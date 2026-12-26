package backend

import (
	"cmp"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"reflect"
	"slices"
	"strings"
	"sync"

	"github.com/lehieu2003/coffee-pos/api/client"
)

// Fake là server giả trong bộ nhớ cho test màn hình. Nó giữ dữ liệu và trả các lỗi nghiệp vụ
// thường gặp (trùng tên, xung đột phiên bản, quản lý cuối cùng) nhưng không thay cho server thật:
// không kiểm tra quyền và giới hạn độ dài. Lỗi khác thì đặt bằng Fail.
type Fake struct {
	Session *Session

	mu       sync.Mutex
	meta     client.Meta
	staff    []client.Staff
	password map[client.ID]string
	menu     client.Menu
	me       client.ID
	expired  bool
	lastID   uint64
	fails    map[string]error
	holds    map[string]chan struct{}
	calls    []Call
}

// Call là một lần gọi Fake: ID trong đường dẫn nếu có, và nội dung yêu cầu.
type Call struct {
	Op   string
	ID   client.ID
	Body any
}

var _ API = (*Fake)(nil)

// NewFake trả về server giả chưa có nhân viên và menu.
func NewFake() *Fake {
	f := &Fake{
		meta:     client.Meta{Version: "0.1.0", MinDesktopVersion: "0.1.0"},
		password: map[client.ID]string{},
		menu:     client.Menu{Categories: []client.Category{}, Products: []client.Product{}, ModifierGroups: []client.ModifierGroup{}},
		fails:    map[string]error{},
		holds:    map[string]chan struct{}{},
	}
	f.Session = newSession(f.Logout)
	return f
}

// AddStaff thêm sẵn một nhân viên đang hoạt động.
func (f *Fake) AddStaff(username, password, displayName string, roles ...client.Role) client.Staff {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.addStaff(client.StaffCreate{Username: username, Password: password, DisplayName: displayName, Roles: roles})
}

// SignIn đặt staff là người đang đăng nhập, không qua màn đăng nhập. Gọi trên goroutine của test.
func (f *Fake) SignIn(staff client.Staff) {
	f.mu.Lock()
	f.me, f.expired = staff.Id, false
	f.mu.Unlock()
	f.Session.Staff.Set(&staff)
	f.Session.NeedsLogin.Set(false)
}

// SetMenu thay toàn bộ menu.
func (f *Fake) SetMenu(m client.Menu) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.menu = clone(m)
}

// SetMinDesktopVersion đặt phiên bản desktop tối thiểu mà getMeta trả về.
func (f *Fake) SetMinDesktopVersion(v string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.meta.MinDesktopVersion = v
}

// Expire làm phiên hết hạn: mọi operation cần đăng nhập trả ErrUnauthenticated đến khi Login lại.
func (f *Fake) Expire() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.expired = true
}

// Fail làm operation op, như "CreateStaff", luôn trả err; err nil thì chạy bình thường lại.
func (f *Fake) Fail(op string, err error) {
	checkOp(op)
	f.mu.Lock()
	defer f.mu.Unlock()
	f.fails[op] = err
}

// Hold giữ các lần gọi op chưa trả lời cho đến khi gọi release.
func (f *Fake) Hold(op string) (release func()) {
	checkOp(op)
	ch := make(chan struct{})
	f.mu.Lock()
	defer f.mu.Unlock()
	f.holds[op] = ch
	return sync.OnceFunc(func() {
		f.mu.Lock()
		defer f.mu.Unlock()
		if f.holds[op] == ch {
			delete(f.holds, op)
		}
		close(ch)
	})
}

// Calls trả về các lần gọi op theo thứ tự, kể cả lần đang bị giữ hoặc bị lỗi.
func (f *Fake) Calls(op string) []Call {
	checkOp(op)
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []Call
	for _, c := range f.calls {
		if c.Op == op {
			out = append(out, c)
		}
	}
	return out
}

func checkOp(op string) {
	if _, ok := reflect.TypeFor[API]().MethodByName(op); !ok {
		panic("backend.Fake: không có operation " + op)
	}
}

// do ghi lại lần gọi, chờ nếu op đang bị giữ, rồi trả lỗi đã đặt hoặc kết quả của reply.
func do[T any](ctx context.Context, f *Fake, call Call, reply func() (T, error)) (T, error) {
	v, err := answer(ctx, f, call, reply)
	if call.Op != "GetMeta" {
		f.Session.observe(err)
	}
	if errors.Is(err, ErrUnauthenticated) {
		f.Session.expired()
	}
	return v, err
}

func answer[T any](ctx context.Context, f *Fake, call Call, reply func() (T, error)) (T, error) {
	var zero T
	f.mu.Lock()
	f.calls = append(f.calls, call)
	hold := f.holds[call.Op]
	f.mu.Unlock()
	if hold != nil {
		select {
		case <-hold:
		case <-ctx.Done():
			return zero, ctx.Err()
		}
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if err := f.fails[call.Op]; err != nil {
		return zero, err
	}
	if f.expired && !slices.Contains([]string{"GetMeta", "Login", "Logout"}, call.Op) {
		return zero, ErrUnauthenticated
	}
	return reply()
}

func (f *Fake) newID() client.ID {
	f.lastID++
	var id client.ID
	binary.BigEndian.PutUint64(id[8:], f.lastID)
	return id
}

func fakeError(code client.ErrorCode, message, field string) error {
	return &Error{Code: string(code), Message: message, Field: field}
}

func notFound() error {
	return fakeError(client.ErrorCodeNotFound, "Không tìm thấy. Hãy tải lại.", "")
}

func conflict() error {
	return fakeError(client.ErrorCodeVersionConflict, "Người khác vừa sửa mục này. Hãy tải lại.", "")
}

func same(a, b string) bool {
	return strings.EqualFold(strings.TrimSpace(a), strings.TrimSpace(b))
}

// GetMeta trả phiên bản đã đặt.
func (f *Fake) GetMeta(ctx context.Context) (client.Meta, error) {
	meta, err := do(ctx, f, Call{Op: "GetMeta"}, func() (client.Meta, error) { return f.meta, nil })
	f.Session.observeMeta(meta, err)
	return meta, err
}

// Login kiểm tra tên và mật khẩu của nhân viên đã thêm.
func (f *Fake) Login(ctx context.Context, username, password string) (client.Staff, error) {
	body := client.LoginRequest{Username: username, Password: password}
	staff, err := do(ctx, f, Call{Op: "Login", Body: body}, func() (client.Staff, error) {
		i := slices.IndexFunc(f.staff, func(s client.Staff) bool { return same(s.Username, username) })
		if i < 0 || !f.staff[i].Active || f.password[f.staff[i].Id] != password {
			return client.Staff{}, fakeError(client.ErrorCodeInvalidCredentials, "Tên đăng nhập hoặc mật khẩu không đúng", "")
		}
		f.me, f.expired = f.staff[i].Id, false
		return clone(f.staff[i]), nil
	})
	if err == nil {
		f.Session.signedIn(staff)
	}
	return staff, err
}

// Logout kết thúc phiên, kể cả khi Fail đặt lỗi cho nó.
func (f *Fake) Logout(ctx context.Context) error {
	f.Session.signedOut()
	_, err := do(context.WithoutCancel(ctx), f, Call{Op: "Logout"}, func() (none, error) {
		f.me = client.ID{}
		return none{}, nil
	})
	return err
}

// GetMe trả nhân viên đang đăng nhập.
func (f *Fake) GetMe(ctx context.Context) (client.Staff, error) {
	return do(ctx, f, Call{Op: "GetMe"}, func() (client.Staff, error) {
		i := f.staffIndex(f.me)
		if i < 0 {
			return client.Staff{}, ErrUnauthenticated
		}
		return clone(f.staff[i]), nil
	})
}

// ChangeMyPassword đổi mật khẩu của người đang đăng nhập.
func (f *Fake) ChangeMyPassword(ctx context.Context, current, password string) error {
	body := client.ChangePasswordRequest{CurrentPassword: current, NewPassword: password}
	_, err := do(ctx, f, Call{Op: "ChangeMyPassword", Body: body}, func() (none, error) {
		if f.password[f.me] != current {
			return none{}, fakeError(client.ErrorCodeInvalidCredentials, "Mật khẩu hiện tại không đúng", "current_password")
		}
		f.password[f.me] = password
		return none{}, nil
	})
	return err
}

func (f *Fake) staffIndex(id client.ID) int {
	return slices.IndexFunc(f.staff, func(s client.Staff) bool { return s.Id == id })
}

func (f *Fake) addStaff(body client.StaffCreate) client.Staff {
	s := client.Staff{
		Id: f.newID(), Username: strings.TrimSpace(body.Username), DisplayName: strings.TrimSpace(body.DisplayName),
		Roles: slices.Clone(list(body.Roles)), Permissions: permissionsOf(body.Roles), Active: true,
	}
	f.staff = append(f.staff, s)
	f.password[s.Id] = body.Password
	return clone(s)
}

func permissionsOf(roles []client.Role) []client.Permission {
	if slices.Contains(roles, client.RoleManager) {
		return []client.Permission{client.PermissionStaffManage, client.PermissionMenuManage, client.PermissionMenuAvailability, client.PermissionMenuRead}
	}
	if slices.Contains(roles, client.RoleBarista) {
		return []client.Permission{client.PermissionMenuAvailability, client.PermissionMenuRead}
	}
	return []client.Permission{client.PermissionMenuRead}
}

// ListStaff trả nhân viên xếp theo tên.
func (f *Fake) ListStaff(ctx context.Context) ([]client.Staff, error) {
	return do(ctx, f, Call{Op: "ListStaff"}, func() ([]client.Staff, error) {
		out := []client.Staff{}
		for _, s := range f.staff {
			out = append(out, clone(s))
		}
		slices.SortStableFunc(out, func(a, b client.Staff) int {
			return cmp.Or(cmp.Compare(a.DisplayName, b.DisplayName), cmp.Compare(a.Username, b.Username))
		})
		return out, nil
	})
}

// CreateStaff thêm nhân viên.
func (f *Fake) CreateStaff(ctx context.Context, body client.StaffCreate) (client.Staff, error) {
	return do(ctx, f, Call{Op: "CreateStaff", Body: body}, func() (client.Staff, error) {
		if slices.ContainsFunc(f.staff, func(s client.Staff) bool { return same(s.Username, body.Username) }) {
			return client.Staff{}, fakeError(client.ErrorCodeDuplicateName, "Tên đăng nhập đã có", "username")
		}
		return f.addStaff(body), nil
	})
}

// UpdateStaff sửa trường được gửi.
func (f *Fake) UpdateStaff(ctx context.Context, id client.ID, body client.StaffUpdate) (client.Staff, error) {
	return do(ctx, f, Call{Op: "UpdateStaff", ID: id, Body: body}, func() (client.Staff, error) {
		i := f.staffIndex(id)
		if i < 0 {
			return client.Staff{}, notFound()
		}
		s := clone(f.staff[i])
		if body.DisplayName != nil {
			s.DisplayName = strings.TrimSpace(*body.DisplayName)
		}
		if body.Roles != nil {
			s.Roles, s.Permissions = slices.Clone(list(*body.Roles)), permissionsOf(*body.Roles)
		}
		if body.Active != nil {
			s.Active = *body.Active
		}
		manages := func(s client.Staff) bool { return s.Active && slices.Contains(s.Roles, client.RoleManager) }
		others := slices.ContainsFunc(f.staff, func(o client.Staff) bool { return o.Id != id && manages(o) })
		if manages(f.staff[i]) && !manages(s) && !others {
			return client.Staff{}, fakeError(client.ErrorCodeLastManager, "Không thể khóa hoặc bỏ vai trò của quản lý cuối cùng", "")
		}
		f.staff[i] = s
		return clone(s), nil
	})
}

// ResetStaffPassword đặt mật khẩu mới.
func (f *Fake) ResetStaffPassword(ctx context.Context, id client.ID, password string) error {
	body := client.ResetPasswordRequest{Password: password}
	_, err := do(ctx, f, Call{Op: "ResetStaffPassword", ID: id, Body: body}, func() (none, error) {
		if f.staffIndex(id) < 0 {
			return none{}, notFound()
		}
		f.password[id] = password
		return none{}, nil
	})
	return err
}

// GetMenu trả menu; mặc định bỏ mục ngừng dùng như server.
func (f *Fake) GetMenu(ctx context.Context, includeInactive bool) (client.Menu, error) {
	return do(ctx, f, Call{Op: "GetMenu", Body: includeInactive}, func() (client.Menu, error) {
		m := clone(f.menu)
		if includeInactive {
			return m, nil
		}
		categories, groups := map[client.ID]bool{}, map[client.ID]bool{}
		m.Categories = slices.DeleteFunc(m.Categories, func(c client.Category) bool {
			categories[c.Id] = c.Active
			return !c.Active
		})
		m.ModifierGroups = slices.DeleteFunc(m.ModifierGroups, func(g client.ModifierGroup) bool {
			groups[g.Id] = g.Active
			return !g.Active
		})
		for i, g := range m.ModifierGroups {
			m.ModifierGroups[i].Modifiers = slices.DeleteFunc(g.Modifiers, func(m client.Modifier) bool { return !m.Active })
		}
		m.Products = slices.DeleteFunc(m.Products, func(p client.Product) bool { return !p.Active || !categories[p.CategoryId] })
		for i, p := range m.Products {
			m.Products[i].Variants = slices.DeleteFunc(p.Variants, func(v client.Variant) bool { return !v.Active })
			m.Products[i].ModifierGroupIds = slices.DeleteFunc(p.ModifierGroupIds, func(id client.ID) bool { return !groups[id] })
		}
		return m, nil
	})
}

// CreateCategory thêm danh mục.
func (f *Fake) CreateCategory(ctx context.Context, body client.CategoryCreate) (client.Category, error) {
	return do(ctx, f, Call{Op: "CreateCategory", Body: body}, func() (client.Category, error) {
		c := client.Category{Id: f.newID(), Name: strings.TrimSpace(body.Name), Position: body.Position, Active: body.Active, Version: 1}
		if f.categoryNameTaken(c) {
			return client.Category{}, duplicateName()
		}
		f.menu.Categories = append(f.menu.Categories, c)
		return c, nil
	})
}

func duplicateName() error {
	return fakeError(client.ErrorCodeDuplicateName, "Tên này đã có", "name")
}

func (f *Fake) categoryNameTaken(c client.Category) bool {
	return slices.ContainsFunc(f.menu.Categories, func(o client.Category) bool { return o.Id != c.Id && same(o.Name, c.Name) })
}

// UpdateCategory thay nội dung danh mục.
func (f *Fake) UpdateCategory(ctx context.Context, id client.ID, body client.CategoryUpdate) (client.Category, error) {
	return do(ctx, f, Call{Op: "UpdateCategory", ID: id, Body: body}, func() (client.Category, error) {
		i := slices.IndexFunc(f.menu.Categories, func(c client.Category) bool { return c.Id == id })
		if i < 0 {
			return client.Category{}, notFound()
		}
		if f.menu.Categories[i].Version != body.Version {
			return client.Category{}, conflict()
		}
		c := client.Category{Id: id, Name: strings.TrimSpace(body.Name), Position: body.Position, Active: body.Active, Version: body.Version + 1}
		if f.categoryNameTaken(c) {
			return client.Category{}, duplicateName()
		}
		f.menu.Categories[i] = c
		return c, nil
	})
}

func (f *Fake) productIndex(id client.ID) int {
	return slices.IndexFunc(f.menu.Products, func(p client.Product) bool { return p.Id == id })
}

func (f *Fake) productNameTaken(p client.Product) bool {
	return slices.ContainsFunc(f.menu.Products, func(o client.Product) bool {
		return o.Id != p.Id && o.CategoryId == p.CategoryId && same(o.Name, p.Name)
	})
}

// CreateProduct thêm món.
func (f *Fake) CreateProduct(ctx context.Context, body client.ProductCreate) (client.Product, error) {
	return do(ctx, f, Call{Op: "CreateProduct", Body: body}, func() (client.Product, error) {
		p := client.Product{
			Id: f.newID(), CategoryId: body.CategoryId, Name: strings.TrimSpace(body.Name), Description: body.Description,
			Position: body.Position, Active: body.Active, Version: 1,
			Variants: []client.Variant{}, ModifierGroupIds: slices.Clone(list(body.ModifierGroupIds)),
		}
		if f.productNameTaken(p) {
			return client.Product{}, duplicateName()
		}
		for _, v := range body.Variants {
			p.Variants = append(p.Variants, client.Variant{Id: f.newID(), Name: v.Name, Price: v.Price, Position: v.Position, Active: v.Active})
		}
		f.menu.Products = append(f.menu.Products, p)
		return clone(p), nil
	})
}

// UpdateProduct thay nội dung món; size không được gửi thì ngừng dùng.
func (f *Fake) UpdateProduct(ctx context.Context, id client.ID, body client.ProductUpdate) (client.Product, error) {
	return do(ctx, f, Call{Op: "UpdateProduct", ID: id, Body: body}, func() (client.Product, error) {
		i := f.productIndex(id)
		if i < 0 {
			return client.Product{}, notFound()
		}
		old := f.menu.Products[i]
		if old.Version != body.Version {
			return client.Product{}, conflict()
		}
		p := client.Product{
			Id: id, CategoryId: body.CategoryId, Name: strings.TrimSpace(body.Name), Description: body.Description,
			Position: body.Position, Active: body.Active, SoldOut: old.SoldOut, Version: old.Version + 1,
			Variants: []client.Variant{}, ModifierGroupIds: slices.Clone(list(body.ModifierGroupIds)),
		}
		if f.productNameTaken(p) {
			return client.Product{}, duplicateName()
		}
		sent := map[client.ID]bool{}
		for _, v := range body.Variants {
			variant := client.Variant{Name: v.Name, Price: v.Price, Position: v.Position, Active: v.Active}
			if v.Id != nil {
				variant.Id = *v.Id
			} else {
				variant.Id = f.newID()
			}
			sent[variant.Id] = true
			p.Variants = append(p.Variants, variant)
		}
		for _, v := range old.Variants {
			if !sent[v.Id] {
				v.Active = false
				p.Variants = append(p.Variants, v)
			}
		}
		f.menu.Products[i] = p
		return clone(p), nil
	})
}

// SetProductAvailability đánh dấu món hết hàng hoặc còn hàng.
func (f *Fake) SetProductAvailability(ctx context.Context, id client.ID, soldOut bool) (client.Product, error) {
	return do(ctx, f, Call{Op: "SetProductAvailability", ID: id, Body: soldOut}, func() (client.Product, error) {
		i := f.productIndex(id)
		if i < 0 {
			return client.Product{}, notFound()
		}
		f.menu.Products[i].SoldOut = soldOut
		return clone(f.menu.Products[i]), nil
	})
}

func (f *Fake) groupNameTaken(g client.ModifierGroup) bool {
	return slices.ContainsFunc(f.menu.ModifierGroups, func(o client.ModifierGroup) bool { return o.Id != g.Id && same(o.Name, g.Name) })
}

// CreateModifierGroup thêm nhóm tùy chọn.
func (f *Fake) CreateModifierGroup(ctx context.Context, body client.ModifierGroupCreate) (client.ModifierGroup, error) {
	return do(ctx, f, Call{Op: "CreateModifierGroup", Body: body}, func() (client.ModifierGroup, error) {
		g := client.ModifierGroup{
			Id: f.newID(), Name: strings.TrimSpace(body.Name), MinSelect: body.MinSelect, MaxSelect: body.MaxSelect,
			Active: body.Active, Version: 1, Modifiers: []client.Modifier{},
		}
		if f.groupNameTaken(g) {
			return client.ModifierGroup{}, duplicateName()
		}
		for _, m := range body.Modifiers {
			g.Modifiers = append(g.Modifiers, client.Modifier{Id: f.newID(), Name: m.Name, Price: m.Price, Position: m.Position, Active: m.Active})
		}
		f.menu.ModifierGroups = append(f.menu.ModifierGroups, g)
		return clone(g), nil
	})
}

// UpdateModifierGroup thay nội dung nhóm; tùy chọn không được gửi thì ngừng dùng.
func (f *Fake) UpdateModifierGroup(ctx context.Context, id client.ID, body client.ModifierGroupUpdate) (client.ModifierGroup, error) {
	return do(ctx, f, Call{Op: "UpdateModifierGroup", ID: id, Body: body}, func() (client.ModifierGroup, error) {
		i := slices.IndexFunc(f.menu.ModifierGroups, func(g client.ModifierGroup) bool { return g.Id == id })
		if i < 0 {
			return client.ModifierGroup{}, notFound()
		}
		old := f.menu.ModifierGroups[i]
		if old.Version != body.Version {
			return client.ModifierGroup{}, conflict()
		}
		g := client.ModifierGroup{
			Id: id, Name: strings.TrimSpace(body.Name), MinSelect: body.MinSelect, MaxSelect: body.MaxSelect,
			Active: body.Active, Version: old.Version + 1, Modifiers: []client.Modifier{},
		}
		if f.groupNameTaken(g) {
			return client.ModifierGroup{}, duplicateName()
		}
		soldOut, sent := map[client.ID]bool{}, map[client.ID]bool{}
		for _, m := range old.Modifiers {
			soldOut[m.Id] = m.SoldOut
		}
		for _, m := range body.Modifiers {
			modifier := client.Modifier{Name: m.Name, Price: m.Price, Position: m.Position, Active: m.Active}
			if m.Id != nil {
				modifier.Id, modifier.SoldOut = *m.Id, soldOut[*m.Id]
			} else {
				modifier.Id = f.newID()
			}
			sent[modifier.Id] = true
			g.Modifiers = append(g.Modifiers, modifier)
		}
		for _, m := range old.Modifiers {
			if !sent[m.Id] {
				m.Active = false
				g.Modifiers = append(g.Modifiers, m)
			}
		}
		f.menu.ModifierGroups[i] = g
		return clone(g), nil
	})
}

// SetModifierAvailability đánh dấu tùy chọn hết hàng hoặc còn hàng.
func (f *Fake) SetModifierAvailability(ctx context.Context, id client.ID, soldOut bool) (client.Modifier, error) {
	return do(ctx, f, Call{Op: "SetModifierAvailability", ID: id, Body: soldOut}, func() (client.Modifier, error) {
		for _, g := range f.menu.ModifierGroups {
			for i := range g.Modifiers {
				if g.Modifiers[i].Id == id {
					g.Modifiers[i].SoldOut = soldOut
					return g.Modifiers[i], nil
				}
			}
		}
		return client.Modifier{}, notFound()
	})
}

// clone chép sâu v, để test và màn hình không sửa nhầm dữ liệu của Fake.
func clone[T any](v T) T {
	data, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	var out T
	if err := json.Unmarshal(data, &out); err != nil {
		panic(err)
	}
	return out
}
