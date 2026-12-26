package backend

import (
	"slices"
	"strings"
	"testing"

	"github.com/lehieu2003/coffee-pos/api/client"
)

// Server kiểm tra toàn bộ body theo schema trước khi đọc database: rồi mới đến 404, version_conflict và nội dung.
func TestFakeChecksInServerOrder(t *testing.T) {
	f := managed()
	ctx := t.Context()
	none := client.ID{15: 200}
	category, err := f.CreateCategory(ctx, client.CategoryCreate{Name: "Cà phê", Active: true})
	if err != nil {
		t.Fatal(err)
	}
	other, err := f.CreateCategory(ctx, client.CategoryCreate{Name: "Trà", Active: true})
	if err != nil {
		t.Fatal(err)
	}
	created, err := f.CreateProduct(ctx, product(category.Id, "Đen", size("M", 1)))
	if err != nil {
		t.Fatal(err)
	}
	group, err := f.CreateModifierGroup(ctx, client.ModifierGroupCreate{Name: "Đường", Active: true, MaxSelect: 1})
	if err != nil {
		t.Fatal(err)
	}

	for _, tc := range []struct {
		what, want string
		id         client.ID
		body       client.CategoryUpdate
	}{
		{"danh mục lạ, tên rỗng", "invalid_request:name", none, client.CategoryUpdate{Name: " ", Version: 1}},
		{"danh mục lạ, thứ tự sai", "invalid_request:position", none, client.CategoryUpdate{Name: "A", Position: -1, Version: 1}},
		{"danh mục lạ, version sai", "invalid_request:version", none, client.CategoryUpdate{Name: "A"}},
		{"danh mục lạ, tên trùng", "not_found", none, client.CategoryUpdate{Name: "Trà", Version: 1}},
		{"danh mục cũ, tên rỗng", "invalid_request:name", category.Id, client.CategoryUpdate{Version: 9}},
		{"danh mục cũ, tên trùng", "version_conflict", category.Id, client.CategoryUpdate{Name: other.Name, Version: 9}},
	} {
		_, err := f.UpdateCategory(ctx, tc.id, tc.body)
		wantError(t, tc.what, err, tc.want)
	}

	update := func(change func(*client.ProductUpdate)) client.ProductUpdate {
		id := created.Variants[0].Id
		body := client.ProductUpdate{CategoryId: category.Id, Name: "Đen", Active: true, Version: 9, Variants: []client.VariantUpdate{{Id: &id, Name: "M", Active: true}}}
		change(&body)
		return body
	}
	for _, tc := range []struct {
		what, want string
		id         client.ID
		body       client.ProductUpdate
	}{
		{"món lạ, giá sai", "invalid_request:variants[0].price", none, update(func(p *client.ProductUpdate) { p.Variants[0].Price = -1 })},
		{"món lạ, không có size", "invalid_request:variants", none, update(func(p *client.ProductUpdate) { p.Variants = nil })},
		{"món cũ, mô tả dài", "invalid_request:description", created.Id, update(func(p *client.ProductUpdate) { p.Description = strings.Repeat("a", 501) })},
		{"món cũ, nhóm trùng", "invalid_request:modifier_group_ids", created.Id, update(func(p *client.ProductUpdate) { p.ModifierGroupIds = []client.ID{none, none} })},
		{"món cũ, danh mục lạ", "version_conflict", created.Id, update(func(p *client.ProductUpdate) { p.CategoryId = none })},
		{"món cũ, size lạ", "version_conflict", created.Id, update(func(p *client.ProductUpdate) { p.Variants[0].Id = &none })},
		{"món cũ, mọi size ngừng bán", "version_conflict", created.Id, update(func(p *client.ProductUpdate) { p.Variants[0].Active = false })},
		// Lỗi schema ở size sau đứng trước lỗi nội dung ở size trước.
		{"danh mục lạ, tên size sau rỗng", "invalid_request:variants[1].name", created.Id, update(func(p *client.ProductUpdate) {
			p.Version, p.CategoryId = 1, none
			p.Variants = append(p.Variants, client.VariantUpdate{})
		})},
	} {
		_, err := f.UpdateProduct(ctx, tc.id, tc.body)
		wantError(t, tc.what, err, tc.want)
	}

	for _, tc := range []struct {
		what, want string
		id         client.ID
		body       client.ModifierGroupUpdate
	}{
		{"nhóm lạ, số chọn sai", "invalid_request:max_select", none, client.ModifierGroupUpdate{Name: "A", MaxSelect: 51, Version: 1}},
		{"nhóm lạ, tối thiểu hơn tối đa", "not_found", none, client.ModifierGroupUpdate{Name: "A", MinSelect: 1, Version: 1}},
		{"nhóm cũ, tùy chọn không tên", "invalid_request:modifiers[0].name", group.Id, client.ModifierGroupUpdate{Name: "A", Version: 9, Modifiers: []client.ModifierUpdate{{}}}},
		{"nhóm cũ, tối thiểu hơn tối đa", "version_conflict", group.Id, client.ModifierGroupUpdate{Name: "A", MinSelect: 1, Version: 9}},
	} {
		_, err := f.UpdateModifierGroup(ctx, tc.id, tc.body)
		wantError(t, tc.what, err, tc.want)
	}

	// Nhiều lỗi nội dung cùng lúc: quy tắc chỉ cần nội dung gửi lên, các dòng con, rồi mới đến danh mục, tên trùng và nhóm.
	if _, err := f.CreateProduct(ctx, product(category.Id, "Sữa", size("M", 1))); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		what, want string
		change     func(*client.ProductUpdate)
	}{
		{"mọi size ngừng bán, danh mục lạ", "invalid_request:variants", func(p *client.ProductUpdate) {
			p.Variants[0].Active, p.CategoryId = false, none
		}},
		{"size lạ, danh mục lạ", "invalid_request:variants[0].id", func(p *client.ProductUpdate) { p.Variants[0].Id, p.CategoryId = &none, none }},
		{"tên trùng, nhóm lạ", "duplicate_name:name", func(p *client.ProductUpdate) { p.Name, p.ModifierGroupIds = "Sữa", []client.ID{none} }},
	} {
		_, err := f.UpdateProduct(ctx, created.Id, update(func(p *client.ProductUpdate) { p.Version = 1; tc.change(p) }))
		wantError(t, tc.what, err, tc.want)
	}
	_, err = f.UpdateModifierGroup(ctx, group.Id, client.ModifierGroupUpdate{Name: "A", MinSelect: 1, Version: 1, Modifiers: []client.ModifierUpdate{{Id: &none, Name: "B"}}})
	wantError(t, "tối thiểu hơn tối đa, tùy chọn lạ", err, "invalid_request:min_select")

	blank := ""
	_, err = f.UpdateStaff(ctx, none, client.StaffUpdate{DisplayName: &blank})
	wantError(t, "nhân viên lạ, tên rỗng", err, "invalid_request:display_name")
	_, err = f.UpdateStaff(ctx, none, client.StaffUpdate{})
	wantError(t, "nhân viên lạ, không có gì để sửa", err, "invalid_request")
	wantError(t, "nhân viên lạ, mật khẩu ngắn", f.ResetStaffPassword(ctx, none, "ngan"), "invalid_request:password")
	wantError(t, "mật khẩu cũ sai, mới quá ngắn", f.ChangeMyPassword(ctx, "sai", "ngan"), "invalid_request:new_password")
	wantError(t, "mật khẩu cũ quá dài", f.ChangeMyPassword(ctx, strings.Repeat("a", 129), "mat-khau-moi"), "invalid_request:current_password")
}

func TestFakePasswordRules(t *testing.T) {
	// Cùng một mật khẩu, gõ bằng dấu dựng sẵn và bằng dấu rời.
	const composed, decomposed = "m\u1eadt-kh\u1ea9u-d\u00e0i", "ma\u0323\u0302t-kha\u0302\u0309u-da\u0300i"
	ctx := t.Context()
	f := managed()
	lan, err := f.CreateStaff(ctx, client.StaffCreate{
		Username: "lan", DisplayName: "Lan", Password: decomposed, Roles: []client.Role{client.RoleCashier},
	})
	if err != nil {
		t.Fatal(err)
	}
	// Giới hạn độ dài tính sau khi chuẩn hóa: 9 chữ dựng sẵn là quá ngắn dù gửi lên thành 18 ký tự.
	wantError(t, "ngắn sau khi chuẩn hóa", f.ResetStaffPassword(ctx, lan.Id, strings.Repeat("a\u0300", 9)), "invalid_request:password")
	wantError(t, "vừa đủ sau khi chuẩn hóa", f.ResetStaffPassword(ctx, lan.Id, strings.Repeat("a\u0300", 128)), "")
	wantError(t, "đặt lại", f.ResetStaffPassword(ctx, lan.Id, decomposed), "")

	_, err = f.Login(ctx, "lan", composed)
	wantError(t, "đăng nhập bằng dạng khác", err, "")
	wantError(t, "đổi bằng dạng khác", f.ChangeMyPassword(ctx, composed, decomposed+"-2"), "")
	_, err = f.Login(ctx, "lan", composed+"-2")
	wantError(t, "đăng nhập bằng mật khẩu mới", err, "")

	f.AddStaff("hoa", decomposed, "Hoa", client.RoleCashier)
	_, err = f.Login(ctx, "hoa", composed)
	wantError(t, "nhân viên thêm sẵn", err, "")

	for _, tc := range []struct{ what, username, password, want string }{
		{"mật khẩu 128 ký tự", "lan", strings.Repeat("a", 128), "invalid_credentials"},
		{"mật khẩu 129 ký tự", "lan", strings.Repeat("a", 129), "invalid_request:password"},
		{"mật khẩu rỗng", "lan", "", "invalid_request:password"},
		{"tên rỗng", " ", "x", "invalid_request:username"},
		{"tên 101 ký tự", strings.Repeat("a", 101), "x", "invalid_request:username"},
	} {
		_, err := f.Login(ctx, tc.username, tc.password)
		wantError(t, tc.what, err, tc.want)
	}
	if calls := f.Calls("Login"); !slices.ContainsFunc(calls, func(c Call) bool { return c.Body.(client.LoginRequest).Password == composed }) {
		t.Error("Call không giữ đúng nội dung đã gửi")
	}
}
