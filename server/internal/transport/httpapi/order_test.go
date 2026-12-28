package httpapi_test

import (
	"bytes"
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"golang.org/x/text/unicode/norm"

	"github.com/lehieu2003/coffee-pos/server/internal/auth/authtest"
	"github.com/lehieu2003/coffee-pos/server/internal/platform/config"
	"github.com/lehieu2003/coffee-pos/server/internal/platform/dbtest"
	"github.com/lehieu2003/coffee-pos/server/internal/transport/httpapi"
)

// Quy tắc bán hàng nằm ở test của package order. Ở đây chỉ kiểm tra phần HTTP: mã trạng thái, JSON, tham số và quyền.

// shop là quán có ca đang mở và một món Latte M 45.000 với tùy chọn Thạch 5.000.
type shop struct {
	server
	cashier              uuid.UUID
	token                string
	variant, group, item uuid.UUID
}

func newShop(t *testing.T) shop {
	t.Helper()
	s := shop{server: newServer(t)}
	s.cashier = s.addUser(t, "thungan", "cashier")
	s.token = s.session(t, s.cashier)
	s.exec(t, "INSERT INTO shifts (opening_cash, opened_by) VALUES (0, $1)", s.cashier)
	manager := s.session(t, s.addUser(t, "quanly", "manager"))
	category := decode[httpapi.Category](t, s.call(t, manager, "POST", "/v1/categories",
		object{"name": "Cà phê", "position": 0, "active": true}), http.StatusCreated)
	group := decode[httpapi.ModifierGroup](t, s.call(t, manager, "POST", "/v1/modifier-groups", object{
		"name": "Topping", "min_select": 0, "max_select": 1, "active": true,
		"modifiers": []any{object{"name": "Thạch", "price": 5000, "position": 0, "active": true}},
	}), http.StatusCreated)
	product := decode[httpapi.Product](t, s.call(t, manager, "POST", "/v1/products", object{
		"category_id": category.Id, "name": "Latte", "description": "", "position": 0, "active": true,
		"variants":           []any{object{"name": "M", "price": 45000, "position": 0, "active": true}},
		"modifier_group_ids": []any{group.Id},
	}), http.StatusCreated)
	s.variant, s.group, s.item = product.Variants[0].Id, group.Id, group.Modifiers[0].Id
	return s
}

func (s shop) line() object {
	return object{"variant_id": s.variant, "modifier_ids": []any{s.item}, "quantity": 2, "note": " ít đá "}
}

// order là đơn hai ly giá 100.000, khách đưa 120.000.
func (s shop) order() object {
	return object{"lines": []any{s.line()}, "expected_total": 100000, "payment": object{"method": "cash", "tendered": 120000}}
}

func (s shop) post(t *testing.T, path string, key uuid.UUID, body object) response {
	t.Helper()
	return s.do(t, request{method: "POST", path: path, token: s.token, body: toJSON(t, body), idempotencyKey: key.String()})
}

func (s shop) get(t *testing.T, path string) response {
	t.Helper()
	return s.do(t, request{method: "GET", path: path, token: s.token})
}

// demo là cùng quán nhưng server nhận chuyển khoản demo.
func (s shop) demo() shop {
	cfg := config.Config{MinDesktopVersion: "1.2.3", TransferMode: config.TransferDemo}
	s.Handler = httpapi.NewWithHasher(s.pool, cfg, slog.New(slog.NewJSONHandler(io.Discard, nil)), authtest.NewHasher())
	return s
}

func TestQuoteOverHTTP(t *testing.T) {
	t.Parallel()
	s := newShop(t)
	res := s.call(t, s.token, "POST", "/v1/orders/quote", object{"lines": []any{s.line()}}).want(t, http.StatusOK)
	want := `{"discount":0,"lines":[{"discount":0,"modifiers":[{"group_name":"Topping","name":"Thạch","price":5000}],` +
		`"note":"ít đá","product_name":"Latte","quantity":2,"total":100000,"unit_price":50000,"variant_name":"M"}],` +
		`"subtotal":100000,"total":100000}`
	if got := strings.TrimSpace(string(res.body)); got != want {
		t.Errorf("báo giá = %s\ncần %s", got, want)
	}
}

func TestOrderOverHTTP(t *testing.T) {
	t.Parallel()
	s := newShop(t)
	key := uuid.New()
	first := s.post(t, "/v1/orders", key, s.order())
	o := decode[httpapi.Order](t, first, http.StatusCreated)
	staff := httpapi.StaffRef{Id: s.cashier, DisplayName: "thungan"}
	if o.ReceiptPath == nil || len(*o.ReceiptPath) != len("/r/")+22 || !strings.HasPrefix(*o.ReceiptPath, "/r/") {
		t.Fatalf("receipt_path = %v", o.ReceiptPath)
	}
	tendered, change := int64(120000), int64(20000)
	want := httpapi.Order{
		Id: o.Id, Number: "001", BusinessDay: o.BusinessDay, Status: "PAID", PaymentStatus: "PAID",
		Lines: []httpapi.OrderLine{{
			Id: o.Lines[0].Id, ProductName: "Latte", VariantName: "M", UnitPrice: 50000, Quantity: 2, Note: "ít đá", Total: 100000,
			Modifiers: []httpapi.OrderLineModifier{{GroupName: "Topping", Name: "Thạch", Price: 5000}},
		}},
		Subtotal: 100000, Total: 100000, CreatedBy: staff, CreatedAt: o.CreatedAt, ReceiptPath: o.ReceiptPath,
		Payment: &httpapi.Payment{Method: "cash", Amount: 100000, Tendered: &tendered, Change: &change, ConfirmedBy: staff, PaidAt: o.CreatedAt},
	}
	if got, want := toJSON(t, o), toJSON(t, want); got != want {
		t.Errorf("đơn = %s\ncần %s", got, want)
	}
	if day := o.CreatedAt.In(time.FixedZone("VN", 7*3600)).Format(time.DateOnly); o.BusinessDay.String() != day || time.Since(o.CreatedAt).Abs() > time.Minute {
		t.Errorf("ngày bán hàng %v, tạo lúc %v", o.BusinessDay, o.CreatedAt)
	}

	// Gửi lại nhận đúng mã 201 và nội dung cũ; đọc lại cũng cùng nội dung.
	again := s.post(t, "/v1/orders", key, s.order()).want(t, http.StatusCreated)
	if !bytes.Equal(again.body, first.body) {
		t.Errorf("gửi lại = %s\ncần %s", again.body, first.body)
	}
	if read := s.get(t, "/v1/orders/"+o.Id.String()).want(t, http.StatusOK); !bytes.Equal(read.body, first.body) {
		t.Errorf("đọc lại = %s", read.body)
	}
	list := decode[httpapi.OrderList](t, s.get(t, "/v1/orders"), http.StatusOK)
	if len(list.Orders) != 1 || toJSON(t, list.Orders[0]) != toJSON(t, o) || list.NextCursor != nil {
		t.Errorf("danh sách = %+v", list)
	}
	changed := s.order()
	changed["payment"] = object{"method": "cash", "tendered": 100000}
	s.post(t, "/v1/orders", key, changed).wantError(t, http.StatusConflict, "idempotency_conflict", "")
	path := "/v1/orders/" + o.Id.String()
	s.post(t, path+"/payment", uuid.New(), object{"method": "cash", "tendered": 100000}).wantError(t, http.StatusConflict, "already_paid", "")
	s.post(t, path+"/cancel", uuid.New(), object{"reason": "Thu nhầm"}).wantError(t, http.StatusConflict, "already_paid", "")
	s.get(t, "/v1/orders/"+uuid.NewString()).wantError(t, http.StatusNotFound, "not_found", "")

	var token string
	if err := s.pool.QueryRow(t.Context(), "SELECT receipt_token FROM orders").Scan(&token); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(s.logs.String(), token) || s.queryInt(t, "SELECT count(*) FROM audit_logs a WHERE position($1 IN a::text) > 0", token) != 0 {
		t.Error("log hoặc nhật ký có mã hóa đơn")
	}
}

func TestPayAndCancelOverHTTP(t *testing.T) {
	t.Parallel()
	s := newShop(t)
	body := s.order()
	delete(body, "payment")
	waiting := s.post(t, "/v1/orders", uuid.New(), body)
	o := decode[httpapi.Order](t, waiting, http.StatusCreated)
	for _, field := range []string{"payment\"", "receipt_path", "demo_qr", "cancel_reason"} {
		if bytes.Contains(waiting.body, []byte(`"`+field)) {
			t.Errorf("đơn chờ có %s: %s", field, waiting.body)
		}
	}
	path := "/v1/orders/" + o.Id.String()
	s.post(t, path+"/payment", uuid.New(), object{"method": "transfer"}).wantError(t, http.StatusConflict, "transfer_disabled", "")
	s.post(t, path+"/payment", uuid.New(), object{"method": "cash", "tendered": 1}).wantError(t, http.StatusBadRequest, "invalid_request", "tendered")

	demo := s.demo()
	if got := decode[httpapi.Order](t, demo.get(t, path), http.StatusOK); got.DemoQr == nil || *got.DemoQr != "COFFEE POS DEMO 001 100000" {
		t.Errorf("demo_qr = %v", got.DemoQr)
	}
	key := uuid.New()
	first := demo.post(t, path+"/payment", key, object{"method": "transfer"})
	paid := decode[httpapi.Order](t, first, http.StatusOK)
	if p := paid.Payment; p == nil || !p.Demo || p.Method != "transfer" || p.Tendered != nil || p.Change != nil {
		t.Errorf("thanh toán = %+v", p)
	}
	// Gửi lại sau khi tắt chuyển khoản vẫn nhận kết quả cũ.
	if again := s.post(t, path+"/payment", key, object{"method": "transfer"}).want(t, http.StatusOK); !bytes.Equal(again.body, first.body) {
		t.Errorf("gửi lại = %s", again.body)
	}

	o = decode[httpapi.Order](t, s.post(t, "/v1/orders", uuid.New(), body), http.StatusCreated)
	path = "/v1/orders/" + o.Id.String()
	for name, reason := range map[string]string{
		"rỗng": "", "toàn khoảng trắng": " \t\u00a0\n", "toàn ký tự ẩn": " \u200b\ufeff", "ký tự nối và đệm": "\u200d\u3164\u2800",
		"có ký tự điều khiển": "Khách\x1bđổi ý", "có ký tự đổi hướng": "\u202eý iổđ", "dài 201": strings.Repeat("ớ", 201),
	} {
		t.Run(name, func(t *testing.T) {
			s.post(t, path+"/cancel", uuid.New(), object{"reason": reason}).wantError(t, http.StatusBadRequest, "invalid_request", "reason")
		})
	}
	reason := strings.Repeat("ớ", 200)
	key = uuid.New()
	cancelled := decode[httpapi.Order](t, s.post(t, path+"/cancel", key, object{"reason": "  " + reason + "\n"}), http.StatusOK)
	if cancelled.Status != "CANCELLED" || cancelled.CancelReason == nil || *cancelled.CancelReason != reason {
		t.Errorf("đơn đã hủy = %+v", cancelled)
	}
	// Khoảng trắng hai đầu và dạng Unicode không làm nội dung khác đi.
	s.post(t, path+"/cancel", key, object{"reason": norm.NFD.String(reason)}).want(t, http.StatusOK)
	s.post(t, path+"/cancel", uuid.New(), object{"reason": reason}).wantError(t, http.StatusConflict, "invalid_state", "")
}

func TestOrderBodyValidation(t *testing.T) {
	t.Parallel()
	s := newShop(t)
	id := s.item.String()
	for name, c := range map[string]struct {
		field  string
		change func(body, line object)
	}{
		"tùy chọn trùng":               {"lines[0].modifier_ids", func(_, l object) { l["modifier_ids"] = []any{id, id} }},
		"tùy chọn chỉ khác hoa thường": {"lines[0].modifier_ids", func(_, l object) { l["modifier_ids"] = []any{strings.ToLower(id), strings.ToUpper(id)} }},
		"số lượng 0":                   {"lines[0].quantity", func(_, l object) { l["quantity"] = 0 }},
		"số lượng 100":                 {"lines[0].quantity", func(_, l object) { l["quantity"] = 100 }},
		"ghi chú dài 201":              {"lines[0].note", func(_, l object) { l["note"] = strings.Repeat("ớ", 201) }},
		"không có dòng":                {"lines", func(b, _ object) { b["lines"] = []any{} }},
		"phương thức lạ":               {"payment.method", func(b, _ object) { b["payment"] = object{"method": "card"} }},
		"tiền mặt không ghi khách đưa": {"payment.tendered", func(b, _ object) { b["payment"] = object{"method": "cash"} }},
		"món không tồn tại":            {"lines[0].variant_id", func(_, l object) { l["variant_id"] = uuid.New() }},
	} {
		t.Run(name, func(t *testing.T) {
			line := s.line()
			body := s.order()
			body["lines"] = []any{line}
			c.change(body, line)
			s.post(t, "/v1/orders", uuid.New(), body).wantError(t, http.StatusBadRequest, "invalid_request", c.field)
		})
	}
	// 51 dòng bị từ chối, 50 dòng thì được.
	body := s.order()
	lines := []any{}
	for range 50 {
		line := s.line()
		line["note"] = "  " + strings.Repeat("ớ", 200) + " "
		lines = append(lines, line)
	}
	body["lines"], body["expected_total"], body["payment"] = append(lines, s.line()), 5_100_000, object{"method": "cash", "tendered": 9_000_000}
	s.post(t, "/v1/orders", uuid.New(), body).wantError(t, http.StatusBadRequest, "invalid_request", "lines")
	body["lines"], body["expected_total"] = lines, 5_000_000
	if o := decode[httpapi.Order](t, s.post(t, "/v1/orders", uuid.New(), body), http.StatusCreated); o.Lines[49].Note != strings.Repeat("ớ", 200) {
		t.Errorf("ghi chú = %q", o.Lines[49].Note)
	}
}

func TestListOrdersParams(t *testing.T) {
	t.Parallel()
	s := newShop(t)
	for range 3 {
		s.post(t, "/v1/orders", uuid.New(), s.order()).want(t, http.StatusCreated)
	}
	today := decode[httpapi.OrderList](t, s.get(t, "/v1/orders"), http.StatusOK).Orders[0].BusinessDay.String()
	for query, want := range map[string]int{
		"":           3,
		"?number=2":  1,
		"?number=02": 1,
		"?status=PAID&payment_status=PAID&from=" + today + "&to=" + today: 3,
		"?status=CANCELLED":   0,
		"?to=2000-01-01":      0,
		"?from=9999-12-31":    0,
		"?number=2147483647":  0,
		"?la=1&from=" + today: 3,
	} {
		res := s.get(t, "/v1/orders"+query)
		if list := decode[httpapi.OrderList](t, res, http.StatusOK); len(list.Orders) != want || !bytes.Contains(res.body, []byte(`"orders":[`)) {
			t.Errorf("%q: %d đơn, cần %d", query, len(list.Orders), want)
		}
	}
	for query, field := range map[string]string{
		"status=paid": "status", "status=": "status", "status=OPEN": "status",
		"payment_status=paid": "payment_status", "payment_status=": "payment_status",
		"number=0": "number", "number=-1": "number", "number=2147483648": "number", "number=x": "number", "number=1.5": "number",
		"from=2026-13-01": "from", "from=27/12/2026": "from", "to=2026-02-30": "to",
		"from=": "from", "to=": "to", "from=&to=2026-12-27": "from",
		"from=2026-12-28&to=2026-12-27": "from",
		"cursor=":                       "cursor", "cursor=sai": "cursor", "cursor=" + strings.Repeat("a", 201): "cursor",
		"cursor=" + url.QueryEscape("2026-12-27/1"): "cursor",
	} {
		t.Run(query, func(t *testing.T) {
			s.get(t, "/v1/orders?"+query).wantError(t, http.StatusBadRequest, "invalid_request", field)
		})
	}
}

func TestListOrdersPagesOverHTTP(t *testing.T) {
	t.Parallel()
	s := newShop(t)
	s.exec(t, `INSERT INTO orders (business_day, number, status, payment_status, subtotal, total, receipt_token, created_by, created_at)
		SELECT '2026-12-27', n, 'PENDING_PAYMENT', 'UNPAID', 0, 0, lpad(n::text, 22, 'a'), $1, '2026-12-27 01:00Z' FROM generate_series(1, 60) n`, s.cashier)
	seen := map[string]bool{}
	path, pages := "/v1/orders?from=2026-12-27", 0
	for query := ""; ; pages++ {
		list := decode[httpapi.OrderList](t, s.get(t, path+query), http.StatusOK)
		for _, o := range list.Orders {
			seen[o.Number] = true
		}
		if list.NextCursor == nil || pages > 2 {
			break
		}
		query = "&cursor=" + url.QueryEscape(*list.NextCursor)
	}
	if len(seen) != 60 || pages != 1 {
		t.Errorf("thấy %d đơn trong %d trang", len(seen), pages+1)
	}
}

// Mất câu trả lời đúng lúc commit: app phải biết là chưa rõ (500 internal), chứ không phải chắc chắn chưa ghi (503).
func TestLostCommitIsUnclear(t *testing.T) {
	t.Parallel()
	for name, how := range map[string]dbtest.LostCommit{"mất kết nối": dbtest.CommitDisconnects, "hết giờ": dbtest.CommitHangs} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := newShop(t)
			pool, fault := dbtest.WithCommitFault(t, s.pool)
			s.Handler = httpapi.NewWithHasher(pool, config.Config{MinDesktopVersion: "1.2.3"},
				slog.New(slog.NewJSONHandler(s.logs, nil)), authtest.NewHasher())
			key := uuid.New()
			// Hạn của yêu cầu ngắn hơn 15 giây của server, để không phải chờ lâu.
			ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
			defer cancel()
			r := httptest.NewRequestWithContext(ctx, http.MethodPost, "/v1/orders", strings.NewReader(toJSON(t, s.order())))
			r.Header.Set("Content-Type", "application/json")
			r.Header.Set("Authorization", "Bearer "+s.token)
			r.Header.Set("Idempotency-Key", key.String())
			w := httptest.NewRecorder()
			fault.Arm(how)
			s.ServeHTTP(w, r)
			response{w.Result(), w.Body.Bytes()}.wantError(t, http.StatusInternalServerError, "internal", "")

			counts := func() [2]int {
				return [2]int{s.queryInt(t, "SELECT count(*) FROM orders"), s.queryInt(t, "SELECT count(*) FROM payments")}
			}
			if got := counts(); got != [2]int{1, 1} {
				t.Fatalf("đơn và thanh toán = %v, test cần commit đã xong", got)
			}
			if out := s.logs.String(); !strings.Contains(out, "commit") || !strings.Contains(out, `"level":"ERROR"`) {
				t.Errorf("log thiếu lỗi gốc: %s", out)
			}
			o := decode[httpapi.Order](t, s.post(t, "/v1/orders", key, s.order()), http.StatusCreated)
			if got := counts(); got != [2]int{1, 1} || o.Number != "001" || o.PaymentStatus != "PAID" {
				t.Errorf("gửi lại cùng khóa: %v, đơn %+v", got, o)
			}
		})
	}
}

// Mất quyền hoặc mất phiên thì không nhận lại được kết quả cũ, kể cả với đúng khóa.
func TestReplayChecksPermissionAgain(t *testing.T) {
	t.Parallel()
	s := newShop(t)
	key := uuid.New()
	s.post(t, "/v1/orders", key, s.order()).want(t, http.StatusCreated)
	s.exec(t, "UPDATE user_roles SET role = 'barista' WHERE user_id = $1", s.cashier)
	s.post(t, "/v1/orders", key, s.order()).wantError(t, http.StatusForbidden, "forbidden", "")
	s.exec(t, "UPDATE users SET active = false WHERE id = $1", s.cashier)
	s.post(t, "/v1/orders", key, s.order()).wantError(t, http.StatusUnauthorized, "unauthenticated", "")
}

func TestConcurrentSameKeyOverHTTP(t *testing.T) {
	t.Parallel()
	s := newShop(t)
	key := uuid.New()
	bodies := make([][]byte, 20)
	var wg sync.WaitGroup
	for i := range bodies {
		wg.Go(func() { bodies[i] = s.post(t, "/v1/orders", key, s.order()).want(t, http.StatusCreated).body })
	}
	wg.Wait()
	for i := range bodies {
		if !bytes.Equal(bodies[i], bodies[0]) {
			t.Errorf("phản hồi %d = %s\ncần %s", i, bodies[i], bodies[0])
		}
	}
	if o, p := s.queryInt(t, "SELECT count(*) FROM orders"), s.queryInt(t, "SELECT count(*) FROM payments"); o != 1 || p != 1 {
		t.Errorf("có %d đơn, %d thanh toán", o, p)
	}
}

// Màn thu tiền dựa vào giá trị này để hiện nút chuyển khoản, nên nó phải khớp với việc server có nhận hay không.
func TestSettingsShowTransferMode(t *testing.T) {
	t.Parallel()
	s := newShop(t)
	for want, s := range map[httpapi.TransferMode]shop{httpapi.TransferModeOff: s, httpapi.TransferModeDemo: s.demo()} {
		if got := decode[httpapi.Settings](t, s.get(t, "/v1/settings"), http.StatusOK).TransferMode; got != want {
			t.Errorf("transfer_mode = %q, cần %q", got, want)
		}
	}
}
