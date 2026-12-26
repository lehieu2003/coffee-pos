package backend

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/lehieu2003/coffee-pos/api/client"
)

func newTestFake() *Fake {
	f := NewFake()
	f.Session.attach(func(fn func()) { fn() })
	return f
}

// managed là Fake có quản lý "chu" đang đăng nhập.
func managed() *Fake {
	f := newTestFake()
	f.SignIn(f.AddStaff("chu", "mat-khau-dai", "Chủ", client.RoleManager))
	return f
}

// wantError kiểm tra mã và trường của lỗi, dạng "duplicate_name:variants[1].name".
func wantError(t *testing.T, what string, err error, want string) {
	t.Helper()
	got := ""
	var e *Error
	switch {
	case errors.Is(err, ErrUnauthenticated):
		got = "unauthenticated"
	case errors.As(err, &e):
		got = e.Code
		if e.Field != "" {
			got += ":" + e.Field
		}
		if e.Message == "" {
			t.Errorf("%s: lỗi không có thông báo", what)
		}
	}
	if got != want {
		t.Errorf("%s: lỗi %q (%v), muốn %q", what, got, err, want)
	}
}

func TestFakeLoginAndExpiry(t *testing.T) {
	f := newTestFake()
	f.AddStaff("lan", "mat-khau-dai", "Lan", client.RoleBarista)
	_, err := f.Login(t.Context(), "lan", "sai")
	wantError(t, "sai mật khẩu", err, "invalid_credentials")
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
	f := managed()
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

// operations gọi mọi operation cần đăng nhập, theo quyền mà api/openapi.yaml ghi ở x-permission.
func operations(f *Fake) map[string]map[string]func(context.Context) error {
	var id client.ID
	return map[string]map[string]func(context.Context) error{
		"": {
			"GetMe":            func(ctx context.Context) error { _, err := f.GetMe(ctx); return err },
			"ChangeMyPassword": func(ctx context.Context) error { return f.ChangeMyPassword(ctx, "mat-khau-dai", "mat-khau-moi") },
		},
		"staff.manage": {
			"ListStaff":          func(ctx context.Context) error { _, err := f.ListStaff(ctx); return err },
			"CreateStaff":        func(ctx context.Context) error { _, err := f.CreateStaff(ctx, client.StaffCreate{}); return err },
			"UpdateStaff":        func(ctx context.Context) error { _, err := f.UpdateStaff(ctx, id, client.StaffUpdate{}); return err },
			"ResetStaffPassword": func(ctx context.Context) error { return f.ResetStaffPassword(ctx, id, "") },
		},
		"menu.read": {
			"GetMenu": func(ctx context.Context) error { _, err := f.GetMenu(ctx, true); return err },
		},
		"menu.manage": {
			"CreateCategory": func(ctx context.Context) error { _, err := f.CreateCategory(ctx, client.CategoryCreate{}); return err },
			"UpdateCategory": func(ctx context.Context) error {
				_, err := f.UpdateCategory(ctx, id, client.CategoryUpdate{})
				return err
			},
			"CreateProduct": func(ctx context.Context) error { _, err := f.CreateProduct(ctx, client.ProductCreate{}); return err },
			"UpdateProduct": func(ctx context.Context) error {
				_, err := f.UpdateProduct(ctx, id, client.ProductUpdate{})
				return err
			},
			"CreateModifierGroup": func(ctx context.Context) error {
				_, err := f.CreateModifierGroup(ctx, client.ModifierGroupCreate{})
				return err
			},
			"UpdateModifierGroup": func(ctx context.Context) error {
				_, err := f.UpdateModifierGroup(ctx, id, client.ModifierGroupUpdate{})
				return err
			},
		},
		"menu.availability": {
			"SetProductAvailability":  func(ctx context.Context) error { _, err := f.SetProductAvailability(ctx, id, true); return err },
			"SetModifierAvailability": func(ctx context.Context) error { _, err := f.SetModifierAvailability(ctx, id, true); return err },
		},
	}
}

func TestFakeNeedsLoginAndPermission(t *testing.T) {
	granted := map[client.Role][]string{
		client.RoleCashier: {"", "menu.read"},
		client.RoleServer:  {"", "menu.read"},
		client.RoleBarista: {"", "menu.read", "menu.availability"},
		client.RoleManager: {"", "menu.read", "menu.availability", "menu.manage", "staff.manage"},
	}
	for permission, ops := range operations(newTestFake()) {
		for name := range ops {
			f := newTestFake()
			wantError(t, name+" khi chưa đăng nhập", operations(f)[permission][name](t.Context()), "unauthenticated")

			f = newTestFake()
			f.AddStaff("chu", "mat-khau-dai", "Chủ", client.RoleManager)
			lan := f.AddStaff("lan", "mat-khau-dai", "Lan", client.RoleManager)
			f.SignIn(lan)
			f.Lock(lan.Id)
			wantError(t, name+" khi bị khóa", operations(f)[permission][name](t.Context()), "unauthenticated")

			for role, permissions := range granted {
				f := newTestFake()
				f.SignIn(f.AddStaff("lan", "mat-khau-dai", "Lan", role))
				err := operations(f)[permission][name](t.Context())
				if forbidden := errorCode(err) == "forbidden"; forbidden == slices.Contains(permissions, permission) {
					t.Errorf("%s gọi %s: %v", role, name, err)
				}
			}
		}
	}
}

func TestFakeStaffRules(t *testing.T) {
	f, ctx := managed(), t.Context()
	good := client.StaffCreate{Username: " lan.1 ", DisplayName: " Lan ", Roles: []client.Role{client.RoleCashier}, Password: "0123456789"}
	for name, tc := range map[string]struct {
		change func(*client.StaffCreate)
		want   string
	}{
		"tên đăng nhập ngắn": {func(b *client.StaffCreate) { b.Username = " a " }, "invalid_request:username"},
		"tên đăng nhập dài":  {func(b *client.StaffCreate) { b.Username = strings.Repeat("a", 51) }, "invalid_request:username"},
		"tên đăng nhập dấu":  {func(b *client.StaffCreate) { b.Username = "hoà" }, "invalid_request:username"},
		"tên rỗng":           {func(b *client.StaffCreate) { b.DisplayName = "  " }, "invalid_request:display_name"},
		"tên dài":            {func(b *client.StaffCreate) { b.DisplayName = strings.Repeat("ộ", 101) }, "invalid_request:display_name"},
		"không vai trò":      {func(b *client.StaffCreate) { b.Roles = nil }, "invalid_request:roles"},
		"vai trò lạ":         {func(b *client.StaffCreate) { b.Roles = []client.Role{"boss"} }, "invalid_request:roles"},
		"vai trò trùng": {func(b *client.StaffCreate) {
			b.Roles = []client.Role{client.RoleCashier, client.RoleCashier}
		}, "invalid_request:roles"},
		"mật khẩu ngắn": {func(b *client.StaffCreate) { b.Password = "ộộộộộộộộộ" }, "invalid_request:password"},
		"mật khẩu dài":  {func(b *client.StaffCreate) { b.Password = strings.Repeat("a", 129) }, "invalid_request:password"},
		"trùng tên":     {func(b *client.StaffCreate) { b.Username = "CHU" }, "duplicate_name:username"},
	} {
		body := good
		tc.change(&body)
		_, err := f.CreateStaff(ctx, body)
		wantError(t, name, err, tc.want)
	}
	lan, err := f.CreateStaff(ctx, good)
	if err != nil || !lan.Active || lan.Username != "lan.1" || lan.DisplayName != "Lan" {
		t.Fatalf("%+v, %v", lan, err)
	}
	empty, long := "", strings.Repeat("ộ", 100)
	var noRoles []client.Role
	_, err = f.UpdateStaff(ctx, lan.Id, client.StaffUpdate{})
	wantError(t, "sửa mà không gửi gì", err, "invalid_request")
	_, err = f.UpdateStaff(ctx, lan.Id, client.StaffUpdate{DisplayName: &empty})
	wantError(t, "sửa tên rỗng", err, "invalid_request:display_name")
	_, err = f.UpdateStaff(ctx, lan.Id, client.StaffUpdate{Roles: &noRoles})
	wantError(t, "bỏ hết vai trò", err, "invalid_request:roles")
	if _, err = f.UpdateStaff(ctx, lan.Id, client.StaffUpdate{DisplayName: &long}); err != nil {
		t.Errorf("tên 100 ký tự: %v", err)
	}
	wantError(t, "đặt lại mật khẩu ngắn", f.ResetStaffPassword(ctx, lan.Id, "ngan"), "invalid_request:password")
	wantError(t, "đổi mật khẩu ngắn", f.ChangeMyPassword(ctx, "mat-khau-dai", "ngan"), "invalid_request:new_password")
	wantError(t, "mật khẩu hiện tại sai", f.ChangeMyPassword(ctx, "sai", "mat-khau-moi"), "invalid_credentials:current_password")

	off := false
	_, err = f.UpdateStaff(ctx, f.me, client.StaffUpdate{Active: &off})
	wantError(t, "khóa quản lý cuối cùng", err, "last_manager")
	cashier := []client.Role{client.RoleCashier}
	_, err = f.UpdateStaff(ctx, f.me, client.StaffUpdate{Roles: &cashier})
	wantError(t, "bỏ vai trò quản lý cuối cùng", err, "last_manager")
}

// Đổi hoặc đặt lại mật khẩu của chính mình qua màn nhân viên kết thúc phiên đang dùng.
func TestFakeResetOwnPasswordEndsSession(t *testing.T) {
	f := managed()
	if err := f.ResetStaffPassword(t.Context(), f.me, "mat-khau-moi"); err != nil {
		t.Fatal(err)
	}
	_, err := f.GetMe(t.Context())
	wantError(t, "sau khi đặt lại mật khẩu", err, "unauthenticated")
}

const (
	nfd = "Ba\u0323c  xi\u0309u" // "Bạc  xỉu" dạng tổ hợp, thừa khoảng trắng
	nfc = "bạc xỉu"
)

func TestFakeNamesCompared(t *testing.T) {
	f, ctx := managed(), t.Context()
	cat, err := f.CreateCategory(ctx, client.CategoryCreate{Name: nfd, Active: false})
	if err != nil {
		t.Fatal(err)
	}
	_, err = f.CreateCategory(ctx, client.CategoryCreate{Name: nfc, Active: true})
	wantError(t, "danh mục trùng", err, "duplicate_name:name")
	if !strings.Contains(err.Error(), "ngừng dùng") {
		t.Errorf("%q không nói danh mục kia đang ngừng dùng", err)
	}
	if _, err = f.CreateCategory(ctx, client.CategoryCreate{Name: "Bác xỉu", Active: true}); err != nil {
		t.Errorf("tên khác dấu là tên khác: %v", err)
	}
	if _, err = f.UpdateCategory(ctx, cat.Id, client.CategoryUpdate{Name: "BẠC XỈU", Active: true, Version: 1}); err != nil {
		t.Errorf("đổi hoa thường của chính nó: %v", err)
	}
}

func product(category client.ID, name string, variants ...client.VariantCreate) client.ProductCreate {
	return client.ProductCreate{CategoryId: category, Name: name, Active: true, Variants: variants}
}

func size(name string, price int64) client.VariantCreate {
	return client.VariantCreate{Name: name, Price: price, Active: true}
}

func TestFakeProductRules(t *testing.T) {
	f, ctx := managed(), t.Context()
	cat, _ := f.CreateCategory(ctx, client.CategoryCreate{Name: "Cà phê", Active: true})
	group, _ := f.CreateModifierGroup(ctx, client.ModifierGroupCreate{Name: "Đá", Active: true})
	many := make([]client.VariantCreate, 21)
	for i := range many {
		many[i] = size(strings.Repeat("a", i+1), 0)
	}
	inactive := size("M", 1)
	inactive.Active = false
	for name, tc := range map[string]struct {
		body client.ProductCreate
		want string
	}{
		"không có size":     {product(cat.Id, "A"), "invalid_request:variants"},
		"size ngừng dùng":   {product(cat.Id, "A", inactive), "invalid_request:variants"},
		"quá nhiều size":    {product(cat.Id, "A", many...), "invalid_request:variants"},
		"tên rỗng":          {product(cat.Id, " ", size("M", 1)), "invalid_request:name"},
		"giá âm":            {product(cat.Id, "A", size("M", 1), size("L", -1)), "invalid_request:variants[1].price"},
		"giá quá lớn":       {product(cat.Id, "A", size("M", 100_000_001)), "invalid_request:variants[0].price"},
		"size không tên":    {product(cat.Id, "A", size("", 1)), "invalid_request:variants[0].name"},
		"size trùng tên":    {product(cat.Id, "A", size("Lớn", 1), size(" LỚN", 1)), "duplicate_name:variants[1].name"},
		"danh mục không có": {product(client.ID{9}, "A", size("M", 1)), "invalid_request:category_id"},
	} {
		_, err := f.CreateProduct(ctx, tc.body)
		wantError(t, name, err, tc.want)
	}
	for name, ids := range map[string][]client.ID{"nhóm không có": {{9}}, "nhóm trùng": {group.Id, group.Id}} {
		body := product(cat.Id, "A", size("M", 1))
		body.ModifierGroupIds = ids
		_, err := f.CreateProduct(ctx, body)
		wantError(t, name, err, "invalid_request:modifier_group_ids")
	}
	if _, err := f.CreateProduct(ctx, product(cat.Id, "A", size("M", 1))); err != nil {
		t.Fatal(err)
	}
	_, err := f.CreateProduct(ctx, product(cat.Id, "a ", size("M", 1)))
	wantError(t, "món trùng tên", err, "duplicate_name:name")
	other, _ := f.CreateCategory(ctx, client.CategoryCreate{Name: "Trà", Active: true})
	if _, err := f.CreateProduct(ctx, product(other.Id, "A", size("M", 1))); err != nil {
		t.Errorf("trùng tên ở danh mục khác: %v", err)
	}
}

func TestFakeUpdateProduct(t *testing.T) {
	f, ctx := managed(), t.Context()
	cat, _ := f.CreateCategory(ctx, client.CategoryCreate{Name: "Cà phê", Active: true})
	p, err := f.CreateProduct(ctx, product(cat.Id, "Bạc xỉu", size("M", 35000), size("L", 45000)))
	if err != nil || p.Version != 1 || p.ModifierGroupIds == nil || len(p.Variants) != 2 {
		t.Fatalf("%+v, %v", p, err)
	}
	ids := map[string]client.ID{}
	for _, v := range p.Variants {
		ids[v.Name] = v.Id
	}
	update := func(variants ...client.VariantUpdate) (client.Product, error) {
		return f.UpdateProduct(ctx, p.Id, client.ProductUpdate{CategoryId: cat.Id, Name: "Bạc xỉu", Active: true, Version: p.Version, Variants: variants})
	}
	row := func(id, name string, price int64) client.VariantUpdate {
		v := client.VariantUpdate{Name: name, Price: price, Active: true}
		if id != "" {
			v.Id = new(ids[id])
		}
		return v
	}
	find := func(name string) client.Variant {
		i := slices.IndexFunc(p.Variants, func(v client.Variant) bool { return v.Name == name })
		if i < 0 {
			t.Fatalf("không có size %q trong %+v", name, p.Variants)
		}
		return p.Variants[i]
	}

	stranger := client.VariantUpdate{Id: &client.ID{9}, Name: "S", Active: true}
	_, err = update(row("M", "M", 1), stranger)
	wantError(t, "size của món khác", err, "invalid_request:variants[1].id")

	if p, err = update(row("M", "L", 1), row("L", "M", 2)); err != nil || find("L").Id != ids["M"] || find("M").Id != ids["L"] {
		t.Fatalf("đổi chéo tên: %+v, %v", p.Variants, err)
	}
	if p, err = update(row("M", "M", 1), row("L", "L", 2)); err != nil {
		t.Fatal(err)
	}
	if p, err = update(row("M", "M", 36000)); err != nil || p.Version != 4 || find("L").Active || find("L").Id != ids["L"] {
		t.Fatalf("bỏ size L: %+v, %v", p, err)
	}
	_, err = update(row("M", "l", 1))
	wantError(t, "đổi sang tên size ngừng dùng", err, "duplicate_name:variants[0].name")
	if p, err = update(row("M", "M", 36000), row("", "l", 50000)); err != nil || find("l").Id != ids["L"] || find("l").Price != 50000 || len(p.Variants) != 2 {
		t.Fatalf("thêm lại size L: %+v, %v", p, err)
	}
	// Size vừa bị bỏ trong chính yêu cầu này cũng được dùng lại.
	if p, err = update(row("L", "L", 1), row("", "M", 2)); err != nil || find("M").Id != ids["M"] || len(p.Variants) != 2 {
		t.Fatalf("bỏ rồi thêm lại M: %+v, %v", p, err)
	}
	old := client.ProductUpdate{CategoryId: cat.Id, Name: "Bạc xỉu", Active: true, Version: 1, Variants: []client.VariantUpdate{row("M", "M", 1)}}
	_, err = f.UpdateProduct(ctx, p.Id, old)
	wantError(t, "phiên bản cũ", err, "version_conflict")
	_, err = f.UpdateProduct(ctx, client.ID{9}, old)
	wantError(t, "món không có", err, "not_found")
	version := p.Version
	if p, err = f.SetProductAvailability(ctx, p.Id, true); err != nil || !p.SoldOut || p.Version != version {
		t.Errorf("%+v, %v", p, err)
	}
	if p, err = update(row("M", "M", 1)); err != nil || !p.SoldOut {
		t.Errorf("sửa món làm mất trạng thái hết hàng: %+v, %v", p, err)
	}
}

func TestFakeModifierGroupRules(t *testing.T) {
	f, ctx := managed(), t.Context()
	half := client.ModifierCreate{Name: "50%", Active: true}
	body := client.ModifierGroupCreate{Name: "Đường", MinSelect: 1, MaxSelect: 1, Active: true}
	_, err := f.CreateModifierGroup(ctx, body)
	wantError(t, "thiếu tùy chọn", err, "invalid_request:min_select")
	body.Active = false
	if _, err = f.CreateModifierGroup(ctx, body); err != nil {
		t.Errorf("nhóm ngừng dùng không cần đủ tùy chọn: %v", err)
	}
	body.Name, body.MinSelect = "Đá", 2
	_, err = f.CreateModifierGroup(ctx, body)
	wantError(t, "tối thiểu lớn hơn tối đa", err, "invalid_request:min_select")
	body.MinSelect, body.MaxSelect = 0, 51
	_, err = f.CreateModifierGroup(ctx, body)
	wantError(t, "tối đa quá lớn", err, "invalid_request:max_select")
	body.MaxSelect, body.Modifiers = 1, []client.ModifierCreate{half, half}
	_, err = f.CreateModifierGroup(ctx, body)
	wantError(t, "tùy chọn trùng tên", err, "duplicate_name:modifiers[1].name")
	body.Name, body.Modifiers = "đường", nil
	_, err = f.CreateModifierGroup(ctx, body)
	wantError(t, "nhóm trùng tên", err, "duplicate_name:name")

	g, err := f.CreateModifierGroup(ctx, client.ModifierGroupCreate{Name: "Topping", MaxSelect: 2, Active: true, Modifiers: []client.ModifierCreate{half}})
	if err != nil {
		t.Fatal(err)
	}
	if m, err := f.SetModifierAvailability(ctx, g.Modifiers[0].Id, true); err != nil || !m.SoldOut {
		t.Errorf("%+v, %v", m, err)
	}
	update := client.ModifierGroupUpdate{Name: "Topping", MaxSelect: 2, Active: true, Version: 1}
	if g, err = f.UpdateModifierGroup(ctx, g.Id, update); err != nil || g.Modifiers[0].Active {
		t.Errorf("tùy chọn không gửi phải ngừng dùng: %+v, %v", g, err)
	}
	update.Version, update.Modifiers = 2, []client.ModifierUpdate{{Name: "50%", Active: true}}
	id := g.Modifiers[0].Id
	if g, err = f.UpdateModifierGroup(ctx, g.Id, update); err != nil || len(g.Modifiers) != 1 || g.Modifiers[0].Id != id || !g.Modifiers[0].SoldOut {
		t.Errorf("thêm lại tùy chọn: %+v, %v", g, err)
	}
	update.Version, update.Modifiers = 3, []client.ModifierUpdate{{Id: &client.ID{9}, Name: "x"}}
	_, err = f.UpdateModifierGroup(ctx, g.Id, update)
	wantError(t, "tùy chọn của nhóm khác", err, "invalid_request:modifiers[0].id")
}

func TestFakeMenuOrderAndFilter(t *testing.T) {
	f, ctx := managed(), t.Context()
	first, _ := f.CreateCategory(ctx, client.CategoryCreate{Name: "Trà", Position: 1, Active: true})
	hidden, _ := f.CreateCategory(ctx, client.CategoryCreate{Name: "Cũ", Position: 0, Active: false})
	last, _ := f.CreateCategory(ctx, client.CategoryCreate{Name: "Bánh", Position: 2, Active: true})
	sugar, _ := f.CreateModifierGroup(ctx, client.ModifierGroupCreate{Name: "Đường", Active: true, Modifiers: []client.ModifierCreate{
		{Name: "B", Position: 1, Active: true}, {Name: "A", Position: 1, Active: true}, {Name: "C", Position: 0, Active: false},
	}})
	ice, _ := f.CreateModifierGroup(ctx, client.ModifierGroupCreate{Name: "A cũ", Active: false})
	body := product(first.Id, "Trà đào", client.VariantCreate{Name: "L", Price: 2, Position: 1, Active: true},
		client.VariantCreate{Name: "M", Price: 1, Position: 0, Active: true}, client.VariantCreate{Name: "S", Active: false})
	body.ModifierGroupIds = []client.ID{sugar.Id, ice.Id}
	peach, err := f.CreateProduct(ctx, body)
	if err != nil {
		t.Fatal(err)
	}
	old, _ := f.CreateProduct(ctx, product(hidden.Id, "Món cũ", size("M", 1)))
	_, _ = f.CreateProduct(ctx, product(first.Id, "Trà chanh", size("M", 1)))
	_ = last

	full, _ := f.GetMenu(ctx, true)
	if names(full) != "Cũ,Trà,Bánh|Món cũ,Trà chanh,Trà đào|A cũ,Đường" {
		t.Errorf("menu đầy đủ = %s", names(full))
	}
	menu, _ := f.GetMenu(ctx, false)
	if names(menu) != "Trà,Bánh|Trà chanh,Trà đào|Đường" {
		t.Errorf("menu mặc định = %s", names(menu))
	}
	p := menu.Products[1]
	if len(p.Variants) != 2 || p.Variants[0].Name != "M" || len(p.ModifierGroupIds) != 1 {
		t.Errorf("món trong menu mặc định = %+v", p)
	}
	if m := menu.ModifierGroups[0].Modifiers; len(m) != 2 || m[0].Name != "A" {
		t.Errorf("tùy chọn = %+v", m)
	}

	f.SignIn(f.AddStaff("minh", "mat-khau-dai", "Minh", client.RoleBarista))
	if menu, _ := f.GetMenu(ctx, true); names(menu) != "Trà,Bánh|Trà chanh,Trà đào|Đường" {
		t.Errorf("include_inactive phải bị bỏ qua khi thiếu menu.manage: %s", names(menu))
	}
	if p, err := f.SetProductAvailability(ctx, peach.Id, true); err != nil || len(p.Variants) != 2 || len(p.ModifierGroupIds) != 1 {
		t.Errorf("phản hồi cho pha chế phải lọc như menu mặc định: %+v, %v", p, err)
	}
	_, err = f.SetProductAvailability(ctx, old.Id, true)
	wantError(t, "món ở danh mục ngừng dùng", err, "not_found")
	for _, m := range sugar.Modifiers {
		_, err := f.SetModifierAvailability(ctx, m.Id, true)
		if want := map[bool]string{true: "", false: "not_found"}[m.Active]; errorCode(err) != want {
			t.Errorf("tùy chọn %s: %v", m.Name, err)
		}
	}
}

// names tóm tắt thứ tự của menu: danh mục|món|nhóm.
func names(m client.Menu) string {
	var categories, products, groups []string
	for _, c := range m.Categories {
		categories = append(categories, c.Name)
	}
	for _, p := range m.Products {
		products = append(products, p.Name)
	}
	for _, g := range m.ModifierGroups {
		groups = append(groups, g.Name)
	}
	return strings.Join([]string{strings.Join(categories, ","), strings.Join(products, ","), strings.Join(groups, ",")}, "|")
}

func errorCode(err error) string {
	var e *Error
	if errors.As(err, &e) {
		return e.Code
	}
	return ""
}
