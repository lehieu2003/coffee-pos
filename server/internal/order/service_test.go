package order

import (
	"context"
	"errors"
	"fmt"
	"math"
	"net/http"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/lehieu2003/coffee-pos/server/internal/apierr"
	"github.com/lehieu2003/coffee-pos/server/internal/auth"
	"github.com/lehieu2003/coffee-pos/server/internal/menu"
	"github.com/lehieu2003/coffee-pos/server/internal/platform/config"
	"github.com/lehieu2003/coffee-pos/server/internal/platform/dbtest"
)

// fixture là quán có một ca đang mở và hai món:
//   - Latte: M 45.000, L 55.000; nhóm Topping (0–2): Thạch 5.000, Trân châu 7.000.
//   - Trà sữa: M 30.000; nhóm Đường (đúng 1): Ít 0, Nhiều 0; rồi nhóm Topping.
type fixture struct {
	*Service
	ctx, manager       context.Context
	cashier            uuid.UUID
	shift              uuid.UUID
	menu               *menu.Service
	category           menu.Category
	latte, tea         menu.Product
	topping, sugar     menu.ModifierGroup
	jelly, pearl, less uuid.UUID
}

func must[T any](t *testing.T) func(T, error) T {
	return func(v T, err error) T {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	pool := dbtest.New(t)
	f := &fixture{Service: NewService(pool, config.TransferOff), menu: menu.NewService(pool)}
	f.ctx, f.cashier = f.staff(t, "thungan", "cashier")
	f.manager, _ = f.staff(t, "quanly", "manager")
	f.openShift(t)

	item := func(name string, price int64, position int32) menu.ItemInput {
		return menu.ItemInput{Name: name, Price: price, Position: position, Active: true}
	}
	f.category = must[menu.Category](t)(f.menu.CreateCategory(f.manager, menu.CategoryInput{Name: "Đồ uống", Active: true}))
	f.topping = must[menu.ModifierGroup](t)(f.menu.CreateModifierGroup(f.manager, menu.ModifierGroupInput{
		Name: "Topping", MaxSelect: 2, Active: true, Modifiers: []menu.ItemInput{item("Thạch", 5000, 0), item("Trân châu", 7000, 1)},
	}))
	f.jelly, f.pearl = f.topping.Modifiers[0].ID, f.topping.Modifiers[1].ID
	f.sugar = must[menu.ModifierGroup](t)(f.menu.CreateModifierGroup(f.manager, menu.ModifierGroupInput{
		Name: "Đường", MinSelect: 1, MaxSelect: 1, Active: true, Modifiers: []menu.ItemInput{item("Ít", 0, 0), item("Nhiều", 0, 1)},
	}))
	f.less = f.sugar.Modifiers[0].ID
	f.latte = must[menu.Product](t)(f.menu.CreateProduct(f.manager, menu.ProductInput{
		CategoryID: f.category.ID, Name: "Latte", Active: true, ModifierGroupIDs: []uuid.UUID{f.topping.ID},
		Variants: []menu.ItemInput{item("M", 45000, 0), item("L", 55000, 1)},
	}))
	f.tea = must[menu.Product](t)(f.menu.CreateProduct(f.manager, menu.ProductInput{
		CategoryID: f.category.ID, Name: "Trà sữa", Active: true, ModifierGroupIDs: []uuid.UUID{f.sugar.ID, f.topping.ID},
		Variants: []menu.ItemInput{item("M", 30000, 0)},
	}))
	return f
}

func (f *fixture) staff(t *testing.T, username, role string) (context.Context, uuid.UUID) {
	t.Helper()
	var id uuid.UUID
	f.scan(t, &id, "INSERT INTO users (username, display_name, password_hash) VALUES ($1, 'Tên ' || $1, 'x') RETURNING id", username)
	f.exec(t, "INSERT INTO user_roles (user_id, role) VALUES ($1, $2)", id, role)
	return auth.WithSession(t.Context(), auth.Session{Principal: auth.Principal{StaffID: id, Roles: []string{role}}}), id
}

func (f *fixture) openShift(t *testing.T) {
	t.Helper()
	f.scan(t, &f.shift, "INSERT INTO shifts (opening_cash, opened_by) VALUES (500000, $1) RETURNING id", f.cashier)
}

func (f *fixture) closeShift(t *testing.T) {
	t.Helper()
	f.exec(t, "UPDATE shifts SET status = 'COUNTING' WHERE id = $1", f.shift)
	f.exec(t, "UPDATE shifts SET status = 'CLOSED', closed_by = $2, closed_at = now() WHERE id = $1", f.shift, f.cashier)
}

func (f *fixture) exec(t *testing.T, sql string, args ...any) {
	t.Helper()
	if _, err := f.pool.Exec(t.Context(), sql, args...); err != nil {
		t.Fatalf("%s: %v", sql, err)
	}
}

func (f *fixture) scan(t *testing.T, into any, sql string, args ...any) {
	t.Helper()
	if err := f.pool.QueryRow(t.Context(), sql, args...).Scan(into); err != nil {
		t.Fatalf("%s: %v", sql, err)
	}
}

func (f *fixture) count(t *testing.T, table string) (n int) {
	t.Helper()
	f.scan(t, &n, "SELECT count(*) FROM "+pgx.Identifier{table}.Sanitize())
	return n
}

func line(variant uuid.UUID, quantity int32, modifiers ...uuid.UUID) LineInput {
	return LineInput{VariantID: variant, ModifierIDs: append([]uuid.UUID{}, modifiers...), Quantity: quantity}
}

func cash(tendered int64) *PaymentInput {
	return &PaymentInput{Method: MethodCash, Tendered: &tendered}
}

func transfer() *PaymentInput { return &PaymentInput{Method: MethodTransfer} }

// latteM là đơn một ly Latte M giá 45.000.
func (f *fixture) latteM(payment *PaymentInput) CreateInput {
	return CreateInput{Lines: []LineInput{line(f.latte.Variants[0].ID, 1)}, ExpectedTotal: 45000, Payment: payment}
}

func (f *fixture) create(t *testing.T, in CreateInput) Order {
	t.Helper()
	return must[Order](t)(f.Create(f.ctx, uuid.New(), in))
}

func wantError(t *testing.T, what string, err error, status int, code, field string) string {
	t.Helper()
	var e apierr.Error
	if !errors.As(err, &e) {
		t.Errorf("%s: lỗi = %v, cần %s", what, err, code)
		return ""
	}
	if e.Status != status || e.Code != code || e.Field != field || e.Message == "" {
		t.Errorf("%s: lỗi = %+v, cần %d %s field=%q", what, e, status, code, field)
	}
	return e.Message
}

func wantConflict(t *testing.T, what string, err error, code, field string) string {
	t.Helper()
	return wantError(t, what, err, http.StatusConflict, code, field)
}

func wantInvalid(t *testing.T, what string, err error, field string) {
	t.Helper()
	wantError(t, what, err, http.StatusBadRequest, apierr.CodeInvalidRequest, field)
}

func equal(t *testing.T, what string, got, want any) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Errorf("%s:\n có  %+v\n cần %+v", what, got, want)
	}
}

func TestCreateOrderSnapshotsMenu(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	now := time.Date(2026, 12, 27, 3, 4, 5, 678901234, time.UTC)
	f.now = func() time.Time { return now }
	in := CreateInput{
		Lines: []LineInput{
			// Gửi ngược thứ tự: phản hồi xếp theo nhóm của món rồi thứ tự trong nhóm.
			{VariantID: f.tea.Variants[0].ID, ModifierIDs: []uuid.UUID{f.pearl, f.jelly, f.less}, Quantity: 2, Note: "ít đá"},
			line(f.latte.Variants[1].ID, 1),
			line(f.latte.Variants[1].ID, 1),
		},
		ExpectedTotal: 194000, Payment: cash(200000),
	}
	got := f.create(t, in)
	jelly, pearl := Modifier{"Topping", "Thạch", 5000}, Modifier{"Topping", "Trân châu", 7000}
	latte := Line{ProductName: "Latte", VariantName: "L", UnitPrice: 55000, Quantity: 1, Modifiers: []Modifier{}, Total: 55000}
	tendered, staff := int64(200000), StaffRef{f.cashier, "Tên thungan"}
	at := time.Date(2026, 12, 27, 3, 4, 5, 678901000, time.UTC)
	want := Order{
		BusinessDay: time.Date(2026, 12, 27, 0, 0, 0, 0, time.UTC), Number: 1, Status: StatusPaid, PaymentStatus: Paid,
		Lines: []Line{
			{
				ProductName: "Trà sữa", VariantName: "M", UnitPrice: 42000, Quantity: 2, Note: "ít đá", Total: 84000,
				Modifiers: []Modifier{{"Đường", "Ít", 0}, jelly, pearl},
			}, latte, latte,
		},
		Subtotal: 194000, Total: 194000, CreatedBy: staff, CreatedAt: at,
		Payment: &Payment{Method: MethodCash, Amount: 194000, Tendered: &tendered, ConfirmedBy: staff, PaidAt: at},
	}
	if got.ID == uuid.Nil || len(got.Lines) != 3 || len(got.ReceiptToken) != 22 {
		t.Fatalf("đơn = %+v", got)
	}
	want.ID, want.ReceiptToken = got.ID, got.ReceiptToken
	for i := range want.Lines {
		if got.Lines[i].ID == uuid.Nil {
			t.Errorf("dòng %d thiếu id", i)
		}
		want.Lines[i].ID = got.Lines[i].ID
	}
	equal(t, "đơn", got, want)

	// Đổi tên, giá và ngừng bán không đổi đơn cũ.
	f.exec(t, "UPDATE products SET name = 'Khác', active = false")
	f.exec(t, "UPDATE product_variants SET name = name || '2', price = 1")
	f.exec(t, "UPDATE modifier_groups SET name = name || '2'")
	f.exec(t, "UPDATE modifiers SET name = name || '2', price = 1")
	equal(t, "đơn sau khi sửa menu", must[Order](t)(f.Get(f.ctx, got.ID)), want)
	if n := f.count(t, "audit_logs"); n != 5 {
		t.Errorf("có %d dòng nhật ký, cần 5 của việc tạo menu: bán hàng không ghi nhật ký", n)
	}
}

func TestReceiptTokensAreRandom(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	a, b := f.create(t, f.latteM(cash(45000))), f.create(t, f.latteM(cash(45000)))
	if a.ReceiptToken == b.ReceiptToken {
		t.Error("hai đơn trùng mã hóa đơn")
	}
	if waiting := f.create(t, f.latteM(nil)); waiting.ReceiptToken != "" {
		t.Error("đơn chưa trả đã có mã hóa đơn")
	}
}

func TestQuote(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.closeShift(t) // Không cần ca đang mở.
	lines := []LineInput{line(f.latte.Variants[0].ID, 3, f.jelly), line(f.tea.Variants[0].ID, 1, f.less)}
	lines[1].Note = "nóng"
	got := must[Quote](t)(f.Quote(f.ctx, lines))
	equal(t, "báo giá", got, Quote{
		Lines: []Line{
			{ProductName: "Latte", VariantName: "M", UnitPrice: 50000, Quantity: 3, Modifiers: []Modifier{{"Topping", "Thạch", 5000}}, Total: 150000},
			{ProductName: "Trà sữa", VariantName: "M", UnitPrice: 30000, Quantity: 1, Modifiers: []Modifier{{"Đường", "Ít", 0}}, Note: "nóng", Total: 30000},
		},
		Subtotal: 180000, Total: 180000,
	})
	if n := f.count(t, "orders"); n != 0 {
		t.Errorf("báo giá đã tạo %d đơn", n)
	}
}

// both gọi cả Quote và Create, vì hai việc phải báo cùng một lỗi. Tiền khách đưa và tổng đều sai, để biết lỗi của món được báo trước.
func (f *fixture) both(t *testing.T, what string, lines []LineInput, check func(what string, err error)) {
	t.Helper()
	_, err := f.Quote(f.ctx, lines)
	check(what+", báo giá", err)
	_, err = f.Create(f.ctx, uuid.New(), CreateInput{Lines: lines, ExpectedTotal: 1, Payment: transfer()})
	check(what+", tạo đơn", err)
}

func TestCreateOrderRejectsSoldOut(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	lines := []LineInput{line(f.tea.Variants[0].ID, 1, f.less), line(f.latte.Variants[0].ID, 1, f.jelly)}
	for _, c := range []struct{ name, off, on, message string }{
		{"món hết hàng", "UPDATE products SET sold_out = true WHERE name = 'Latte'", "UPDATE products SET sold_out = false", "Latte"},
		{"món ngừng bán", "UPDATE products SET active = false WHERE name = 'Latte'", "UPDATE products SET active = true", "Latte"},
		{"size ngừng bán", "UPDATE product_variants SET active = false WHERE price = 45000", "UPDATE product_variants SET active = true", "Latte"},
		{"tùy chọn hết hàng", "UPDATE modifiers SET sold_out = true WHERE name = 'Thạch'", "UPDATE modifiers SET sold_out = false", "Thạch"},
		{"tùy chọn ngừng dùng", "UPDATE modifiers SET active = false WHERE name = 'Thạch'", "UPDATE modifiers SET active = true", "Thạch"},
		{"nhóm ngừng dùng", "UPDATE modifier_groups SET active = false WHERE name = 'Topping'", "UPDATE modifier_groups SET active = true", "Thạch"},
	} {
		f.exec(t, c.off)
		f.both(t, c.name, lines, func(what string, err error) {
			if m := wantConflict(t, what, err, apierr.CodeItemUnavailable, "lines[1]"); !strings.Contains(m, c.message) {
				t.Errorf("%s: thông báo %q không nói đến %s", what, m, c.message)
			}
		})
		f.exec(t, c.on)
	}
	f.exec(t, "UPDATE categories SET active = false")
	f.both(t, "danh mục ngừng dùng", lines, func(what string, err error) {
		wantConflict(t, what, err, apierr.CodeItemUnavailable, "lines[0]")
	})
	if n := f.count(t, "orders") + f.count(t, "order_counters") + f.count(t, "idempotency_keys"); n != 0 {
		t.Errorf("đơn bị từ chối để lại %d dòng", n)
	}
}

func TestCreateOrderChecksModifierGroups(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	latte, tea := f.latte.Variants[0].ID, f.tea.Variants[0].ID
	more := f.sugar.Modifiers[1].ID
	third := must[menu.ModifierGroup](t)(f.menu.UpdateModifierGroup(f.manager, f.topping.ID, 1, menu.ModifierGroupInput{
		Name: "Topping", MaxSelect: 2, Active: true, Modifiers: []menu.ItemInput{
			{ID: &f.jelly, Name: "Thạch", Price: 5000, Active: true},
			{ID: &f.pearl, Name: "Trân châu", Price: 7000, Active: true},
			{Name: "Kem", Price: 9000, Active: true},
		},
	})).Modifiers
	for _, c := range []struct {
		name, field string
		line        LineInput
	}{
		{"thiếu tùy chọn bắt buộc", "modifier_ids", line(tea, 1)},
		{"nhiều hơn max_select", "modifier_ids", line(tea, 1, f.less, more)},
		{"ba topping", "modifier_ids", line(latte, 1, third[0].ID, third[1].ID, third[2].ID)},
		{"tùy chọn của món khác", "modifier_ids", line(latte, 1, f.less)},
		{"tùy chọn không tồn tại", "modifier_ids", line(latte, 1, uuid.New())},
		{"tùy chọn trùng", "modifier_ids", line(latte, 1, f.jelly, f.jelly)},
		{"size không tồn tại", "variant_id", line(uuid.New(), 1)},
	} {
		f.both(t, c.name, []LineInput{line(latte, 1), c.line}, func(what string, err error) {
			wantInvalid(t, what, err, "lines[1]."+c.field)
		})
	}
	// Nhóm ngừng dùng thì không còn bắt buộc.
	f.exec(t, "UPDATE modifier_groups SET active = false WHERE name = 'Đường'")
	must[Quote](t)(f.Quote(f.ctx, []LineInput{line(tea, 1)}))
}

func TestCreateOrderTotalChanged(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.exec(t, "UPDATE product_variants SET price = 47000 WHERE price = 45000")
	for name, payment := range map[string]*PaymentInput{
		"không thu tiền": nil, "khách đưa vừa đủ giá cũ": cash(45000), "thiếu tiền khách đưa": {Method: MethodCash}, "chuyển khoản đang tắt": transfer(),
	} {
		_, err := f.Create(f.ctx, uuid.New(), f.latteM(payment))
		wantConflict(t, name, err, apierr.CodeTotalChanged, "expected_total")
	}
	f.closeShift(t)
	_, err := f.Create(f.ctx, uuid.New(), f.latteM(cash(45000)))
	wantConflict(t, "không có ca", err, apierr.CodeTotalChanged, "expected_total")
	if n := f.count(t, "orders"); n != 0 {
		t.Errorf("có %d đơn", n)
	}
}

func TestNumberRestartsAtMidnightVietnam(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	for _, c := range []struct {
		at     time.Time
		day    int
		number int32
	}{
		{time.Date(2026, 12, 27, 16, 59, 58, 0, time.UTC), 27, 1},
		{time.Date(2026, 12, 27, 16, 59, 59, 999_999_999, time.UTC), 27, 2},
		{time.Date(2026, 12, 27, 17, 0, 0, 0, time.UTC), 28, 1},
		{time.Date(2026, 12, 28, 0, 0, 1, 0, time.FixedZone("VN", 7*3600)), 28, 2},
	} {
		f.now = func() time.Time { return c.at }
		o := f.create(t, f.latteM(nil))
		if want := time.Date(2026, 12, c.day, 0, 0, 0, 0, time.UTC); !o.BusinessDay.Equal(want) || o.Number != c.number ||
			!o.CreatedAt.Equal(c.at.Truncate(time.Microsecond)) {
			t.Errorf("%v: ngày %v, mã %d, tạo lúc %v; cần ngày %d, mã %d", c.at, o.BusinessDay, o.Number, o.CreatedAt, c.day, c.number)
		}
	}
	for number, want := range map[int32]string{1: "001", 42: "042", 999: "999", 1000: "1000"} {
		if got := (Order{Number: number}).DisplayNumber(); got != want {
			t.Errorf("mã %d hiện là %q, cần %q", number, got, want)
		}
	}
}

func TestConcurrentOrdersGetDistinctNumbers(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	now := time.Date(2026, 12, 27, 3, 0, 0, 0, time.UTC)
	f.now = func() time.Time { return now }
	// Hai món ở hai thứ tự khác nhau, trong lúc quản lý sửa cả hai món và nhóm: không được deadlock.
	latte, tea := line(f.latte.Variants[0].ID, 1, f.jelly), line(f.tea.Variants[0].ID, 1, f.less, f.jelly)
	var orders, edits sync.WaitGroup
	var done atomic.Bool
	for _, edit := range []func(on bool) error{
		func(on bool) error { return second(f.menu.SetProductAvailability(f.manager, f.latte.ID, !on)) },
		func(on bool) error { return second(f.menu.SetModifierAvailability(f.manager, f.jelly, !on)) },
	} {
		edits.Go(func() {
			for i := 0; !done.Load() || i%2 != 0; i++ {
				if err := edit(i%2 != 0); err != nil {
					t.Error(err)
					return
				}
				time.Sleep(time.Millisecond)
			}
		})
	}
	var mu sync.Mutex
	seen := map[int32]bool{}
	for i := range 50 {
		orders.Go(func() {
			in := CreateInput{Lines: []LineInput{latte, tea}, ExpectedTotal: 85000}
			if i%2 == 0 {
				in = CreateInput{Lines: []LineInput{tea, latte}, ExpectedTotal: 85000, Payment: cash(100000)}
			}
			for {
				o, err := f.Create(f.ctx, uuid.New(), in)
				var e apierr.Error
				if errors.As(err, &e) && e.Code == apierr.CodeItemUnavailable {
					continue
				}
				if err != nil {
					t.Error(err)
					return
				}
				mu.Lock()
				defer mu.Unlock()
				if seen[o.Number] || o.Number < 1 || o.Number > 50 {
					t.Errorf("mã %d bị trùng hoặc có khoảng trống", o.Number)
				}
				seen[o.Number] = true
				return
			}
		})
	}
	orders.Wait()
	done.Store(true)
	edits.Wait()
	if len(seen) != 50 {
		t.Errorf("có %d mã, cần 50", len(seen))
	}
}

func second[T any](_ T, err error) error { return err }

// Đơn đến khi quản lý đang sửa món, nhóm hoặc danh mục thì chờ, rồi thấy bản mới; hai máy bán cùng món thì không chờ nhau.
func TestCreateOrderLocksMenu(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		lock, change string // change rỗng là không phải chờ
		code, field  string
	}{
		"máy khác đang bán": {lock: "SELECT id FROM products FOR SHARE"},
		"đang sửa món": {
			"SELECT id FROM products WHERE name = 'Latte' FOR NO KEY UPDATE", "UPDATE product_variants SET price = 47000 WHERE price = 45000",
			apierr.CodeTotalChanged, "expected_total",
		},
		"đang sửa nhóm": {
			"SELECT id FROM modifier_groups WHERE name = 'Topping' FOR NO KEY UPDATE", "UPDATE modifiers SET price = 6000 WHERE name = 'Thạch'",
			apierr.CodeTotalChanged, "expected_total",
		},
		"đang sửa danh mục": {
			"SELECT id FROM categories FOR NO KEY UPDATE", "UPDATE categories SET active = false",
			apierr.CodeItemUnavailable, "lines[0]",
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := newFixture(t)
			tx := must[pgx.Tx](t)(f.pool.Begin(t.Context()))
			defer func() { _ = tx.Rollback(context.WithoutCancel(t.Context())) }()
			if _, err := tx.Exec(t.Context(), c.lock); err != nil {
				t.Fatal(err)
			}
			in := CreateInput{Lines: []LineInput{line(f.latte.Variants[0].ID, 1, f.jelly)}, ExpectedTotal: 50000}
			done := make(chan error, 1)
			go func() { done <- second(f.Create(f.ctx, uuid.New(), in)) }()
			if c.change == "" {
				wantDone(t, done, nil)
				return
			}
			wantWaiting(t, done)
			if _, err := tx.Exec(t.Context(), c.change); err != nil {
				t.Fatal(err)
			}
			if err := tx.Commit(t.Context()); err != nil {
				t.Fatal(err)
			}
			wantConflict(t, name, <-done, c.code, c.field)
		})
	}
}

// afterQuery gọi do một lần, ngay sau câu lệnh đầu tiên có chứa text.
type afterQuery struct {
	text string
	do   func()
}

type queryKey struct{}

func (a *afterQuery) TraceQueryStart(ctx context.Context, _ *pgx.Conn, data pgx.TraceQueryStartData) context.Context {
	return context.WithValue(ctx, queryKey{}, strings.Contains(data.SQL, a.text))
}

func (a *afterQuery) TraceQueryEnd(ctx context.Context, _ *pgx.Conn, _ pgx.TraceQueryEndData) {
	if match, _ := ctx.Value(queryKey{}).(bool); match && a.do != nil {
		do := a.do
		a.do = nil
		do()
	}
}

// Giá size và giá tùy chọn đọc bằng hai câu lệnh. Quản lý sửa cả hai ở giữa thì báo giá vẫn là của một bản menu.
func TestQuoteSeesOneMenu(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	tracer := &afterQuery{text: "FROM product_variants v JOIN products"}
	changed := false
	tracer.do = func() {
		f.exec(t, "UPDATE product_variants SET price = 100000")
		f.exec(t, "UPDATE modifiers SET price = 100000")
		changed = true
	}
	cfg := f.pool.Config()
	cfg.ConnConfig.Tracer = tracer
	pool := must[*pgxpool.Pool](t)(pgxpool.NewWithConfig(t.Context(), cfg))
	defer pool.Close()
	quote := must[Quote](t)(NewService(pool, config.TransferOff).Quote(f.ctx, []LineInput{line(f.latte.Variants[0].ID, 1, f.jelly)}))
	if !changed || quote.Total != 50000 {
		t.Errorf("đã sửa menu: %v, tổng = %d, cần 50000", changed, quote.Total)
	}
}

func wantWaiting(t *testing.T, done <-chan error) {
	t.Helper()
	select {
	case err := <-done:
		t.Fatalf("không chờ khóa: %v", err)
	case <-time.After(300 * time.Millisecond):
	}
}

func wantDone(t *testing.T, done <-chan error, want error) {
	t.Helper()
	select {
	case err := <-done:
		if !errors.Is(err, want) {
			t.Errorf("lỗi = %v, cần %v", err, want)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("chờ khóa quá lâu")
	}
}

func TestSameKeyReturnsSameOrder(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	key := uuid.New()
	var wg sync.WaitGroup
	orders := make([]Order, 20)
	for i := range orders {
		wg.Go(func() {
			var err error
			if orders[i], err = f.Create(f.ctx, key, f.latteM(cash(50000))); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	for i := range orders {
		equal(t, fmt.Sprintf("phản hồi %d", i), orders[i], orders[0])
	}
	if o, p := f.count(t, "orders"), f.count(t, "payments"); o != 1 || p != 1 || orders[0].ID == uuid.Nil {
		t.Errorf("có %d đơn, %d thanh toán", o, p)
	}
	// Ca đã chốt và món hết hàng: gửi lại vẫn nhận kết quả cũ.
	f.closeShift(t)
	f.exec(t, "UPDATE products SET sold_out = true")
	equal(t, "gửi lại sau khi chốt ca", must[Order](t)(f.Create(f.ctx, key, f.latteM(cash(50000)))), orders[0])
}

func TestSameKeyDifferentBody(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	key := uuid.New()
	waiting := must[Order](t)(f.Create(f.ctx, key, f.latteM(nil)))
	other := f.create(t, f.latteM(nil))

	note, quantity := f.latteM(nil), f.latteM(nil)
	note.Lines[0].Note = "ít đá"
	quantity.Lines[0].Quantity = 2
	for name, in := range map[string]CreateInput{"thêm thanh toán": f.latteM(cash(45000)), "thêm ghi chú": note, "đổi số lượng": quantity} {
		_, err := f.Create(f.ctx, key, in)
		wantConflict(t, name, err, apierr.CodeIdempotencyConflict, "")
	}
	_, err := f.Cancel(f.ctx, key, waiting.ID, "Khách đổi ý")
	wantConflict(t, "khác operation", err, apierr.CodeIdempotencyConflict, "")

	pay := uuid.New()
	must[Order](t)(f.Pay(f.ctx, pay, waiting.ID, *cash(45000)))
	_, err = f.Pay(f.ctx, pay, other.ID, *cash(45000))
	wantConflict(t, "khác đơn", err, apierr.CodeIdempotencyConflict, "")
	_, err = f.Pay(f.ctx, pay, waiting.ID, *cash(50000))
	wantConflict(t, "khác tiền khách đưa", err, apierr.CodeIdempotencyConflict, "")

	cancel := uuid.New()
	must[Order](t)(f.Cancel(f.ctx, cancel, other.ID, "Khách đổi ý"))
	third := f.create(t, f.latteM(nil))
	_, err = f.Cancel(f.ctx, cancel, third.ID, "Khách đổi ý")
	wantConflict(t, "hủy đơn khác", err, apierr.CodeIdempotencyConflict, "")
	_, err = f.Cancel(f.ctx, cancel, other.ID, "Lý do khác")
	wantConflict(t, "khác lý do", err, apierr.CodeIdempotencyConflict, "")
}

func TestFailedRequestDoesNotUseKey(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	key := uuid.New()
	_, err := f.Create(f.ctx, key, f.latteM(cash(1000)))
	wantInvalid(t, "đưa thiếu", err, "payment.tendered")
	if o := must[Order](t)(f.Create(f.ctx, key, f.latteM(cash(50000)))); o.Number != 1 || o.PaymentStatus != Paid {
		t.Errorf("đơn = %+v", o)
	}
}

func TestTwoKeysOnePayment(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	o := f.create(t, f.latteM(nil))
	var wg sync.WaitGroup
	var paid atomic.Int32
	for range 10 {
		wg.Go(func() {
			_, err := f.Pay(f.ctx, uuid.New(), o.ID, *cash(45000))
			if err == nil {
				paid.Add(1)
				return
			}
			wantConflict(t, "thu lần sau", err, apierr.CodeAlreadyPaid, "")
		})
	}
	wg.Wait()
	if n := f.count(t, "payments"); paid.Load() != 1 || n != 1 {
		t.Errorf("%d lần thành công, %d thanh toán", paid.Load(), n)
	}
}

func TestKeyOfAnotherStaff(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	key := uuid.New()
	mine := must[Order](t)(f.Create(f.ctx, key, f.latteM(nil)))
	theirs := must[Order](t)(f.Create(f.manager, key, f.latteM(nil)))
	if mine.ID == theirs.ID || theirs.CreatedBy.DisplayName != "Tên quanly" {
		t.Errorf("người khác nhận %+v", theirs)
	}
}

func TestPayWithCash(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	o := f.create(t, f.latteM(nil))
	if o.Status != StatusPending || o.PaymentStatus != Unpaid || o.Payment != nil || o.DemoQR != "" {
		t.Errorf("đơn chờ = %+v", o)
	}
	for name, in := range map[string]PaymentInput{"đưa thiếu": *cash(44999), "không ghi khách đưa": {Method: MethodCash}} {
		_, err := f.Pay(f.ctx, uuid.New(), o.ID, in)
		wantInvalid(t, name, err, "tendered")
		_, err = f.Create(f.ctx, uuid.New(), f.latteM(&in))
		wantInvalid(t, name+" khi tạo đơn", err, "payment.tendered")
	}
	_, err := f.Pay(f.ctx, uuid.New(), uuid.New(), *cash(1))
	wantError(t, "đơn không có", err, http.StatusNotFound, apierr.CodeNotFound, "")

	paid := must[Order](t)(f.Pay(f.manager, uuid.New(), o.ID, *cash(50000)))
	if p := paid.Payment; paid.Status != StatusPaid || paid.PaymentStatus != Paid || p == nil || p.Method != MethodCash || p.Demo ||
		p.Amount != 45000 || *p.Tendered != 50000 || p.ConfirmedBy.DisplayName != "Tên quanly" || paid.CreatedBy.ID != f.cashier || paid.ReceiptToken == "" {
		t.Errorf("đơn đã trả = %+v, %+v", paid, p)
	}
	var shift uuid.UUID
	f.scan(t, &shift, "SELECT shift_id FROM payments WHERE order_id = $1", o.ID)
	if shift != f.shift {
		t.Error("thanh toán không thuộc ca đang mở")
	}
	equal(t, "đọc lại", must[Order](t)(f.Get(f.ctx, o.ID)), paid)
}

func TestFreeOrderPaidWithCash(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.exec(t, "UPDATE product_variants SET price = 0")
	in := f.latteM(cash(0))
	in.ExpectedTotal = 0
	if o := f.create(t, in); o.PaymentStatus != Paid || o.Total != 0 || o.Payment.Amount != 0 {
		t.Errorf("đơn 0đ = %+v", o)
	}
	in.Payment = nil
	waiting := f.create(t, in)
	if o := must[Order](t)(f.Pay(f.ctx, uuid.New(), waiting.ID, *cash(0))); o.PaymentStatus != Paid {
		t.Errorf("đơn 0đ thu sau = %+v", o)
	}
}

// Đơn lớn nhất theo hợp đồng qua được mọi giới hạn của database.
func TestLargestOrder(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.exec(t, "UPDATE product_variants SET price = 100000000")
	f.exec(t, "UPDATE modifiers SET price = 100000000")
	in := CreateInput{ExpectedTotal: 50 * 99 * 300_000_000, Payment: cash(100_000_000_000_000)}
	for range 50 {
		l := line(f.latte.Variants[0].ID, 99, f.jelly, f.pearl)
		l.Note = strings.Repeat("ớ", 200)
		in.Lines = append(in.Lines, l)
	}
	if o := f.create(t, in); o.Total != in.ExpectedTotal || len(o.Lines) != 50 || o.Total > math.MaxInt64/1000 {
		t.Errorf("tổng = %d, %d dòng", o.Total, len(o.Lines))
	}
}

func TestPaidOrderCannotBeCancelled(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	o := f.create(t, f.latteM(cash(45000)))
	for name, ctx := range map[string]context.Context{"thu ngân": f.ctx, "quản lý": f.manager} {
		_, err := f.Cancel(ctx, uuid.New(), o.ID, "Thu nhầm")
		wantConflict(t, name, err, apierr.CodeAlreadyPaid, "")
	}
	_, err := f.pool.Exec(t.Context(), "UPDATE orders SET status = 'CANCELLED', payment_status = 'UNPAID', cancel_reason = 'x' WHERE id = $1", o.ID)
	if err == nil {
		t.Error("sửa thẳng database hủy được đơn đã trả")
	}
	equal(t, "đơn", must[Order](t)(f.Get(f.ctx, o.ID)), o)
}

func TestCancelOrder(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	o := f.create(t, f.latteM(nil))
	f.closeShift(t) // Hủy không cần ca đang mở.
	key := uuid.New()
	got := must[Order](t)(f.Cancel(f.ctx, key, o.ID, "Khách đổi ý"))
	want := o
	want.Status, want.CancelReason = StatusCancelled, "Khách đổi ý"
	equal(t, "đơn đã hủy", got, want)
	equal(t, "gửi lại", must[Order](t)(f.Cancel(f.ctx, key, o.ID, "Khách đổi ý")), want)

	_, err := f.Cancel(f.ctx, uuid.New(), o.ID, "Lần nữa")
	wantConflict(t, "hủy lần hai", err, apierr.CodeInvalidState, "")
	_, err = f.Pay(f.ctx, uuid.New(), o.ID, *cash(45000))
	wantConflict(t, "thu đơn đã hủy", err, apierr.CodeInvalidState, "")
	_, err = f.Cancel(f.ctx, uuid.New(), uuid.New(), "x")
	wantError(t, "đơn không có", err, http.StatusNotFound, apierr.CodeNotFound, "")

	var n int
	f.scan(t, &n, `SELECT count(*) FROM audit_logs WHERE action = 'order.cancel' AND entity_type = 'order' AND entity_id = $1
		AND actor_id = $2 AND reason = 'Khách đổi ý' AND before = '{"status":"PENDING_PAYMENT"}' AND after = '{"status":"CANCELLED"}'`, o.ID, f.cashier)
	var all int
	f.scan(t, &all, "SELECT count(*) FROM audit_logs WHERE entity_type = 'order'")
	if n != 1 || all != 1 {
		t.Errorf("nhật ký hủy đơn: %d dòng đúng trong %d dòng", n, all)
	}
	var token string
	f.scan(t, &token, "SELECT receipt_token FROM orders WHERE id = $1", o.ID)
	f.scan(t, &n, "SELECT count(*) FROM audit_logs a WHERE position($1 IN a::text) > 0", token)
	if n != 0 {
		t.Error("nhật ký có mã hóa đơn")
	}
}

func TestCancelAndPayRace(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	for i := range 20 {
		o := f.create(t, f.latteM(nil))
		var wg sync.WaitGroup
		var payErr, cancelErr error
		wg.Go(func() { _, payErr = f.Pay(f.ctx, uuid.New(), o.ID, *cash(45000)) })
		wg.Go(func() { _, cancelErr = f.Cancel(f.manager, uuid.New(), o.ID, "Khách đổi ý") })
		wg.Wait()
		switch now := must[Order](t)(f.Get(f.ctx, o.ID)); {
		case payErr == nil && now.Payment != nil:
			wantConflict(t, "hủy sau khi thu", cancelErr, apierr.CodeAlreadyPaid, "")
		case cancelErr == nil && now.Payment == nil:
			wantConflict(t, "thu sau khi hủy", payErr, apierr.CodeInvalidState, "")
		default:
			t.Fatalf("lần %d: thu %v, hủy %v, đơn %+v", i, payErr, cancelErr, now)
		}
	}
}

func TestSellingNeedsOpenShift(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	o := f.create(t, f.latteM(nil))
	check := func(what string) {
		t.Helper()
		_, err := f.Pay(f.ctx, uuid.New(), o.ID, *cash(45000))
		wantConflict(t, what+": thu tiền", err, apierr.CodeShiftRequired, "")
		for name, payment := range map[string]*PaymentInput{"chờ thanh toán": nil, "tiền mặt": cash(45000), "chuyển khoản": transfer()} {
			_, err = f.Create(f.ctx, uuid.New(), f.latteM(payment))
			wantConflict(t, what+": "+name, err, apierr.CodeShiftRequired, "")
		}
	}
	f.exec(t, "UPDATE shifts SET status = 'COUNTING'")
	check("ca đang đếm")
	f.exec(t, "UPDATE shifts SET status = 'CLOSED', closed_by = opened_by, closed_at = now()")
	check("không có ca mở")
	if n := f.count(t, "orders"); n != 1 {
		t.Errorf("có %d đơn, cần 1", n)
	}
}

// Đếm két khóa ca trước, nên đơn mới phải chờ rồi bị từ chối; đơn đang tạo dở thì đếm két phải chờ.
func TestCountingBlocksNewOrders(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	tx := must[pgx.Tx](t)(f.pool.Begin(t.Context()))
	defer func() { _ = tx.Rollback(context.WithoutCancel(t.Context())) }()
	if _, err := tx.Exec(t.Context(), "UPDATE shifts SET status = 'COUNTING'"); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- second(f.Create(f.ctx, uuid.New(), f.latteM(nil))) }()
	wantWaiting(t, done)
	if err := tx.Commit(t.Context()); err != nil {
		t.Fatal(err)
	}
	wantConflict(t, "đơn đến lúc đếm", <-done, apierr.CodeShiftRequired, "")

	f.exec(t, "UPDATE shifts SET status = 'CLOSED', closed_by = opened_by, closed_at = now()")
	f.openShift(t)
	menuTx := must[pgx.Tx](t)(f.pool.Begin(t.Context()))
	defer func() { _ = menuTx.Rollback(context.WithoutCancel(t.Context())) }()
	if _, err := menuTx.Exec(t.Context(), "SELECT id FROM products FOR NO KEY UPDATE"); err != nil {
		t.Fatal(err)
	}
	go func() { done <- second(f.Create(f.ctx, uuid.New(), f.latteM(nil))) }()
	wantWaiting(t, done)
	counted := make(chan error, 1)
	go func() {
		counted <- second(f.pool.Exec(t.Context(), "UPDATE shifts SET status = 'COUNTING' WHERE id = $1", f.shift))
	}()
	wantWaiting(t, counted)
	if err := menuTx.Rollback(t.Context()); err != nil {
		t.Fatal(err)
	}
	wantDone(t, done, nil)
	wantDone(t, counted, nil)
}

// Thu tiền và bắt đầu đếm cùng lúc: tiền hoặc nằm trong số đáng có, hoặc bị từ chối.
func TestPaymentRacesCount(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	for i := range 20 {
		if i > 0 {
			f.openShift(t)
		}
		var wg sync.WaitGroup
		errs := make([]error, 4)
		for j := range errs {
			wg.Go(func() { _, errs[j] = f.Create(f.ctx, uuid.New(), f.latteM(cash(45000))) })
		}
		var sales int64
		wg.Go(func() {
			err := pgx.BeginFunc(f.ctx, f.pool, func(tx pgx.Tx) error {
				if _, err := tx.Exec(f.ctx, "UPDATE shifts SET status = 'COUNTING' WHERE id = $1", f.shift); err != nil {
					return err
				}
				return tx.QueryRow(f.ctx, "SELECT coalesce(sum(amount), 0)::bigint FROM payments WHERE shift_id = $1", f.shift).Scan(&sales)
			})
			if err != nil {
				t.Error(err)
			}
		})
		wg.Wait()
		var want int64
		for _, err := range errs {
			if err == nil {
				want += 45000
				continue
			}
			wantConflict(t, "bán lúc đếm", err, apierr.CodeShiftRequired, "")
		}
		if sales != want {
			t.Fatalf("lần %d: lúc đếm thấy %d, đã thu %d", i, sales, want)
		}
		f.exec(t, "UPDATE shifts SET status = 'CLOSED', closed_by = opened_by, closed_at = now() WHERE id = $1", f.shift)
	}
}

func TestDemoTransfer(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	waiting := f.create(t, f.latteM(nil))
	_, err := f.Pay(f.ctx, uuid.New(), waiting.ID, *transfer())
	wantConflict(t, "đang tắt", err, apierr.CodeTransferDisabled, "")
	_, err = f.Create(f.ctx, uuid.New(), f.latteM(transfer()))
	wantConflict(t, "đang tắt, tạo đơn", err, apierr.CodeTransferDisabled, "")

	f.transfer = config.TransferDemo
	waiting = must[Order](t)(f.Get(f.ctx, waiting.ID))
	if want := "COFFEE POS DEMO 001 45000"; waiting.DemoQR != want {
		t.Errorf("demo_qr = %q, cần %q", waiting.DemoQR, want)
	}
	_, err = f.Pay(f.ctx, uuid.New(), waiting.ID, PaymentInput{Method: MethodTransfer, Tendered: new(int64)})
	wantInvalid(t, "chuyển khoản có tiền khách đưa", err, "tendered")
	for name, o := range map[string]Order{
		"thu sau":     must[Order](t)(f.Pay(f.ctx, uuid.New(), waiting.ID, *transfer())),
		"tạo rồi thu": f.create(t, f.latteM(transfer())),
	} {
		if o.Payment == nil || !o.Payment.Demo || o.Payment.Method != MethodTransfer || o.Payment.Tendered != nil || o.DemoQR != "" {
			t.Errorf("%s: %+v", name, o)
		}
	}
	if o := f.create(t, f.latteM(cash(45000))); o.Payment.Demo {
		t.Error("tiền mặt bị đánh dấu demo")
	}

	// Tắt demo khi còn đơn chờ: không còn QR nhưng vẫn thu tiền mặt được.
	waiting = f.create(t, f.latteM(nil))
	if waiting.DemoQR == "" {
		t.Error("đơn chờ thiếu demo_qr")
	}
	f.transfer = config.TransferOff
	if o := must[Order](t)(f.Get(f.ctx, waiting.ID)); o.DemoQR != "" {
		t.Error("đã tắt mà vẫn có demo_qr")
	}
	if o := must[Order](t)(f.Pay(f.ctx, uuid.New(), waiting.ID, *cash(45000))); o.PaymentStatus != Paid || o.Payment.Demo {
		t.Errorf("thu tiền mặt sau khi tắt = %+v", o)
	}
}

func TestListOrders(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	page := must[Page](t)(f.List(f.ctx, Filter{}))
	if page.Orders == nil || len(page.Orders) != 0 || page.NextCursor != "" {
		t.Errorf("chưa có đơn: %+v", page)
	}
	day := func(d int) *time.Time { v := time.Date(2026, 12, d, 0, 0, 0, 0, time.UTC); return &v }
	// Ngày 26: 60 đơn, đơn 001 đã hủy. Ngày 27: 5 đơn, đơn 002 đã trả.
	f.now = func() time.Time { return day(26).Add(3 * time.Hour) }
	for i := range 60 {
		o := f.create(t, f.latteM(nil))
		if i == 0 {
			must[Order](t)(f.Cancel(f.ctx, uuid.New(), o.ID, "Khách đổi ý"))
		}
	}
	f.now = func() time.Time { return day(27).Add(3 * time.Hour) }
	for i := range 5 {
		o := f.create(t, f.latteM(nil))
		if i == 1 {
			must[Order](t)(f.Pay(f.ctx, uuid.New(), o.ID, *cash(45000)))
		}
	}

	names := func(orders []Order) (out []string) {
		for _, o := range orders {
			out = append(out, o.BusinessDay.Format("02")+"/"+o.DisplayNumber())
		}
		return out
	}
	first := must[Page](t)(f.List(f.ctx, Filter{}))
	if len(first.Orders) != 50 || first.NextCursor == "" || names(first.Orders)[0] != "27/005" || names(first.Orders)[5] != "26/060" {
		t.Fatalf("trang đầu: %v, con trỏ %q", names(first.Orders), first.NextCursor)
	}
	equal(t, "đơn trong danh sách", first.Orders[3], must[Order](t)(f.Get(f.ctx, first.Orders[3].ID)))
	// Đơn mới đến giữa hai trang không làm lặp hay sót đơn.
	f.create(t, f.latteM(nil))
	next := must[Page](t)(f.List(f.ctx, Filter{Cursor: first.NextCursor}))
	if got := names(next.Orders); len(got) != 15 || got[0] != "26/015" || got[14] != "26/001" || next.NextCursor != "" {
		t.Errorf("trang sau: %v, con trỏ %q", got, next.NextCursor)
	}

	number := func(n int32) *int32 { return &n }
	for name, c := range map[string]struct {
		filter Filter
		want   []string
	}{
		"mã 2 mọi ngày":     {Filter{Number: number(2)}, []string{"27/002", "26/002"}},
		"mã 2 ngày 26":      {Filter{Number: number(2), From: day(26), To: day(26)}, []string{"26/002"}},
		"đã trả":            {Filter{Status: StatusPaid}, []string{"27/002"}},
		"thanh toán đã trả": {Filter{PaymentStatus: Paid}, []string{"27/002"}},
		"đã hủy":            {Filter{Status: StatusCancelled}, []string{"26/001"}},
		"từ ngày 28":        {Filter{From: day(28)}, nil},
		"đến ngày 25":       {Filter{To: day(25)}, nil},
		"chưa trả ngày 27":  {Filter{PaymentStatus: Unpaid, From: day(27)}, []string{"27/006", "27/005", "27/004", "27/003", "27/001"}},
	} {
		equal(t, name, names(must[Page](t)(f.List(f.ctx, c.filter)).Orders), c.want)
	}
	exact := must[Page](t)(f.List(f.ctx, Filter{To: day(26), Cursor: encodeCursor(*day(26), 51)}))
	if len(exact.Orders) != 50 || exact.NextCursor != "" {
		t.Errorf("đúng 50 đơn cuối: %d đơn, con trỏ %q", len(exact.Orders), exact.NextCursor)
	}
	for _, cursor := range []string{"sai", "MjAyNi0xMi0yNw", encodeCursor(*day(1), 0), encodeCursor(*day(1), 1) + "x", "%%%"} {
		_, err := f.List(f.ctx, Filter{Cursor: cursor})
		wantInvalid(t, "con trỏ "+cursor, err, "cursor")
	}
	_, err := f.List(f.ctx, Filter{From: day(27), To: day(26)})
	wantInvalid(t, "khoảng ngày ngược", err, "from")
	_, err = f.Get(f.ctx, uuid.New())
	wantError(t, "đơn không có", err, http.StatusNotFound, apierr.CodeNotFound, "")
}
