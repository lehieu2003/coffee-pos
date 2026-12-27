package menu

import (
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/lehieu2003/coffee-pos/api/client"
	"github.com/lehieu2003/coffee-pos/desktop/internal/backend"
	"github.com/lehieu2003/coffee-pos/desktop/internal/uitest"
)

// Xung đột hoặc mục không còn thì danh sách tải lại, để đóng form rồi mở lại là bản mới.
func TestConflictRefreshesList(t *testing.T) {
	t.Run("version_conflict", func(t *testing.T) {
		f, tt := open(t, client.RoleManager)
		edit(t, tt, "Bạc xỉu")
		enter(t, tt, "Mô tả", "Ít sữa")
		m := sample()
		m.Products[0].Version, m.Products[0].Name = 5, "Bạc xỉu nóng"
		f.SetMenu(m)
		click(t, tt, "Lưu")
		uitest.WaitText(t, tt, "vừa được người khác sửa")
		uitest.WaitText(t, tt, "Bạc xỉu nóng") // Tên mới ở danh sách.
		if name, note := uitest.Value(t, tt, "Tên món"), uitest.Value(t, tt, "Mô tả"); name != "Bạc xỉu" || note != "Ít sữa" {
			t.Errorf("form bị thay: tên %q, mô tả %q", name, note)
		}
		// Lưu lại vẫn là bản cũ, nên không được ghi đè bản của người khác.
		click(t, tt, "Lưu")
		if body := waitCalls(t, tt, f, "UpdateProduct", 2)[1].Body.(client.ProductUpdate); body.Version != 4 {
			t.Errorf("gửi version %d", body.Version)
		}
		settle(tt)
		click(t, tt, "Đóng")
		click(t, tt, "Bỏ thay đổi")
		edit(t, tt, "Bạc xỉu nóng")
		enter(t, tt, "Mô tả", "Ít sữa")
		click(t, tt, "Lưu")
		uitest.WaitText(t, tt, "Đã lưu Bạc xỉu nóng")
	})
	t.Run("not_found", func(t *testing.T) {
		f, tt := open(t, client.RoleManager)
		edit(t, tt, "Bạc xỉu")
		enter(t, tt, "Mô tả", "Ít sữa")
		m := sample()
		m.Products = m.Products[1:]
		f.SetMenu(m)
		click(t, tt, "Lưu")
		uitest.WaitFor(t, tt, "món biến khỏi danh sách", func() bool { return tt.HasText("2 món") })
		if v := uitest.Value(t, tt, "Mô tả"); v != "Ít sữa" {
			t.Errorf("mô tả = %q", v)
		}
	})
}

// Gõ thiếu ba số 0 là lỗi hay gặp nhất, nên giá dưới 1.000đ bị chặn. 0đ là giá thật của nhiều tùy chọn.
func TestTinyPriceIsRefused(t *testing.T) {
	f, tt := open(t, client.RoleManager)
	edit(t, tt, "Đen đá")
	for typed, want := range map[string]string{
		"35":  "Giá này là 35đ. Nếu là 35 nghìn, hãy nhập 35.000",
		"035": "Giá này là 35đ. Nếu là 35 nghìn, hãy nhập 35.000",
		"1":   "Giá này là 1đ. Nếu là 1 nghìn, hãy nhập 1.000",
		"999": "Giá này là 999đ. Nếu là 999 nghìn, hãy nhập 999.000",
	} {
		enter(t, tt, "Giá size 1", typed)
		click(t, tt, "Tên món")
		tt.Frame()
		shows(t, tt, want)
		click(t, tt, "Lưu")
		tt.Frame()
		if got := focused(tt); got != "Giá size 1" {
			t.Errorf("%q: focus ở %q", typed, got)
		}
	}
	if n := len(f.Calls("UpdateProduct")); n != 0 {
		t.Errorf("gửi %d yêu cầu", n)
	}
	enter(t, tt, "Giá size 1", "0")
	click(t, tt, "Lưu")
	if body := waitCalls(t, tt, f, "UpdateProduct", 1)[0].Body.(client.ProductUpdate); body.Variants[0].Price != 0 {
		t.Errorf("giá = %d", body.Variants[0].Price)
	}
	uitest.WaitText(t, tt, "Đã lưu")

	editGroup(t, tt, "Topping")
	enter(t, tt, "Giá thêm tùy chọn 1", "5")
	click(t, tt, "Lưu")
	tt.Frame()
	shows(t, tt, "Giá này là 5đ. Nếu là 5 nghìn, hãy nhập 5.000")
	if n := len(f.Calls("UpdateModifierGroup")); n != 0 {
		t.Errorf("gửi %d yêu cầu", n)
	}
}

func TestShortPricesAreRewritten(t *testing.T) {
	_, tt := open(t, client.RoleManager)
	edit(t, tt, "Đen đá")
	for _, typed := range []string{"35k", "35 000", "35\u00a0000", "35.000 VND", "35.000Đ"} {
		enter(t, tt, "Giá size 1", typed)
		click(t, tt, "Tên món")
		if v := uitest.Value(t, tt, "Giá size 1"); v != "35.000" {
			t.Errorf("%q thành %q", typed, v)
		}
	}
}

// Lần thêm trước mất câu trả lời nhưng server đã ghi: lần sau báo trùng tên thì phải nói đúng chuyện.
func TestUnknownCreateThenDuplicate(t *testing.T) {
	f, tt := open(t, client.RoleManager)
	click(t, tt, "Thêm món")
	enter(t, tt, "Tên món", "Cà phê muối")
	choose(t, tt, "Danh mục", "Cà phê")
	enter(t, tt, "Tên size 1", "M")
	enter(t, tt, "Giá size 1", "39.000")
	f.Fail("CreateProduct", backend.ErrOffline)
	click(t, tt, "Lưu")
	uitest.WaitText(t, tt, "chưa chắc đã lưu")

	f.Fail("CreateProduct", nil)
	m := sample()
	m.Products = append(m.Products, client.Product{
		Id: id(99), CategoryId: coffee, Name: "Cà phê muối", Position: 5, Active: true, Version: 1,
		Variants: []client.Variant{{Id: id(98), Name: "M", Price: 39000, Active: true}}, ModifierGroupIds: []client.ID{},
	})
	f.SetMenu(m)
	click(t, tt, "Lưu")
	uitest.WaitText(t, tt, "có thể lần lưu trước đã xong")
	uitest.WaitText(t, tt, "4 món")
	tt.Frame()
	if got := focused(tt); got != "Tên món" {
		t.Errorf("focus ở %q", got)
	}
	if v := uitest.Value(t, tt, "Tên món"); v != "Cà phê muối" {
		t.Errorf("tên = %q", v)
	}
}

// Trùng tên bình thường thì không nói về lần lưu trước.
func TestPlainDuplicate(t *testing.T) {
	_, tt := open(t, client.RoleManager)
	click(t, tt, "Thêm danh mục")
	enter(t, tt, "Tên danh mục", "Trà")
	click(t, tt, "Lưu")
	uitest.WaitText(t, tt, "Tên này đã có")
	missing(t, tt, "lần lưu trước")
}

// Sửa nhóm phải gửi lại ID của từng tùy chọn, không thì server coi là tùy chọn mới.
func TestGroupUpdateKeepsIDs(t *testing.T) {
	f, tt := open(t, client.RoleManager)
	editGroup(t, tt, "Topping")
	enter(t, tt, "Tên tùy chọn 1", "Trân châu đen")
	enter(t, tt, "Chọn ít nhất", "1")
	click(t, tt, "Đang dùng")
	click(t, tt, "Lưu")
	body := waitCalls(t, tt, f, "UpdateModifierGroup", 1)[0].Body.(client.ModifierGroupUpdate)
	var ids []client.ID
	for _, x := range body.Modifiers {
		if x.Id != nil {
			ids = append(ids, *x.Id)
		}
	}
	if !slices.Equal(ids, []client.ID{pearl, jelly}) || body.Modifiers[0].Name != "Trân châu đen" {
		t.Errorf("gửi %+v", body.Modifiers)
	}
	if body.MinSelect != 1 || body.MaxSelect != 3 || body.Active {
		t.Errorf("gửi ít nhất %d, nhiều nhất %d, đang dùng %v", body.MinSelect, body.MaxSelect, body.Active)
	}
}

func TestNewGroupSendsRule(t *testing.T) {
	f, tt := open(t, client.RoleManager)
	click(t, tt, "Nhóm tùy chọn")
	click(t, tt, "Thêm nhóm")
	enter(t, tt, "Tên nhóm", "Sữa")
	enter(t, tt, "Chọn ít nhất", "1")
	enter(t, tt, "Chọn nhiều nhất", "2")
	enter(t, tt, "Tên tùy chọn 1", "Sữa tươi")
	click(t, tt, "Đang dùng")
	click(t, tt, "Lưu")
	body := waitCalls(t, tt, f, "CreateModifierGroup", 1)[0].Body.(client.ModifierGroupCreate)
	if body.MinSelect != 1 || body.MaxSelect != 2 || body.Active || len(body.Modifiers) != 1 || body.Modifiers[0].Price != 0 {
		t.Errorf("gửi %+v", body)
	}
}

func TestStopSelling(t *testing.T) {
	f, tt := open(t, client.RoleManager)
	edit(t, tt, "Đen đá")
	click(t, tt, "Đang bán")
	click(t, tt, "Lưu")
	if body := waitCalls(t, tt, f, "UpdateProduct", 1)[0].Body.(client.ProductUpdate); body.Active {
		t.Error("bỏ chọn Đang bán mà vẫn gửi đang bán")
	}
	uitest.WaitText(t, tt, "Đã lưu Đen đá")

	click(t, tt, "Thêm món")
	enter(t, tt, "Tên món", "Món thử")
	choose(t, tt, "Danh mục", "Cà phê")
	enter(t, tt, "Tên size 1", "M")
	enter(t, tt, "Giá size 1", "20.000")
	click(t, tt, "Đang bán")
	click(t, tt, "Lưu")
	body := waitCalls(t, tt, f, "CreateProduct", 1)[0].Body.(client.ProductCreate)
	// Món mới xếp cùng lượt với món cuối, là Trà đào ở vị trí 5.
	if body.Active || body.Position != 5 {
		t.Errorf("gửi %+v", body)
	}
}

// Lưu xong thì phải thấy món vừa lưu, dù bộ lọc đang chọn che nó.
func TestSavedProductIsRevealed(t *testing.T) {
	_, tt := open(t, client.RoleManager)
	click(t, tt, "Theo mùa")
	enter(t, tt, "Tìm món", "dao")
	click(t, tt, "Thêm món")
	enter(t, tt, "Tên món", "Cà phê muối")
	choose(t, tt, "Danh mục", "Cà phê")
	enter(t, tt, "Tên size 1", "M")
	enter(t, tt, "Giá size 1", "39.000")
	click(t, tt, "Lưu")
	uitest.WaitText(t, tt, "Đã lưu Cà phê muối")
	tt.Advance(10 * time.Second) // Lời báo đã tắt, còn lại là danh sách.
	shows(t, tt, "Cà phê muối", "Bạc xỉu")
	if v := uitest.Value(t, tt, "Tìm món"); v != "" {
		t.Errorf("ô tìm = %q", v)
	}
}

// 35.000 và 35000 là một giá, nên viết lại không phải là sửa.
func TestSamePriceIsNotAChange(t *testing.T) {
	f, tt := open(t, client.RoleManager)
	edit(t, tt, "Bạc xỉu")
	enter(t, tt, "Giá size 1", "35000")
	tt.Key(0, ui.KeyEnter) // Còn ở trong ô, nên giá chưa được viết lại thành 35.000.
	settle(tt)
	missing(t, tt, "Sửa món")
	if n := len(f.Calls("UpdateProduct")); n != 0 {
		t.Errorf("gửi %d yêu cầu", n)
	}
}

func TestLostSaveMarksListStale(t *testing.T) {
	f, tt := open(t, client.RoleManager)
	edit(t, tt, "Bạc xỉu")
	enter(t, tt, "Tên món", "Bạc xỉu đá")
	f.Fail("UpdateProduct", backend.ErrOffline)
	f.Fail("GetMenu", backend.ErrOffline)
	click(t, tt, "Lưu")
	uitest.WaitText(t, tt, "chưa chắc đã lưu")
	uitest.WaitText(t, tt, "Thông tin có thể đã cũ")
	waitCalls(t, tt, f, "GetMenu", 2)
}

// Quản lý thành pha chế trong lúc hộp hỏi đang mở: hộp phải đóng, không thì đồng ý là mở form sửa cho pha chế.
func TestRoleChangeWhileAsking(t *testing.T) {
	f, tt := open(t, client.RoleManager)
	edit(t, tt, "Bạc xỉu")
	enter(t, tt, "Tên món", "Bạc xỉu đá")
	click(t, tt, "Đen đá")
	shows(t, tt, "Bỏ thay đổi của Bạc xỉu?")
	f.SetRoles(f.Session.Staff.Peek().Id, client.RoleBarista)
	if _, err := f.Login(t.Context(), "lan", password); err != nil {
		t.Fatal(err)
	}
	uitest.WaitFor(t, tt, "hộp đóng", func() bool { return !tt.HasText("Bỏ thay đổi") })
	settle(tt)
	missing(t, tt, "Sửa món", "Lưu", "Hủy")
}

// Đang lưu mà rời màn thì không biết kết quả, nên hỏi đúng như vậy; lưu xong thì không còn gì để hỏi.
func TestLeavingWhileSaving(t *testing.T) {
	f, tt := open(t, client.RoleManager)
	edit(t, tt, "Bạc xỉu")
	enter(t, tt, "Tên món", "Bạc xỉu đá")
	release := f.Hold("UpdateProduct")
	click(t, tt, "Lưu")
	click(t, tt, "Đăng xuất")
	uitest.WaitText(t, tt, "Rời đi khi đang lưu?")
	shows(t, tt, "Vẫn rời đi")
	release()
	uitest.WaitText(t, tt, "Đã lưu Bạc xỉu đá")
	missing(t, tt, "Rời đi khi đang lưu?")
	if f.Session.Staff.Peek() == nil {
		t.Error("đăng xuất dù chưa đồng ý")
	}
}

func TestLogoutAsksAboutForm(t *testing.T) {
	f, tt := open(t, client.RoleManager)
	edit(t, tt, "Bạc xỉu")
	enter(t, tt, "Tên món", "Bạc xỉu đá")
	click(t, tt, "Đăng xuất")
	uitest.WaitText(t, tt, "Bỏ thay đổi của Bạc xỉu?")
	click(t, tt, "Bỏ thay đổi")
	uitest.WaitFor(t, tt, "đăng xuất", func() bool { return f.Session.Staff.Peek() == nil })
}

// Size đã bỏ không hiện trong form, nên lời báo trùng tên phải chỉ cách làm.
func TestRenameToRetired(t *testing.T) {
	_, tt := open(t, client.RoleManager)
	edit(t, tt, "Bạc xỉu")
	enter(t, tt, "Tên size 2", " xl ")
	click(t, tt, "Lưu")
	uitest.WaitText(t, tt, `Size "xl" đã ngừng bán. Hãy bỏ dòng này rồi thêm size mới tên "xl"`)
	tt.Frame()
	if got := focused(tt); got != "Tên size 2" {
		t.Errorf("focus ở %q", got)
	}
	enter(t, tt, "Tên size 2", "m")
	click(t, tt, "Lưu")
	uitest.WaitText(t, tt, "Tên này đã có")
	missing(t, tt, "đã ngừng bán")
	click(t, tt, "Đóng")
	click(t, tt, "Bỏ thay đổi")

	editGroup(t, tt, "Topping")
	enter(t, tt, "Tên tùy chọn 1", "Kem cheese")
	click(t, tt, "Lưu")
	uitest.WaitText(t, tt, `Tùy chọn "Kem cheese" đã ngừng dùng. Hãy bỏ dòng này rồi thêm tùy chọn mới tên "Kem cheese"`)
}

func TestUnchangedSaveSendsNothing(t *testing.T) {
	f, tt := open(t, client.RoleManager)
	edit(t, tt, "Bạc xỉu")
	click(t, tt, "Lưu")
	tt.Frame()
	missing(t, tt, "Sửa món")
	settle(tt)
	if n := len(f.Calls("UpdateProduct")); n != 0 {
		t.Errorf("gửi %d yêu cầu", n)
	}
	// Form thêm mới còn trống thì vẫn phải báo thiếu gì.
	click(t, tt, "Thêm món")
	click(t, tt, "Lưu")
	tt.Frame()
	shows(t, tt, "Nhập tên món")
}

func TestEnterSaves(t *testing.T) {
	f, tt := open(t, client.RoleManager)
	edit(t, tt, "Bạc xỉu")
	enter(t, tt, "Giá size 2", "49k")
	tt.Key(0, ui.KeyEnter)
	if body := waitCalls(t, tt, f, "UpdateProduct", 1)[0].Body.(client.ProductUpdate); body.Variants[1].Price != 49000 {
		t.Errorf("gửi %+v", body.Variants)
	}
	uitest.WaitText(t, tt, "Đã lưu Bạc xỉu")
	settle(tt)
	click(t, tt, "Cà phê")
	click(t, tt, "Sửa danh mục")
	enter(t, tt, "Tên danh mục", "Cà phê máy")
	tt.Key(0, ui.KeyEnter)
	waitCalls(t, tt, f, "UpdateCategory", 1)
}

// Lùi bằng Shift+Tab từ cuối form dài: ô nào nhận focus thì cả ô và nhãn của nó phải hiện ra.
func TestFocusShowsLabel(t *testing.T) {
	_, tt := open(t, client.RoleManager)
	edit(t, tt, "Bạc xỉu")
	show(tt, "Thêm nhóm tùy chọn")
	uitest.Open(t, tt, "Thêm nhóm tùy chọn")
	tt.Key(0, ui.KeyEscape)
	want := []string{"Giá size 2", "Tên size 2", "Giá size 1", "Tên size 1", "Mô tả", "Danh mục", "Tên món"}
	for range 40 {
		tt.Key(ui.Shift, ui.KeyTab)
		tt.Advance(time.Second)
		name := focused(tt)
		if len(want) == 0 || name != want[0] {
			continue
		}
		want = want[1:]
		var in ui.AccessInfo
		for _, a := range tt.AccessAll() {
			if a.Focused {
				in = a
			}
		}
		if in.Bounds.H < in.UnclippedBounds.H {
			t.Errorf("ô %q bị cắt: thấy %v của %v", name, in.Bounds, in.UnclippedBounds)
		}
		label := false
		for _, a := range tt.AccessAll() {
			// Nhãn nằm ngay trên ô, cách không quá 8.
			b := a.UnclippedBounds
			if a.Role == ui.RoleText && b.X == in.UnclippedBounds.X && b.Y < in.UnclippedBounds.Y && b.Y+b.H > in.UnclippedBounds.Y-12 {
				label = !a.Offscreen && a.Bounds.H >= b.H
			}
		}
		if !label {
			t.Errorf("focus vào %q mà không thấy nhãn", name)
		}
	}
	if len(want) != 0 {
		t.Errorf("Shift+Tab không đến %q", want)
	}
}

func TestWords(t *testing.T) {
	f, tt := open(t, client.RoleManager)
	shows(t, tt, "Đang ẩn: danh mục ngừng bán", "Ngừng bán")
	missing(t, tt, "Ngừng dùng")
	tt.Resize(1024, 720)
	edit(t, tt, "Trà đào")
	within(t, tt, 1024)
	uitest.Check(t, tt)
	if v, ok := tt.AccessByRole(ui.RoleButton, "Bỏ size 1"); !ok || !tt.HasText("Bỏ") {
		t.Errorf("nút bỏ size không có chữ: %+v", v)
	}
	click(t, tt, "Đóng")
	editGroup(t, tt, "Topping")
	shows(t, tt, "Giá thêm")
	click(t, tt, "Đóng")

	f.SetMenu(client.Menu{})
	tt2 := uitest.New(t, app(fake(client.Menu{}, client.RoleManager)))
	uitest.WaitText(t, tt2, "Chưa có danh mục")
	click(t, tt2, "Nhóm tùy chọn")
	shows(t, tt2, "Ví dụ: Đường, đá, topping")
}
