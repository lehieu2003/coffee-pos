package receipt_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"regexp"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/lehieu2003/coffee-pos/server/internal/platform/dbtest"
	"github.com/lehieu2003/coffee-pos/server/internal/receipt"
)

const (
	cashToken    = "cash-AAAAAAAAAAAAAAAA_" //nolint:gosec // mã giả cho test
	demoToken    = "demo-AAAAAAAAAAAAAAAA_"
	waitingToken = "wait-AAAAAAAAAAAAAAAA_"
	cancelToken  = "stop-AAAAAAAAAAAAAAAA_"
	missingToken = "none-AAAAAAAAAAAAAAAA_"
	staffName    = "Nguyễn Thu Ngân"
	itemNote     = "ít ngọt, anh Minh 0900000000"
)

type shop struct {
	pool    *pgxpool.Pool
	handler http.Handler
	log     *bytes.Buffer
	ids     []string
}

// serve gắn handler như httpapi, với IP lấy từ RemoteAddr.
func (s *shop) serve() {
	s.log = &bytes.Buffer{}
	logger := slog.New(slog.NewJSONHandler(s.log, &slog.HandlerOptions{Level: slog.LevelDebug}))
	type ipKey struct{}
	mux := http.NewServeMux()
	mux.Handle("GET /r/{token}", receipt.Handler(s.pool, logger, func(ctx context.Context) netip.Addr {
		return ctx.Value(ipKey{}).(netip.Addr)
	}))
	s.handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ip := netip.MustParseAddrPort(r.RemoteAddr).Addr()
		mux.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), ipKey{}, ip)))
	})
}

func (s *shop) id(t *testing.T, sql string, args ...any) string {
	t.Helper()
	var id string
	if err := s.pool.QueryRow(t.Context(), sql+" RETURNING id", args...).Scan(&id); err != nil {
		t.Fatalf("%s: %v", sql, err)
	}
	s.ids = append(s.ids, id)
	return id
}

func (s *shop) exec(t *testing.T, sql string, args ...any) {
	t.Helper()
	if _, err := s.pool.Exec(t.Context(), sql, args...); err != nil {
		t.Fatalf("%s: %v", sql, err)
	}
}

// newShop có một đơn trả tiền mặt đủ mọi phần, một đơn chuyển khoản demo, một đơn chờ và một đơn đã hủy.
func newShop(t *testing.T) *shop {
	t.Helper()
	s := &shop{pool: dbtest.New(t)}
	s.serve()
	s.exec(t, `UPDATE settings SET shop_name = 'Quán <b>Mây</b>', address = '1 Đường A', phone = '028 1234 5678',
		receipt_footer = $1`, "Cảm ơn quý khách\n<script>alert(1)</script>")
	user := s.id(t, "INSERT INTO users (username, display_name, password_hash) VALUES ('thungan1', $1, 'x')", staffName)
	shift := s.id(t, "INSERT INTO shifts (opening_cash, opened_by) VALUES (777000, $1)", user)
	category := s.id(t, "INSERT INTO categories (name, name_key) VALUES ('Trà', 'trà')")
	product := s.id(t, "INSERT INTO products (category_id, name, name_key) VALUES ($1, 'Tên mới', 'tên mới')", category)
	variant := s.id(t, "INSERT INTO product_variants (product_id, name, name_key, price) VALUES ($1, 'M', 'm', 1)", product)
	group := s.id(t, "INSERT INTO modifier_groups (name, name_key, min_select, max_select) VALUES ('Đá', 'đá', 0, 2)")
	modifier := func(name string) string {
		return s.id(t, "INSERT INTO modifiers (group_id, name, name_key, price) VALUES ($1, $2, $2, 1)", group, name)
	}
	lessIce, pearl := modifier("ít"), modifier("trân châu")

	order := func(number int, token string, total int) string {
		// 17:30 ngày 27 giờ UTC là 00:30 ngày 28 ở Việt Nam.
		return s.id(t, `INSERT INTO orders (business_day, number, status, payment_status, subtotal, total, receipt_token, created_by, created_at)
			VALUES ('2026-12-28', $1, 'PENDING_PAYMENT', 'UNPAID', $2, $2, $3, $4, '2026-12-27 17:30Z')`, number, total, token, user)
	}
	pay := func(order, method string, demo bool, amount int, tendered any) {
		s.id(t, `INSERT INTO payments (order_id, shift_id, method, demo, amount, tendered, confirmed_by, paid_at)
			VALUES ($1, $2, $3, $4, $5, $6, $7, '2026-12-27 17:31Z')`, order, shift, method, demo, amount, tendered, user)
		s.exec(t, "UPDATE orders SET status = 'PAID', payment_status = 'PAID' WHERE id = $1", order)
	}
	item := func(order string, position int, name, note string, price, quantity int) string {
		return s.id(t, `INSERT INTO order_items (order_id, position, variant_id, product_name, variant_name, unit_price, quantity, note, total)
			VALUES ($1, $2, $3, $4, 'L', $5, $6, $7, $5::bigint * $6::integer)`, order, position, variant, name, price, quantity, note)
	}

	cash := order(7, cashToken, 1235000)
	// Thêm ngược thứ tự, để thấy trang xếp theo position.
	item(cash, 1, "Bạc xỉu", "", 35000, 1)
	tea := item(cash, 0, `Trà <img src=x onerror=alert(1)> đào`, itemNote, 400000, 3)
	s.exec(t, `INSERT INTO order_item_modifiers (order_item_id, position, modifier_id, group_name, name, price)
		VALUES ($1, 1, $2, 'Topping', 'Trân châu', 5000), ($1, 0, $3, 'Đá', 'Ít <u>', 0)`, tea, pearl, lessIce)
	pay(cash, "cash", false, 1235000, 5678000)

	demo := order(1234, demoToken, 35000)
	item(demo, 0, "Bạc xỉu", "", 35000, 1)
	pay(demo, "transfer", true, 35000, nil)
	order(8, waitingToken, 35000)
	s.exec(t, "UPDATE orders SET status = 'CANCELLED', cancel_reason = 'Khách đổi ý' WHERE id = $1", order(9, cancelToken, 35000))
	return s
}

func (s *shop) get(t *testing.T, path, remote string) *httptest.ResponseRecorder {
	t.Helper()
	r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, path, nil)
	r.RemoteAddr = remote
	w := httptest.NewRecorder()
	s.handler.ServeHTTP(w, r)
	return w
}

const guest = "192.0.2.1:1234"

func wantContains(t *testing.T, body string, parts ...string) {
	t.Helper()
	// Các phần phải xuất hiện đúng thứ tự.
	rest := body
	for _, part := range parts {
		_, after, ok := strings.Cut(rest, part)
		if !ok {
			t.Fatalf("trang thiếu %q sau các phần trước đó:\n%s", part, body)
		}
		rest = after
	}
}

func TestReceiptShowsOrder(t *testing.T) {
	t.Parallel()
	s := newShop(t)
	w := s.get(t, "/r/"+cashToken, guest)
	if w.Code != http.StatusOK || w.Header().Get("Content-Type") != "text/html; charset=utf-8" {
		t.Fatalf("phản hồi = %d %q", w.Code, w.Header().Get("Content-Type"))
	}
	wantContains(t, w.Body.String(),
		`<html lang="vi">`, "Quán &lt;b&gt;Mây&lt;/b&gt;", "1 Đường A", "028 1234 5678",
		"007", "00:31 28/12/2026",
		"Trà &lt;img src=x onerror=alert(1)&gt; đào", "1.200.000đ", "3 × 400.000đ", "Size: L", "Đá: Ít &lt;u&gt;", "Topping: Trân châu (+5.000đ)",
		"Bạc xỉu", "35.000đ",
		"Tổng cộng", "1.235.000đ", "Tiền mặt",
		"Cảm ơn quý khách\n&lt;script&gt;alert(1)&lt;/script&gt;")
}

func TestReceiptHidesInternalData(t *testing.T) {
	t.Parallel()
	s := newShop(t)
	for _, token := range []string{cashToken, demoToken} {
		body := s.get(t, "/r/"+token, guest).Body.String()
		// 5.678.000 là tiền khách đưa, 4.443.000 là tiền thừa, 777.000 là tiền đầu ca.
		secrets := append([]string{staffName, "thungan1", "5.678.000", "5678000", "4.443.000", "777.000", token, "Ghi chú", itemNote}, s.ids...)
		for _, secret := range secrets {
			if strings.Contains(body, secret) {
				t.Errorf("trang của %s có %q", token, secret)
			}
		}
	}
}

// Thu ngân có thể gõ tên hay số điện thoại khách vào ghi chú, nên trang không được đọc cột đó.
func TestReceiptDoesNotReadNotes(t *testing.T) {
	t.Parallel()
	s := newShop(t)
	s.exec(t, "ALTER TABLE order_items RENAME note TO note_moved")
	if w := s.get(t, "/r/"+cashToken, guest); w.Code != http.StatusOK {
		t.Errorf("phản hồi = %d, cần 200: %s", w.Code, s.log)
	}
}

func TestDemoTransferIsLabelled(t *testing.T) {
	t.Parallel()
	s := newShop(t)
	wantContains(t, s.get(t, "/r/"+demoToken, guest).Body.String(), "1234", "Chuyển khoản (demo)")
	if body := s.get(t, "/r/"+cashToken, guest).Body.String(); strings.Contains(body, "demo") {
		t.Error("hóa đơn tiền mặt có chữ demo")
	}
}

// Người ngoài không được biết một mã có đơn hay không, kể cả đơn chưa trả hoặc đã hủy.
func TestUnavailableReceiptsLookTheSame(t *testing.T) {
	t.Parallel()
	s := newShop(t)
	want := s.get(t, "/r/"+missingToken, guest)
	if want.Code != http.StatusNotFound || !strings.Contains(want.Body.String(), "Không tìm thấy hóa đơn") {
		t.Fatalf("mã không tồn tại = %d %s", want.Code, want.Body)
	}
	for name, path := range map[string]string{
		"chờ thanh toán": "/r/" + waitingToken, "đã hủy": "/r/" + cancelToken, "quá ngắn": "/r/abc",
		"quá dài": "/r/" + cashToken + "A", "ký tự lạ": "/r/%00%ff'--", "có xuống dòng": "/r/" + cashToken + "%0A",
	} {
		got := s.get(t, path, guest)
		if got.Code != want.Code || got.Body.String() != want.Body.String() {
			t.Errorf("%s: %d, khác với mã không tồn tại", name, got.Code)
		}
		for key := range want.Header() {
			if got.Header().Get(key) != want.Header().Get(key) {
				t.Errorf("%s: %s = %q, cần %q", name, key, got.Header().Get(key), want.Header().Get(key))
			}
		}
	}
}

func TestMalformedTokenSkipsDatabase(t *testing.T) {
	t.Parallel()
	s := newShop(t)
	s.pool.Close()
	if w := s.get(t, "/r/sai", guest); w.Code != http.StatusNotFound {
		t.Errorf("mã sai dạng = %d, cần 404 dù database đã tắt", w.Code)
	}
	if w := s.get(t, "/r/"+missingToken, guest); w.Code == http.StatusNotFound {
		t.Error("database đã tắt mà vẫn báo không có hóa đơn")
	}
}

var styleTag = regexp.MustCompile(`(?s)<style>(.*?)</style>`)

func TestSecurityHeaders(t *testing.T) {
	t.Parallel()
	s := newShop(t)
	for name, path := range map[string]string{"hóa đơn": "/r/" + cashToken, "không có": "/r/" + missingToken} {
		w := s.get(t, path, guest)
		body := w.Body.String()
		for key, want := range map[string]string{
			"Cache-Control": "no-store, no-transform", "Referrer-Policy": "no-referrer", "X-Robots-Tag": "noindex, nofollow",
			"X-Content-Type-Options": "nosniff",
		} {
			if got := w.Header().Get(key); got != want {
				t.Errorf("%s: %s = %q, cần %q", name, key, got, want)
			}
		}
		style := styleTag.FindStringSubmatch(body)
		if style == nil {
			t.Fatalf("%s: không có thẻ style", name)
		}
		hash := sha256.Sum256([]byte(style[1]))
		want := "default-src 'none'; style-src 'sha256-" + base64.StdEncoding.EncodeToString(hash[:]) +
			"'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'"
		if got := w.Header().Get("Content-Security-Policy"); got != want {
			t.Errorf("%s: CSP = %q, cần %q", name, got, want)
		}
		// Style theo thuộc tính bị CSP chặn, và trang không được tải gì.
		for _, banned := range []string{"<script", " style=", "src=\"", "http:", "https:", "@import", "url("} {
			if strings.Contains(body, banned) {
				t.Errorf("%s: trang có %q", name, banned)
			}
		}
		wantContains(t, body, `name="viewport"`, `name="robots" content="noindex, nofollow"`)
	}
}

func TestOnlyGetAndHead(t *testing.T) {
	t.Parallel()
	s := newShop(t)
	// Server thật, vì net/http bỏ nội dung của HEAD chứ không phải handler.
	server := httptest.NewServer(s.handler)
	defer server.Close()
	for method, want := range map[string]int{"GET": 200, "HEAD": 200, "POST": 405, "PUT": 405, "DELETE": 405} {
		r, err := http.NewRequestWithContext(t.Context(), method, server.URL+"/r/"+cashToken, nil)
		if err != nil {
			t.Fatal(err)
		}
		res, err := server.Client().Do(r)
		if err != nil {
			t.Fatal(err)
		}
		body, err := io.ReadAll(res.Body)
		_ = res.Body.Close()
		if err != nil || res.StatusCode != want || method == "HEAD" && len(body) != 0 {
			t.Errorf("%s = %d, %d byte, %v; cần %d", method, res.StatusCode, len(body), err, want)
		}
	}
}

func TestRateLimitPerIP(t *testing.T) {
	t.Parallel()
	s := newShop(t)
	for i := range 60 {
		if w := s.get(t, "/r/"+missingToken, guest); w.Code != http.StatusNotFound {
			t.Fatalf("lần %d = %d", i+1, w.Code)
		}
	}
	w := s.get(t, "/r/"+cashToken, guest)
	if w.Code != http.StatusTooManyRequests || w.Header().Get("Retry-After") == "" || !strings.Contains(w.Body.String(), "thử lại") {
		t.Errorf("quá giới hạn = %d, Retry-After %q: %s", w.Code, w.Header().Get("Retry-After"), w.Body)
	}
	if w := s.get(t, "/r/"+cashToken, "192.0.2.2:1234"); w.Code != http.StatusOK {
		t.Errorf("IP khác = %d, cần 200", w.Code)
	}
}

// Cả quán thường chung một IP công khai, nên mã gõ sai không được làm người khác hết lượt.
func TestMalformedTokenDoesNotCount(t *testing.T) {
	t.Parallel()
	s := newShop(t)
	for i := range 100 {
		if w := s.get(t, "/r/sai", guest); w.Code != http.StatusNotFound {
			t.Fatalf("lần %d = %d, cần 404", i+1, w.Code)
		}
	}
	if w := s.get(t, "/r/"+cashToken, guest); w.Code != http.StatusOK {
		t.Errorf("mã đúng = %d, cần 200", w.Code)
	}
}

func TestDatabaseErrorDoesNotLeak(t *testing.T) {
	t.Parallel()
	s := newShop(t)
	s.exec(t, "ALTER TABLE payments RENAME TO payments_moved")
	w := s.get(t, "/r/"+cashToken, guest)
	if w.Code != http.StatusInternalServerError || strings.Contains(w.Body.String(), "payments") ||
		!strings.Contains(w.Body.String(), "Chưa mở được hóa đơn") {
		t.Errorf("phản hồi = %d %s", w.Code, w.Body)
	}
	if out := s.log.String(); !strings.Contains(out, "payments") || strings.Contains(out, cashToken) {
		t.Errorf("log phải có nguyên nhân và không có mã: %s", out)
	}
}

func TestCancelledRequestIsNotAnError(t *testing.T) {
	t.Parallel()
	s := newShop(t)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	r := httptest.NewRequestWithContext(ctx, http.MethodGet, "/r/"+cashToken, nil)
	s.handler.ServeHTTP(httptest.NewRecorder(), r)
	if out := s.log.String(); strings.Contains(out, `"level":"ERROR"`) {
		t.Errorf("khách đóng trang mà server ghi lỗi: %s", out)
	}
}
