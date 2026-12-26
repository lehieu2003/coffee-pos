package backend

import (
	"errors"
	"testing"

	"github.com/lehieu2003/coffee-pos/api/client"
)

func newTestFake() *Fake {
	f := NewFake()
	f.Session.attach(func(fn func()) { fn() })
	return f
}

func TestFakeLoginAndExpiry(t *testing.T) {
	f := newTestFake()
	f.AddStaff("lan", "mat-khau-dai", "Lan", client.RoleBarista)
	if _, err := f.Login(t.Context(), "lan", "sai"); errorCode(err) != "invalid_credentials" {
		t.Errorf("err = %v", err)
	}
	s, err := f.Login(t.Context(), " LAN ", "mat-khau-dai")
	if err != nil || len(s.Permissions) != 2 {
		t.Fatalf("%v, %v", s, err)
	}
	f.Expire()
	if _, err := f.GetMenu(t.Context(), false); !errors.Is(err, ErrUnauthenticated) || !f.Session.NeedsLogin.Peek() {
		t.Errorf("err = %v", err)
	}
	if _, err := f.Login(t.Context(), "lan", "mat-khau-dai"); err != nil || f.Session.NeedsLogin.Peek() {
		t.Errorf("err = %v", err)
	}
	if _, err := f.GetMenu(t.Context(), false); err != nil {
		t.Error(err)
	}
}

func TestFakeFailAndHold(t *testing.T) {
	f := newTestFake()
	f.Fail("GetMeta", ErrOffline)
	if _, err := f.GetMeta(t.Context()); !errors.Is(err, ErrOffline) || f.Session.Online.Peek() {
		t.Errorf("err = %v", err)
	}
	f.Fail("GetMeta", nil)
	if _, err := f.GetMeta(t.Context()); err != nil || !f.Session.Online.Peek() {
		t.Errorf("err = %v", err)
	}

	release := f.Hold("ListStaff")
	done := make(chan error)
	go func() { _, err := f.ListStaff(t.Context()); done <- err }()
	for len(f.Calls("ListStaff")) == 0 {
		select {
		case err := <-done:
			t.Fatalf("trả lời khi đang giữ: %v", err)
		default:
		}
	}
	release()
	if err := <-done; err != nil {
		t.Error(err)
	}
	defer func() {
		if recover() == nil {
			t.Error("tên operation sai phải panic")
		}
	}()
	f.Fail("KhongCo", ErrOffline)
}

func TestFakeKeepsData(t *testing.T) {
	f, ctx := newTestFake(), t.Context()
	f.AddStaff("chu", "mat-khau-dai", "Chủ", client.RoleManager)
	lan, err := f.CreateStaff(ctx, client.StaffCreate{Username: "lan", DisplayName: "Lan", Roles: []client.Role{client.RoleCashier}})
	if err != nil || !lan.Active {
		t.Fatal(lan, err)
	}
	if _, err := f.CreateStaff(ctx, client.StaffCreate{Username: "LAN"}); errorCode(err) != "duplicate_name" {
		t.Errorf("err = %v", err)
	}
	off := false
	staff, _ := f.ListStaff(ctx)
	if len(staff) != 2 {
		t.Fatalf("có %d nhân viên", len(staff))
	}
	if _, err := f.UpdateStaff(ctx, staff[0].Id, client.StaffUpdate{Active: &off}); errorCode(err) != "last_manager" {
		t.Errorf("err = %v", err)
	}

	cat, _ := f.CreateCategory(ctx, client.CategoryCreate{Name: "Cà phê", Active: true})
	p, err := f.CreateProduct(ctx, client.ProductCreate{CategoryId: cat.Id, Name: "Bạc xỉu", Active: true, Variants: []client.VariantCreate{{Name: "M", Price: 35000, Active: true}}})
	if err != nil || p.Version != 1 || p.ModifierGroupIds == nil {
		t.Fatalf("%+v, %v", p, err)
	}
	keep := p.Variants[0].Id
	up := client.ProductUpdate{CategoryId: cat.Id, Name: "Bạc xỉu đá", Active: true, Version: 1, Variants: []client.VariantUpdate{{Id: &keep, Name: "M", Price: 36000, Active: true}}}
	p, err = f.UpdateProduct(ctx, p.Id, up)
	if err != nil || p.Version != 2 || p.Variants[0].Id != keep || p.Variants[0].Price != 36000 {
		t.Fatalf("%+v, %v", p, err)
	}
	if _, err := f.UpdateProduct(ctx, p.Id, up); errorCode(err) != "version_conflict" {
		t.Errorf("err = %v", err)
	}
	if p, err = f.SetProductAvailability(ctx, p.Id, true); err != nil || !p.SoldOut || p.Version != 2 {
		t.Errorf("%+v, %v", p, err)
	}
	g, err := f.CreateModifierGroup(ctx, client.ModifierGroupCreate{Name: "Đường", Active: true, Modifiers: []client.ModifierCreate{{Name: "50%", Active: true}}})
	if err != nil {
		t.Fatal(err)
	}
	if m, err := f.SetModifierAvailability(ctx, g.Modifiers[0].Id, true); err != nil || !m.SoldOut {
		t.Errorf("%+v, %v", m, err)
	}
	if g, err = f.UpdateModifierGroup(ctx, g.Id, client.ModifierGroupUpdate{Name: "Đường", Active: false, Version: 1}); err != nil || g.Modifiers[0].Active {
		t.Errorf("tùy chọn không gửi phải ngừng dùng: %+v, %v", g, err)
	}
	if m, _ := f.GetMenu(ctx, false); len(m.ModifierGroups) != 0 || len(m.Products) != 1 {
		t.Errorf("menu mặc định = %+v", m)
	}
	if m, _ := f.GetMenu(ctx, true); len(m.ModifierGroups) != 1 {
		t.Errorf("menu đầy đủ = %+v", m)
	}
}

func errorCode(err error) string {
	var e *Error
	if errors.As(err, &e) {
		return e.Code
	}
	return ""
}
