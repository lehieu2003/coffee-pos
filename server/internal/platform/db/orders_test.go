package db_test

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/getkin/kin-openapi/openapi3"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/lehieu2003/coffee-pos/server/internal/platform/db"
	"github.com/lehieu2003/coffee-pos/server/internal/platform/dbtest"
	"github.com/lehieu2003/coffee-pos/server/internal/transport/httpapi"
)

const foreignKeyViolation = "23503"

// row là giá trị của từng cột khi thêm một dòng.
type row map[string]any

// with trả về bản sao của r với các cột trong changes được thay.
func (r row) with(changes row) row {
	r = maps.Clone(r)
	maps.Copy(r, changes)
	return r
}

type execer interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

func insertRow(ctx context.Context, q execer, table string, r row) error {
	columns := slices.Sorted(maps.Keys(r))
	marks, args := make([]string, len(columns)), make([]any, len(columns))
	for i, column := range columns {
		marks[i], args[i] = fmt.Sprintf("$%d", i+1), r[column]
	}
	_, err := q.Exec(ctx, fmt.Sprintf("INSERT INTO %s (%s) VALUES (%s)", table, strings.Join(columns, ", "), strings.Join(marks, ", ")), args...)
	return err
}

// sale là database có một ca đang mở, một đơn đã trả tiền mặt và một đơn chờ thanh toán. rows là một dòng hợp lệ
// chưa được thêm cho mỗi bảng.
type sale struct {
	pool             *pgxpool.Pool
	user, paid, wait string
	shift            string
	rows             map[string]row
}

func newSale(t *testing.T) sale {
	t.Helper()
	s := sale{pool: dbtest.New(t)}
	m := newMenu(t, s.pool)
	id := func(sql string, args ...any) (id string) {
		t.Helper()
		if err := s.pool.QueryRow(t.Context(), sql+" RETURNING id", args...).Scan(&id); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
		return id
	}
	s.user = id("INSERT INTO users (username, display_name, password_hash) VALUES ('lan', 'Lan', 'x')")
	s.shift = id("INSERT INTO shifts (opening_cash, opened_by) VALUES (500000, $1)", s.user)
	order := `INSERT INTO orders (business_day, number, status, payment_status, subtotal, total, receipt_token, created_by, created_at)
		VALUES ('2026-12-27', $1, 'PENDING_PAYMENT', 'UNPAID', 45000, 45000, $2, $3, '2026-12-27 01:00Z')`
	s.paid = id(order, 1, strings.Repeat("a", 22), s.user)
	s.wait = id(order, 2, strings.Repeat("b", 22), s.user)
	mustExec(t, s.pool, `INSERT INTO payments (order_id, shift_id, method, demo, amount, tendered, confirmed_by)
		VALUES ($1, $2, 'cash', false, 45000, 50000, $3)`, s.paid, s.shift, s.user)
	mustExec(t, s.pool, "UPDATE orders SET status = 'PAID', payment_status = 'PAID' WHERE id = $1", s.paid)
	item := id(`INSERT INTO order_items (order_id, position, variant_id, product_name, variant_name, unit_price, quantity, total)
		VALUES ($1, 0, $2, 'Latte', 'M', 45000, 1, 45000)`, s.paid, m.variantM)

	s.rows = map[string]row{
		"orders": {
			"business_day": "2026-12-27", "number": 3, "status": "PENDING_PAYMENT", "payment_status": "UNPAID",
			"subtotal": 45000, "discount": 0, "total": 45000, "receipt_token": strings.Repeat("c", 22),
			"created_by": s.user, "created_at": time.Date(2026, 12, 27, 1, 0, 0, 0, time.UTC),
		},
		"order_items": {
			"order_id": s.wait, "position": 0, "variant_id": m.variantM, "product_name": "Latte", "variant_name": "M",
			"unit_price": 45000, "quantity": 2, "note": "", "discount": 0, "total": 90000,
		},
		"order_item_modifiers": {
			"order_item_id": item, "position": 0, "modifier_id": m.modifier, "group_name": "Topping", "name": "Thạch", "price": 5000,
		},
		"payments": {
			"order_id": s.wait, "shift_id": s.shift, "method": "cash", "demo": false, "amount": 45000, "tendered": 45000,
			"confirmed_by": s.user,
		},
		"shifts":          {"opening_cash": 0, "opened_by": s.user, "status": "CLOSED", "closed_by": s.user, "closed_at": time.Now()},
		"shift_movements": {"shift_id": s.shift, "kind": "in", "amount": 1000, "reason": "Thêm tiền lẻ", "created_by": s.user},
		"shift_counts":    {"shift_id": s.shift, "counted_cash": 545000, "counted_by": s.user},
		"order_counters":  {"business_day": "2026-12-27", "last_number": 2},
		"idempotency_keys": {
			"actor_id": s.user, "key": "0190a0b0-0000-7000-8000-000000000000", "operation": "createOrder",
			"request_hash": make([]byte, 32), "response": `{"id": 1}`,
		},
	}
	return s
}

// try thêm một dòng rồi bỏ thay đổi, sau khi chạy các câu trong before.
func (s sale) try(t *testing.T, table string, r row, before ...string) error {
	t.Helper()
	tx, err := s.pool.Begin(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(context.WithoutCancel(t.Context())) }()
	for _, sql := range before {
		if _, err := tx.Exec(t.Context(), sql); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
	}
	return insertRow(t.Context(), tx, table, r)
}

func TestOrderConstraints(t *testing.T) {
	t.Parallel()
	s := newSale(t)
	for table, r := range s.rows {
		if err := s.try(t, table, r); err != nil {
			t.Fatalf("%s: dòng mẫu phải hợp lệ: %v", table, err)
		}
	}

	for _, c := range []struct {
		name, table string
		changes     row
		code        string
		constraint  string
	}{
		{"trùng mã trong ngày", "orders", row{"number": 1}, uniqueViolation, "orders_number_key"},
		{"trùng mã hóa đơn", "orders", row{"receipt_token": strings.Repeat("a", 22)}, uniqueViolation, "orders_receipt_token_key"},
		{"mã hóa đơn quá ngắn", "orders", row{"receipt_token": "abc"}, checkViolation, "orders_receipt_token_check"},
		{"tổng sai", "orders", row{"total": 44999}, checkViolation, "orders_total_check"},
		{"tổng âm", "orders", row{"discount": 45001, "total": -1}, checkViolation, "orders_total_check"},
		{"giảm giá âm", "orders", row{"discount": -1, "total": 45001}, checkViolation, "orders_discount_check"},
		{"mã số 0", "orders", row{"number": 0}, checkViolation, "orders_number_check"},
		{"trạng thái lạ", "orders", row{"status": "OPEN"}, checkViolation, ""},
		{"đã trả mà ghi chưa trả", "orders", row{"status": "PAID"}, checkViolation, "orders_paid_check"},
		{"hủy mà ghi đã trả", "orders", row{"status": "CANCELLED", "payment_status": "PAID", "cancel_reason": "x"}, checkViolation, "orders_paid_check"},
		{"hủy không lý do", "orders", row{"status": "CANCELLED"}, checkViolation, "orders_cancel_reason_check"},
		{"có lý do mà chưa hủy", "orders", row{"cancel_reason": "x"}, checkViolation, "orders_cancel_reason_check"},
		// 17:00 UTC là 0 giờ hôm sau ở Việt Nam.
		{"sai ngày bán hàng", "orders", row{"created_at": time.Date(2026, 12, 27, 17, 0, 0, 0, time.UTC)}, checkViolation, "orders_business_day_check"},
		{"dòng tính sai", "order_items", row{"total": 90001}, checkViolation, "order_items_total_check"},
		{"dòng âm", "order_items", row{"discount": 90001, "total": -1}, checkViolation, "order_items_total_check"},
		{"dòng thứ 51", "order_items", row{"position": 50}, checkViolation, "order_items_position_check"},
		{"thu đơn đã trả", "payments", row{"order_id": s.paid}, raiseException, ""},
		{"thu khác tổng của đơn", "payments", row{"amount": 44999}, raiseException, ""},
		{"thu tiền không có ca", "payments", row{"shift_id": nil}, raiseException, ""},
		{"khách đưa thiếu", "payments", row{"tendered": 44999}, checkViolation, "payments_tendered_check"},
		{"tiền mặt không ghi khách đưa", "payments", row{"tendered": nil}, checkViolation, "payments_tendered_check"},
		{"chuyển khoản có khách đưa", "payments", row{"method": "transfer"}, checkViolation, "payments_tendered_check"},
		{"tiền mặt demo", "payments", row{"demo": true}, checkViolation, "payments_demo_check"},
		{"phương thức lạ", "payments", row{"method": "card"}, checkViolation, ""},
		{"ca thứ hai chưa chốt", "shifts", row{"status": "OPEN", "closed_by": nil, "closed_at": nil}, uniqueViolation, "shifts_one_unclosed_key"},
		{"ca thứ hai đang đếm", "shifts", row{"status": "COUNTING", "closed_by": nil, "closed_at": nil}, uniqueViolation, "shifts_one_unclosed_key"},
		{"chốt mà không ghi ai", "shifts", row{"closed_by": nil}, checkViolation, "shifts_closed_check"},
		{"chưa chốt mà ghi người chốt", "shifts", row{"status": "OPEN"}, checkViolation, "shifts_closed_check"},
		{"loại thu chi lạ", "shift_movements", row{"kind": "refund"}, checkViolation, "shift_movements_kind_check"},
		{"mã băm sai độ dài", "idempotency_keys", row{"request_hash": []byte{1}}, checkViolation, "idempotency_keys_request_hash_check"},
		{"bộ đếm từ 0", "order_counters", row{"last_number": 0}, checkViolation, "order_counters_last_number_check"},
	} {
		t.Run(c.name, func(t *testing.T) {
			wantPgError(t, c.table, s.try(t, c.table, s.rows[c.table].with(c.changes)), c.code, c.constraint)
		})
	}

	for name, c := range map[string]struct {
		table   string
		changes row
	}{
		"mã 1 của ngày khác":       {"orders", row{"number": 1, "business_day": "2026-12-28", "created_at": time.Date(2026, 12, 27, 17, 0, 0, 0, time.UTC)}},
		"giây cuối ngày":           {"orders", row{"created_at": time.Date(2026, 12, 27, 16, 59, 59, 0, time.UTC)}},
		"đơn 0đ":                   {"orders", row{"subtotal": 0, "total": 0}},
		"giảm hết":                 {"orders", row{"discount": 45000, "total": 0}},
		"chuyển khoản demo":        {"payments", row{"method": "transfer", "demo": true, "tendered": nil}},
		"chuyển khoản thật về sau": {"payments", row{"method": "transfer", "tendered": nil}},
	} {
		if err := s.try(t, c.table, s.rows[c.table].with(c.changes)); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}

	// Trạng thái của đơn chưa kịp đổi thì thanh toán thứ hai vẫn bị chặn.
	err := db.InTx(t.Context(), s.pool, func(tx pgx.Tx) error {
		if err := insertRow(t.Context(), tx, "payments", s.rows["payments"]); err != nil {
			t.Fatal(err)
		}
		return insertRow(t.Context(), tx, "payments", s.rows["payments"])
	})
	wantPgError(t, "thanh toán lần hai", err, uniqueViolation, "payments_order_id_key")

	// Cùng khóa của người khác là khóa khác; cùng người thì trùng.
	key := s.rows["idempotency_keys"]
	if err := insertRow(t.Context(), s.pool, "idempotency_keys", key); err != nil {
		t.Fatal(err)
	}
	wantPgError(t, "khóa trùng", s.try(t, "idempotency_keys", key), uniqueViolation, "idempotency_keys_pkey")
	other := "INSERT INTO users (id, username, display_name, password_hash) VALUES ('0190a0b0-0000-7000-8000-000000000001', 'minh', 'Minh', 'x')"
	if err := s.try(t, "idempotency_keys", key.with(row{"actor_id": "0190a0b0-0000-7000-8000-000000000001"}), other); err != nil {
		t.Errorf("khóa của người khác: %v", err)
	}
	_, err = s.pool.Exec(t.Context(), "DELETE FROM orders WHERE id = $1", s.paid)
	wantPgError(t, "xóa đơn đã trả", err, foreignKeyViolation, "")
}

// Giới hạn lấy từ hợp đồng API, nên đổi một bên mà quên bên kia thì test lỗi.
func TestOrderLimitsMatchContract(t *testing.T) {
	t.Parallel()
	s := newSale(t)
	spec, err := httpapi.GetSpec()
	if err != nil {
		t.Fatal(err)
	}
	schema := func(path string) *openapi3.Schema {
		name, property, ok := strings.Cut(path, ".")
		found := spec.Components.Schemas[name]
		if ok && found != nil {
			found = found.Value.Properties[property]
		}
		if found == nil {
			t.Fatalf("hợp đồng thiếu %s", path)
		}
		return found.Value
	}

	for _, c := range []struct {
		column, schema string
		// fix giữ các ràng buộc khác luôn đúng, để chỉ giới hạn của cột bị thử.
		fix func(v int64) row
	}{
		{"orders.subtotal", "Order.subtotal", func(v int64) row { return row{"total": v} }},
		{"order_items.unit_price", "UnitPrice", func(v int64) row { return row{"quantity": 1, "total": v} }},
		{"order_items.quantity", "Quantity", func(v int64) row { return row{"total": 45000 * v} }},
		{"order_item_modifiers.price", "Price", nil},
		{"shifts.opening_cash", "ShiftOpen.opening_cash", nil},
		{"shift_movements.amount", "CashMovementInput.amount", nil},
		{"shift_counts.counted_cash", "CashCountInput.counted_cash", nil},
	} {
		table, column, _ := strings.Cut(c.column, ".")
		limits := schema(c.schema)
		lo, hi := int64(*limits.Min), int64(*limits.Max)
		for value, ok := range map[int64]bool{lo - 1: false, lo: true, hi: true, hi + 1: false} {
			r := s.rows[table].with(row{column: value})
			if c.fix != nil {
				r = r.with(c.fix(value))
			}
			wantInsert(t, fmt.Sprintf("%s = %d", c.column, value), s.try(t, table, r), ok)
		}
	}

	// amount phải bằng tổng của đơn, nên tổng của đơn đã giới hạn nó.
	hi := int64(*schema("Payment.amount").Max)
	setTotal := func(total int64) string { return fmt.Sprintf("UPDATE orders SET subtotal = %d, total = %[1]d", total) }
	// Đơn đã trả không đổi tổng được, nên chỉ đổi đơn đang chờ.
	pending := " WHERE status = 'PENDING_PAYMENT'"
	for tendered, ok := range map[int64]bool{-1: false, 0: true, hi: true, hi + 1: false} {
		r := s.rows["payments"].with(row{"amount": 0, "tendered": tendered})
		wantInsert(t, fmt.Sprintf("payments.tendered = %d", tendered), s.try(t, "payments", r, setTotal(0)+pending), ok)
	}
	largest := s.rows["payments"].with(row{"amount": hi, "tendered": hi})
	wantInsert(t, "payments.amount lớn nhất", s.try(t, "payments", largest, setTotal(hi)+pending), true)

	cancelled := row{"status": "CANCELLED"}
	for _, c := range []struct {
		column, schema string
		fix            row
	}{
		{"orders.cancel_reason", "OrderCancel.reason", cancelled},
		{"order_items.product_name", "Name", nil},
		{"order_items.variant_name", "Name", nil},
		{"order_items.note", "OrderLineInput.note", nil},
		{"order_item_modifiers.group_name", "Name", nil},
		{"order_item_modifiers.name", "Name", nil},
		{"shifts.note", "ShiftClose.note", nil},
		{"shift_movements.reason", "CashMovementInput.reason", nil},
	} {
		table, column, _ := strings.Cut(c.column, ".")
		limits := schema(c.schema)
		lo, hi := int(limits.MinLength), int(*limits.MaxLength) //nolint:gosec // Giới hạn nhỏ trong hợp đồng.
		for length, ok := range map[int]bool{lo - 1: false, lo: true, hi: true, hi + 1: false} {
			if length < 0 {
				continue
			}
			r := s.rows[table].with(c.fix).with(row{column: strings.Repeat("ớ", length)})
			wantInsert(t, fmt.Sprintf("%s dài %d", c.column, length), s.try(t, table, r), ok)
		}
	}

	for _, c := range []struct{ column, schema string }{
		{"settings.shop_name", "Name"},
		{"settings.address", "SettingsUpdate.address"},
		{"settings.phone", "SettingsUpdate.phone"},
		{"settings.receipt_footer", "SettingsUpdate.receipt_footer"},
	} {
		limits := schema(c.schema)
		char := "ớ"
		if limits.Pattern != "" {
			char = "0"
		}
		lo, hi := int(limits.MinLength), int(*limits.MaxLength) //nolint:gosec // Giới hạn nhỏ trong hợp đồng.
		wantColumn(t, s.pool, c.column, strings.Repeat(char, lo), true)
		if lo > 0 {
			wantColumn(t, s.pool, c.column, strings.Repeat(char, lo-1), false)
		}
		wantColumn(t, s.pool, c.column, strings.Repeat(char, hi), true)
		wantColumn(t, s.pool, c.column, strings.Repeat(char, hi+1), false)
	}
	url := schema("SettingsUpdate.public_url")
	longest := "https://" + strings.Repeat("a", int(*url.MaxLength)-len("https://")) //nolint:gosec // Giới hạn nhỏ trong hợp đồng.
	for value, ok := range map[string]bool{
		"": true, "https://hoadon.example.com": true, "https://quan.example:8443": true, longest: true, longest + "a": false,
		"http://hoadon.example.com": false, "https://": false, "https://a.example/": false, "https://a.example/r?x=1": false,
		"https://a.example\n": false, "javascript:alert(1)": false, "https://u:p@a.example": false,
	} {
		wantColumn(t, s.pool, "settings.public_url", value, ok)
		if got := url.VisitJSON(value) == nil; got != ok {
			t.Errorf("hợp đồng với public_url %q: hợp lệ = %v, cần %v", value, got, ok)
		}
	}
	wantColumn(t, s.pool, "settings.phone", "+84 (28) 1234.5678-9", true)
	wantColumn(t, s.pool, "settings.phone", "gọi Lan", false)
	wantColumn(t, s.pool, "settings.version", 0, false)

	// Mọi giá trị enum của hợp đồng phải lưu được.
	for _, c := range []struct {
		column, schema string
		fix            map[string]row
	}{
		{"orders.status", "OrderStatus", map[string]row{"PAID": {"payment_status": "PAID"}, "CANCELLED": {"cancel_reason": "x"}}},
		{"orders.payment_status", "PaymentStatus", map[string]row{"PAID": {"status": "PAID"}}},
		{"payments.method", "PaymentMethod", map[string]row{"transfer": {"tendered": nil}}},
		{"shift_movements.kind", "CashMovementKind", nil},
	} {
		table, column, _ := strings.Cut(c.column, ".")
		for _, value := range schema(c.schema).Enum {
			r := s.rows[table].with(row{column: value}).with(c.fix[value.(string)])
			wantInsert(t, fmt.Sprintf("%s = %v", c.column, value), s.try(t, table, r), true)
		}
	}
	for _, status := range schema("ShiftStatus").Enum {
		wantInsert(t, fmt.Sprintf("shifts.status = %v", status), func() error {
			r := s.rows["shifts"].with(row{"status": status})
			if status != "CLOSED" {
				r = r.with(row{"closed_by": nil, "closed_at": nil})
			}
			return s.try(t, "shifts", r, "UPDATE shifts SET status = 'COUNTING'",
				"UPDATE shifts SET status = 'CLOSED', closed_by = opened_by, closed_at = now()")
		}(), true)
	}
}

func wantInsert(t *testing.T, label string, err error, ok bool) {
	t.Helper()
	switch {
	case !ok:
		wantPgError(t, label, err, checkViolation, "")
	case err != nil:
		t.Errorf("%s: %v", label, err)
	}
}

// Không có hoàn tiền: đơn đã thu tiền không hủy được, kể cả khi sửa thẳng database.
func TestPaidOrderCannotBeCancelledInDatabase(t *testing.T) {
	t.Parallel()
	s := newSale(t)
	cancel := "UPDATE orders SET status = 'CANCELLED', payment_status = 'UNPAID', cancel_reason = 'x' WHERE id = $1"

	_, err := s.pool.Exec(t.Context(), cancel, s.paid)
	wantPgError(t, "đơn đã trả", err, raiseException, "")
	// Đã ghi thanh toán nhưng chưa đổi trạng thái đơn thì cũng không hủy được.
	err = db.InTx(t.Context(), s.pool, func(tx pgx.Tx) error {
		if err := insertRow(t.Context(), tx, "payments", s.rows["payments"]); err != nil {
			t.Fatal(err)
		}
		_, err := tx.Exec(t.Context(), cancel, s.wait)
		return err
	})
	wantPgError(t, "đơn vừa ghi thanh toán", err, raiseException, "")

	mustExec(t, s.pool, cancel, s.wait)
	wantPgError(t, "thu tiền đơn đã hủy", insertRow(t.Context(), s.pool, "payments", s.rows["payments"]), raiseException, "")
}

func TestPaidOrderIsFrozen(t *testing.T) {
	t.Parallel()
	s := newSale(t)
	for name, set := range map[string]string{
		"tổng":            "subtotal = 40000, discount = 0, total = 40000",
		"giảm giá":        "subtotal = 45000, discount = 5000, total = 40000",
		"mã đơn":          "number = 9",
		"ngày bán hàng":   "business_day = '2026-12-28', created_at = '2026-12-28 01:00Z'",
		"về chờ thu tiền": "status = 'PENDING_PAYMENT', payment_status = 'UNPAID'",
	} {
		_, err := s.pool.Exec(t.Context(), "UPDATE orders SET "+set+" WHERE id = $1", s.paid)
		wantPgError(t, name, err, raiseException, "")
		mustExec(t, s.pool, "UPDATE orders SET "+set+" WHERE id = $1", s.wait)
	}

	// Bước 3 thêm trạng thái pha chế bằng cách thay ràng buộc của status, rồi đổi status của đơn và sửa từng món.
	mustExec(t, s.pool, `ALTER TABLE orders DROP CONSTRAINT orders_status_check`)
	mustExec(t, s.pool, "UPDATE orders SET status = 'PREPARING' WHERE id = $1", s.paid)
	mustExec(t, s.pool, "UPDATE order_items SET note = 'ít đá' WHERE order_id = $1", s.paid)
}

func TestShiftOnlyMovesForward(t *testing.T) {
	t.Parallel()
	s := newSale(t)
	set := map[string]string{
		"OPEN":     "status = 'OPEN', closed_by = NULL, closed_at = NULL",
		"COUNTING": "status = 'COUNTING', closed_by = NULL, closed_at = NULL",
		"CLOSED":   "status = 'CLOSED', closed_by = opened_by, closed_at = now()",
	}
	reject := func(label, sql string) {
		t.Helper()
		_, err := s.pool.Exec(t.Context(), "UPDATE shifts SET "+sql)
		wantPgError(t, label, err, raiseException, "")
	}
	// Đi hết OPEN, COUNTING, CLOSED; ở mỗi trạng thái thử mọi bước không được phép.
	for _, c := range []struct {
		status    string
		forbidden []string
	}{
		{"OPEN", []string{"CLOSED"}},
		{"COUNTING", []string{"OPEN"}},
		{"CLOSED", []string{"OPEN", "COUNTING"}},
	} {
		mustExec(t, s.pool, "UPDATE shifts SET "+set[c.status])
		for _, to := range c.forbidden {
			reject(c.status+" sang "+to, set[to])
		}
		reject(c.status+": tiền đầu ca", "opening_cash = opening_cash + 1")
		reject(c.status+": giờ mở ca", "opened_at = opened_at - interval '1 hour'")
		reject(c.status+": người mở ca", "opened_by = '0190a0b0-0000-7000-8000-000000000001'")
	}
}

func TestClosedShiftIsFrozen(t *testing.T) {
	t.Parallel()
	s := newSale(t)
	insert := func(table string) error { return insertRow(t.Context(), s.pool, table, s.rows[table]) }

	mustExec(t, s.pool, "UPDATE shifts SET status = 'COUNTING'")
	wantPgError(t, "thu tiền khi đang đếm", insert("payments"), raiseException, "")
	wantPgError(t, "thu chi khác khi đang đếm", insert("shift_movements"), raiseException, "")
	for range 2 {
		if err := insert("shift_counts"); err != nil {
			t.Fatalf("đếm lại: %v", err)
		}
	}

	mustExec(t, s.pool, "UPDATE shifts SET status = 'CLOSED', closed_by = opened_by, closed_at = now(), note = 'thiếu'")
	for _, table := range []string{"payments", "shift_movements", "shift_counts"} {
		wantPgError(t, table+" khi đã chốt", insert(table), raiseException, "")
	}
	for _, sql := range []string{
		"UPDATE shifts SET note = 'khác'",
		"UPDATE shifts SET opening_cash = 0",
		"UPDATE shifts SET status = 'OPEN', closed_by = NULL, closed_at = NULL",
	} {
		_, err := s.pool.Exec(t.Context(), sql)
		wantPgError(t, sql, err, raiseException, "")
	}
}

// Khóa ngoại không chặn việc đổi trạng thái, nên không có khóa trong trigger thì hai transaction chồng nhau dễ cùng thành công.
func TestMoneyWritesWaitForEachOther(t *testing.T) {
	t.Parallel()
	insert := func(table string) func(*testing.T, sale, execer) error {
		return func(t *testing.T, s sale, q execer) error { return insertRow(t.Context(), q, table, s.rows[table]) }
	}
	update := func(sql string) func(*testing.T, sale, execer) error {
		return func(t *testing.T, s sale, q execer) error {
			_, err := q.Exec(t.Context(), strings.ReplaceAll(sql, "$order", "'"+s.wait+"'"))
			return err
		}
	}
	pay, move, count := insert("payments"), insert("shift_movements"), insert("shift_counts")
	cancel := update("UPDATE orders SET status = 'CANCELLED', cancel_reason = 'x' WHERE id = $order")
	startCount := update("UPDATE shifts SET status = 'COUNTING'")
	closeShift := update("UPDATE shifts SET status = 'CLOSED', closed_by = opened_by, closed_at = now()")

	for name, c := range map[string]struct {
		first, second func(*testing.T, sale, execer) error
		rejected      bool // việc sau có bị từ chối không
		counting      bool // ca đang đếm từ trước
	}{
		"thu rồi hủy":          {pay, cancel, true, false},
		"hủy rồi thu":          {cancel, pay, true, false},
		"thu rồi đếm":          {pay, startCount, false, false},
		"đếm rồi thu":          {startCount, pay, true, false},
		"thu khác rồi đếm":     {move, startCount, false, false},
		"đếm rồi thu khác":     {startCount, move, true, false},
		"đếm lại rồi chốt":     {count, closeShift, false, true},
		"chốt rồi đếm lại":     {closeShift, count, true, true},
		"hai lần đếm cùng lúc": {count, count, false, false},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := newSale(t)
			if c.counting {
				mustExec(t, s.pool, "UPDATE shifts SET status = 'COUNTING'")
			}

			done := make(chan error, 1)
			err := db.InTx(t.Context(), s.pool, func(tx pgx.Tx) error {
				if err := c.first(t, s, tx); err != nil {
					return err
				}
				go func() { done <- c.second(t, s, s.pool) }()
				// Việc sau phải chờ việc trước commit.
				for range 100 {
					if queryInt(t, s.pool, "SELECT count(*) FROM pg_stat_activity WHERE datname = current_database() AND wait_event_type = 'Lock'") > 0 {
						return nil
					}
					time.Sleep(20 * time.Millisecond)
				}
				return errors.New("việc sau không chờ việc trước")
			})
			if err != nil {
				t.Fatal(err)
			}
			err = <-done
			if c.rejected {
				wantPgError(t, "việc sau", err, raiseException, "")
			} else if err != nil {
				t.Errorf("việc sau: %v", err)
			}
		})
	}
}

// Nhiều máy cùng thu, hủy, thu chi khác, đếm và chốt: không deadlock, và tiền lúc đếm bằng tiền cuối cùng.
func TestConcurrentShiftKeepsMoney(t *testing.T) {
	t.Parallel()
	s := newSale(t)
	const orders = 60
	mustExec(t, s.pool, `INSERT INTO orders (business_day, number, status, payment_status, subtotal, total, receipt_token, created_by, created_at)
		SELECT '2026-12-27', n, 'PENDING_PAYMENT', 'UNPAID', n * 1000, n * 1000, lpad(n::text, 22, '0'), $1, '2026-12-27 01:00Z'
		FROM generate_series(100, 99 + $2::int) n`, s.user, orders)
	const expected = `SELECT s.opening_cash
		+ (SELECT coalesce(sum(amount), 0) FROM payments WHERE shift_id = s.id AND method = 'cash')
		+ (SELECT coalesce(sum(CASE kind WHEN 'in' THEN amount ELSE -amount END), 0) FROM shift_movements WHERE shift_id = s.id)
		FROM shifts s`

	// Mỗi việc chỉ dựa vào khóa của trigger, không tự khóa trước.
	pay := func(number int) error {
		return db.InTx(t.Context(), s.pool, func(tx pgx.Tx) error {
			if _, err := tx.Exec(t.Context(), `INSERT INTO payments (order_id, shift_id, method, demo, amount, tendered, confirmed_by)
				SELECT id, $2, 'cash', false, total, total, $3 FROM orders WHERE number = $1`, number, s.shift, s.user); err != nil {
				return err
			}
			_, err := tx.Exec(t.Context(), "UPDATE orders SET status = 'PAID', payment_status = 'PAID' WHERE number = $1", number)
			return err
		})
	}
	cancel := func(number int) error {
		_, err := s.pool.Exec(t.Context(), "UPDATE orders SET status = 'CANCELLED', cancel_reason = 'x' WHERE number = $1", number)
		return err
	}
	move := func(number int) error {
		_, err := s.pool.Exec(t.Context(), `INSERT INTO shift_movements (shift_id, kind, amount, reason, created_by)
			VALUES ($1, CASE WHEN $2::int % 2 = 0 THEN 'in' ELSE 'out' END, $2, 'x', $3)`, s.shift, number, s.user)
		return err
	}
	count := func(int) error {
		return db.InTx(t.Context(), s.pool, func(tx pgx.Tx) error {
			if _, err := tx.Exec(t.Context(), "UPDATE shifts SET status = 'COUNTING' WHERE status = 'OPEN'"); err != nil {
				return err
			}
			var cash int64
			if err := tx.QueryRow(t.Context(), expected).Scan(&cash); err != nil {
				return err
			}
			_, err := tx.Exec(t.Context(), "INSERT INTO shift_counts (shift_id, counted_cash, counted_by) VALUES ($1, $2, $3)", s.shift, cash, s.user)
			return err
		})
	}
	closeShift := func(int) error {
		_, err := s.pool.Exec(t.Context(), `UPDATE shifts SET status = 'CLOSED', closed_by = opened_by, closed_at = now()
			WHERE status = 'COUNTING'`)
		return err
	}

	type job struct {
		name string
		run  func(int) error
		n    int
	}
	var jobs []job
	for i := range orders {
		jobs = append(jobs, job{"thu", pay, 100 + i}, job{"hủy", cancel, 100 + i}, job{"thu lại", pay, 100 + i}, job{"thu chi khác", move, 100 + i})
		if i > orders/3 && i%5 == 0 {
			jobs = append(jobs, job{"đếm", count, 0})
		}
	}
	jobs = append(jobs, job{"chốt", closeShift, 0})
	queue, errs := make(chan job), make(chan error, len(jobs))
	for range 16 {
		go func() {
			for j := range queue {
				err := j.run(j.n)
				var pgErr *pgconn.PgError
				// Bị từ chối vì đến sau là đúng; deadlock và mọi lỗi khác thì không.
				if errors.As(err, &pgErr) && pgErr.Code == raiseException {
					err = nil
				}
				if err != nil {
					err = fmt.Errorf("%s %d: %w", j.name, j.n, err)
				}
				errs <- err
			}
		}()
	}
	for _, j := range jobs {
		queue <- j
	}
	close(queue)
	for range jobs {
		if err := <-errs; err != nil {
			t.Error(err)
		}
	}

	cash := queryInt(t, s.pool, expected)
	if n := queryInt(t, s.pool, "SELECT count(*) FROM shift_counts WHERE counted_cash <> $1", cash); n != 0 {
		t.Errorf("%d lần đếm khác số tiền cuối cùng %d", n, cash)
	}
	if n := queryInt(t, s.pool, "SELECT count(*) FROM shift_counts"); n == 0 {
		t.Error("chưa đếm lần nào")
	}
	if n := queryInt(t, s.pool, `SELECT count(*) FROM orders o LEFT JOIN payments p ON p.order_id = o.id
		WHERE (o.payment_status = 'PAID') <> (p.id IS NOT NULL) OR p.amount <> o.total`); n != 0 {
		t.Errorf("%d đơn lệch với thanh toán", n)
	}
	paid := queryInt(t, s.pool, "SELECT count(*) FROM orders WHERE number >= 100 AND status = 'PAID'")
	cancelled := queryInt(t, s.pool, "SELECT count(*) FROM orders WHERE number >= 100 AND status = 'CANCELLED'")
	if paid == 0 || cancelled == 0 {
		t.Errorf("thử chưa đủ: %d đơn đã trả, %d đơn đã hủy", paid, cancelled)
	}
}

func TestMoneyRecordsAreAppendOnly(t *testing.T) {
	t.Parallel()
	s := newSale(t)
	for _, table := range []string{"shift_movements", "shift_counts"} {
		if err := insertRow(t.Context(), s.pool, table, s.rows[table]); err != nil {
			t.Fatal(err)
		}
	}
	for _, table := range []string{"payments", "shift_movements", "shift_counts"} {
		for _, sql := range []string{"UPDATE " + table + " SET id = id", "DELETE FROM " + table, "TRUNCATE " + table} {
			_, err := s.pool.Exec(t.Context(), sql)
			wantPgError(t, sql, err, raiseException, "")
		}
		if n := queryInt(t, s.pool, "SELECT count(*) FROM "+table); n != 1 {
			t.Errorf("%s còn %d dòng, cần 1", table, n)
		}
	}
}

func TestSettingsHasExactlyOneRow(t *testing.T) {
	t.Parallel()
	pool := dbtest.New(t)
	if n := queryInt(t, pool, "SELECT count(*) FROM settings WHERE version = 1 AND shop_name <> '' AND public_url = ''"); n != 1 {
		t.Fatalf("có %d dòng mặc định, cần 1", n)
	}
	_, err := pool.Exec(t.Context(), "INSERT INTO settings (shop_name) VALUES ('Quán khác')")
	wantPgError(t, "dòng thứ hai", err, uniqueViolation, "settings_singleton_key")
	_, err = pool.Exec(t.Context(), "UPDATE settings SET singleton = false")
	wantPgError(t, "singleton = false", err, checkViolation, "settings_singleton_check")
	for _, sql := range []string{"DELETE FROM settings", "TRUNCATE settings"} {
		_, err = pool.Exec(t.Context(), sql)
		wantPgError(t, sql, err, raiseException, "")
	}
}
