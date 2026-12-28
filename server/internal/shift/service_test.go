package shift

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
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
	"github.com/lehieu2003/coffee-pos/server/internal/order"
	"github.com/lehieu2003/coffee-pos/server/internal/platform/config"
	"github.com/lehieu2003/coffee-pos/server/internal/platform/db"
	"github.com/lehieu2003/coffee-pos/server/internal/platform/dbtest"
)

// price là giá món duy nhất của quán trong test.
const price = 120000

// fixture là quán chưa mở ca, bán một món giá 120.000 và nhận chuyển khoản demo.
type fixture struct {
	*Service
	ctx, manager       context.Context
	cashier, managerID uuid.UUID
	orders             *order.Service
	variant            uuid.UUID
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

func second[T any](_ T, err error) error { return err }

func newFixture(t *testing.T) *fixture {
	t.Helper()
	pool := dbtest.New(t)
	f := &fixture{Service: NewService(pool), orders: order.NewService(pool, config.TransferDemo)}
	f.ctx, f.cashier = f.staff(t, "thungan", "cashier")
	f.manager, f.managerID = f.staff(t, "quanly", "manager")
	products := menu.NewService(pool)
	category := must[menu.Category](t)(products.CreateCategory(f.manager, menu.CategoryInput{Name: "Cà phê", Active: true}))
	product := must[menu.Product](t)(products.CreateProduct(f.manager, menu.ProductInput{
		CategoryID: category.ID, Name: "Latte", Active: true, Variants: []menu.ItemInput{{Name: "M", Price: price, Active: true}},
	}))
	f.variant = product.Variants[0].ID
	f.exec(t, "DELETE FROM idempotency_keys")
	return f
}

func (f *fixture) staff(t *testing.T, username, role string) (context.Context, uuid.UUID) {
	t.Helper()
	var id uuid.UUID
	f.scan(t, &id, "INSERT INTO users (username, display_name, password_hash) VALUES ($1, 'Tên ' || $1, 'x') RETURNING id", username)
	f.exec(t, "INSERT INTO user_roles (user_id, role) VALUES ($1, $2)", id, role)
	return auth.WithSession(t.Context(), auth.Session{Principal: auth.Principal{StaffID: id, Roles: []string{role}}}), id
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

func (f *fixture) rows(t *testing.T, table string) (n int) {
	t.Helper()
	f.scan(t, &n, "SELECT count(*) FROM "+pgx.Identifier{table}.Sanitize())
	return n
}

func (f *fixture) open(t *testing.T, cash int64) Shift {
	t.Helper()
	return must[Shift](t)(f.Open(f.ctx, uuid.New(), cash))
}

func (f *fixture) count(t *testing.T, id uuid.UUID, cash int64) Shift {
	t.Helper()
	return must[Shift](t)(f.Count(f.ctx, uuid.New(), id, cash))
}

func (f *fixture) move(t *testing.T, id uuid.UUID, kind string, amount int64) Shift {
	t.Helper()
	return must[Shift](t)(f.AddMovement(f.ctx, uuid.New(), id, MovementInput{Kind: kind, Amount: amount, Reason: "Lý do"}))
}

// finish đếm đúng số đáng có rồi chốt.
func (f *fixture) finish(t *testing.T, id uuid.UUID) Shift {
	t.Helper()
	first := f.count(t, id, 0)
	s := f.count(t, id, first.Result.ExpectedCash)
	return must[Shift](t)(f.Close(f.ctx, uuid.New(), id, CloseInput{CountID: s.Counts[1].ID}))
}

func cash() *order.PaymentInput {
	tendered := int64(200000)
	return &order.PaymentInput{Method: order.MethodCash, Tendered: &tendered}
}

func transfer() *order.PaymentInput { return &order.PaymentInput{Method: order.MethodTransfer} }

// sell tạo đơn một món. payment là nil thì đơn chờ thanh toán.
func (f *fixture) sell(payment *order.PaymentInput) (order.Order, error) {
	return f.orders.Create(f.ctx, uuid.New(), order.CreateInput{
		Lines:         []order.LineInput{{VariantID: f.variant, ModifierIDs: []uuid.UUID{}, Quantity: 1}},
		ExpectedTotal: price, Payment: payment,
	})
}

func wantError(t *testing.T, what string, err error, status int, code, field string) {
	t.Helper()
	var e apierr.Error
	if !errors.As(err, &e) {
		t.Errorf("%s: lỗi = %v, cần %s", what, err, code)
		return
	}
	if e.Status != status || e.Code != code || e.Field != field || e.Message == "" {
		t.Errorf("%s: lỗi = %+v, cần %d %s field=%q", what, e, status, code, field)
	}
}

func wantConflict(t *testing.T, what string, err error, code string) {
	t.Helper()
	wantError(t, what, err, http.StatusConflict, code, "")
}

func isCode(err error, code string) bool {
	var e apierr.Error
	return errors.As(err, &e) && e.Code == code
}

func equal(t *testing.T, what string, got, want any) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Errorf("%s:\n có  %+v\n cần %+v", what, got, want)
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

func wantDone(t *testing.T, done <-chan error) error {
	t.Helper()
	select {
	case err := <-done:
		return err
	case <-time.After(10 * time.Second):
		t.Fatal("chờ khóa quá lâu")
		return nil
	}
}

// begin mở transaction giữ khóa, tự rollback khi test xong.
func (f *fixture) begin(t *testing.T, sql string, args ...any) pgx.Tx {
	t.Helper()
	tx := must[pgx.Tx](t)(f.pool.Begin(t.Context()))
	t.Cleanup(func() { _ = tx.Rollback(context.WithoutCancel(t.Context())) })
	if _, err := tx.Exec(t.Context(), sql, args...); err != nil {
		t.Fatal(err)
	}
	return tx
}

func TestShiftFromOpenToClose(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	if s := must[*Shift](t)(f.Current(f.ctx)); s != nil {
		t.Errorf("chưa mở ca mà có %+v", s)
	}
	clock := time.Date(2026, 12, 27, 1, 0, 0, 123456789, time.UTC)
	at := func(minutes int) time.Time {
		return time.Date(2026, 12, 27, 1, minutes, 0, 123456000, time.UTC)
	}
	f.now = func() time.Time { return clock }
	cashier, manager := StaffRef{f.cashier, "Tên thungan"}, StaffRef{f.managerID, "Tên quanly"}

	s := f.open(t, 500000)
	want := Shift{ID: s.ID, Status: StatusOpen, OpenedBy: cashier, OpenedAt: at(0), OpeningCash: 500000, Movements: []Movement{}, Counts: []Count{}}
	equal(t, "mở ca", s, want)

	must[order.Order](t)(f.sell(cash()))
	must[order.Order](t)(f.sell(transfer()))
	clock = clock.Add(time.Minute)
	f.move(t, s.ID, KindIn, 50000)
	clock = clock.Add(time.Minute)
	s = must[Shift](t)(f.AddMovement(f.manager, uuid.New(), s.ID, MovementInput{Kind: KindOut, Amount: 30000, Reason: "Mua đá"}))
	if len(s.Movements) != 2 {
		t.Fatalf("thu chi = %+v", s.Movements)
	}
	want.Movements = []Movement{
		{ID: s.Movements[0].ID, Kind: KindIn, Amount: 50000, Reason: "Lý do", CreatedBy: cashier, CreatedAt: at(1)},
		{ID: s.Movements[1].ID, Kind: KindOut, Amount: 30000, Reason: "Mua đá", CreatedBy: manager, CreatedAt: at(2)},
	}
	equal(t, "sau thu chi", s, want)
	equal(t, "ca hiện tại", must[*Shift](t)(f.Current(f.ctx)), &want)

	clock = clock.Add(time.Minute)
	s = f.count(t, s.ID, 600000)
	want.Status = StatusCounting
	want.Counts = []Count{{ID: s.Counts[0].ID, CountedCash: 600000, CountedBy: cashier, CountedAt: at(3)}}
	want.Result = &Result{CashSales: price, TransferDemo: price, ExpectedCash: 640000, Difference: -40000}
	equal(t, "đếm lần đầu", s, want)

	clock = clock.Add(time.Minute)
	s = must[Shift](t)(f.Count(f.manager, uuid.New(), s.ID, 620000))
	want.Counts = append(want.Counts, Count{ID: s.Counts[1].ID, CountedCash: 620000, CountedBy: manager, CountedAt: at(4)})
	want.Result.Difference = -20000
	equal(t, "đếm lại", s, want)
	equal(t, "ca đang đếm", must[*Shift](t)(f.Current(f.ctx)), &want)

	clock = clock.Add(time.Minute)
	s = must[Shift](t)(f.Close(f.ctx, uuid.New(), s.ID, CloseInput{CountID: s.Counts[1].ID, Note: "Thối nhầm"}))
	closed := at(5)
	want.Status, want.ClosedBy, want.ClosedAt, want.Note = StatusClosed, &cashier, &closed, "Thối nhầm"
	equal(t, "chốt", s, want)
	if s := must[*Shift](t)(f.Current(f.ctx)); s != nil {
		t.Errorf("đã chốt mà còn ca %+v", s)
	}
	equal(t, "lịch sử", must[Page](t)(f.List(f.ctx, Filter{})), Page{Shifts: []Shift{want}})

	// Tiền của ca cũ không tính vào ca mới.
	next := f.open(t, 100000)
	if r := f.count(t, next.ID, 100000).Result; *r != (Result{ExpectedCash: 100000}) {
		t.Errorf("ca sau = %+v", r)
	}
}

func TestShiftAudited(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	s := f.open(t, 500000)
	f.count(t, s.ID, 400000)
	s = f.count(t, s.ID, 480000)
	f.exec(t, "UPDATE users SET display_name = 'Tên mới'")
	must[Shift](t)(f.Close(f.manager, uuid.New(), s.ID, CloseInput{CountID: s.Counts[1].ID, Note: "Thối nhầm"}))

	rows := must[pgx.Rows](t)(f.pool.Query(t.Context(), `SELECT action || '|' || (actor_id = $1) || '|' || coalesce(reason, '') || '|' ||
		coalesce(before::text, '') || '|' || after::text FROM audit_logs WHERE entity_type = 'shift' AND entity_id = $2 ORDER BY id`, f.cashier, s.ID))
	got := must[[]string](t)(pgx.CollectRows(rows, pgx.RowTo[string]))
	canonical := func(v string) string { // jsonb tự xếp lại khóa
		var out string
		f.scan(t, &out, "SELECT $1::jsonb::text", v)
		return out
	}
	open, counting := canonical(`{"status":"OPEN"}`), canonical(`{"status":"COUNTING"}`)
	equal(t, "nhật ký", got, []string{
		"shift.open|true|||" + canonical(`{"status":"OPEN","opening_cash":500000}`),
		"shift.count|true||" + open + "|" + canonical(fmt.Sprintf(`{"status":"COUNTING","count_id":%q,"counted_cash":400000}`, s.Counts[0].ID)),
		"shift.count|true||" + counting + "|" + canonical(fmt.Sprintf(`{"status":"COUNTING","count_id":%q,"counted_cash":480000}`, s.Counts[1].ID)),
		"shift.close|false|Thối nhầm|" + counting + "|" + canonical(fmt.Sprintf(
			`{"status":"CLOSED","count_id":%q,"counted_cash":480000,"expected_cash":500000,"difference":-20000}`, s.Counts[1].ID)),
	})
}

func TestCloseRules(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	old := f.finish(t, f.open(t, 0).ID)
	id := f.open(t, 500000).ID
	try := func(id, count uuid.UUID, note string) error {
		return second(f.Close(f.ctx, uuid.New(), id, CloseInput{CountID: count, Note: note}))
	}
	wantConflict(t, "chưa đếm", try(id, uuid.New(), "ghi chú"), apierr.CodeInvalidState)
	f.count(t, id, 500000)
	s := f.count(t, id, 510000)
	wantConflict(t, "lần đếm cũ, dù khớp", try(id, s.Counts[0].ID, "ghi chú"), apierr.CodeInvalidState)
	for name, count := range map[string]uuid.UUID{"lần đếm không có": uuid.New(), "lần đếm của ca khác": old.Counts[1].ID} {
		wantError(t, name, try(id, count, "ghi chú"), http.StatusBadRequest, apierr.CodeInvalidRequest, "count_id")
	}
	wantError(t, "thừa tiền", try(id, s.Counts[1].ID, ""), http.StatusBadRequest, apierr.CodeNoteRequired, "note")
	s = f.count(t, id, 490000)
	wantError(t, "thiếu tiền", try(id, s.Counts[2].ID, ""), http.StatusBadRequest, apierr.CodeNoteRequired, "note")
	s = f.count(t, id, 500000)
	s = must[Shift](t)(f.Close(f.ctx, uuid.New(), id, CloseInput{CountID: s.Counts[3].ID}))
	if s.Status != StatusClosed || len(s.Counts) != 4 || s.Result.Difference != 0 {
		t.Errorf("ca = %+v", s)
	}

	// Ca đã chốt và ca không có.
	wantConflict(t, "chốt lại", try(id, s.Counts[3].ID, ""), apierr.CodeInvalidState)
	wantConflict(t, "đếm ca đã chốt", second(f.Count(f.ctx, uuid.New(), id, 1)), apierr.CodeInvalidState)
	in := MovementInput{Kind: KindIn, Amount: 1, Reason: "x"}
	wantConflict(t, "thu chi ca đã chốt", second(f.AddMovement(f.ctx, uuid.New(), id, in)), apierr.CodeInvalidState)
	missing := uuid.New()
	for name, err := range map[string]error{
		"chốt": try(missing, uuid.New(), ""), "đếm": second(f.Count(f.ctx, uuid.New(), missing, 1)),
		"thu chi": second(f.AddMovement(f.ctx, uuid.New(), missing, in)),
	} {
		wantError(t, name, err, http.StatusNotFound, apierr.CodeNotFound, "")
	}
	wantConflict(t, "thu chi lúc đếm", func() error {
		next := f.open(t, 0).ID
		f.count(t, next, 0)
		return second(f.AddMovement(f.ctx, uuid.New(), next, in))
	}(), apierr.CodeInvalidState)
}

// Khoản chi nhiều hơn tiền trong két vẫn ghi được: từ chối sẽ làm lộ số đáng có.
func TestMovementNeverRevealsExpectedCash(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	s := f.open(t, 1000)
	if s = f.move(t, s.ID, KindOut, 100000000000); s.Result != nil {
		t.Errorf("có result khi đang mở: %+v", s.Result)
	}
	if r := f.count(t, s.ID, 0).Result; r.ExpectedCash != 1000-100000000000 || r.Difference != 100000000000-1000 {
		t.Errorf("kết quả = %+v", r)
	}
}

func TestCountNeedsNoPendingOrders(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	s := f.open(t, 0)
	paid, cancelled := must[order.Order](t)(f.sell(nil)), must[order.Order](t)(f.sell(nil))
	try := func() error { return second(f.Count(f.ctx, uuid.New(), s.ID, 0)) }
	wantConflict(t, "hai đơn chờ", try(), apierr.CodeShiftHasPendingOrders)
	must[order.Order](t)(f.orders.Pay(f.ctx, uuid.New(), paid.ID, *cash()))
	wantConflict(t, "một đơn chờ", try(), apierr.CodeShiftHasPendingOrders)
	if n := f.rows(t, "shift_counts"); n != 0 || must[*Shift](t)(f.Current(f.ctx)).Status != StatusOpen {
		t.Errorf("bị từ chối mà có %d lần đếm hoặc đã đổi trạng thái", n)
	}
	must[order.Order](t)(f.orders.Cancel(f.ctx, uuid.New(), cancelled.ID, "Khách đổi ý"))
	if r := f.count(t, s.ID, price).Result; *r != (Result{CashSales: price, ExpectedCash: price}) {
		t.Errorf("kết quả = %+v", r)
	}
}

func TestOnlyOneShiftOpens(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	for round := range 10 {
		var wg sync.WaitGroup
		var opened atomic.Int32
		for i := range 8 {
			wg.Go(func() {
				err := second(f.Open([]context.Context{f.ctx, f.manager}[i%2], uuid.New(), 0))
				if err == nil {
					opened.Add(1)
					return
				}
				wantConflict(t, "ca thứ hai", err, apierr.CodeShiftAlreadyOpen)
			})
		}
		wg.Wait()
		if n := opened.Load(); n != 1 {
			t.Fatalf("lần %d: mở được %d ca", round, n)
		}
		id := must[*Shift](t)(f.Current(f.ctx)).ID
		f.count(t, id, 0)
		wantConflict(t, "mở khi đang đếm", second(f.Open(f.ctx, uuid.New(), 0)), apierr.CodeShiftAlreadyOpen)
		must[Shift](t)(f.Close(f.ctx, uuid.New(), id, CloseInput{CountID: must[*Shift](t)(f.Current(f.ctx)).Counts[0].ID}))
	}
}

func TestRetriesReturnOldResult(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	keys := [4]uuid.UUID{uuid.New(), uuid.New(), uuid.New(), uuid.New()}
	in := MovementInput{Kind: KindIn, Amount: 5000, Reason: "Thêm tiền lẻ"}
	opened := must[Shift](t)(f.Open(f.ctx, keys[0], 1000))
	moved := must[Shift](t)(f.AddMovement(f.ctx, keys[1], opened.ID, in))
	counted := must[Shift](t)(f.Count(f.ctx, keys[2], opened.ID, 5000))
	end := CloseInput{CountID: counted.Counts[0].ID, Note: "Thiếu"}
	closed := must[Shift](t)(f.Close(f.ctx, keys[3], opened.ID, end))

	equal(t, "mở lại", must[Shift](t)(f.Open(f.ctx, keys[0], 1000)), opened)
	equal(t, "thu chi lại", must[Shift](t)(f.AddMovement(f.ctx, keys[1], opened.ID, in)), moved)
	equal(t, "đếm lại", must[Shift](t)(f.Count(f.ctx, keys[2], opened.ID, 5000)), counted)
	equal(t, "chốt lại", must[Shift](t)(f.Close(f.ctx, keys[3], opened.ID, end)), closed)
	if m, c := f.rows(t, "shift_movements"), f.rows(t, "shift_counts"); f.rows(t, "shifts") != 1 || m != 1 || c != 1 {
		t.Errorf("gửi lại đã ghi thêm: %d thu chi, %d lần đếm", m, c)
	}

	other := uuid.New()
	more, otherKind, otherReason, otherNote := in, in, in, end
	more.Amount++
	otherKind.Kind = KindOut
	otherReason.Reason = "Khác"
	otherNote.Note = "Khác"
	for name, err := range map[string]error{
		"tiền đầu ca":  second(f.Open(f.ctx, keys[0], 1001)),
		"số tiền":      second(f.AddMovement(f.ctx, keys[1], opened.ID, more)),
		"loại":         second(f.AddMovement(f.ctx, keys[1], opened.ID, otherKind)),
		"lý do":        second(f.AddMovement(f.ctx, keys[1], opened.ID, otherReason)),
		"ca thu chi":   second(f.AddMovement(f.ctx, keys[1], other, in)),
		"số đếm":       second(f.Count(f.ctx, keys[2], opened.ID, 6000)),
		"ca đếm":       second(f.Count(f.ctx, keys[2], other, 5000)),
		"ghi chú":      second(f.Close(f.ctx, keys[3], opened.ID, otherNote)),
		"lần đếm":      second(f.Close(f.ctx, keys[3], opened.ID, CloseInput{CountID: other, Note: "Thiếu"})),
		"ca chốt":      second(f.Close(f.ctx, keys[3], other, end)),
		"việc khác":    second(f.Count(f.ctx, keys[0], opened.ID, 1000)),
		"mở bằng khóa": second(f.Open(f.ctx, keys[2], 5000)),
	} {
		wantConflict(t, name, err, apierr.CodeIdempotencyConflict)
	}
}

// Bấm nhiều lần hoặc gửi lại khi mạng chậm: chỉ một khoản và một lần đếm.
func TestSameKeyConcurrently(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	id := f.open(t, 0).ID
	run := func(what string, call func(key uuid.UUID) (Shift, error)) {
		key, got := uuid.New(), make([]Shift, 10)
		var wg sync.WaitGroup
		for i := range got {
			wg.Go(func() {
				var err error
				if got[i], err = call(key); err != nil {
					t.Error(err)
				}
			})
		}
		wg.Wait()
		for i := range got {
			equal(t, fmt.Sprintf("%s, phản hồi %d", what, i), got[i], got[0])
		}
	}
	run("thu chi", func(key uuid.UUID) (Shift, error) {
		return f.AddMovement(f.ctx, key, id, MovementInput{Kind: KindIn, Amount: 7, Reason: "x"})
	})
	run("đếm", func(key uuid.UUID) (Shift, error) { return f.Count(f.ctx, key, id, 7) })
	if m, c := f.rows(t, "shift_movements"), f.rows(t, "shift_counts"); m != 1 || c != 1 {
		t.Errorf("%d thu chi, %d lần đếm", m, c)
	}
}

func TestLostCommitStaysUnclear(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	id := f.open(t, 0).ID
	pool, fault := dbtest.WithCommitFault(t, f.pool)
	key := uuid.New()
	fault.Arm(dbtest.CommitDisconnects)
	if _, err := NewService(pool).Count(f.ctx, key, id, 0); !errors.Is(err, db.ErrCommitUnclear) {
		t.Fatalf("lỗi = %v, cần ErrCommitUnclear", err)
	}
	if s := must[Shift](t)(f.Count(f.ctx, key, id, 0)); len(s.Counts) != 1 || s.Result == nil {
		t.Errorf("gửi lại = %+v", s)
	}
}

// Ca mở trước nửa đêm giờ Việt Nam vẫn nhận tiền sau nửa đêm, và nằm ở ngày mở ca trong lịch sử.
func TestShiftCrossesMidnight(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.now = func() time.Time { return time.Date(2026, 12, 27, 16, 59, 59, 0, time.UTC) }
	s := f.open(t, 0)
	must[order.Order](t)(f.sell(cash()))
	f.now = func() time.Time { return time.Date(2026, 12, 27, 17, 0, 1, 0, time.UTC) }
	must[order.Order](t)(f.sell(cash()))
	f.move(t, s.ID, KindIn, 1)
	if got := f.finish(t, s.ID); got.ID != s.ID || got.Result.CashSales != 2*price || got.Result.ExpectedCash != 2*price+1 {
		t.Errorf("ca = %+v", got)
	}
	day := func(d int) *time.Time { v := time.Date(2026, 12, d, 0, 0, 0, 0, time.UTC); return &v }
	next := f.open(t, 0) // 00:00:01 ngày 28
	ids := func(filter Filter) (out []uuid.UUID) {
		for _, s := range must[Page](t)(f.List(f.ctx, filter)).Shifts {
			out = append(out, s.ID)
		}
		return out
	}
	equal(t, "ngày 27", ids(Filter{From: day(27), To: day(27)}), []uuid.UUID{s.ID})
	equal(t, "ngày 28", ids(Filter{From: day(28), To: day(28)}), []uuid.UUID{next.ID})
	equal(t, "từ 27", ids(Filter{From: day(27)}), []uuid.UUID{next.ID, s.ID})
	equal(t, "đến 26", ids(Filter{To: day(26)}), []uuid.UUID(nil))
}

// Đồng hồ máy chủ bị chỉnh lùi giữa hai lần đếm: lần đếm sau vẫn là lần cuối.
func TestLastCountSurvivesClockStep(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	now := time.Now()
	f.now = func() time.Time { return now }
	id := f.open(t, 500).ID
	f.count(t, id, 100)
	now = now.Add(-time.Hour)
	s := f.count(t, id, 500)
	if s.Counts[1].CountedCash != 500 || s.Result.Difference != 0 {
		t.Fatalf("ca = %+v, %+v", s.Counts, s.Result)
	}
	must[Shift](t)(f.Close(f.ctx, uuid.New(), id, CloseInput{CountID: s.Counts[1].ID}))
}

func TestListShifts(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	page := must[Page](t)(f.List(f.ctx, Filter{}))
	if page.Shifts == nil || len(page.Shifts) != 0 || page.NextCursor != "" {
		t.Errorf("chưa có ca: %+v", page)
	}
	// 60 ca đã chốt, từng cặp mở cùng một lúc, để con trỏ phải dùng đến id.
	f.exec(t, `INSERT INTO shifts (status, opening_cash, opened_by, opened_at, closed_by, closed_at)
		SELECT 'CLOSED', n, $1, '2026-12-01 00:00Z'::timestamptz + (n / 2) * interval '1 hour', $1, now() FROM generate_series(1, 60) n`, f.cashier)
	open := f.open(t, 61)
	first := must[Page](t)(f.List(f.ctx, Filter{}))
	if len(first.Shifts) != 50 || first.NextCursor == "" {
		t.Fatalf("trang đầu có %d ca, con trỏ %q", len(first.Shifts), first.NextCursor)
	}
	equal(t, "ca đang mở", first.Shifts[0], open)
	f.finish(t, open.ID)
	f.open(t, 62) // Ca mới giữa hai trang không làm lặp hay sót.
	next := must[Page](t)(f.List(f.ctx, Filter{Cursor: first.NextCursor}))
	if len(next.Shifts) != 11 || next.NextCursor != "" {
		t.Fatalf("trang sau có %d ca, con trỏ %q", len(next.Shifts), next.NextCursor)
	}
	seen := map[int64]bool{}
	all := append(first.Shifts, next.Shifts...)
	for i, s := range all {
		seen[s.OpeningCash] = true
		if i > 0 && s.OpenedAt.After(all[i-1].OpenedAt) {
			t.Errorf("ca %d sai thứ tự", i)
		}
	}
	if len(seen) != 61 {
		t.Errorf("thấy %d ca khác nhau, cần 61", len(seen))
	}

	far := time.Date(9999, 12, 31, 0, 0, 0, 0, time.UTC)
	must[Page](t)(f.List(f.ctx, Filter{From: &far, To: &far}))
	early := far.AddDate(0, 0, -1)
	_, err := f.List(f.ctx, Filter{From: &far, To: &early})
	wantError(t, "khoảng ngày ngược", err, http.StatusBadRequest, apierr.CodeInvalidRequest, "from")
	for _, cursor := range []string{"sai", "%%%", first.NextCursor + "x", first.NextCursor[:len(first.NextCursor)-4], "MjAyNi0xMi0yN1QwMDowMDowMFo"} {
		_, err := f.List(f.ctx, Filter{Cursor: cursor})
		wantError(t, "con trỏ "+cursor, err, http.StatusBadRequest, apierr.CodeInvalidRequest, "cursor")
	}
}

// Đếm và chốt chờ mọi việc đang giữ khóa ca, kể cả đơn chờ đang tạo dở; thu chi thì không chờ việc thu tiền.
func TestCountLocks(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	id := f.open(t, 0).ID
	seller := f.begin(t, "SELECT id FROM shifts WHERE id = $1 FOR SHARE", id)
	f.move(t, id, KindIn, 10)
	done := make(chan error, 1)
	go func() { done <- second(f.Count(f.ctx, uuid.New(), id, 0)) }()
	wantWaiting(t, done)
	_, err := seller.Exec(t.Context(), `INSERT INTO orders (business_day, number, status, payment_status, subtotal, total, receipt_token, created_by, created_at)
		VALUES ('2026-12-27', 1, 'PENDING_PAYMENT', 'UNPAID', 0, 0, repeat('a', 22), $1, '2026-12-27 01:00Z')`, f.cashier)
	if err != nil {
		t.Fatal(err)
	}
	if err := seller.Commit(t.Context()); err != nil {
		t.Fatal(err)
	}
	// Đơn vừa tạo trong lúc chờ khóa cũng phải thấy.
	wantConflict(t, "đơn chờ vừa tạo", wantDone(t, done), apierr.CodeShiftHasPendingOrders)
	f.exec(t, "UPDATE orders SET status = 'CANCELLED', cancel_reason = 'x'")

	// Khoản thu chi đến lúc đếm thì chờ rồi bị từ chối.
	counter := f.begin(t, "UPDATE shifts SET status = 'COUNTING' WHERE id = $1", id)
	go func() {
		done <- second(f.AddMovement(f.ctx, uuid.New(), id, MovementInput{Kind: KindIn, Amount: 1, Reason: "x"}))
	}()
	wantWaiting(t, done)
	if err := counter.Commit(t.Context()); err != nil {
		t.Fatal(err)
	}
	wantConflict(t, "thu chi lúc đếm", wantDone(t, done), apierr.CodeInvalidState)

	// Đang đếm lại thì chốt phải chờ, rồi từ chối vì lần đếm người chốt thấy không còn là lần cuối.
	last := f.count(t, id, 10).Counts[0].ID
	recount := f.begin(t, "INSERT INTO shift_counts (shift_id, counted_cash, counted_by) VALUES ($1, 5, $2)", id, f.cashier)
	go func() { done <- second(f.Close(f.ctx, uuid.New(), id, CloseInput{CountID: last})) }()
	wantWaiting(t, done)
	if err := recount.Commit(t.Context()); err != nil {
		t.Fatal(err)
	}
	wantConflict(t, "chốt theo lần đếm cũ", wantDone(t, done), apierr.CodeInvalidState)
}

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

// Ca được đọc bằng nhiều câu lệnh. Máy khác bắt đầu đếm ở giữa thì vẫn thấy trọn trạng thái trước đó.
func TestReadsSeeOneMoment(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	want := f.open(t, 0)
	for name, read := range map[string]func(*Service) (Shift, error){
		"ca hiện tại": func(s *Service) (Shift, error) {
			got, err := s.Current(f.ctx)
			if err != nil {
				return Shift{}, err
			}
			return *got, nil
		},
		"lịch sử": func(s *Service) (Shift, error) {
			page, err := s.List(f.ctx, Filter{})
			if err != nil {
				return Shift{}, err
			}
			return page.Shifts[0], nil
		},
	} {
		changed := false
		tracer := &afterQuery{text: "FROM shifts"}
		tracer.do = func() {
			f.move(t, want.ID, KindIn, 1)
			f.count(t, want.ID, 1)
			changed = true
		}
		cfg := f.pool.Config()
		cfg.ConnConfig.Tracer = tracer
		pool := must[*pgxpool.Pool](t)(pgxpool.NewWithConfig(t.Context(), cfg))
		got := must[Shift](t)(read(NewService(pool)))
		pool.Close()
		if !changed {
			t.Errorf("%s: chưa đếm ở giữa", name)
		}
		equal(t, name, got, want)
		f.finishCounted(t)
		want = f.open(t, 0)
	}
}

// finishCounted chốt ca đang đếm.
func (f *fixture) finishCounted(t *testing.T) {
	t.Helper()
	s := must[*Shift](t)(f.Current(f.ctx))
	must[Shift](t)(f.Close(f.ctx, uuid.New(), s.ID, CloseInput{CountID: s.Counts[len(s.Counts)-1].ID, Note: "x"}))
}

// Đếm lại và chốt cùng lúc: ca chỉ chốt theo lần đếm cuối cùng.
func TestCloseRacesRecount(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	for range 20 {
		id := f.open(t, 0).ID
		count := f.count(t, id, 0).Counts[0].ID
		var wg sync.WaitGroup
		var closeErr, countErr error
		wg.Go(func() { _, closeErr = f.Close(f.ctx, uuid.New(), id, CloseInput{CountID: count}) })
		wg.Go(func() { _, countErr = f.Count(f.manager, uuid.New(), id, 5) })
		wg.Wait()
		if (closeErr == nil) == (countErr == nil) {
			t.Fatalf("chốt: %v; đếm lại: %v; cần đúng một việc thành công", closeErr, countErr)
		}
		if closeErr != nil {
			wantConflict(t, "chốt", closeErr, apierr.CodeInvalidState)
			f.finishCounted(t)
		} else {
			wantConflict(t, "đếm lại", countErr, apierr.CodeInvalidState)
		}
	}
}

// Nhiều máy bán, tạo đơn chờ, hủy và ghi thu chi trong lúc hai máy khác đếm rồi chốt. Số đáng có phải bằng đúng tổng những
// việc đã báo thành công. Mọi lỗi khác lỗi nghiệp vụ, như deadlock, đều làm test thất bại.
func TestMoneyAddsUpUnderLoad(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	var sales, transfers, movements, cancels, rejected, pendingBlocks atomic.Int64
	const rounds = 8
	for round := range rounds {
		id := f.open(t, 500000).ID
		var cashIn, demo, moved atomic.Int64
		var work, counting sync.WaitGroup
		// step chạy một việc của máy bán; false khi ca đã bắt đầu đếm.
		loop := func(n int, step func(i int) (bool, error)) {
			work.Go(func() {
				for i := range n {
					more, err := step(i)
					if err != nil {
						t.Error(err)
					}
					if !more || err != nil {
						return
					}
					// Bán liên tục không nghỉ thì FOR SHARE nối nhau và lần đếm chờ đến khi hết khách.
					time.Sleep(time.Duration(5+i%7) * time.Millisecond)
				}
			})
		}
		stopped := func(err error, code string) (bool, error) {
			if isCode(err, code) {
				rejected.Add(1)
				return false, nil
			}
			return true, err
		}
		for range 6 {
			loop(40, func(i int) (bool, error) {
				payment, total := cash(), &cashIn
				if i%4 == 3 {
					payment, total = transfer(), &demo
				}
				if _, err := f.sell(payment); err != nil {
					return stopped(err, apierr.CodeShiftRequired)
				}
				total.Add(price)
				return true, nil
			})
		}
		for range 2 {
			loop(15, func(i int) (bool, error) {
				o, err := f.sell(nil)
				if err != nil {
					return stopped(err, apierr.CodeShiftRequired)
				}
				// Còn đơn này thì chưa đếm được, nên thu và hủy luôn phải thành công.
				if i%2 == 0 {
					cancels.Add(1)
					return true, second(f.orders.Cancel(f.ctx, uuid.New(), o.ID, "Khách đổi ý"))
				}
				if _, err := f.orders.Pay(f.ctx, uuid.New(), o.ID, *cash()); err != nil {
					return false, err
				}
				cashIn.Add(price)
				return true, nil
			})
		}
		for range 3 {
			loop(40, func(i int) (bool, error) {
				in, sign := MovementInput{Kind: KindIn, Amount: int64(1000 + i), Reason: "Thêm tiền lẻ"}, int64(1)
				if i%2 == 1 {
					in.Kind, sign = KindOut, -1
				}
				if _, err := f.AddMovement(f.ctx, uuid.New(), id, in); err != nil {
					return stopped(err, apierr.CodeInvalidState)
				}
				movements.Add(1)
				moved.Add(sign * in.Amount)
				return true, nil
			})
		}
		for range 2 {
			counting.Go(func() {
				time.Sleep(time.Duration(round*25) * time.Millisecond)
				for {
					s, err := f.Count(f.manager, uuid.New(), id, 0)
					if isCode(err, apierr.CodeShiftHasPendingOrders) {
						pendingBlocks.Add(1)
						time.Sleep(time.Millisecond)
						continue
					}
					if err == nil {
						_, err = f.Close(f.manager, uuid.New(), id, CloseInput{CountID: s.Counts[len(s.Counts)-1].ID, Note: "Thử tải"})
					}
					if err != nil && !isCode(err, apierr.CodeInvalidState) {
						t.Error(err)
					}
					return
				}
			})
		}
		work.Wait()
		counting.Wait()

		page := must[Page](t)(f.List(f.ctx, Filter{}))
		s := page.Shifts[0]
		if s.Status == StatusCounting { // Hai máy đếm xen nhau nên chưa máy nào chốt được.
			f.finishCounted(t)
			s = must[Page](t)(f.List(f.ctx, Filter{})).Shifts[0]
		}
		want := Result{CashSales: cashIn.Load(), TransferDemo: demo.Load(), ExpectedCash: 500000 + cashIn.Load() + moved.Load()}
		want.Difference = -want.ExpectedCash
		if s.ID != id || s.Status != StatusClosed || *s.Result != want {
			t.Fatalf("lần %d: ca %s có %+v, cần %+v", round, s.Status, *s.Result, want)
		}
		sales.Add(cashIn.Load() / price)
		transfers.Add(demo.Load() / price)
	}
	var pending int
	f.scan(t, &pending, "SELECT count(*) FROM orders WHERE status = 'PENDING_PAYMENT'")
	if pending != 0 {
		t.Errorf("còn %d đơn chờ sau khi chốt", pending)
	}
	if rejected.Load() == 0 {
		t.Error("không việc nào đến sau khi đếm: test không còn thử được tranh chấp")
	}
	t.Logf("%d ca: %d đơn tiền mặt, %d chuyển khoản, %d hủy, %d thu chi; %d việc bị từ chối vì đã đếm, %d lần đếm bị chặn vì còn đơn chờ",
		rounds, sales.Load(), transfers.Load(), cancels.Load(), movements.Load(), rejected.Load(), pendingBlocks.Load())
}

// Kết quả cũ nằm trong idempotency_keys và được đọc lại qua JSON, nên không được mất gì.
func TestShiftSurvivesJSON(t *testing.T) {
	t.Parallel()
	at := time.Date(2026, 12, 27, 1, 2, 3, 4000, time.UTC)
	staff := StaffRef{uuid.New(), "Lan"}
	in := Shift{
		ID: uuid.New(), Status: StatusClosed, OpenedBy: staff, OpenedAt: at, OpeningCash: 1,
		Movements: []Movement{{uuid.New(), KindIn, 1, "x", staff, at}}, Counts: []Count{{uuid.New(), 1, staff, at}},
		ClosedBy: &staff, ClosedAt: &at, Note: "x", Result: &Result{1, 2, 3, 4},
	}
	var out Shift
	if err := json.Unmarshal(must[[]byte](t)(json.Marshal(in)), &out); err != nil {
		t.Fatal(err)
	}
	equal(t, "ca", out, in)
}
