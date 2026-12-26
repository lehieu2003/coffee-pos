package menu

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/lehieu2003/coffee-pos/api/client"
	"github.com/lehieu2003/coffee-pos/desktop/internal/backend"
	"github.com/lehieu2003/coffee-pos/desktop/internal/screens/login"
	"github.com/lehieu2003/coffee-pos/desktop/internal/screens/shell"
	"github.com/lehieu2003/coffee-pos/desktop/internal/uitest"
)

const password = "mat-khau-dai" //nolint:gosec // Mật khẩu giả của test.

// id là ID cố định, không trùng với ID mà Fake tự cấp.
func id(n byte) client.ID { return client.ID{0: 1, 1: n} }

var (
	coffee, tea, seasonal    = id(1), id(2), id(3)
	bacXiu, denDa, traDao    = id(11), id(12), id(13)
	sugar, topping, ice      = id(21), id(22), id(23)
	pearl, jelly, oldTopping = id(31), id(32), id(33)
)

func sample() client.Menu {
	return client.Menu{
		Categories: []client.Category{
			{Id: coffee, Name: "Cà phê", Position: 0, Active: true, Version: 3},
			{Id: tea, Name: "Trà", Position: 1, Active: true, Version: 1},
			{Id: seasonal, Name: "Theo mùa", Position: 2, Active: false, Version: 1},
		},
		Products: []client.Product{
			{
				Id: bacXiu, CategoryId: coffee, Name: "Bạc xỉu", Description: "Nhiều sữa", Position: 3, Active: true, Version: 4,
				Variants: []client.Variant{
					{Id: id(41), Name: "M", Price: 35000, Position: 0, Active: true},
					{Id: id(42), Name: "L", Price: 45000, Position: 1, Active: true},
					{Id: id(43), Name: "XL", Price: 55000, Position: 2, Active: false},
				},
				ModifierGroupIds: []client.ID{ice, sugar},
			},
			{
				Id: denDa, CategoryId: coffee, Name: "Đen đá", Position: 4, Active: true, Version: 1,
				Variants:         []client.Variant{{Id: id(44), Name: "M", Price: 25000, Active: true}},
				ModifierGroupIds: []client.ID{},
			},
			{
				Id: traDao, CategoryId: seasonal, Name: "Trà đào", Position: 5, Active: true, Version: 1,
				Variants:         []client.Variant{{Id: id(45), Name: "M", Price: 40000, Active: true}},
				ModifierGroupIds: []client.ID{},
			},
		},
		ModifierGroups: []client.ModifierGroup{
			{Id: ice, Name: "Đá", MinSelect: 0, MaxSelect: 1, Active: false, Version: 1, Modifiers: []client.Modifier{}},
			{Id: sugar, Name: "Đường", MinSelect: 0, MaxSelect: 1, Active: true, Version: 1, Modifiers: []client.Modifier{
				{Id: id(34), Name: "Ít đường", Active: true},
			}},
			{Id: topping, Name: "Topping", MinSelect: 0, MaxSelect: 3, Active: true, Version: 2, Modifiers: []client.Modifier{
				{Id: pearl, Name: "Trân châu", Price: 5000, Position: 0, Active: true},
				{Id: jelly, Name: "Thạch", Price: 7000, Position: 1, Active: true},
				{Id: oldTopping, Name: "Kem cheese", Price: 9000, Position: 2, Active: false, SoldOut: true},
			}},
		},
	}
}

func fake(m client.Menu, roles ...client.Role) *backend.Fake {
	f := backend.NewFake()
	f.SetMenu(m)
	f.SignIn(f.AddStaff("lan", password, "Lan", roles...))
	return f
}

func app(f *backend.Fake) func() {
	return shell.View(f.Session, []shell.Screen{
		{ID: "menu", Title: "Menu", Permission: "menu.read", View: View(f, f.Session)},
	})
}

// open mở màn menu với dữ liệu mẫu trong khung app thật.
func open(t *testing.T, roles ...client.Role) (*backend.Fake, *ui.Tester) {
	t.Helper()
	f := fake(sample(), roles...)
	tt := uitest.New(t, app(f))
	uitest.WaitText(t, tt, "Bạc xỉu")
	waitCalls(t, tt, f, "GetMenu", 1)
	return f, tt
}

// click, enter và choose cuộn đến chỗ cần bấm trước, như người dùng phải làm với form dài.
func click(t *testing.T, tt *ui.Tester, name string) {
	t.Helper()
	show(tt, name)
	uitest.Click(t, tt, name)
}

func enter(t *testing.T, tt *ui.Tester, name, text string) {
	t.Helper()
	show(tt, name)
	uitest.Fill(t, tt, name, text)
}

func choose(t *testing.T, tt *ui.Tester, name, option string) {
	t.Helper()
	show(tt, name)
	uitest.Choose(t, tt, name, option)
}

func show(tt *ui.Tester, name string) {
	for _, a := range tt.AccessAll() {
		if b := a.UnclippedBounds; a.Name == name && a.Focusable && a.Bounds.H < b.H {
			tt.Scroll(ui.Point{X: b.X + b.W/2, Y: uitest.Height / 2}, 0, b.Y+b.H/2-uitest.Height/2)
			tt.Advance(time.Second)
			return
		}
	}
}

func missing(t *testing.T, tt *ui.Tester, texts ...string) {
	t.Helper()
	for _, text := range texts {
		if tt.HasText(text) {
			t.Errorf("không được thấy %q; đang có %q", text, tt.Texts())
		}
	}
}

func shows(t *testing.T, tt *ui.Tester, texts ...string) {
	t.Helper()
	for _, text := range texts {
		if !tt.HasText(text) {
			t.Errorf("không thấy %q; đang có %q", text, tt.Texts())
		}
	}
}

func waitCalls(t *testing.T, tt *ui.Tester, f *backend.Fake, op string, n int) []backend.Call {
	t.Helper()
	uitest.WaitFor(t, tt, fmt.Sprintf("%d lần gọi %s", n, op), func() bool { return len(f.Calls(op)) >= n })
	calls := f.Calls(op)
	if len(calls) != n {
		t.Fatalf("%s được gọi %d lần, muốn %d", op, len(calls), n)
	}
	return calls
}

func focused(tt *ui.Tester) string {
	for _, a := range tt.AccessAll() {
		if a.Focused {
			return a.Name
		}
	}
	return ""
}

// edit mở form sửa của món hoặc nhóm.
func edit(t *testing.T, tt *ui.Tester, name string) {
	t.Helper()
	click(t, tt, name)
	uitest.WaitText(t, tt, "Sửa món")
}

func editGroup(t *testing.T, tt *ui.Tester, name string) {
	t.Helper()
	click(t, tt, "Nhóm tùy chọn")
	click(t, tt, "Sửa nhóm "+name)
	uitest.WaitText(t, tt, "Lưu")
}

func switchOn(t *testing.T, tt *ui.Tester, name string) bool {
	t.Helper()
	a, ok := tt.AccessByRole(ui.RoleSwitch, "Hết hàng: "+name)
	if !ok {
		t.Fatalf("không có công tắc của %q; đang có %q", name, tt.Texts())
	}
	return a.Checked
}

func TestCreateProduct(t *testing.T) {
	f, tt := open(t, client.RoleManager)
	click(t, tt, "Thêm món")
	tt.Frame()
	if !tt.Focused("Tên món") {
		t.Errorf("focus ở %q", focused(tt))
	}
	enter(t, tt, "Tên món", "Bạc xỉu")
	choose(t, tt, "Danh mục", "Trà")
	enter(t, tt, "Tên size 1", "M")
	enter(t, tt, "Giá size 1", "35.000")
	click(t, tt, "Thêm size")
	enter(t, tt, "Tên size 2", "L")
	enter(t, tt, "Giá size 2", "45000")
	choose(t, tt, "Thêm nhóm tùy chọn", "Đường")
	uitest.Check(t, tt)
	click(t, tt, "Lưu")
	body := waitCalls(t, tt, f, "CreateProduct", 1)[0].Body.(client.ProductCreate)
	want := []client.VariantCreate{
		{Name: "M", Price: 35000, Position: 0, Active: true},
		{Name: "L", Price: 45000, Position: 1, Active: true},
	}
	if body.Name != "Bạc xỉu" || body.CategoryId != tea || !body.Active || !slices.Equal(body.Variants, want) ||
		!slices.Equal(body.ModifierGroupIds, []client.ID{sugar}) {
		t.Errorf("gửi %+v", body)
	}
	uitest.WaitText(t, tt, "Đã lưu Bạc xỉu")
	missing(t, tt, "Món mới")
}

func TestInvalidPriceStaysInForm(t *testing.T) {
	f, tt := open(t, client.RoleManager)
	edit(t, tt, "Bạc xỉu")
	for _, bad := range []string{"35.5", "-1", "abc", "", "100.000.001"} {
		enter(t, tt, "Giá size 2", bad)
		click(t, tt, "Lưu")
		tt.Frame()
		a, ok := tt.AccessByRole(ui.RoleTextField, "Giá size 2")
		if !ok || !a.Invalid || !a.Focused || a.Value != bad {
			t.Errorf("%q: ô giá = %+v", bad, a)
		}
	}
	if n := len(f.Calls("UpdateProduct")); n != 0 {
		t.Errorf("gửi %d yêu cầu", n)
	}
	shows(t, tt, "Giá phải từ 0 đến 100.000.000đ")
}

// Rời ô thì giá đúng được viết lại cho dễ đọc, giá sai được báo ngay.
func TestPriceCheckedOnBlur(t *testing.T) {
	_, tt := open(t, client.RoleManager)
	edit(t, tt, "Bạc xỉu")
	enter(t, tt, "Giá size 1", "39000")
	missing(t, tt, "Nhập số tiền")
	enter(t, tt, "Giá size 2", "4x")
	missing(t, tt, "Nhập số tiền")
	if v := uitest.Value(t, tt, "Giá size 1"); v != "39.000" {
		t.Errorf("giá = %q", v)
	}
	click(t, tt, "Tên món")
	shows(t, tt, "Nhập số tiền")
}

func TestVersionConflict(t *testing.T) {
	f, tt := open(t, client.RoleManager)
	edit(t, tt, "Bạc xỉu")
	enter(t, tt, "Tên món", "Bạc xỉu đá")

	m := sample()
	m.Products[0].Version, m.Products[0].Name = 5, "Bạc xỉu nóng"
	f.SetMenu(m)
	click(t, tt, "Lưu")
	uitest.WaitText(t, tt, "Món này vừa được người khác sửa")
	shows(t, tt, "bỏ nội dung đang nhập", "Tải bản mới")
	uitest.Check(t, tt)
	if v := uitest.Value(t, tt, "Tên món"); v != "Bạc xỉu đá" {
		t.Errorf("tên = %q", v)
	}

	// Tải lỗi thì nội dung vẫn còn.
	f.Fail("GetMenu", backend.ErrOffline)
	click(t, tt, "Tải bản mới")
	uitest.WaitText(t, tt, "Không kết nối được máy chủ")
	if v := uitest.Value(t, tt, "Tên món"); v != "Bạc xỉu đá" {
		t.Errorf("tên = %q", v)
	}
	f.Fail("GetMenu", nil)
	click(t, tt, "Tải bản mới")
	uitest.WaitFor(t, tt, "bản mới", func() bool { return uitest.Value(t, tt, "Tên món") == "Bạc xỉu nóng" })
	missing(t, tt, "vừa được người khác sửa")
	enter(t, tt, "Tên món", "Bạc xỉu đá")
	click(t, tt, "Lưu")
	body := waitCalls(t, tt, f, "UpdateProduct", 2)[1].Body.(client.ProductUpdate)
	if body.Version != 5 || body.Name != "Bạc xỉu đá" {
		t.Errorf("gửi %+v", body)
	}
}

func TestSessionExpiryKeepsForm(t *testing.T) {
	f := fake(sample(), client.RoleManager)
	tt := uitest.New(t, login.View(login.Options{API: f, Session: f.Session}, app(f)))
	uitest.WaitText(t, tt, "Bạc xỉu")
	edit(t, tt, "Bạc xỉu")
	enter(t, tt, "Tên món", "Bạc xỉu đá")
	f.Expire()
	click(t, tt, "Lưu")
	uitest.WaitFor(t, tt, "hộp đăng nhập", func() bool { _, ok := tt.AccessByRole(ui.RoleTextField, "Mật khẩu"); return ok })
	enter(t, tt, "Mật khẩu", password)
	if !tt.Focused("Mật khẩu") {
		t.Error("có gì đó đè lên hộp đăng nhập lại")
	}
	if n := len(f.Calls("UpdateProduct")); n != 1 {
		t.Fatalf("gửi %d lần trước khi đăng nhập lại", n)
	}
	release := f.Hold("UpdateProduct")
	click(t, tt, "Đăng nhập")
	uitest.WaitFor(t, tt, "lần gửi lại", func() bool { return len(f.Calls("UpdateProduct")) == 2 })
	tt.Frame()
	if v := uitest.Value(t, tt, "Tên món"); v != "Bạc xỉu đá" {
		t.Errorf("tên = %q", v)
	}
	release()
	uitest.WaitText(t, tt, "Đã lưu Bạc xỉu đá")
	waitCalls(t, tt, f, "UpdateProduct", 2)
	missing(t, tt, "Sửa món")
}

func TestBaristaSeesOnlyAvailability(t *testing.T) {
	f, tt := open(t, client.RoleBarista)
	missing(t, tt, "Thêm món", "Thêm danh mục", "Trà đào")
	click(t, tt, "Bạc xỉu")
	click(t, tt, "Cà phê")
	missing(t, tt, "Sửa món", "Sửa danh mục", "Lưu")
	click(t, tt, "Hết hàng: Bạc xỉu")
	if c := waitCalls(t, tt, f, "SetProductAvailability", 1)[0]; c.ID != bacXiu || c.Body != true {
		t.Errorf("gửi %+v", c)
	}
	click(t, tt, "Nhóm tùy chọn")
	missing(t, tt, "Sửa nhóm", "Thêm nhóm")
	click(t, tt, "Hết hàng: Trân châu")
	if c := waitCalls(t, tt, f, "SetModifierAvailability", 1)[0]; c.ID != pearl || c.Body != true {
		t.Errorf("gửi %+v", c)
	}
}

func TestCashierOnlyReads(t *testing.T) {
	m := sample()
	m.Products[0].SoldOut = true
	f := fake(m, client.RoleCashier)
	tt := uitest.New(t, app(f))
	uitest.WaitText(t, tt, "Bạc xỉu")
	shows(t, tt, "Hết hàng")
	if _, ok := tt.AccessByRole(ui.RoleSwitch, ""); ok {
		t.Error("thu ngân có công tắc hết hàng")
	}
	missing(t, tt, "Thêm món")
}

// Đổi vai trò trong lúc màn đang mở: nút sửa và mục ngừng dùng đi theo quyền mới.
func TestRoleChangeWhileOpen(t *testing.T) {
	f, tt := open(t, client.RoleManager)
	edit(t, tt, "Bạc xỉu")
	lan := f.Session.Staff.Peek().Id
	f.SetRoles(lan, client.RoleBarista)
	if _, err := f.Login(t.Context(), "lan", password); err != nil {
		t.Fatal(err)
	}
	uitest.WaitFor(t, tt, "form đóng", func() bool { return !tt.HasText("Sửa món") })
	uitest.WaitFor(t, tt, "menu mới", func() bool { return tt.HasText("Bạc xỉu") && !tt.HasText("Trà đào") })
	missing(t, tt, "Thêm món")
	switchOn(t, tt, "Bạc xỉu")
}

func TestSearchIgnoresDiacritics(t *testing.T) {
	_, tt := open(t, client.RoleManager)
	for query, want := range map[string]string{"bac xiu": "Bạc xỉu", "den da": "Đen đá", "ĐEN": "Đen đá", " xỉu  bạc ": "Bạc xỉu", "ba\u0323c": "Bạc xỉu"} {
		enter(t, tt, "Tìm món", query)
		shows(t, tt, want, "1 món")
	}
	enter(t, tt, "Tìm món", "khong co")
	shows(t, tt, "Không tìm thấy món nào")
	click(t, tt, "Xem tất cả món")
	shows(t, tt, "Bạc xỉu", "Đen đá", "3 món")
}

func TestFilterByCategory(t *testing.T) {
	_, tt := open(t, client.RoleManager)
	click(t, tt, "Theo mùa")
	shows(t, tt, "Trà đào", "1 món")
	missing(t, tt, "Bạc xỉu")
	edit(t, tt, "Trà đào")
	choose(t, tt, "Lọc danh mục", "Tất cả")
	shows(t, tt, "Bạc xỉu")
}

func TestInactiveGroupLinkKept(t *testing.T) {
	f, tt := open(t, client.RoleManager)
	edit(t, tt, "Bạc xỉu")
	enter(t, tt, "Tên món", "Bạc xỉu đá")
	click(t, tt, "Lưu")
	body := waitCalls(t, tt, f, "UpdateProduct", 1)[0].Body.(client.ProductUpdate)
	if !slices.Equal(body.ModifierGroupIds, []client.ID{ice, sugar}) {
		t.Errorf("nhóm = %v", body.ModifierGroupIds)
	}
	if body.Version != 4 || body.Position != 3 || body.Description != "Nhiều sữa" || len(body.Variants) != 2 || *body.Variants[0].Id != id(41) {
		t.Errorf("gửi %+v", body)
	}
}

func TestInactiveMarked(t *testing.T) {
	_, tt := open(t, client.RoleManager)
	shows(t, tt, "Ngừng bán", "Đang ẩn: danh mục ngừng bán")
	edit(t, tt, "Trà đào")
	shows(t, tt, "Theo mùa (ngừng bán)", "món này đang bị ẩn")
	show(tt, "Thêm nhóm tùy chọn")
	uitest.Open(t, tt, "Thêm nhóm tùy chọn")
	shows(t, tt, "Đá (ngừng dùng)")
	tt.Key(0, ui.KeyEscape)
	uitest.Open(t, tt, "Danh mục")
	shows(t, tt, "Theo mùa (ngừng bán)")
}

// Lưu xong mà tải lại lỗi thì phải thấy là đã lưu, và danh sách dùng kết quả của lần lưu.
func TestSavedButReloadFails(t *testing.T) {
	f, tt := open(t, client.RoleManager)
	edit(t, tt, "Bạc xỉu")
	enter(t, tt, "Tên món", "Bạc xỉu đá")
	f.Fail("GetMenu", backend.ErrOffline)
	click(t, tt, "Lưu")
	uitest.WaitText(t, tt, "Đã lưu Bạc xỉu đá")
	missing(t, tt, "Sửa món")
	uitest.WaitText(t, tt, "Danh sách có thể đã cũ")
	uitest.Check(t, tt)
	tt.Advance(10 * time.Second) // Thông báo đã tắt, còn lại là danh sách.
	shows(t, tt, "Bạc xỉu đá")
	waitCalls(t, tt, f, "UpdateProduct", 1)

	f.Fail("GetMenu", nil)
	click(t, tt, "Thử lại")
	uitest.WaitFor(t, tt, "danh sách mới", func() bool { return !tt.HasText("có thể đã cũ") })
	shows(t, tt, "Bạc xỉu đá")
}

func TestDoubleSaveSendsOnce(t *testing.T) {
	f, tt := open(t, client.RoleManager)
	edit(t, tt, "Bạc xỉu")
	enter(t, tt, "Tên món", "Bạc xỉu đá")
	release := f.Hold("UpdateProduct")
	click(t, tt, "Lưu")
	_ = tt.Click("Đang lưu…")
	_ = tt.Click("Hủy")
	_ = tt.Click("Đóng")
	_ = tt.Click("Đen đá")
	tt.Frame()
	if a, ok := tt.AccessByRole(ui.RoleButton, "Đang lưu…"); !ok || !a.Disabled {
		t.Errorf("nút chưa khóa: %+v", a)
	}
	if v := uitest.Value(t, tt, "Tên món"); v != "Bạc xỉu đá" {
		t.Errorf("tên = %q", v)
	}
	release()
	uitest.WaitText(t, tt, "Đã lưu")
	waitCalls(t, tt, f, "UpdateProduct", 1)
}

func TestUnsavedAsks(t *testing.T) {
	for name, leave := range map[string]string{
		"đóng": "Đóng", "hủy": "Hủy", "đổi món": "Đen đá", "đổi tab": "Nhóm tùy chọn", "thêm món": "Thêm món",
	} {
		t.Run(name, func(t *testing.T) {
			f, tt := open(t, client.RoleManager)
			edit(t, tt, "Bạc xỉu")
			enter(t, tt, "Tên món", "Bạc xỉu đá")
			click(t, tt, leave)
			shows(t, tt, "Bỏ thay đổi của Bạc xỉu?")
			tt.Key(0, ui.KeyEscape)
			tt.Frame()
			if v := uitest.Value(t, tt, "Tên món"); v != "Bạc xỉu đá" {
				t.Fatalf("bấm Hủy mà tên = %q", v)
			}
			click(t, tt, leave)
			click(t, tt, "Bỏ thay đổi")
			tt.Frame()
			if a, ok := tt.AccessByRole(ui.RoleTextField, "Tên món"); ok && a.Value == "Bạc xỉu đá" {
				t.Error("nội dung cũ còn đó")
			}
			if n := len(f.Calls("UpdateProduct")); n != 0 {
				t.Errorf("gửi %d yêu cầu", n)
			}
		})
	}
}

func TestUnchangedClosesAtOnce(t *testing.T) {
	_, tt := open(t, client.RoleManager)
	edit(t, tt, "Bạc xỉu")
	click(t, tt, "Giá size 1") // Vào rồi rời ô không phải là sửa.
	click(t, tt, "Đen đá")
	if v := uitest.Value(t, tt, "Tên món"); v != "Đen đá" {
		t.Errorf("tên = %q", v)
	}
	click(t, tt, "Đóng")
	missing(t, tt, "Sửa món", "Bỏ thay đổi")
}

func TestServerFieldErrors(t *testing.T) {
	f, tt := open(t, client.RoleManager)
	edit(t, tt, "Bạc xỉu")
	enter(t, tt, "Mô tả", "Ít sữa")
	for field, want := range map[string]string{
		"name": "Tên món", "category_id": "Danh mục", "description": "Mô tả",
		"variants[1].price": "Giá size 2", "variants[0].name": "Tên size 1", "variants[1].id": "Tên size 2",
	} {
		message := "Lỗi ở " + field
		f.Fail("UpdateProduct", &backend.Error{Code: "invalid_request", Message: message, Field: field})
		click(t, tt, "Lưu")
		uitest.WaitText(t, tt, message)
		tt.Frame()
		if got := focused(tt); got != want {
			t.Errorf("%s: focus ở %q, muốn %q", field, got, want)
		}
	}
	for _, field := range []string{"variants", "modifier_group_ids", "position", ""} {
		message := "Lỗi chung " + field
		f.Fail("UpdateProduct", &backend.Error{Code: "invalid_request", Message: message, Field: field})
		click(t, tt, "Lưu")
		uitest.WaitText(t, tt, message)
	}

	click(t, tt, "Đóng")
	click(t, tt, "Bỏ thay đổi")
	editGroup(t, tt, "Topping")
	enter(t, tt, "Chọn nhiều nhất", "2")
	f.Fail("UpdateModifierGroup", &backend.Error{Code: "invalid_request", Message: "Tên bị trùng", Field: "modifiers[0].name"})
	click(t, tt, "Lưu")
	uitest.WaitText(t, tt, "Tên bị trùng")
	tt.Frame()
	if got := focused(tt); got != "Tên tùy chọn 1" {
		t.Errorf("focus ở %q", got)
	}
}

// Nhiều ô sai thì mọi ô đều báo, và focus ở ô đầu tiên theo mắt nhìn.
func TestFocusFirstInvalid(t *testing.T) {
	_, tt := open(t, client.RoleManager)
	click(t, tt, "Thêm món")
	enter(t, tt, "Giá size 1", "abc")
	click(t, tt, "Lưu")
	tt.Frame()
	shows(t, tt, "Nhập tên món", "Chọn một danh mục", "Nhập tên size", "Nhập số tiền")
	if got := focused(tt); got != "Tên món" {
		t.Errorf("focus ở %q", got)
	}
}

func TestSizesAddRemoveMove(t *testing.T) {
	f, tt := open(t, client.RoleManager)
	edit(t, tt, "Bạc xỉu")
	click(t, tt, "Thêm size")
	tt.Frame()
	if got := focused(tt); got != "Tên size 3" {
		t.Errorf("focus ở %q", got)
	}
	tt.Type("S")
	enter(t, tt, "Giá size 3", "30.000")
	click(t, tt, "Chuyển size 3 lên")
	click(t, tt, "Chuyển size 2 lên")
	tt.Frame()
	if got := focused(tt); got != "Chuyển size 1 xuống" {
		t.Errorf("focus ở %q", got)
	}
	click(t, tt, "Bỏ size 3")
	click(t, tt, "Chuyển nhóm Đá xuống")
	click(t, tt, "Lưu")
	body := waitCalls(t, tt, f, "UpdateProduct", 1)[0].Body.(client.ProductUpdate)
	var got []string
	for _, v := range body.Variants {
		got = append(got, fmt.Sprintf("%s %d %d %v", v.Name, v.Price, v.Position, v.Id != nil))
	}
	if want := []string{"S 30000 0 false", "M 35000 1 true"}; !slices.Equal(got, want) {
		t.Errorf("size = %q, muốn %q", got, want)
	}
	if !slices.Equal(body.ModifierGroupIds, []client.ID{sugar, ice}) {
		t.Errorf("nhóm = %v", body.ModifierGroupIds)
	}
}

func TestSoldOutAnswersAtOnce(t *testing.T) {
	f, tt := open(t, client.RoleBarista)
	release := f.Hold("SetProductAvailability")
	click(t, tt, "Hết hàng: Bạc xỉu")
	if !switchOn(t, tt, "Bạc xỉu") {
		t.Fatal("công tắc phải đổi ngay, không chờ server")
	}
	f.Fail("SetProductAvailability", backend.ErrOffline)
	release()
	uitest.WaitText(t, tt, "Chưa đổi được Bạc xỉu")
	tt.Frame()
	if switchOn(t, tt, "Bạc xỉu") {
		t.Error("lỗi mà công tắc không về trạng thái cũ")
	}
	f.Fail("SetProductAvailability", nil)
	click(t, tt, "Hết hàng: Bạc xỉu")
	waitCalls(t, tt, f, "SetProductAvailability", 2)
	click(t, tt, "Hết hàng: Đen đá")
	waitCalls(t, tt, f, "SetProductAvailability", 3)
	if !switchOn(t, tt, "Bạc xỉu") || !switchOn(t, tt, "Đen đá") {
		t.Error("công tắc không giữ trạng thái")
	}
}

// Bấm nhanh nhiều lần thì các yêu cầu không chạy đua: server nhận trạng thái cuối cùng.
func TestSoldOutLastTapWins(t *testing.T) {
	f, tt := open(t, client.RoleBarista)
	release := f.Hold("SetProductAvailability")
	for range 2 {
		click(t, tt, "Hết hàng: Bạc xỉu")
	}
	waitCalls(t, tt, f, "SetProductAvailability", 1)
	release()
	if c := waitCalls(t, tt, f, "SetProductAvailability", 2)[1]; c.Body != false {
		t.Errorf("lần cuối gửi %v", c.Body)
	}
	if switchOn(t, tt, "Bạc xỉu") {
		t.Error("công tắc phải tắt")
	}
}

// Danh sách đọc trước khi bấm không được ghi đè công tắc vừa bấm.
func TestSoldOutSurvivesOldReload(t *testing.T) {
	f, tt := open(t, client.RoleManager)
	edit(t, tt, "Đen đá")
	enter(t, tt, "Mô tả", "Đậm")
	release := f.Hold("SetProductAvailability")
	click(t, tt, "Hết hàng: Bạc xỉu")
	click(t, tt, "Lưu")
	uitest.WaitText(t, tt, "Đã lưu Đen đá")
	waitCalls(t, tt, f, "GetMenu", 2)
	time.Sleep(20 * time.Millisecond)
	tt.Frame()
	if !switchOn(t, tt, "Bạc xỉu") {
		t.Error("lần tải lại xóa mất trạng thái vừa bấm")
	}
	release()
}

func TestGroupSaveAndReadded(t *testing.T) {
	f, tt := open(t, client.RoleManager)
	editGroup(t, tt, "Topping")
	click(t, tt, "Thêm tùy chọn")
	enter(t, tt, "Tên tùy chọn 3", "Kem cheese")
	enter(t, tt, "Giá thêm tùy chọn 3", "10.000")
	enter(t, tt, "Chọn nhiều nhất", "2")
	click(t, tt, "Lưu")
	body := waitCalls(t, tt, f, "UpdateModifierGroup", 1)[0].Body.(client.ModifierGroupUpdate)
	if body.MaxSelect != 2 || body.Version != 2 || len(body.Modifiers) != 3 || body.Modifiers[2].Id != nil || body.Modifiers[2].Price != 10000 {
		t.Errorf("gửi %+v", body)
	}
	// Server dùng lại dòng cũ, đang hết hàng.
	uitest.WaitText(t, tt, "Đang hết hàng: Kem cheese")
	if !switchOn(t, tt, "Kem cheese") {
		t.Error("danh sách không cho thấy tùy chọn đang hết hàng")
	}
}

func TestGroupLimits(t *testing.T) {
	f, tt := open(t, client.RoleManager)
	click(t, tt, "Nhóm tùy chọn")
	click(t, tt, "Thêm nhóm")
	enter(t, tt, "Tên nhóm", "Sữa")
	enter(t, tt, "Chọn ít nhất", "2")
	enter(t, tt, "Chọn nhiều nhất", "1")
	click(t, tt, "Lưu")
	shows(t, tt, "Không được lớn hơn số nhiều nhất")
	enter(t, tt, "Chọn ít nhất", "x")
	click(t, tt, "Lưu")
	shows(t, tt, "Nhập số từ 0 đến 50")
	if n := len(f.Calls("CreateModifierGroup")); n != 0 {
		t.Errorf("gửi %d yêu cầu", n)
	}
	enter(t, tt, "Chọn ít nhất", "0")
	enter(t, tt, "Tên tùy chọn 1", "Sữa tươi")
	click(t, tt, "Lưu")
	waitCalls(t, tt, f, "CreateModifierGroup", 1)
	uitest.WaitText(t, tt, "Đã lưu Sữa")
}

func TestCategories(t *testing.T) {
	f, tt := open(t, client.RoleManager)
	click(t, tt, "Thêm danh mục")
	enter(t, tt, "Tên danh mục", "Bánh")
	click(t, tt, "Lưu")
	if body := waitCalls(t, tt, f, "CreateCategory", 1)[0].Body.(client.CategoryCreate); body.Name != "Bánh" || body.Position != 3 || !body.Active {
		t.Errorf("gửi %+v", body)
	}
	uitest.WaitText(t, tt, "Đã lưu Bánh")
	click(t, tt, "Cà phê")
	click(t, tt, "Sửa danh mục")
	click(t, tt, "Đang bán")
	shows(t, tt, "2 món đang bán sẽ bị ẩn")
	click(t, tt, "Lưu")
	if body := waitCalls(t, tt, f, "UpdateCategory", 1)[0].Body.(client.CategoryUpdate); body.Active || body.Version != 3 {
		t.Errorf("gửi %+v", body)
	}
	uitest.WaitFor(t, tt, "món bị ẩn", func() bool { return tt.HasText("Đang ẩn: danh mục ngừng bán") })
}

func TestStates(t *testing.T) {
	f := fake(client.Menu{}, client.RoleManager)
	release := f.Hold("GetMenu")
	tt := uitest.New(t, app(f))
	tt.Advance(400 * time.Millisecond)
	shows(t, tt, "Đang tải")
	f.Fail("GetMenu", backend.ErrOffline)
	release()
	uitest.WaitText(t, tt, "Không kết nối được máy chủ")
	uitest.Check(t, tt)
	f.Fail("GetMenu", &backend.Error{Code: "internal", Message: "Máy chủ đang gặp sự cố."})
	click(t, tt, "Thử lại")
	uitest.WaitText(t, tt, "Máy chủ đang gặp sự cố.")
	f.Fail("GetMenu", nil)
	click(t, tt, "Thử lại")
	uitest.WaitText(t, tt, "Chưa có danh mục")
	click(t, tt, "Nhóm tùy chọn")
	shows(t, tt, "Chưa có nhóm tùy chọn")
	click(t, tt, "Thêm nhóm")
	shows(t, tt, "Nhóm mới")
}

// Có mạng lại thì danh sách tự tải, không phải bấm "Thử lại".
func TestReloadsWhenBackOnline(t *testing.T) {
	f := fake(sample(), client.RoleBarista)
	f.Fail("GetMenu", backend.ErrOffline)
	f.Fail("GetMeta", backend.ErrOffline)
	tt := uitest.New(t, app(f))
	uitest.WaitText(t, tt, "Thử lại")
	uitest.WaitText(t, tt, "Mất kết nối")
	f.Fail("GetMenu", nil)
	f.Fail("GetMeta", nil)
	if _, err := f.GetMeta(t.Context()); err != nil {
		t.Fatal(err)
	}
	uitest.WaitText(t, tt, "Bạc xỉu")
}

// Lưu mà không có câu trả lời thì không biết server đã ghi chưa. Lưu lại gặp xung đột thì có thể do chính lần đó.
func TestUnknownOutcome(t *testing.T) {
	f, tt := open(t, client.RoleManager)
	edit(t, tt, "Bạc xỉu")
	enter(t, tt, "Tên món", "Bạc xỉu đá")
	f.Fail("UpdateProduct", backend.ErrOffline)
	click(t, tt, "Lưu")
	uitest.WaitText(t, tt, "chưa chắc đã lưu")
	f.Fail("UpdateProduct", &backend.Error{Code: "version_conflict", Message: "Tải lại"})
	click(t, tt, "Lưu")
	uitest.WaitText(t, tt, "có thể do lần lưu trước")
	if v := uitest.Value(t, tt, "Tên món"); v != "Bạc xỉu đá" {
		t.Errorf("tên = %q", v)
	}
}

// Hai tên dài 100 ký tự: có khoảng trắng và không có.
var (
	long     = string([]rune(strings.Repeat("Cà phê sữa đá ", 8))[:99]) + "."
	unbroken = strings.Repeat("W", 100)
)

func bigMenu() client.Menu {
	m := sample()
	m.Categories[1].Name, m.ModifierGroups[2].Name = unbroken, long
	m.ModifierGroups[2].Modifiers[0].Name, m.ModifierGroups[2].Modifiers[0].Price = unbroken, 100_000_000
	for i := range 300 {
		name := fmt.Sprintf("Món %03d", i)
		switch i {
		case 0:
			name = long
		case 1:
			name = unbroken
		}
		m.Products = append(m.Products, client.Product{
			Id: client.ID{0: 9, 1: byte(i / 256), 2: byte(i)}, CategoryId: coffee, Name: name, Active: true, Version: 1, SoldOut: i < 2,
			Variants: []client.Variant{
				{Id: client.ID{0: 8, 1: byte(i / 256), 2: byte(i)}, Name: long, Price: 100_000_000, Active: true},
				{Id: client.ID{0: 7, 1: byte(i / 256), 2: byte(i)}, Name: unbroken, Price: 90_000_000, Position: 1, Active: true},
			},
			ModifierGroupIds: []client.ID{topping, ice},
		})
	}
	return m
}

// within báo lỗi khi có phần tử tràn ra ngoài cửa sổ hoặc ngoài khung chứa nó theo chiều ngang.
func within(t *testing.T, tt *ui.Tester, width float32) {
	t.Helper()
	all := map[uint64]ui.AccessInfo{}
	for _, a := range tt.AccessAll() {
		all[a.ID] = a
	}
	for _, a := range all {
		left, right := float32(0), width
		if p, ok := all[a.ParentID]; ok && p.UnclippedBounds.W > 0 {
			left, right = p.UnclippedBounds.X, p.UnclippedBounds.X+p.UnclippedBounds.W
		}
		if b := a.UnclippedBounds; b.X < left-0.5 || b.X+b.W > right+0.5 {
			t.Errorf("%v %.30q tràn ngang: %v ngoài %v–%v", a.Role, a.Name, b, left, right)
		}
	}
}

func TestLongMenuFits(t *testing.T) {
	for _, size := range [][2]float32{{1280, 800}, {1024, 720}} {
		t.Run(fmt.Sprint(size), func(t *testing.T) {
			f := fake(bigMenu(), client.RoleManager)
			tt := uitest.New(t, app(f))
			tt.Resize(size[0], size[1])
			uitest.WaitText(t, tt, "303 món")
			within(t, tt, size[0])
			click(t, tt, "Món 002")
			uitest.WaitText(t, tt, "Sửa món")
			within(t, tt, size[0])
			uitest.Check(t, tt)
			save, ok := tt.AccessByRole(ui.RoleButton, "Lưu")
			if !ok || save.Offscreen || save.Bounds.Y+save.Bounds.H > size[1] {
				t.Errorf("không thấy nút Lưu: %+v", save)
			}
			click(t, tt, "Đóng")
			click(t, tt, "Nhóm tùy chọn")
			within(t, tt, size[0])
			click(t, tt, "Sửa nhóm "+long)
			within(t, tt, size[0])
		})
	}
}

// Danh sách dài chỉ dựng các hàng đang thấy, và đổi công tắc không dựng lại hàng nào.
func TestLongMenuIsCheap(t *testing.T) {
	f := fake(bigMenu(), client.RoleBarista)
	tt := uitest.New(t, app(f))
	uitest.WaitText(t, tt, "302 món")
	n := 0
	for _, a := range tt.AccessAll() {
		if a.Role == ui.RoleSwitch {
			n++
		}
	}
	if n > 30 {
		t.Errorf("dựng %d hàng", n)
	}
	before := tt.Stats()
	click(t, tt, "Hết hàng: Món 002")
	uitest.WaitFor(t, tt, "yêu cầu", func() bool { return len(f.Calls("SetProductAvailability")) == 1 })
	if made := tt.Stats().Made - before.Made; made > 30 {
		t.Errorf("đổi một công tắc dựng %d phần tử", made)
	}
}

// Đóng khung chi tiết thì bàn phím về lại danh sách.
func TestFocusReturnsToList(t *testing.T) {
	_, tt := open(t, client.RoleManager)
	edit(t, tt, "Bạc xỉu")
	click(t, tt, "Đóng")
	uitest.WaitFor(t, tt, "focus về danh sách", func() bool { return focused(tt) == "Danh sách món" })
	tt.Key(0, ui.KeyDown)
	uitest.WaitText(t, tt, "Sửa món")
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if got := focused(tt); got != "Tên món" {
		t.Errorf("focus ở %q", got)
	}
}

// Form dài đang cuộn ở dưới mà lưu lỗi thì lời báo phải được cuộn vào chỗ nhìn thấy.
func TestFormMessageScrollsIntoView(t *testing.T) {
	f, tt := open(t, client.RoleManager)
	edit(t, tt, "Bạc xỉu")
	enter(t, tt, "Mô tả", "Ít sữa")
	visible := func(text string) bool {
		for _, a := range tt.AccessAll() {
			if a.Role == ui.RoleStatus && strings.Contains(a.Name+a.Value, text) {
				return !a.Offscreen && a.Bounds.H >= a.UnclippedBounds.H
			}
		}
		return false
	}
	for code, want := range map[string]string{"version_conflict": "vừa được người khác sửa", "internal": "Máy chủ đang gặp sự cố"} {
		show(tt, "Thêm nhóm tùy chọn")
		f.Fail("UpdateProduct", &backend.Error{Code: code, Message: "Máy chủ đang gặp sự cố"})
		click(t, tt, "Lưu")
		uitest.WaitText(t, tt, want)
		tt.Advance(time.Second)
		if !visible(want) {
			t.Errorf("%s: lời báo nằm ngoài chỗ nhìn thấy", code)
		}
	}
}

func TestNeedsOneSize(t *testing.T) {
	f, tt := open(t, client.RoleManager)
	edit(t, tt, "Đen đá")
	click(t, tt, "Bỏ size 1")
	click(t, tt, "Lưu")
	tt.Frame()
	shows(t, tt, "Món cần ít nhất một size")
	if got := focused(tt); got != "Thêm size" {
		t.Errorf("focus ở %q", got)
	}
	if n := len(f.Calls("UpdateProduct")); n != 0 {
		t.Errorf("gửi %d yêu cầu", n)
	}
	click(t, tt, "Thêm size")
	missing(t, tt, "Món cần ít nhất một size")
}
