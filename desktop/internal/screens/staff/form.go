package staff

import (
	"context"
	"errors"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"golang.org/x/text/unicode/norm"

	"github.com/lehieu2003/coffee-pos/api/client"
	"github.com/lehieu2003/coffee-pos/desktop/internal/backend"
	"github.com/lehieu2003/coffee-pos/desktop/internal/icon"
	"github.com/lehieu2003/coffee-pos/desktop/internal/look"
)

const (
	maxName      = 100
	minPassword  = 10
	maxPassword  = 128
	lengthRule   = "Từ 10 đến 128 ký tự"
	usernameRule = "2 đến 50 ký tự: chữ không dấu, số, dấu . _ -"
)

var usernamePattern = regexp.MustCompile(`^[A-Za-z0-9._-]{2,50}$`)

// roles là các vai trò theo thứ tự hiện, kèm việc mà vai trò đó làm được.
var roles = []struct {
	role       client.Role
	name, does string
}{
	{client.RoleCashier, "Thu ngân", "Bán hàng, thu tiền, tra cứu đơn"},
	{client.RoleBarista, "Pha chế", "Làm món, báo món hết hàng"},
	{client.RoleServer, "Giao đồ", "Giao đồ, gọi và thu thiết bị báo"},
	{client.RoleManager, "Quản lý", "Làm mọi việc, gồm quản lý nhân viên và menu"},
}

func roleNames(have []client.Role) string {
	var names []string
	for _, r := range roles {
		if slices.Contains(have, r.role) {
			names = append(names, r.name)
		}
	}
	return strings.Join(names, ", ")
}

// field là một ô nhận lỗi từ server theo tên trong hợp đồng.
type field struct {
	name    string
	failure *ui.Signal[string]
	input   ui.Element
}

// form là phần chung của các khung chi tiết.
type form struct {
	x     *screen
	panel ui.Element
	// busy là true khi có yêu cầu của khung chưa trả lời: ô chỉ đọc, và không rời khung được.
	busy *ui.Signal[bool]
	// saving là busy của riêng nút chính.
	saving  *ui.Signal[bool]
	failure *ui.Signal[string]
	fields  []*field
	submit  ui.Element

	dirty func() bool
	// rebase nhận dữ liệu mới của người đang mở mà không đụng đến phần đang sửa.
	rebase func(client.Staff)
}

func (x *screen) newForm() *form {
	f := &form{
		x: x, busy: ui.NewSignal(false), saving: ui.NewSignal(false), failure: ui.NewSignal(""),
		dirty: func() bool { return false }, rebase: func(client.Staff) {},
	}
	x.form = f
	return f
}

// detail dựng khung: nội dung cuộn được, lỗi chung và các nút luôn nhìn thấy ở dưới.
func (f *form) detail(title string, save look.Action, back func(), body func()) {
	save.Busy = f.saving
	f.panel = look.Detail(title, func() { f.x.goTo(detail{}) }, body, func() {
		ui.Column().Style(s.Width(s.Fill), s.Gap(look.Space12)).Children(func() {
			ui.Show(func() bool { return f.failure.Get() != "" }, func() {
				look.Notice(look.Critical, icon.WarningCircle, f.failure)
			})
			ui.Row().Style(s.Width(s.Fill), s.Justify(s.End), s.Gap(look.Space12)).Children(func() {
				if back != nil {
					look.Secondary(look.Action{Label: "Quay lại", OnClick: back}).Disabled(f.busy)
				}
				f.submit = look.Primary(save).Disabled(f.busy)
			})
		})
	})
}

// focus đưa con trỏ vào ô đầu tiên.
func (f *form) focus() {
	if len(f.fields) > 0 {
		f.fields[0].input.Focus()
	}
}

func (f *form) field(name string) *field {
	v := &field{name: name, failure: ui.NewSignal("")}
	f.fields = append(f.fields, v)
	return v
}

func (f *form) text(name, label string, value *ui.Signal[string], submit func()) *ui.TextInputElement {
	v := f.field(name)
	var in *ui.TextInputElement
	look.Field(label, v.failure, func() ui.Element {
		in = ui.TextInput(value).ReadOnly(f.busy).OnSubmit(submit)
		in.Style(look.Input)
		return in.Element
	})
	v.input = in.Element
	return in
}

func (f *form) password(name, label string, value *ui.Signal[string], submit func()) *ui.TextInputElement {
	v := f.field(name)
	in := look.Password(label, value, v.failure)
	in.ReadOnly(f.busy).OnSubmit(submit)
	v.input = in.Element
	return in
}

// ruled đặt quy tắc ngay dưới ô mà build dựng, luôn hiện.
func ruled(rule string, build func() *ui.TextInputElement) *ui.TextInputElement {
	var in *ui.TextInputElement
	ui.Column().Style(s.Width(s.Fill), s.Gap(look.Space8)).Children(func() {
		in = build()
		in.DescribedBy(ui.Text(rule).Style(look.Small))
	})
	return in
}

// check xóa lỗi cũ, đặt lỗi mới theo thứ tự ô và đưa focus đến ô sai đầu tiên.
func (f *form) check(problems map[string]string) bool {
	f.failure.Set("")
	ok := true
	for _, v := range f.fields {
		v.failure.Set(problems[v.name])
		if problems[v.name] != "" && ok {
			ok = false
			v.input.Focus()
		}
	}
	return ok
}

// report hiện lỗi ở đúng ô, hoặc ở cuối khung khi lỗi không thuộc ô nào. Trả về false khi lỗi không thuộc ô nào.
func (f *form) report(err error) (atField bool) {
	var e *backend.Error
	if errors.As(err, &e) {
		name, _, _ := strings.Cut(e.Field, "[")
		for _, v := range f.fields {
			if v.name == name {
				v.failure.Set(e.Message)
				v.input.Focus()
				return true
			}
		}
	}
	f.failure.Set(explain(err))
	// Nút bị khóa trong lúc gửi nên mất focus.
	f.submit.Focus()
	return false
}

// explain là câu báo cho lỗi của một lần lưu.
func explain(err error) string {
	var e *backend.Error
	switch {
	case errors.Is(err, backend.ErrOffline):
		// Yêu cầu có thể đã đến server rồi mới đứt mạng.
		return "Mất kết nối nên chưa rõ đã lưu hay chưa. Hãy xem lại danh sách rồi thử lại."
	case errors.As(err, &e) && e.Code == string(client.ErrorCodeLastManager):
		return "Đây là quản lý đang hoạt động cuối cùng. Hãy thêm một quản lý khác trước."
	default:
		return err.Error()
	}
}

// send gửi một yêu cầu, bỏ qua khi yêu cầu trước chưa xong. busy là của nút vừa bấm.
func send[T any](f *form, busy *ui.Signal[bool], call func(context.Context) (T, error), done func(T, error)) {
	if f.busy.Peek() {
		return
	}
	f.failure.Set("")
	f.busy.Set(true)
	busy.Set(true)
	backend.Run(f.x.c, call, func(v T, err error) {
		f.busy.Set(false)
		busy.Set(false)
		done(v, err)
		if err != nil {
			f.x.load() // Server có thể đã ghi, hoặc dữ liệu trên màn đã cũ.
		}
	})
}

// clean đưa tên về dạng server lưu, để so xem có sửa không.
func clean(name string) string { return norm.NFC.String(strings.TrimSpace(name)) }

func nameProblem(name string) string {
	switch n := utf8.RuneCountInString(clean(name)); {
	case n == 0:
		return "Nhập tên hiển thị"
	case n > maxName:
		return "Tên dài quá 100 ký tự. Hãy viết ngắn lại."
	}
	return ""
}

func usernameProblem(username string) string {
	switch {
	case username == "":
		return "Nhập tên đăng nhập"
	case !usernamePattern.MatchString(username):
		return "Chỉ dùng chữ không dấu, số, dấu . _ - và từ 2 đến 50 ký tự"
	}
	return ""
}

func passwordProblem(password string) string {
	switch n := utf8.RuneCountInString(norm.NFC.String(password)); {
	case n == 0:
		return "Nhập mật khẩu"
	case n < minPassword:
		return "Mật khẩu cần ít nhất 10 ký tự"
	case n > maxPassword:
		return "Mật khẩu dài quá 128 ký tự. Hãy đặt ngắn lại."
	}
	return ""
}

// roleBoxes là các ô đánh dấu vai trò của một form.
type roleBoxes []*ui.Signal[bool]

func newRoleBoxes(have []client.Role) roleBoxes {
	var out roleBoxes
	for _, r := range roles {
		out = append(out, ui.NewSignal(slices.Contains(have, r.role)))
	}
	return out
}

func (b roleBoxes) chosen() []client.Role {
	out := []client.Role{}
	for i, on := range b {
		if on.Peek() {
			out = append(out, roles[i].role)
		}
	}
	return out
}

// differ cho biết các ô có khác have không.
func (b roleBoxes) differ(have []client.Role) bool {
	for i, on := range b {
		if on.Peek() != slices.Contains(have, roles[i].role) {
			return true
		}
	}
	return false
}

// build dựng các ô, mỗi ô kèm một câu nói vai trò đó làm được gì.
func (b roleBoxes) build(f *form) {
	v := f.field("roles")
	ui.Column().Role(ui.RoleGroup).Label("Vai trò").Style(s.Width(s.Fill), s.Gap(look.Space8)).Children(func() {
		ui.Text("Vai trò").Style(look.Body, s.FontWeight(s.Medium))
		// Trên các ô, để cửa sổ thấp không che mất.
		message := ui.Text(v.failure).Role(ui.RoleAlert).Style(s.FontSize(14), s.TextColor(s.Palette.Danger)).
			Hidden(func() bool { return v.failure.Get() == "" })
		for i, on := range b {
			box := ui.Checkbox(on, "").Label(roles[i].name).Description(roles[i].does).Disabled(f.busy).DimDisabled(false).
				Style(look.Control, s.Width(s.Fill), s.Gap(look.Space12)).Children(func() {
				ui.Column().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
					ui.Text(roles[i].name).Style(look.Body)
					ui.Text(roles[i].does).Style(look.Small)
				})
			})
			if i == 0 {
				v.input = box
			}
		}
		v.input.ErrorMessage(message).Invalid(func() bool { return v.failure.Get() != "" })
	})
}

func (x *screen) create() {
	f := x.newForm()
	name, username, password, boxes := ui.NewSignal(""), ui.NewSignal(""), ui.NewSignal(""), newRoleBoxes(nil)
	f.dirty = func() bool {
		return clean(name.Peek()) != "" || strings.TrimSpace(username.Peek()) != "" || password.Peek() != "" || boxes.differ(nil)
	}
	// lost là tên đăng nhập của lần lưu không có câu trả lời, nên có thể server đã tạo.
	lost := ""
	save := func() {
		body := client.StaffCreate{
			DisplayName: clean(name.Peek()), Username: strings.TrimSpace(username.Peek()), Password: password.Peek(), Roles: boxes.chosen(),
		}
		problems := map[string]string{
			"display_name": nameProblem(body.DisplayName), "username": usernameProblem(body.Username), "password": passwordProblem(body.Password),
		}
		if len(body.Roles) == 0 {
			problems["roles"] = "Chọn ít nhất một vai trò"
		}
		if f.busy.Peek() || !f.check(problems) {
			return
		}
		send(f, f.saving, func(ctx context.Context) (client.Staff, error) { return x.api.CreateStaff(ctx, body) }, func(v client.Staff, err error) {
			if err != nil {
				var e *backend.Error
				switch {
				case errors.Is(err, backend.ErrOffline):
					lost = body.Username
				case errors.As(err, &e) && e.Code == string(client.ErrorCodeDuplicateName) && strings.EqualFold(lost, body.Username):
					again := *e
					again.Message = "Tên đăng nhập này đã có, có thể lần lưu trước đã xong. Hãy xem lại danh sách."
					err = &again
				}
				f.report(err)
				return
			}
			x.saved(v)
			x.show(detail{})
			x.c.Toast("Đã thêm " + v.DisplayName)
			x.c.Post(func() { x.scrollTo(v.Id.String()) })
			x.load()
		})
	}
	f.detail("Thêm nhân viên", look.Action{Label: "Lưu", BusyLabel: "Đang lưu…", OnClick: save}, nil, func() {
		f.text("display_name", "Tên hiển thị", name, save).AutoFocus()
		ruled(usernameRule, func() *ui.TextInputElement {
			return f.text("username", "Tên đăng nhập", username, save).InputMethod(false).Capitalize(ui.CapitalizeNone).Autocorrect(false)
		})
		ruled(lengthRule, func() *ui.TextInputElement {
			return f.password("password", "Mật khẩu", password, save).Autofill(ui.AutofillNewPassword)
		})
		boxes.build(f)
	})
}

func (x *screen) edit(was client.Staff) {
	f := x.newForm()
	self := x.self(was.Id)
	name, active, boxes := ui.NewSignal(was.DisplayName), ui.NewSignal(was.Active), newRoleBoxes(was.Roles)
	renamed := func() bool { return clean(name.Peek()) != clean(was.DisplayName) }
	f.dirty = func() bool { return renamed() || boxes.differ(was.Roles) }
	// Trường chưa sửa theo giá trị mới. Giữ giá trị cũ thì nó thành "đã sửa", và lần lưu sau ghi đè người khác.
	f.rebase = func(v client.Staff) {
		if !renamed() {
			name.Set(v.DisplayName)
		}
		for i, on := range boxes {
			if on.Peek() == slices.Contains(was.Roles, roles[i].role) {
				on.Set(slices.Contains(v.Roles, roles[i].role))
			}
		}
		was = v
		active.Set(v.Active)
	}

	demoting := ui.NewSignal(false)
	var patch client.StaffUpdate
	sendPatch := func() {
		id, body := was.Id, patch // call chạy ngoài luồng chính, còn danh sách tải lại có thể đổi was.
		send(f, f.saving, func(ctx context.Context) (client.Staff, error) { return x.api.UpdateStaff(ctx, id, body) }, func(v client.Staff, err error) {
			if err != nil {
				if f.report(err) {
					demoting.Set(false)
				}
				return
			}
			demoting.Set(false)
			name.Set(v.DisplayName)
			f.rebase(v)
			x.saved(v)
			x.c.Toast("Đã lưu " + v.DisplayName)
			f.submit.Focus()
			if self {
				// Tên ở thanh bên và các màn được dùng theo phiên. Bỏ vai trò quản lý thì màn này đóng ngay.
				x.session.Staff.Set(&v)
				if !slices.Contains(v.Permissions, client.PermissionStaffManage) {
					return
				}
			}
			x.load()
		})
	}
	save := func() {
		if f.busy.Peek() {
			return
		}
		problems := map[string]string{"display_name": nameProblem(name.Peek())}
		if len(boxes.chosen()) == 0 {
			problems["roles"] = "Chọn ít nhất một vai trò"
		}
		if !f.check(problems) {
			return
		}
		// Chỉ gửi trường đã sửa: nhân viên không có version, gửi cả form sẽ ghi đè thay đổi của quản lý khác.
		patch = client.StaffUpdate{}
		if renamed() {
			patch.DisplayName = new(clean(name.Peek()))
		}
		if boxes.differ(was.Roles) {
			chosen := boxes.chosen()
			// Vai trò mà bản app này chưa biết thì giữ nguyên.
			for _, r := range was.Roles {
				if !r.Valid() {
					chosen = append(chosen, r)
				}
			}
			patch.Roles = &chosen
		}
		switch {
		case !f.dirty():
			x.show(detail{})
		case self && slices.Contains(was.Roles, client.RoleManager) && !slices.Contains(boxes.chosen(), client.RoleManager):
			demoting.Set(true)
		default:
			sendPatch()
		}
	}

	title := "Sửa nhân viên"
	if self {
		title = "Tài khoản của bạn"
	}
	f.detail(title, look.Action{Label: "Lưu", BusyLabel: "Đang lưu…", OnClick: save}, nil, func() {
		f.text("display_name", "Tên hiển thị", name, save)
		ui.Column().Style(s.Width(s.Fill), s.Gap(look.Space4)).Children(func() {
			ui.Text("Tên đăng nhập").Style(look.Small)
			ui.Text(was.Username).Selectable().Style(look.Body, s.Width(s.Fill))
		})
		boxes.build(f)
		ui.Box().Style(s.Width(s.Fill), s.Height(1), s.NoShrink(true), s.Background(s.Palette.Border))
		ui.Column().Style(s.Width(s.Fill), s.Align(s.Start), s.Gap(look.Space12)).Children(func() {
			label := "Đặt lại mật khẩu"
			if self {
				label = "Đổi mật khẩu"
			}
			look.Secondary(look.Action{Label: label, Icon: icon.Key, OnClick: func() { x.goTo(detail{settingPassword, was.Id}) }}).Disabled(f.busy)
			x.lockButtons(f, active, func() client.Staff { return was })
		})
	})
	look.Confirm(demoting, func() look.Confirmation {
		return look.Confirmation{
			Title:     "Bỏ vai trò quản lý của chính bạn?",
			Message:   "Màn Nhân viên sẽ đóng ngay và bạn không tự lấy lại được vai trò này. Chỉ một quản lý khác mới cấp lại được.",
			Action:    look.Action{Label: "Bỏ vai trò quản lý", Busy: f.saving, BusyLabel: "Đang lưu…", OnClick: sendPatch},
			Dangerous: true, Failure: f.failure,
		}
	})
}

// lockButtons là nút khóa, hỏi lại trước khi làm, hoặc nút mở khóa. current là dữ liệu mới nhất của người đang mở.
func (x *screen) lockButtons(f *form, active *ui.Signal[bool], current func() client.Staff) {
	asking, busy, failure := ui.NewSignal(false), ui.NewSignal(false), ui.NewSignal("")
	var toggle ui.Element
	set := func(on bool) {
		body := client.StaffUpdate{Active: &on}
		id := current().Id
		failure.Set("")
		send(f, busy, func(ctx context.Context) (client.Staff, error) { return x.api.UpdateStaff(ctx, id, body) }, func(v client.Staff, err error) {
			switch {
			case err != nil && on:
				f.report(err)
				return
			case err != nil:
				failure.Set(explain(err))
				return
			}
			asking.Set(false)
			f.rebase(v)
			x.saved(v)
			if on {
				x.c.Toast("Đã mở khóa tài khoản " + v.DisplayName)
			} else {
				x.c.Toast("Đã khóa tài khoản " + v.DisplayName)
			}
			if !on && x.self(id) {
				// Server đã hủy phiên này. Đăng xuất luôn, thay vì để lần gọi sau đòi đăng nhập lại mà không được.
				backend.Run(x.c, func(ctx context.Context) (bool, error) { return true, x.session.Logout(ctx) }, func(bool, error) {})
				return
			}
			x.c.Post(func() {
				toggle.Focus()
				x.scrollTo(v.Id.String()) // Hàng vừa chuyển sang nhóm khác.
			})
			x.load()
		})
	}
	ui.Show(active, func() {
		toggle = look.DangerOutline(look.Action{Label: "Khóa tài khoản", Icon: icon.Lock, OnClick: func() {
			failure.Set("")
			asking.Set(true)
		}}).Disabled(f.busy)
	}, func() {
		toggle = look.Secondary(look.Action{
			Label: "Mở khóa tài khoản", Icon: icon.LockOpen, Busy: busy, BusyLabel: "Đang mở khóa…", OnClick: func() { set(true) },
		}).Disabled(f.busy)
	})
	look.Confirm(asking, func() look.Confirmation {
		name := current().DisplayName
		c := look.Confirmation{
			Title:     "Khóa tài khoản " + name + "?",
			Message:   name + " bị đăng xuất ngay trên mọi máy và không đăng nhập được cho đến khi được mở khóa.",
			Action:    look.Action{Label: "Khóa tài khoản", Busy: busy, BusyLabel: "Đang khóa…", OnClick: func() { set(false) }},
			Dangerous: true, Failure: failure,
		}
		if x.self(current().Id) {
			c.Title = "Khóa tài khoản của chính bạn?"
			c.Message = "Bạn bị đăng xuất ngay trên mọi máy, kể cả máy này, và chỉ đăng nhập lại được sau khi một quản lý khác mở khóa."
		}
		return c
	})
}

// resetPassword là khung đặt mật khẩu mới cho người khác.
func (x *screen) resetPassword(v client.Staff) {
	f := x.newForm()
	password := ui.NewSignal("")
	f.dirty = func() bool { return password.Peek() != "" }
	back := detail{editing, v.Id}
	save := func() {
		next := password.Peek()
		if f.busy.Peek() || !f.check(map[string]string{"password": passwordProblem(next)}) {
			return
		}
		send(f, f.saving, func(ctx context.Context) (bool, error) { return true, x.api.ResetStaffPassword(ctx, v.Id, next) }, func(_ bool, err error) {
			if err != nil {
				f.report(err)
				return
			}
			x.show(back)
			x.c.Toast("Đã đặt lại mật khẩu của " + v.DisplayName)
			x.c.Post(func() { x.table.Focus() })
		})
	}
	f.detail("Đặt lại mật khẩu", look.Action{Label: "Đặt lại mật khẩu", BusyLabel: "Đang đặt lại…", OnClick: save}, func() { x.goTo(back) }, func() {
		ui.Text(v.DisplayName+" sẽ bị đăng xuất trên mọi máy và phải nhận mật khẩu mới từ bạn.").Style(look.Body, s.Width(s.Fill))
		ruled(lengthRule, func() *ui.TextInputElement {
			in := f.password("password", "Mật khẩu mới", password, save).Autofill(ui.AutofillNewPassword)
			in.AutoFocus()
			return in
		})
	})
}

// changePassword là khung đổi mật khẩu của chính mình: đặt lại sẽ làm mất cả phiên đang dùng.
func (x *screen) changePassword() {
	f := x.newForm()
	current, password := ui.NewSignal(""), ui.NewSignal("")
	f.dirty = func() bool { return current.Peek() != "" || password.Peek() != "" }
	back := x.detail.Peek()
	back.mode = editing
	save := func() {
		old, next := current.Peek(), password.Peek()
		problems := map[string]string{"new_password": passwordProblem(next)}
		if old == "" {
			problems["current_password"] = "Nhập mật khẩu hiện tại"
		}
		if f.busy.Peek() || !f.check(problems) {
			return
		}
		send(f, f.saving, func(ctx context.Context) (bool, error) { return true, x.api.ChangeMyPassword(ctx, old, next) }, func(_ bool, err error) {
			if err != nil {
				f.report(err)
				return
			}
			x.show(back)
			x.c.Toast("Đã đổi mật khẩu")
			x.c.Post(func() { x.table.Focus() })
		})
	}
	f.detail("Đổi mật khẩu", look.Action{Label: "Đổi mật khẩu", BusyLabel: "Đang đổi…", OnClick: save}, func() { x.goTo(back) }, func() {
		ui.Text("Các máy khác đang dùng tài khoản này sẽ bị đăng xuất.").Style(look.Body, s.Width(s.Fill))
		f.password("current_password", "Mật khẩu hiện tại", current, save).Autofill(ui.AutofillPassword).AutoFocus()
		ruled(lengthRule, func() *ui.TextInputElement {
			return f.password("new_password", "Mật khẩu mới", password, save).Autofill(ui.AutofillNewPassword)
		})
	})
}
