package menu

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"reflect"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/text/unicode/norm"

	"github.com/lehieu2003/coffee-pos/server/internal/apierr"
	"github.com/lehieu2003/coffee-pos/server/internal/auth"
	"github.com/lehieu2003/coffee-pos/server/internal/platform/dbtest"
)

// fixture là service trên một database riêng, cùng ctx của một quản lý và một barista.
type fixture struct {
	*Service
	manager, barista context.Context
	managerID        uuid.UUID
}

func newFixture(t *testing.T) fixture {
	t.Helper()
	f := fixture{Service: NewService(dbtest.New(t))}
	as := func(username, role string) (context.Context, uuid.UUID) {
		var id uuid.UUID
		err := f.pool.QueryRow(t.Context(),
			"INSERT INTO users (username, display_name, password_hash) VALUES ($1, $1, 'x') RETURNING id", username).Scan(&id)
		if err != nil {
			t.Fatal(err)
		}
		return auth.WithSession(t.Context(), auth.Session{Principal: auth.Principal{StaffID: id, Roles: []string{role}}}), id
	}
	f.manager, f.managerID = as("quanly", "manager")
	f.barista, _ = as("phache", "barista")
	return f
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

func exec(t *testing.T, conn interface {
	Exec(context.Context, string, ...any) (pgconn.CommandTag, error)
}, sql string, args ...any,
) {
	t.Helper()
	if _, err := conn.Exec(t.Context(), sql, args...); err != nil {
		t.Fatal(err)
	}
}

// wantError kiểm tra lỗi và trả về thông báo của nó.
func wantError(t *testing.T, err error, status int, code, field string) string {
	t.Helper()
	var e apierr.Error
	if !errors.As(err, &e) {
		t.Errorf("lỗi = %v, cần %s", err, code)
		return ""
	}
	if e.Status != status || e.Code != code || e.Field != field || e.Message == "" {
		t.Errorf("lỗi = %+v, cần %d %s field=%q", e, status, code, field)
	}
	return e.Message
}

func wantInvalid(t *testing.T, err error, field string) {
	t.Helper()
	wantError(t, err, http.StatusBadRequest, "invalid_request", field)
}

func wantDuplicate(t *testing.T, err error, field string) string {
	t.Helper()
	return wantError(t, err, http.StatusConflict, "duplicate_name", field)
}

func wantConflict(t *testing.T, err error) {
	t.Helper()
	wantError(t, err, http.StatusConflict, "version_conflict", "")
}

func wantNotFound(t *testing.T, err error) {
	t.Helper()
	wantError(t, err, http.StatusNotFound, "not_found", "")
}

func equal(t *testing.T, what string, got, want any) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Errorf("%s:\n có  %+v\n cần %+v", what, got, want)
	}
}

func item(name string, price int64, position int32) ItemInput {
	return ItemInput{Name: name, Price: price, Position: position, Active: true}
}

func withID(in ItemInput, id uuid.UUID) ItemInput {
	in.ID = &id
	return in
}

func (f fixture) category(t *testing.T, name string) Category {
	t.Helper()
	return must[Category](t)(f.CreateCategory(f.manager, CategoryInput{Name: name, Active: true}))
}

func (f fixture) group(t *testing.T, name string, modifiers ...ItemInput) ModifierGroup {
	t.Helper()
	return must[ModifierGroup](t)(f.CreateModifierGroup(f.manager,
		ModifierGroupInput{Name: name, MaxSelect: 1, Active: true, Modifiers: modifiers}))
}

func productInput(category uuid.UUID, name string, variants ...ItemInput) ProductInput {
	return ProductInput{CategoryID: category, Name: name, Active: true, Variants: variants}
}

func (f fixture) product(t *testing.T, in ProductInput) Product {
	t.Helper()
	return must[Product](t)(f.CreateProduct(f.manager, in))
}

// find trả về món trong menu của quản lý, kể cả mục ngừng dùng.
func (f fixture) find(t *testing.T, id uuid.UUID) Product {
	t.Helper()
	menu := must[Menu](t)(f.Menu(f.manager, true))
	i := slices.IndexFunc(menu.Products, func(p Product) bool { return p.ID == id })
	if i < 0 {
		t.Fatalf("menu không có món %s", id)
	}
	return menu.Products[i]
}

func (f fixture) findGroup(t *testing.T, id uuid.UUID) ModifierGroup {
	t.Helper()
	menu := must[Menu](t)(f.Menu(f.manager, true))
	i := slices.IndexFunc(menu.ModifierGroups, func(g ModifierGroup) bool { return g.ID == id })
	if i < 0 {
		t.Fatalf("menu không có nhóm %s", id)
	}
	return menu.ModifierGroups[i]
}

// begin mở transaction của test để giữ khóa, làm các lệnh của service phải chờ đúng chỗ.
func (f fixture) begin(t *testing.T) pgx.Tx {
	t.Helper()
	tx := must[pgx.Tx](t)(f.pool.Begin(t.Context()))
	t.Cleanup(func() { _ = tx.Rollback(context.Background()) })
	return tx
}

func commit(t *testing.T, tx pgx.Tx) {
	t.Helper()
	if err := tx.Commit(t.Context()); err != nil {
		t.Fatal(err)
	}
}

// waitBlocked chờ đến khi đúng n kết nối đang chờ khóa.
func (f fixture) waitBlocked(t *testing.T, n int) {
	t.Helper()
	deadline := time.Now().Add(20 * time.Second)
	for {
		var got int
		err := f.pool.QueryRow(t.Context(), `SELECT count(*) FROM pg_stat_activity
			WHERE datname = current_database() AND wait_event_type = 'Lock'`).Scan(&got)
		if err != nil {
			t.Fatal(err)
		}
		if got == n {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("có %d kết nối chờ khóa, cần %d", got, n)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

type result[T any] struct {
	value T
	err   error
}

func async[T any](fn func() (T, error)) <-chan result[T] {
	ch := make(chan result[T], 1)
	go func() {
		v, err := fn()
		ch <- result[T]{v, err}
	}()
	return ch
}

func TestCreateProductWithVariants(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	coffee := f.category(t, "Cà phê")
	in := productInput(coffee.ID, "Bạc xỉu", item("L", 45000, 2), item("M", 35000, 1))
	in.Description, in.Position = "Nhiều sữa", 7
	inactive := item("S", 25000, 0)
	inactive.Active = false
	in.Variants = append(in.Variants, inactive)

	created := f.product(t, in)
	if len(created.Variants) != 3 {
		t.Fatalf("size = %+v", created.Variants)
	}
	equal(t, "món", created, Product{
		ID: created.ID, CategoryID: coffee.ID, Name: "Bạc xỉu", Description: "Nhiều sữa", Position: 7, Active: true, Version: 1,
		Variants: []Item{
			{created.Variants[0].ID, "S", 25000, 0, false},
			{created.Variants[1].ID, "M", 35000, 1, true},
			{created.Variants[2].ID, "L", 45000, 2, true},
		},
		ModifierGroupIDs: []uuid.UUID{},
	})
	equal(t, "đọc lại", f.find(t, created.ID), created)
}

func TestProductNeedsActiveVariant(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	coffee := f.category(t, "Cà phê")
	off := item("M", 35000, 0)
	off.Active = false
	_, err := f.CreateProduct(f.manager, productInput(coffee.ID, "Bạc xỉu", off))
	wantInvalid(t, err, "variants")

	p := f.product(t, productInput(coffee.ID, "Bạc xỉu", item("M", 35000, 0)))
	_, err = f.UpdateProduct(f.manager, p.ID, 1, productInput(coffee.ID, "Bạc xỉu", withID(off, p.Variants[0].ID)))
	wantInvalid(t, err, "variants")
	equal(t, "món không đổi", f.find(t, p.ID), p)
}

func TestProductReferencesMustExist(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	coffee := f.category(t, "Cà phê")
	p := f.product(t, productInput(coffee.ID, "Bạc xỉu", item("M", 35000, 0)))
	group := f.group(t, "Đường", item("50%", 0, 0))

	noCategory := productInput(uuid.New(), "Trà", item("M", 1, 0))
	noGroup := productInput(coffee.ID, "Trà", item("M", 1, 0))
	noGroup.ModifierGroupIDs = []uuid.UUID{group.ID, uuid.New()}
	sameGroup := productInput(coffee.ID, "Trà", item("M", 1, 0))
	sameGroup.ModifierGroupIDs = []uuid.UUID{group.ID, group.ID}
	for field, inputs := range map[string][]ProductInput{"category_id": {noCategory}, "modifier_group_ids": {noGroup, sameGroup}} {
		for _, in := range inputs {
			_, err := f.CreateProduct(f.manager, in)
			wantInvalid(t, err, field)
			_, err = f.UpdateProduct(f.manager, p.ID, 1, in)
			wantInvalid(t, err, field)
		}
	}
	menu := must[Menu](t)(f.Menu(f.manager, true))
	equal(t, "món", menu.Products, []Product{p})
}

func TestUpdateProductVersionConflict(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	coffee := f.category(t, "Cà phê")
	p := f.product(t, productInput(coffee.ID, "Bạc xỉu", item("M", 35000, 0)))

	first := must[Product](t)(f.UpdateProduct(f.manager, p.ID, 1, productInput(coffee.ID, "Bạc xỉu đá", item("M", 36000, 0))))
	if first.Version != 2 {
		t.Errorf("version = %d, cần 2", first.Version)
	}
	_, err := f.UpdateProduct(f.manager, p.ID, 1, productInput(coffee.ID, "Bạc xỉu nóng", item("M", 37000, 0)))
	wantConflict(t, err)
	// Người sửa bản cũ phải tải lại trước, kể cả khi nội dung gửi lên còn lỗi khác.
	_, err = f.UpdateProduct(f.manager, p.ID, 1, productInput(uuid.New(), "Bạc xỉu nóng"))
	wantConflict(t, err)
	_, err = f.UpdateProduct(f.manager, p.ID, 3, productInput(coffee.ID, "Bạc xỉu nóng", item("M", 37000, 0)))
	wantConflict(t, err)
	equal(t, "dữ liệu của lần đầu", f.find(t, p.ID), first)
}

func TestUpdateMissing(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	_, err := f.UpdateProduct(f.manager, uuid.New(), 1, productInput(uuid.New(), "Trà"))
	wantNotFound(t, err)
	_, err = f.UpdateCategory(f.manager, uuid.New(), 1, CategoryInput{Name: "Trà"})
	wantNotFound(t, err)
	_, err = f.UpdateModifierGroup(f.manager, uuid.New(), 1, ModifierGroupInput{Name: "Đá", MinSelect: 2, MaxSelect: 1})
	wantNotFound(t, err)
	_, err = f.SetProductAvailability(f.manager, uuid.New(), true)
	wantNotFound(t, err)
	_, err = f.SetModifierAvailability(f.manager, uuid.New(), true)
	wantNotFound(t, err)
}

func TestRemovedVariantIsDeactivated(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	coffee := f.category(t, "Cà phê")
	p := f.product(t, productInput(coffee.ID, "Bạc xỉu", item("M", 35000, 0), item("L", 45000, 1)))
	got := must[Product](t)(f.UpdateProduct(f.manager, p.ID, 1,
		productInput(coffee.ID, "Bạc xỉu", withID(item("M", 35000, 0), p.Variants[0].ID))))
	want := slices.Clone(p.Variants)
	want[1].Active = false
	equal(t, "size", got.Variants, want)
	equal(t, "đọc lại", f.find(t, p.ID), got)
}

func TestRemovedModifierIsDeactivated(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	g := f.group(t, "Đường", item("0%", 0, 0), item("50%", 0, 1))
	got := must[ModifierGroup](t)(f.UpdateModifierGroup(f.manager, g.ID, 1, ModifierGroupInput{
		Name: "Mức đường", MinSelect: 1, MaxSelect: 1, Active: true,
		Modifiers: []ItemInput{withID(item("0%", 1000, 0), g.Modifiers[0].ID)},
	}))
	want := ModifierGroup{
		ID: g.ID, Name: "Mức đường", MinSelect: 1, MaxSelect: 1, Active: true, Version: 2,
		Modifiers: []Modifier{
			{Item: Item{g.Modifiers[0].ID, "0%", 1000, 0, true}},
			{Item: Item{g.Modifiers[1].ID, "50%", 0, 1, false}},
		},
	}
	equal(t, "nhóm", got, want)
	equal(t, "đọc lại", f.findGroup(t, g.ID), want)
	_, err := f.UpdateModifierGroup(f.manager, g.ID, 1, ModifierGroupInput{Name: "Khác", Active: true})
	wantConflict(t, err)
}

func TestVariantOfOtherProductRejected(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	coffee := f.category(t, "Cà phê")
	a := f.product(t, productInput(coffee.ID, "A", item("M", 1000, 0)))
	b := f.product(t, productInput(coffee.ID, "B", item("M", 2000, 0)))
	for _, id := range []uuid.UUID{b.Variants[0].ID, uuid.New()} {
		_, err := f.UpdateProduct(f.manager, a.ID, 1, productInput(coffee.ID, "A", withID(item("M", 3000, 0), id)))
		wantInvalid(t, err, "variants[0].id")
	}
	// Một size gửi hai lần: không rõ lấy dòng nào.
	id := a.Variants[0].ID
	_, err := f.UpdateProduct(f.manager, a.ID, 1,
		productInput(coffee.ID, "A", withID(item("M", 1, 0), id), withID(item("L", 2, 0), id)))
	wantInvalid(t, err, "variants[1].id")
	equal(t, "A", f.find(t, a.ID), a)
	equal(t, "B", f.find(t, b.ID), b)

	g, other := f.group(t, "Đường", item("50%", 0, 0)), f.group(t, "Đá", item("50%", 0, 0))
	_, err = f.UpdateModifierGroup(f.manager, g.ID, 1, ModifierGroupInput{
		Name: "Đường", Active: true, Modifiers: []ItemInput{withID(item("50%", 0, 0), other.Modifiers[0].ID)},
	})
	wantInvalid(t, err, "modifiers[0].id")
	equal(t, "nhóm kia", f.findGroup(t, other.ID), other)
}

func TestDuplicateChildNames(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	coffee := f.category(t, "Cà phê")
	same := []ItemInput{item("Cỡ lớn", 1, 0), item(norm.NFD.String("cỡ  LỚN"), 2, 1)}
	_, err := f.CreateProduct(f.manager, productInput(coffee.ID, "A", same...))
	wantDuplicate(t, err, "variants[1].name")
	_, err = f.CreateModifierGroup(f.manager, ModifierGroupInput{Name: "G", Active: true, Modifiers: same})
	wantDuplicate(t, err, "modifiers[1].name")

	p := f.product(t, productInput(coffee.ID, "A", item("M", 1, 0)))
	_, err = f.UpdateProduct(f.manager, p.ID, 1, productInput(coffee.ID, "A", withID(item("M", 1, 0), p.Variants[0].ID), item("m", 2, 0)))
	wantDuplicate(t, err, "variants[1].name")
	g := f.group(t, "G", item("M", 1, 0))
	_, err = f.UpdateModifierGroup(f.manager, g.ID, 1, ModifierGroupInput{Name: "G", Active: true, Modifiers: same})
	wantDuplicate(t, err, "modifiers[1].name")
}

func TestSwapChildNames(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	coffee := f.category(t, "Cà phê")
	p := f.product(t, productInput(coffee.ID, "A", item("M", 1, 0), item("L", 2, 1)))
	m, l := p.Variants[0].ID, p.Variants[1].ID
	got := must[Product](t)(f.UpdateProduct(f.manager, p.ID, 1,
		productInput(coffee.ID, "A", withID(item("L", 1, 0), m), withID(item("M", 2, 1), l))))
	equal(t, "size", got.Variants, []Item{{m, "L", 1, 0, true}, {l, "M", 2, 1, true}})

	// Tên vừa được nhường thì size mới dùng được, và là một dòng mới.
	got = must[Product](t)(f.UpdateProduct(f.manager, p.ID, 2,
		productInput(coffee.ID, "A", item("L", 3, 0), withID(item("XL", 1, 1), m), withID(item("M", 2, 2), l))))
	if id := got.Variants[0].ID; id == m || id == l || got.Variants[1].ID != m {
		t.Errorf("size = %+v", got.Variants)
	}

	g := f.group(t, "G", item("M", 1, 0), item("L", 2, 1))
	m, l = g.Modifiers[0].ID, g.Modifiers[1].ID
	group := must[ModifierGroup](t)(f.UpdateModifierGroup(f.manager, g.ID, 1, ModifierGroupInput{
		Name: "G", Active: true, Modifiers: []ItemInput{withID(item("L", 1, 0), m), withID(item("M", 2, 1), l)},
	}))
	equal(t, "tùy chọn", group.Modifiers, []Modifier{{Item: Item{m, "L", 1, 0, true}}, {Item: Item{l, "M", 2, 1, true}}})
}

func TestInactiveChildReused(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	coffee := f.category(t, "Cà phê")
	p := f.product(t, productInput(coffee.ID, "A", item("M", 1, 0), item("L", 2, 1)))
	m, l := p.Variants[0].ID, p.Variants[1].ID

	// L bị bỏ rồi được thêm lại ở lần sau.
	must[Product](t)(f.UpdateProduct(f.manager, p.ID, 1, productInput(coffee.ID, "A", withID(item("M", 1, 0), m))))
	got := must[Product](t)(f.UpdateProduct(f.manager, p.ID, 2, productInput(coffee.ID, "A", withID(item("M", 1, 0), m), item("l", 9, 5))))
	equal(t, "thêm lại", got.Variants, []Item{{m, "M", 1, 0, true}, {l, "l", 9, 5, true}})
	// L bị bỏ và được thêm lại trong cùng một yêu cầu.
	got = must[Product](t)(f.UpdateProduct(f.manager, p.ID, 3, productInput(coffee.ID, "A", item("L", 7, 1), withID(item("M", 1, 0), m))))
	equal(t, "bỏ và thêm lại", got.Variants, []Item{{m, "M", 1, 0, true}, {l, "L", 7, 1, true}})

	// Đổi tên một size sang tên của size không được gửi.
	for _, version := range []int64{4, 5} {
		_, err := f.UpdateProduct(f.manager, p.ID, version, productInput(coffee.ID, "A", withID(item("L", 1, 0), m)))
		if message := wantDuplicate(t, err, "variants[0].name"); !strings.Contains(message, "ngừng dùng") {
			t.Errorf("thông báo = %q", message)
		}
		if version == 4 { // lần sau L đã ngừng dùng từ trước
			must[Product](t)(f.UpdateProduct(f.manager, p.ID, 4, productInput(coffee.ID, "A", withID(item("M", 1, 0), m))))
		}
	}

	g := f.group(t, "G", item("M", 1, 0), item("L", 2, 1))
	m, l = g.Modifiers[0].ID, g.Modifiers[1].ID
	must[Modifier](t)(f.SetModifierAvailability(f.manager, l, true))
	groupInput := func(items ...ItemInput) ModifierGroupInput {
		return ModifierGroupInput{Name: "G", Active: true, Modifiers: items}
	}
	must[ModifierGroup](t)(f.UpdateModifierGroup(f.manager, g.ID, 1, groupInput(withID(item("M", 1, 0), m))))
	_, err := f.UpdateModifierGroup(f.manager, g.ID, 2, groupInput(withID(item("L", 1, 0), m)))
	wantDuplicate(t, err, "modifiers[0].name")
	group := must[ModifierGroup](t)(f.UpdateModifierGroup(f.manager, g.ID, 2, groupInput(withID(item("M", 1, 0), m), item("L", 9, 1))))
	// PUT không đổi sold_out, kể cả với dòng được dùng lại.
	equal(t, "tùy chọn", group.Modifiers, []Modifier{{Item: Item{m, "M", 1, 0, true}}, {Item{l, "L", 9, 1, true}, true}})
}

func TestDuplicateNames(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	coffee, tea := f.category(t, "Cà phê"), f.category(t, "Trà")
	f.product(t, productInput(coffee.ID, "Bạc xỉu", item("M", 1, 0)))
	black := f.product(t, productInput(coffee.ID, "Đen đá", item("M", 1, 0)))
	f.group(t, "Đường")
	ice := f.group(t, "Đá")
	// Cùng tên ở danh mục khác thì được, nhưng không chuyển sang được.
	other := f.product(t, productInput(tea.ID, "Bạc xỉu", item("M", 1, 0)))

	check := func(inactive bool) {
		t.Helper()
		same := func(name string) string { return norm.NFD.String(strings.ToUpper(name)) }
		calls := map[string]func() error{
			"thêm danh mục": func() error {
				_, err := f.CreateCategory(f.manager, CategoryInput{Name: same("Cà  phê")})
				return err
			},
			"sửa danh mục": func() error {
				_, err := f.UpdateCategory(f.manager, tea.ID, 1, CategoryInput{Name: same("Cà phê")})
				return err
			},
			"thêm món": func() error {
				_, err := f.CreateProduct(f.manager, productInput(coffee.ID, same("Bạc xỉu"), item("M", 1, 0)))
				return err
			},
			"sửa món": func() error {
				_, err := f.UpdateProduct(f.manager, black.ID, 1, productInput(coffee.ID, same("Bạc xỉu"), item("M", 1, 0)))
				return err
			},
			"chuyển danh mục": func() error {
				_, err := f.UpdateProduct(f.manager, other.ID, 1, productInput(coffee.ID, "Bạc xỉu", item("M", 1, 0)))
				return err
			},
			"thêm nhóm": func() error {
				_, err := f.CreateModifierGroup(f.manager, ModifierGroupInput{Name: same("Đường")})
				return err
			},
			"sửa nhóm": func() error {
				_, err := f.UpdateModifierGroup(f.manager, ice.ID, 1, ModifierGroupInput{Name: same("Đường")})
				return err
			},
		}
		for name, call := range calls {
			if message := wantDuplicate(t, call(), "name"); strings.Contains(message, "ngừng dùng") != inactive {
				t.Errorf("%s: thông báo = %q", name, message)
			}
		}
	}
	check(false)
	exec(t, f.pool, "UPDATE categories SET active = false WHERE id = $1", coffee.ID)
	exec(t, f.pool, "UPDATE products SET active = false WHERE name = 'Bạc xỉu' AND category_id = $1", coffee.ID)
	exec(t, f.pool, "UPDATE modifier_groups SET active = false WHERE name = 'Đường'")
	check(true)
}

// Khi dòng cũ có name_key khác cách tính hiện tại, ràng buộc của database vẫn bắt được và không thành lỗi 500.
func TestChildConstraintErrorsHaveCodes(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	coffee := f.category(t, "Cà phê")
	p := f.product(t, productInput(coffee.ID, "A", item("M", 1, 0)))
	g := f.group(t, "G", item("M", 1, 0))
	exec(t, f.pool, "UPDATE product_variants SET name_key = 'l'")
	exec(t, f.pool, "UPDATE modifiers SET name_key = 'l'")
	_, err := f.UpdateProduct(f.manager, p.ID, 1, productInput(coffee.ID, "A", item("L", 1, 0)))
	wantDuplicate(t, err, "variants")
	_, err = f.UpdateModifierGroup(f.manager, g.ID, 1, ModifierGroupInput{Name: "G", Modifiers: []ItemInput{item("L", 1, 0)}})
	wantDuplicate(t, err, "modifiers")
}

func TestModifierGroupOrderKept(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	coffee := f.category(t, "Cà phê")
	a, b, c := f.group(t, "A").ID, f.group(t, "B").ID, f.group(t, "C").ID
	in := productInput(coffee.ID, "Bạc xỉu", item("M", 1, 0))
	in.ModifierGroupIDs = []uuid.UUID{c, a, b}
	p := f.product(t, in)
	equal(t, "khi thêm", p.ModifierGroupIDs, []uuid.UUID{c, a, b})
	for i, order := range [][]uuid.UUID{{b, c, a}, {a, b}, {}} {
		in.ModifierGroupIDs = order
		got := must[Product](t)(f.UpdateProduct(f.manager, p.ID, int64(i+1), in))
		equal(t, "khi sửa", got.ModifierGroupIDs, order)
		equal(t, "đọc lại", f.find(t, p.ID).ModifierGroupIDs, order)
	}
}

func TestGroupNeedsEnoughModifiers(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	off := item("100%", 0, 0)
	off.Active = false
	g := f.group(t, "Đá", item("50%", 0, 0))
	tests := map[string]struct {
		in ModifierGroupInput
		ok bool
	}{
		"min lớn hơn max":                   {ModifierGroupInput{MinSelect: 2, MaxSelect: 1, Active: true, Modifiers: []ItemInput{item("a", 0, 0), item("b", 0, 0)}}, false},
		"min lớn hơn max, nhóm ngừng dùng":  {ModifierGroupInput{MinSelect: 2, MaxSelect: 1}, false},
		"thiếu tùy chọn đang dùng":          {ModifierGroupInput{MinSelect: 2, MaxSelect: 2, Active: true, Modifiers: []ItemInput{item("a", 0, 0), off}}, false},
		"thiếu tùy chọn, nhóm ngừng dùng":   {ModifierGroupInput{MinSelect: 1, MaxSelect: 1}, true},
		"vừa đủ":                            {ModifierGroupInput{MinSelect: 1, MaxSelect: 5, Active: true, Modifiers: []ItemInput{item("a", 0, 0), off}}, true},
		"không bắt buộc, không có tùy chọn": {ModifierGroupInput{Active: true}, true},
	}
	version := int64(1)
	for name, tt := range tests {
		tt.in.Name = name
		_, createErr := f.CreateModifierGroup(f.manager, tt.in)
		tt.in.Name = "Đá"
		_, updateErr := f.UpdateModifierGroup(f.manager, g.ID, version, tt.in)
		for _, err := range []error{createErr, updateErr} {
			if tt.ok && err != nil {
				t.Errorf("%s: %v", name, err)
			} else if !tt.ok {
				wantInvalid(t, err, "min_select")
			}
		}
		if tt.ok {
			version++
		}
	}
}

func TestUpdateCategory(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	c := f.category(t, "Cà phê")
	equal(t, "vừa thêm", c, Category{c.ID, "Cà phê", 0, true, 1})
	// Đổi cách viết tên của chính nó không phải là trùng.
	got := must[Category](t)(f.UpdateCategory(f.manager, c.ID, 1, CategoryInput{Name: "CÀ PHÊ", Position: 3}))
	equal(t, "đã sửa", got, Category{c.ID, "CÀ PHÊ", 3, false, 2})
	_, err := f.UpdateCategory(f.manager, c.ID, 1, CategoryInput{Name: "Khác"})
	wantConflict(t, err)
	equal(t, "đọc lại", must[Menu](t)(f.Menu(f.manager, true)).Categories, []Category{got})
}

// hiddenMenu có đủ các kiểu mục ngừng dùng. Mục nào có tên bắt đầu bằng "ẩn" không được nằm trong menu mặc định.
func hiddenMenu(t *testing.T, f fixture) {
	t.Helper()
	coffee, closed := f.category(t, "Cà phê"), f.category(t, "ẩn danh mục")
	off := func(name string) ItemInput { return ItemInput{Name: name} }
	sugar := f.group(t, "Đường", item("50%", 0, 0), off("ẩn tùy chọn"))
	hidden := f.group(t, "ẩn nhóm", item("ẩn vì nhóm", 0, 0))
	in := productInput(coffee.ID, "Bạc xỉu", item("M", 1, 0), off("ẩn size"))
	in.ModifierGroupIDs = []uuid.UUID{hidden.ID, sugar.ID}
	f.product(t, in)
	stopped := productInput(coffee.ID, "ẩn món", item("ẩn vì món", 1, 0))
	stopped.Active = false
	f.product(t, stopped)
	f.product(t, productInput(closed.ID, "ẩn vì danh mục", item("ẩn size khác", 1, 0)))
	exec(t, f.pool, "UPDATE categories SET active = false WHERE id = $1", closed.ID)
	exec(t, f.pool, "UPDATE modifier_groups SET active = false WHERE id = $1", hidden.ID)
}

// checkReferences kiểm tra mọi ID được nhắc đến đều có trong cùng menu.
func checkReferences(t *testing.T, m Menu) {
	t.Helper()
	for _, p := range m.Products {
		if !slices.ContainsFunc(m.Categories, func(c Category) bool { return c.ID == p.CategoryID }) {
			t.Errorf("món %q có danh mục không nằm trong menu", p.Name)
		}
		for _, id := range p.ModifierGroupIDs {
			if !slices.ContainsFunc(m.ModifierGroups, func(g ModifierGroup) bool { return g.ID == id }) {
				t.Errorf("món %q có nhóm không nằm trong menu", p.Name)
			}
		}
	}
}

func TestMenuHidesInactive(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	hiddenMenu(t, f)
	for name, read := range map[string]func() (Menu, error){
		"quản lý, mặc định":              func() (Menu, error) { return f.Menu(f.manager, false) },
		"barista, mặc định":              func() (Menu, error) { return f.Menu(f.barista, false) },
		"barista, include_inactive":      func() (Menu, error) { return f.Menu(f.barista, true) },
		"không có người gọi, kể cả hỏng": func() (Menu, error) { return f.Menu(t.Context(), true) },
	} {
		menu := must[Menu](t)(read())
		data := string(must[[]byte](t)(json.Marshal(menu)))
		if strings.Contains(data, "ẩn") || len(menu.Categories) != 1 || len(menu.Products) != 1 || len(menu.ModifierGroups) != 1 {
			t.Errorf("%s: %s", name, data)
			continue
		}
		equal(t, name, menu.Products[0].ModifierGroupIDs, []uuid.UUID{menu.ModifierGroups[0].ID})
		checkReferences(t, menu)
	}
	all := must[Menu](t)(f.Menu(f.manager, true))
	if len(all.Categories) != 2 || len(all.Products) != 3 || len(all.ModifierGroups) != 2 ||
		strings.Count(string(must[[]byte](t)(json.Marshal(all))), "ẩn") != 9 {
		t.Errorf("menu đầy đủ: %+v", all)
	}
	checkReferences(t, all)
}

func TestMenuOrder(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	// Đúng thứ tự cần có: position trước, rồi tên theo bảng chữ cái tiếng Việt.
	names := []string{"z đầu", "ăn", "bánh", "Cà phê", "dừa", "Đá xay", "Trà"}
	position := func(name string) int32 {
		if name == "z đầu" {
			return 0
		}
		return 1
	}
	mixed := slices.Clone(names)
	slices.Reverse(mixed)
	var items []ItemInput
	for _, name := range mixed {
		must[Category](t)(f.CreateCategory(f.manager, CategoryInput{Name: name, Position: position(name), Active: true}))
		items = append(items, item(name, 0, position(name)))
	}
	category := must[Menu](t)(f.Menu(f.manager, false)).Categories[0].ID
	for _, name := range mixed {
		in := productInput(category, name, items...)
		in.Position = position(name)
		f.product(t, in)
		f.group(t, name, items...)
	}

	menu := must[Menu](t)(f.Menu(f.manager, false))
	got := map[string][]string{}
	for _, c := range menu.Categories {
		got["danh mục"] = append(got["danh mục"], c.Name)
	}
	for _, p := range menu.Products {
		got["món"] = append(got["món"], p.Name)
	}
	for _, v := range menu.Products[0].Variants {
		got["size"] = append(got["size"], v.Name)
	}
	for _, m := range menu.ModifierGroups[0].Modifiers {
		got["tùy chọn"] = append(got["tùy chọn"], m.Name)
	}
	for _, what := range []string{"danh mục", "món", "size", "tùy chọn"} {
		equal(t, what, got[what], names)
	}
	var groups []string
	for _, g := range menu.ModifierGroups {
		groups = append(groups, g.Name)
	}
	equal(t, "nhóm chỉ xếp theo tên", groups, append(slices.Clone(names[1:]), names[0]))
}

func TestProductAvailability(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	hiddenMenu(t, f)
	menu := must[Menu](t)(f.Menu(f.manager, true))
	for _, full := range menu.Products {
		visible := full.Name == "Bạc xỉu"
		got, err := f.SetProductAvailability(f.barista, full.ID, true)
		if !visible {
			wantNotFound(t, err)
			if f.find(t, full.ID).SoldOut {
				t.Errorf("%s: vẫn bị đổi", full.Name)
			}
		} else {
			// Phản hồi giống món trong menu mặc định, kể cả version.
			must[Product](t)(got, err)
			equal(t, "barista", got, must[Menu](t)(f.Menu(f.barista, false)).Products[0])
			if !got.SoldOut || got.Version != 1 || len(got.Variants) != 1 {
				t.Errorf("món = %+v", got)
			}
		}
		full.SoldOut = true
		equal(t, "quản lý", must[Product](t)(f.SetProductAvailability(f.manager, full.ID, true)), full)
	}

	// PUT giữ sold_out, và form mở trước khi barista tắt món vẫn lưu được.
	p := menu.Products[slices.IndexFunc(menu.Products, func(p Product) bool { return p.Name == "Bạc xỉu" })]
	saved := must[Product](t)(f.UpdateProduct(f.manager, p.ID, p.Version, productInput(p.CategoryID, p.Name, item("M", 2, 0))))
	if !saved.SoldOut {
		t.Error("PUT đổi sold_out")
	}
	if must[Product](t)(f.SetProductAvailability(f.barista, p.ID, false)).SoldOut || f.find(t, p.ID).SoldOut {
		t.Error("không bật lại được món")
	}
}

func TestModifierAvailability(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	hiddenMenu(t, f)
	for _, g := range must[Menu](t)(f.Menu(f.manager, true)).ModifierGroups {
		for i, m := range g.Modifiers {
			got, err := f.SetModifierAvailability(f.barista, m.ID, true)
			want := m
			want.SoldOut = true
			if m.Name == "50%" {
				equal(t, "barista", must[Modifier](t)(got, err), want)
			} else {
				wantNotFound(t, err)
				if f.findGroup(t, g.ID).Modifiers[i].SoldOut {
					t.Errorf("%s: vẫn bị đổi", m.Name)
				}
			}
			equal(t, "quản lý", must[Modifier](t)(f.SetModifierAvailability(f.manager, m.ID, true)), want)
			after := f.findGroup(t, g.ID)
			equal(t, "đọc lại", after.Modifiers[i], want)
			if after.Version != g.Version {
				t.Error("sold_out làm đổi version của nhóm")
			}
		}
	}
}

func TestChangesAudited(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	coffee := f.category(t, "Cà phê")
	p := f.product(t, productInput(coffee.ID, "Bạc xỉu", item("M", 35000, 0)))
	must[Product](t)(f.UpdateProduct(f.manager, p.ID, 1, productInput(coffee.ID, "Bạc xỉu", withID(item("M", 39000, 0), p.Variants[0].ID))))
	must[Product](t)(f.SetProductAvailability(f.manager, p.ID, true))
	must[Product](t)(f.SetProductAvailability(f.manager, p.ID, true)) // không đổi gì
	g := f.group(t, "Topping", item("Trân châu", 5000, 0))
	must[ModifierGroup](t)(f.UpdateModifierGroup(f.manager, g.ID, 1, ModifierGroupInput{
		Name: "Topping", Active: true, Modifiers: []ItemInput{withID(item("Trân châu", 7000, 0), g.Modifiers[0].ID)},
	}))
	must[Modifier](t)(f.SetModifierAvailability(f.manager, g.Modifiers[0].ID, true))
	must[Modifier](t)(f.SetModifierAvailability(f.manager, g.Modifiers[0].ID, true)) // không đổi gì
	must[Category](t)(f.UpdateCategory(f.manager, coffee.ID, 1, CategoryInput{Name: "Cafe"}))
	// Yêu cầu thất bại không để lại nhật ký.
	_, err := f.UpdateCategory(f.manager, coffee.ID, 1, CategoryInput{Name: "Khác"})
	wantConflict(t, err)

	rows, err := f.pool.Query(t.Context(), `SELECT action || ' ' || entity_type || ' ' ||
			coalesce(before #>> '{variants,0,price}', before #>> '{modifiers,0,price}', before ->> 'sold_out', before ->> 'name', '-') || ' ' ||
			coalesce(after #>> '{variants,0,price}', after #>> '{modifiers,0,price}', after ->> 'sold_out', after ->> 'name', '-')
		FROM audit_logs WHERE actor_id = $1 ORDER BY created_at, id`, f.managerID)
	if err != nil {
		t.Fatal(err)
	}
	equal(t, "nhật ký", must[[]string](t)(pgx.CollectRows(rows, pgx.RowTo[string])), []string{
		"category.create category - Cà phê",
		"product.create product - 35000",
		"product.update product 35000 39000",
		"product.availability product false true",
		"modifier_group.create modifier_group - 5000",
		"modifier_group.update modifier_group 5000 7000",
		"modifier.availability modifier false true",
		"category.update category Cà phê Cafe",
	})
}

// Hai PUT cùng version cùng chờ một khóa: đúng một cái được lưu, và dữ liệu là của riêng cái đó.
func TestConcurrentUpdates(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	coffee, tea := f.category(t, "Cà phê"), f.category(t, "Trà")
	a, b := f.group(t, "A", item("x", 0, 0)), f.group(t, "B")
	base := productInput(coffee.ID, "Bạc xỉu", item("M", 1, 0))
	p := f.product(t, base)

	inputs := []ProductInput{
		productInput(coffee.ID, "Một", withID(item("M1", 100, 0), p.Variants[0].ID), item("L1", 101, 1)),
		productInput(tea.ID, "Hai", withID(item("M2", 200, 0), p.Variants[0].ID), item("L2", 201, 1)),
	}
	inputs[0].ModifierGroupIDs, inputs[1].ModifierGroupIDs = []uuid.UUID{a.ID, b.ID}, []uuid.UUID{b.ID, a.ID}
	product := race(t, f, "SELECT 1 FROM products WHERE id = $1 FOR UPDATE", p.ID, func(i int) (Product, error) {
		return f.UpdateProduct(f.manager, p.ID, 1, inputs[i])
	})
	won := inputs[0]
	if product.Name == "Hai" {
		won = inputs[1]
	}
	stored := f.find(t, p.ID)
	equal(t, "món đã lưu", stored, product)
	if stored.Version != 2 || stored.CategoryID != won.CategoryID || !slices.Equal(stored.ModifierGroupIDs, won.ModifierGroupIDs) ||
		len(stored.Variants) != 2 || stored.Variants[0].Name != won.Variants[0].Name || stored.Variants[1].Price != won.Variants[1].Price {
		t.Errorf("dữ liệu bị trộn: %+v", stored)
	}

	group := race(t, f, "SELECT 1 FROM modifier_groups WHERE id = $1 FOR UPDATE", a.ID, func(i int) (ModifierGroup, error) {
		return f.UpdateModifierGroup(f.manager, a.ID, 1, ModifierGroupInput{
			Name: fmt.Sprint("nhóm ", i), Active: true, Modifiers: []ItemInput{item(fmt.Sprint("tùy chọn ", i), int64(i), 0)},
		})
	})
	equal(t, "nhóm đã lưu", f.findGroup(t, a.ID), group)
	if len(group.Modifiers) != 2 || group.Modifiers[0].Active == group.Modifiers[1].Active { // một dòng cũ ngừng dùng, một dòng mới
		t.Errorf("tùy chọn bị trộn: %+v", group.Modifiers)
	}

	race(t, f, "SELECT 1 FROM categories WHERE id = $1 FOR UPDATE", coffee.ID, func(i int) (Category, error) {
		return f.UpdateCategory(f.manager, coffee.ID, 1, CategoryInput{Name: fmt.Sprint("danh mục ", i)})
	})
}

// race giữ khóa bằng lock, chờ cả hai lần gọi update cùng bị chặn rồi mới thả. Trả về kết quả của lần thành công.
func race[T any](t *testing.T, f fixture, lock string, id uuid.UUID, update func(i int) (T, error)) T {
	t.Helper()
	tx := f.begin(t)
	exec(t, tx, lock, id)
	first := async(func() (T, error) { return update(0) })
	second := async(func() (T, error) { return update(1) })
	f.waitBlocked(t, 2)
	commit(t, tx)
	won, lost := <-first, <-second
	if won.err != nil {
		won, lost = lost, won
	}
	wantConflict(t, lost.err)
	return must[T](t)(won.value, won.err)
}

// Danh mục hoặc nhóm ngừng dùng trong lúc món đang được gắn vào.
func TestDeactivateWhileAttaching(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	coffee := f.category(t, "Cà phê")
	sugar, ice := f.group(t, "Đường"), f.group(t, "Đá")
	in := productInput(coffee.ID, "Bạc xỉu", item("M", 1, 0))
	in.ModifierGroupIDs = []uuid.UUID{ice.ID, sugar.ID}

	// Món đã ghi, đang dừng ở bước gắn nhóm Đường. Lúc đó nhóm Đá ngừng dùng.
	tx := f.begin(t)
	exec(t, tx, "SELECT 1 FROM modifier_groups WHERE id = $1 FOR UPDATE", sugar.ID)
	creating := async(func() (Product, error) { return f.CreateProduct(f.manager, in) })
	f.waitBlocked(t, 1)
	must[ModifierGroup](t)(f.UpdateModifierGroup(f.manager, ice.ID, 1, ModifierGroupInput{Name: "Đá"}))
	commit(t, tx)
	created := <-creating
	p := must[Product](t)(created.value, created.err)
	equal(t, "liên kết vẫn giữ", f.find(t, p.ID).ModifierGroupIDs, []uuid.UUID{ice.ID, sugar.ID})
	menu := must[Menu](t)(f.Menu(f.barista, false))
	checkReferences(t, menu)
	equal(t, "menu mặc định", menu.Products[0].ModifierGroupIDs, []uuid.UUID{sugar.ID})

	// Tương tự với danh mục.
	tx = f.begin(t)
	exec(t, tx, "SELECT 1 FROM modifier_groups WHERE id = $1 FOR UPDATE", sugar.ID)
	in.Name = "Đen đá"
	creating = async(func() (Product, error) { return f.CreateProduct(f.manager, in) })
	f.waitBlocked(t, 1)
	must[Category](t)(f.UpdateCategory(f.manager, coffee.ID, 1, CategoryInput{Name: "Cà phê"}))
	commit(t, tx)
	created = <-creating
	must[Product](t)(created.value, created.err)
	if menu = must[Menu](t)(f.Menu(f.barista, false)); len(menu.Categories)+len(menu.Products) != 0 {
		t.Errorf("menu mặc định còn mục của danh mục ngừng dùng: %+v", menu)
	}
	menu = must[Menu](t)(f.Menu(f.manager, true))
	checkReferences(t, menu)
	if len(menu.Products) != 2 {
		t.Errorf("món = %+v", menu.Products)
	}
}

// Menu thay đổi trong lúc getMenu đang đọc giữa chừng: phản hồi phải là menu ở một thời điểm.
func TestMenuIsOneSnapshot(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	coffee := f.category(t, "Cà phê")
	sugar := f.group(t, "Đường")
	in := productInput(coffee.ID, "Bạc xỉu", item("M", 1, 0))
	in.ModifierGroupIDs = []uuid.UUID{sugar.ID}
	f.product(t, in)
	before := must[Menu](t)(f.Menu(f.barista, false))

	for _, table := range []string{"products", "product_variants", "product_modifier_groups", "modifier_groups", "modifiers"} {
		tx := f.begin(t)
		exec(t, tx, "LOCK TABLE "+table+" IN ACCESS EXCLUSIVE MODE")
		reading := async(func() (Menu, error) { return f.Menu(f.barista, false) })
		f.waitBlocked(t, 1)
		exec(t, tx, "UPDATE categories SET active = NOT active")
		exec(t, tx, "UPDATE modifier_groups SET active = NOT active")
		exec(t, tx, "UPDATE product_variants SET price = price + 1")
		commit(t, tx)
		got := <-reading
		equal(t, table, must[Menu](t)(got.value, got.err), before)

		exec(t, f.pool, "UPDATE categories SET active = true")
		exec(t, f.pool, "UPDATE modifier_groups SET active = true")
		exec(t, f.pool, "UPDATE product_variants SET price = 1")
	}
}

// Mục ngừng dùng trong lúc barista đang chờ khóa thì barista không đổi được nữa.
func TestAvailabilityWhileDeactivating(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	coffee := f.category(t, "Cà phê")
	p := f.product(t, productInput(coffee.ID, "Bạc xỉu", item("M", 1, 0)))
	g := f.group(t, "Đường", item("50%", 0, 0))

	tx := f.begin(t)
	exec(t, tx, "UPDATE products SET active = false")
	exec(t, tx, "UPDATE modifier_groups SET active = false")
	product := async(func() (Product, error) { return f.SetProductAvailability(f.barista, p.ID, true) })
	modifier := async(func() (Modifier, error) { return f.SetModifierAvailability(f.barista, g.Modifiers[0].ID, true) })
	f.waitBlocked(t, 2)
	commit(t, tx)
	wantNotFound(t, (<-product).err)
	wantNotFound(t, (<-modifier).err)
	if f.find(t, p.ID).SoldOut || f.findGroup(t, g.ID).Modifiers[0].SoldOut {
		t.Error("mục ngừng dùng vẫn bị đổi")
	}
}

// Hai người cùng thêm một tên: người sau phải chờ, rồi nhận duplicate_name.
func TestConcurrentCreateSameName(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	tx := f.begin(t)
	exec(t, tx, "INSERT INTO categories (name, name_key, active) VALUES ('Trà', 'trà', false)")
	creating := async(func() (Category, error) {
		return f.CreateCategory(f.manager, CategoryInput{Name: "TRÀ", Active: true})
	})
	f.waitBlocked(t, 1)
	commit(t, tx)
	if message := wantDuplicate(t, (<-creating).err, "name"); !strings.Contains(message, "ngừng dùng") {
		t.Errorf("thông báo = %q", message)
	}
}

// Hai món đổi tên cho nhau cùng lúc có thể làm PostgreSQL hủy một transaction vì deadlock. Lệnh đó phải được chạy lại.
func TestDeadlockRetried(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	a, b := f.category(t, "A"), f.category(t, "B")

	tx := f.begin(t)
	exec(t, tx, "SET LOCAL deadlock_timeout = '1min'") // để PostgreSQL hủy lệnh của service, không hủy của test
	exec(t, tx, "UPDATE categories SET name = 'C', name_key = 'c' WHERE id = $1", b.ID)
	updating := async(func() (Category, error) { return f.UpdateCategory(f.manager, a.ID, 1, CategoryInput{Name: "B"}) })
	f.waitBlocked(t, 1)
	exec(t, tx, "SELECT 1 FROM categories WHERE id = $1 FOR UPDATE", a.ID)
	commit(t, tx)
	got := <-updating
	equal(t, "đã sửa", must[Category](t)(got.value, got.err), Category{a.ID, "B", 0, false, 2})
}

// queryCounter đếm câu lệnh gửi đến PostgreSQL.
type queryCounter struct{ n atomic.Int64 }

func (c *queryCounter) TraceQueryStart(ctx context.Context, _ *pgx.Conn, _ pgx.TraceQueryStartData) context.Context {
	c.n.Add(1)
	return ctx
}
func (c *queryCounter) TraceQueryEnd(context.Context, *pgx.Conn, pgx.TraceQueryEndData) {}

// fillMenu thêm n món; mỗi món có 3 size và 4 nhóm, mỗi nhóm có 10 tùy chọn.
func fillMenu(t *testing.T, f fixture, n int) {
	t.Helper()
	var categories, groups []uuid.UUID
	for i := range 10 {
		categories = append(categories, f.category(t, fmt.Sprint("Danh mục ", i)).ID)
		var items []ItemInput
		for j := range 10 {
			items = append(items, item(fmt.Sprint("Tùy chọn ", j), 5000, 0))
		}
		groups = append(groups, f.group(t, fmt.Sprint("Nhóm ", i), items...).ID)
	}
	for i := range n {
		in := productInput(categories[i%10], fmt.Sprint("Món ", i), item("S", 1, 0), item("M", 2, 1), item("L", 3, 2))
		for j := range 4 {
			in.ModifierGroupIDs = append(in.ModifierGroupIDs, groups[(i+j)%10])
		}
		f.product(t, in)
	}
}

func TestMenuQueryCountIsFixed(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	counter := &queryCounter{}
	cfg := f.pool.Config()
	cfg.ConnConfig.Tracer = counter
	traced := must[*pgxpool.Pool](t)(pgxpool.NewWithConfig(t.Context(), cfg))
	t.Cleanup(traced.Close)
	service := NewService(traced)

	read := func(products int) int64 {
		t.Helper()
		counter.n.Store(0)
		start := time.Now()
		menu := must[Menu](t)(service.Menu(f.manager, true))
		elapsed := time.Since(start)
		if len(menu.Products) != products {
			t.Fatalf("menu có %d món, cần %d", len(menu.Products), products)
		}
		t.Logf("%d món: %d câu lệnh, %v", products, counter.n.Load(), elapsed)
		if elapsed > 2*time.Second {
			t.Errorf("đọc %d món mất %v", products, elapsed)
		}
		return counter.n.Load()
	}
	empty := read(0)
	fillMenu(t, f, 300)
	if full := read(300); full != empty || full == 0 {
		t.Errorf("menu rỗng dùng %d câu lệnh, 300 món dùng %d", empty, full)
	}
	read(300) // lần hai, khi câu lệnh đã được chuẩn bị sẵn
}
