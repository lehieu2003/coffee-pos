package backend

import (
	"cmp"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"sync"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"

	"github.com/lehieu2003/coffee-pos/api/client"
)

// Fake là server giả trong bộ nhớ cho test màn hình. Nó giữ dữ liệu và theo các quy tắc của api/openapi.yaml:
// đăng nhập, quyền, giới hạn từng trường, trùng tên, thứ tự, lọc mục ngừng dùng và xung đột phiên bản.
// Thứ tự kiểm tra cũng như server: phiên, quyền, toàn bộ nội dung theo schema, not_found, version_conflict, rồi các
// quy tắc cần dữ liệu đang có như trùng tên.
//
// Những gì Fake không giả lập:
//   - Mỗi Fake chỉ có một phiên, nên không thấy được phiên ở máy khác mất hiệu lực.
//   - too_many_attempts, payload_too_large và lỗi 5xx: đặt bằng Fail.
//   - Tên xếp theo mã Unicode; server thật có thể xếp theo bảng chữ cái tiếng Việt.
//   - request_id, nhật ký và giới hạn version của kiểu int64.
//   - AddStaff và SetMenu nhận dữ liệu như được đưa, không kiểm tra.
type Fake struct {
	Session *Session

	mu       sync.Mutex
	meta     client.Meta
	staff    []client.Staff
	password map[client.ID]string
	menu     client.Menu
	me       client.ID
	// token là phiên mà app đang giữ, 0 khi không có. Mỗi lần đăng nhập là một số mới.
	token   int
	logins  int
	expired bool
	lastID  uint64
	fails   map[string]error
	holds   map[string]chan struct{}
	calls   []Call
}

// Call là một lần gọi Fake: ID trong đường dẫn nếu có, và nội dung yêu cầu.
type Call struct {
	Op   string
	ID   client.ID
	Body any
}

// permissions là x-permission của từng operation trong hợp đồng; rỗng thì chỉ cần đăng nhập.
var permissions = map[string]client.Permission{
	"GetMe":                   "",
	"ChangeMyPassword":        "",
	"ListStaff":               client.PermissionStaffManage,
	"CreateStaff":             client.PermissionStaffManage,
	"UpdateStaff":             client.PermissionStaffManage,
	"ResetStaffPassword":      client.PermissionStaffManage,
	"GetMenu":                 client.PermissionMenuRead,
	"CreateCategory":          client.PermissionMenuManage,
	"UpdateCategory":          client.PermissionMenuManage,
	"CreateProduct":           client.PermissionMenuManage,
	"UpdateProduct":           client.PermissionMenuManage,
	"SetProductAvailability":  client.PermissionMenuAvailability,
	"CreateModifierGroup":     client.PermissionMenuManage,
	"UpdateModifierGroup":     client.PermissionMenuManage,
	"SetModifierAvailability": client.PermissionMenuAvailability,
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
	f.Session = newSession(f.Logout, func(ctx context.Context) { _, _ = f.GetMeta(ctx) }, f.GetMe)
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
	f.open(staff.Id)
	f.mu.Unlock()
	f.Session.mu.Lock()
	visit := f.Session.turnLocked(staff.Id, true)
	f.Session.mu.Unlock()
	f.Session.setStaff(&staff, visit)
}

// open mở phiên mới cho id.
func (f *Fake) open(id client.ID) {
	f.logins++
	f.me, f.token, f.expired = id, f.logins, false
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

// Lock khóa một nhân viên, như khi quản lý khác vừa khóa; phiên của người đó mất hiệu lực.
func (f *Fake) Lock(id client.ID) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.staff[f.staffIndex(id)].Active = false
}

// SetRoles đổi vai trò của một nhân viên, như khi quản lý khác vừa đổi. App chỉ biết khi đăng nhập lại.
func (f *Fake) SetRoles(id client.ID, roles ...client.Role) {
	f.mu.Lock()
	defer f.mu.Unlock()
	s := &f.staff[f.staffIndex(id)]
	s.Roles, s.Permissions = slices.Clone(roles), permissionsOf(roles)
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
// Trong Run, yêu cầu gặp lúc hết phiên được gửi lại như với server thật, và mỗi lần gửi là một Call.
func do[T any](ctx context.Context, f *Fake, call Call, reply func() (T, error)) (T, error) {
	if _, needsLogin := permissions[call.Op]; !needsLogin {
		return answer(ctx, f, 0, call, reply)
	}
	writes := func() bool { return !strings.HasPrefix(call.Op, "Get") && !strings.HasPrefix(call.Op, "List") }
	return authorized(ctx, f.Session, writes, func() (int, loginState) {
		f.mu.Lock()
		defer f.mu.Unlock()
		return f.token, f.Session.currentLogin()
	}, func(ctx context.Context, token int) (T, error) { return answer(ctx, f, token, call, reply) })
}

func answer[T any](ctx context.Context, f *Fake, token int, call Call, reply func() (T, error)) (T, error) {
	f.mu.Lock()
	f.calls = append(f.calls, call)
	hold := f.holds[call.Op]
	f.mu.Unlock()
	if hold != nil {
		select {
		case <-hold:
		case <-ctx.Done():
			var zero T
			return zero, ctx.Err()
		}
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	v, err := f.check(token, call.Op, reply)
	if call.Op != "GetMeta" {
		f.Session.observe(err)
	}
	if errors.Is(err, ErrUnauthenticated) && token != 0 && token == f.token {
		f.token = 0
		f.Session.expired()
	}
	return v, err
}

// check làm việc của server: lỗi đã đặt, đăng nhập, quyền, rồi reply.
func (f *Fake) check[T any](token int, op string, reply func() (T, error)) (T, error) {
	var zero T
	if err := f.fails[op]; err != nil {
		return zero, err
	}
	if permission, needsLogin := permissions[op]; needsLogin {
		i := f.staffIndex(f.me)
		if token == 0 || token != f.token || f.expired || i < 0 || !f.staff[i].Active {
			return zero, ErrUnauthenticated
		}
		if permission != "" && !f.can(permission) {
			return zero, fakeError(client.ErrorCodeForbidden, "Bạn không có quyền làm việc này.", "")
		}
	}
	return reply()
}

// can cho biết người đang đăng nhập có quyền không, theo vai trò hiện tại của họ.
func (f *Fake) can(permission client.Permission) bool {
	i := f.staffIndex(f.me)
	return i >= 0 && slices.Contains(f.staff[i].Permissions, permission)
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

func invalid(message, field string) error {
	return fakeError(client.ErrorCodeInvalidRequest, message, field)
}

func notFound() error {
	return fakeError(client.ErrorCodeNotFound, "Không tìm thấy. Hãy tải lại.", "")
}

func conflict() error {
	return fakeError(client.ErrorCodeVersionConflict, "Người khác vừa sửa mục này. Hãy tải lại.", "")
}

// checkName cắt khoảng trắng hai đầu tên và kiểm tra độ dài theo ký tự Unicode.
func checkName(name *string, field string) error {
	*name = strings.TrimSpace(*name)
	if n := utf8.RuneCountInString(*name); n < 1 || n > 100 {
		return invalid("Tên phải có từ 1 đến 100 ký tự.", field)
	}
	return nil
}

// checkPassword đưa mật khẩu mới về NFC như server rồi kiểm tra độ dài.
func checkPassword(password *string, field string) error {
	*password = norm.NFC.String(*password)
	if n := utf8.RuneCountInString(*password); n < 10 || n > 128 {
		return invalid("Mật khẩu phải có từ 10 đến 128 ký tự.", field)
	}
	return nil
}

// checkCurrentPassword là checkPassword cho mật khẩu đang dùng: ngắn vẫn được kiểm tra, để trả invalid_credentials.
func checkCurrentPassword(password *string, field string) error {
	*password = norm.NFC.String(*password)
	if n := utf8.RuneCountInString(*password); n < 1 || n > 128 {
		return invalid("Mật khẩu phải có từ 1 đến 128 ký tự.", field)
	}
	return nil
}

func checkRoles(roles []client.Role) error {
	seen := map[client.Role]bool{}
	for _, role := range roles {
		if !role.Valid() || seen[role] {
			return invalid("Vai trò không hợp lệ.", "roles")
		}
		seen[role] = true
	}
	if len(roles) == 0 {
		return invalid("Hãy chọn ít nhất một vai trò.", "roles")
	}
	return nil
}

var usernamePattern = regexp.MustCompile(`^[A-Za-z0-9._-]{2,50}$`)

// GetMeta trả phiên bản đã đặt.
func (f *Fake) GetMeta(ctx context.Context) (client.Meta, error) {
	meta, err := do(ctx, f, Call{Op: "GetMeta"}, func() (client.Meta, error) { return f.meta, nil })
	f.Session.observeMeta(meta, err)
	return meta, err
}

// Login kiểm tra tên và mật khẩu của nhân viên đã thêm.
func (f *Fake) Login(ctx context.Context, username, password string) (client.Staff, error) {
	body := client.LoginRequest{Username: username, Password: password}
	return do(ctx, f, Call{Op: "Login", Body: body}, func() (client.Staff, error) {
		username := username
		if err := cmp.Or(checkName(&username, "username"), checkCurrentPassword(&password, "password")); err != nil {
			return client.Staff{}, err
		}
		i := slices.IndexFunc(f.staff, func(s client.Staff) bool { return strings.EqualFold(s.Username, username) })
		if i < 0 || !f.staff[i].Active || f.password[f.staff[i].Id] != password {
			return client.Staff{}, fakeError(client.ErrorCodeInvalidCredentials, "Tên đăng nhập hoặc mật khẩu không đúng", "")
		}
		f.open(f.staff[i].Id)
		f.Session.signedIn(clone(f.staff[i]))
		return clone(f.staff[i]), nil
	})
}

// Logout kết thúc phiên, kể cả khi Fail đặt lỗi cho nó.
func (f *Fake) Logout(ctx context.Context) error {
	f.mu.Lock()
	f.me, f.token = client.ID{}, 0
	f.Session.signedOut()
	f.mu.Unlock()
	_, err := do(context.WithoutCancel(ctx), f, Call{Op: "Logout"}, func() (none, error) { return none{}, nil })
	return err
}

// GetMe trả nhân viên đang đăng nhập.
func (f *Fake) GetMe(ctx context.Context) (client.Staff, error) {
	return do(ctx, f, Call{Op: "GetMe"}, func() (client.Staff, error) {
		return clone(f.staff[f.staffIndex(f.me)]), nil
	})
}

// ChangeMyPassword đổi mật khẩu của người đang đăng nhập.
func (f *Fake) ChangeMyPassword(ctx context.Context, current, password string) error {
	body := client.ChangePasswordRequest{CurrentPassword: current, NewPassword: password}
	_, err := do(ctx, f, Call{Op: "ChangeMyPassword", Body: body}, func() (none, error) {
		if err := cmp.Or(checkCurrentPassword(&current, "current_password"), checkPassword(&password, "new_password")); err != nil {
			return none{}, err
		}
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
	f.password[s.Id] = norm.NFC.String(body.Password)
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
		body.Username = strings.TrimSpace(body.Username)
		if !usernamePattern.MatchString(body.Username) {
			return client.Staff{}, invalid("Tên đăng nhập có 2 đến 50 ký tự, chỉ gồm chữ không dấu, số và . _ -", "username")
		}
		if err := cmp.Or(checkName(&body.DisplayName, "display_name"), checkRoles(body.Roles), checkPassword(&body.Password, "password")); err != nil {
			return client.Staff{}, err
		}
		if slices.ContainsFunc(f.staff, func(s client.Staff) bool { return strings.EqualFold(s.Username, body.Username) }) {
			return client.Staff{}, fakeError(client.ErrorCodeDuplicateName, "Tên đăng nhập đã có", "username")
		}
		return f.addStaff(body), nil
	})
}

// UpdateStaff sửa trường được gửi.
func (f *Fake) UpdateStaff(ctx context.Context, id client.ID, body client.StaffUpdate) (client.Staff, error) {
	return do(ctx, f, Call{Op: "UpdateStaff", ID: id, Body: body}, func() (client.Staff, error) {
		if body.DisplayName == nil && body.Roles == nil && body.Active == nil {
			return client.Staff{}, invalid("Không có gì để sửa.", "")
		}
		name := ""
		if body.DisplayName != nil {
			name = *body.DisplayName
			if err := checkName(&name, "display_name"); err != nil {
				return client.Staff{}, err
			}
		}
		if body.Roles != nil {
			if err := checkRoles(*body.Roles); err != nil {
				return client.Staff{}, err
			}
		}
		i := f.staffIndex(id)
		if i < 0 {
			return client.Staff{}, notFound()
		}
		s := clone(f.staff[i])
		if body.DisplayName != nil {
			s.DisplayName = name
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
		if err := checkPassword(&password, "password"); err != nil {
			return none{}, err
		}
		if f.staffIndex(id) < 0 {
			return none{}, notFound()
		}
		f.password[id] = password
		f.expired = f.expired || id == f.me
		return none{}, nil
	})
	return err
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
