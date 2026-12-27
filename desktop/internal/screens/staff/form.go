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
	noRole       = "Chọn ít nhất một vai trò"
)

var usernamePattern = regexp.MustCompile(`^[A-Za-z0-9._-]{2,50}$`)

// field là một ô nhận lỗi từ server theo tên trong hợp đồng.
type field struct {
	name    string
	failure *ui.Signal[string]
	input   ui.Element
}

// form là một khung chi tiết: thêm, sửa, đặt lại mật khẩu hoặc đổi mật khẩu của mình.
type form struct {
	x *screen
	// id là người đang mở, rỗng khi đang thêm. editing là khung sửa của người đó, không phải khung mật khẩu.
	id      client.ID
	editing bool
	title   string
	// discard là câu hỏi khi rời khung lúc chưa lưu.
	discard string
	// save là nút chính. back là việc của "Quay lại"; nil thì khung có "Hủy".
	save look.Action
	back func()
	body func()
	// dialogs dựng các hộp xác nhận của khung, nil khi không có.
	dialogs func()

	// busy là true khi có yêu cầu của khung chưa trả lời: ô chỉ đọc, và không rời khung được.
	busy *ui.Signal[bool]
	// saving là busy của riêng nút chính.
	saving  *ui.Signal[bool]
	failure *ui.Signal[string]
	fields  []*field
	submit  ui.Element

	// dirty cho biết có nội dung chưa lưu. Đọc signal bằng Get, vì unsaved theo dõi nó.
	dirty func() bool
	// received nhận dữ liệu của người đang mở từ một lần tải danh sách, và không đụng đến phần đang sửa.
	received func(client.Staff)
}

func (x *screen) newForm(id client.ID, title, discard string) *form {
	return &form{
		x: x, id: id, title: title, discard: discard,
		busy: ui.NewSignal(false), saving: ui.NewSignal(false), failure: ui.NewSignal(""),
		dirty: func() bool { return false }, received: func(client.Staff) {},
	}
}

// view dựng khung: nội dung cuộn được, lỗi chung và các nút luôn nhìn thấy ở dưới.
func (f *form) view() {
	leave := func() { f.x.guard(f.x.leave) }
	look.Detail(f.title, leave, f.body, func() {
		ui.Show(func() bool { return f.failure.Get() != "" }, func() {
			look.Notice(look.Critical, icon.WarningCircle, f.failure)
		})
		look.Buttons(func() {
			cancel := look.Action{Label: "Hủy", OnClick: leave}
			if f.back != nil {
				cancel = look.Action{Label: "Quay lại", OnClick: func() { f.x.guard(f.back) }}
			}
			look.Secondary(cancel).Disabled(f.busy)
			f.save.Busy = f.saving
			f.submit = look.Primary(f.save).Disabled(f.busy)
		})
	})
	if f.dialogs != nil {
		f.dialogs()
	}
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

// bind nối ô in với v: sửa ô thì xóa lỗi, rời ô đã có chữ thì kiểm tra bằng problem, và Enter là submit.
func (f *form) bind(v *field, in *ui.TextInputElement, value *ui.Signal[string], problem func(string) string, submit func()) {
	v.input = look.IgnoreHeld(in.Element, ui.KeyEnter)
	in.ReadOnly(f.busy).OnSubmit(submit)
	ui.Watch(value.Get, func(string, string) { v.failure.Set("") })
	in.OnFocus(func(on bool) {
		// Lỗi của server còn đó đến khi ô được sửa, nên ô đúng quy tắc thì không đụng đến.
		if text := value.Peek(); !on && text != "" && problem(text) != "" {
			v.failure.Set(problem(text))
		}
	})
}

func (f *form) text(name, label string, value *ui.Signal[string], problem func(string) string, submit func()) *ui.TextInputElement {
	v := f.field(name)
	var in *ui.TextInputElement
	look.Field(label, v.failure, func() ui.Element {
		in = ui.TextInput(value)
		in.Style(look.Input)
		return in.Element
	})
	f.bind(v, in, value, problem, submit)
	return in
}

func (f *form) password(name, label string, value *ui.Signal[string], problem func(string) string, submit func()) *ui.TextInputElement {
	v := f.field(name)
	in := look.Password(label, value, v.failure)
	f.bind(v, in, value, problem, submit)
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

// report hiện lỗi ở đúng ô, hoặc ngay trên các nút khi lỗi không thuộc ô nào. unclear là câu báo khi không rõ server đã
// ghi hay chưa. Trả về false khi lỗi không thuộc ô nào.
func (f *form) report(err error, unclear string) (atField bool) {
	var e *backend.Error
	if errors.As(err, &e) {
		name, _, _ := strings.Cut(e.Field, "[")
		for _, v := range f.fields {
			if v.name == name {
				v.failure.Set(e.Message)
				f.refocus(v.input)
				return true
			}
		}
	}
	f.failure.Set(explain(err, unclear))
	f.refocus(f.submit)
	return false
}

// refocus trả focus cho el, đã mất vì bị khóa trong lúc gửi. Chờ khung hình mở khóa xong, sớm hơn thì el chưa nhận.
func (f *form) refocus(el ui.Element) {
	f.x.c.Post(func() {
		if el.Valid() {
			el.Focus()
		}
	})
}

// unreadError là lỗi của lần đọc trước khi ghi: chắc chắn chưa ghi gì, dù lỗi bên trong là gì.
type unreadError struct{ err error }

func (e unreadError) Error() string { return "Chưa lưu. " + e.err.Error() }

// explain là câu báo cho lỗi của một lần lưu.
func explain(err error, unclear string) string {
	var e *backend.Error
	switch {
	case backend.Unclear(err):
		return unclear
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

// named là cách gọi một người trong hộp xác nhận: hai người có thể trùng tên hiển thị.
func named(v client.Staff) string { return v.DisplayName + " (" + v.Username + ")" }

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
	switch username = strings.TrimSpace(username); {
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

func currentProblem(password string) string {
	if password == "" {
		return "Nhập mật khẩu hiện tại"
	}
	return ""
}

const (
	unclearSave   = "Chưa rõ đã lưu hay chưa. Hãy xem lại danh sách rồi thử lại."
	unclearReset  = "Chưa rõ đã đặt lại hay chưa. Bấm Đặt lại mật khẩu lần nữa với đúng mật khẩu này."
	unclearChange = "Có thể mật khẩu đã đổi. Nếu bấm lại mà báo sai mật khẩu hiện tại thì mật khẩu mới đã dùng được."
)

// create là khung thêm nhân viên.
func (x *screen) create() *form {
	f := x.newForm(client.ID{}, "Thêm nhân viên", "Bỏ nhân viên đang nhập?")
	name, username, password, boxes := ui.NewSignal(""), ui.NewSignal(""), ui.NewSignal(""), newRoleBoxes(nil)
	f.dirty = func() bool {
		typed := clean(name.Get()) != "" || strings.TrimSpace(username.Get()) != "" || password.Get() != ""
		return typed || !boxes.edits(nil).none()
	}
	// lost là các tên đăng nhập đã gửi mà không rõ kết quả, nên có thể server đã tạo.
	lost := map[string]bool{}
	save := func() {
		body := client.StaffCreate{
			DisplayName: clean(name.Peek()), Username: strings.TrimSpace(username.Peek()), Password: password.Peek(), Roles: boxes.edits(nil).apply(nil),
		}
		problems := map[string]string{
			"display_name": nameProblem(body.DisplayName), "username": usernameProblem(body.Username), "password": passwordProblem(body.Password),
		}
		if len(body.Roles) == 0 {
			problems["roles"] = noRole
		}
		if f.busy.Peek() || !f.check(problems) {
			return
		}
		send(f, f.saving, func(ctx context.Context) (client.Staff, error) { return x.api.CreateStaff(ctx, body) }, func(v client.Staff, err error) {
			if err != nil {
				key := strings.ToLower(body.Username)
				var e *backend.Error
				switch {
				case backend.Unclear(err):
					lost[key] = true
				case errors.As(err, &e) && e.Code == string(client.ErrorCodeDuplicateName) && lost[key]:
					again := *e
					again.Message = "Tên đăng nhập này đã có, có thể từ lần lưu trước. Khi đó mật khẩu có hiệu lực là của lần lưu trước. " +
						"Không chắc thì mở người đó trong danh sách rồi đặt lại mật khẩu."
					err = &again
				}
				f.report(err, unclearSave)
				return
			}
			x.leave()
			x.saved(v)
			x.c.Toast("Đã thêm " + v.DisplayName)
			x.load()
		})
	}
	f.save = look.Action{Label: "Lưu", BusyLabel: "Đang lưu…", OnClick: save}
	f.body = func() {
		f.text("display_name", "Tên hiển thị", name, nameProblem, save).AutoFocus()
		ruled(usernameRule, func() *ui.TextInputElement {
			return f.text("username", "Tên đăng nhập", username, usernameProblem, save).InputMethod(false).Capitalize(ui.CapitalizeNone).Autocorrect(false)
		})
		ruled(lengthRule, func() *ui.TextInputElement {
			return f.password("password", "Mật khẩu", password, passwordProblem, save).Autofill(ui.AutofillNewPassword)
		})
		boxes.build(f)
	}
	return f
}

// edit là khung sửa một người đã có.
func (x *screen) edit(v client.Staff) *form {
	f := x.newForm(v.Id, "Sửa nhân viên", "Bỏ thay đổi của "+v.DisplayName+"?")
	f.editing = true
	self := x.self(v.Id)
	if self {
		f.title = "Tài khoản của bạn"
	}
	// was là dữ liệu mới nhất đã biết của người này, là gốc để so xem đã sửa gì.
	was := ui.NewSignalFunc(v, nil)
	name, boxes := ui.NewSignal(v.DisplayName), newRoleBoxes(v.Roles)
	renamed := func() bool { return clean(name.Get()) != clean(was.Get().DisplayName) }
	f.dirty = func() bool { return renamed() || !boxes.edits(was.Get().Roles).none() }
	// opened là vai trò lúc mở khung, sau lần đọc lại đi kèm.
	opened, reread := v.Roles, false
	lock := x.newLock(f, was)
	// Trường chưa sửa theo giá trị mới. Giữ giá trị cũ thì nó thành "đã sửa", và lần lưu sau ghi đè người khác.
	f.received = func(now client.Staff) {
		if !ui.Untrack(renamed) {
			name.Set(now.DisplayName)
		}
		boxes.rebase(was.Peek().Roles, now.Roles)
		was.Set(now)
		if !reread {
			opened, reread = now.Roles, true
		}
		lock.received(now)
	}

	demoting := ui.NewSignal(false)
	sendEdits := func() {
		edits, base := boxes.edits(was.Peek().Roles), opened
		var body client.StaffUpdate
		if ui.Untrack(renamed) {
			body.DisplayName = new(clean(name.Peek()))
		}
		send(f, f.saving, func(ctx context.Context) (client.Staff, error) { return x.update(ctx, f.id, body, edits) }, func(v client.Staff, err error) {
			if err != nil {
				if f.report(err, unclearSave) {
					demoting.Set(false)
				}
				return
			}
			demoting.Set(false)
			x.leave()
			x.saved(v)
			said := ui.Toast{Title: "Đã lưu " + v.DisplayName}
			if !sameRoles(v.Roles, edits.apply(base)) {
				said.Description = "Vai trò vừa được người khác đổi, nay là " + roleNames(v.Roles)
				said.Timeout = longToast
			}
			x.c.AddToast(said)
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
		edits := boxes.edits(was.Peek().Roles)
		if len(edits.apply(was.Peek().Roles)) == 0 {
			problems["roles"] = noRole
		}
		switch {
		case !f.check(problems):
		case !ui.Untrack(f.dirty):
			x.leave()
		case self && slices.Contains(edits.remove, client.RoleManager):
			demoting.Set(true)
		default:
			sendEdits()
		}
	}

	f.save = look.Action{Label: "Lưu", BusyLabel: "Đang lưu…", OnClick: save}
	f.body = func() {
		f.text("display_name", "Tên hiển thị", name, nameProblem, save)
		ui.Column().Style(s.Width(s.Fill), s.Gap(look.Space4)).Children(func() {
			ui.Text("Tên đăng nhập").Style(look.Small)
			ui.Text(v.Username).Selectable().Style(look.Body, s.Width(s.Fill))
		})
		boxes.build(f)
		ui.Box().Style(s.Width(s.Fill), s.Height(1), s.NoShrink(true), s.Background(s.Palette.Border))
		ui.Column().Style(s.Width(s.Fill), s.Align(s.Start), s.Gap(look.Space12)).Children(func() {
			label, next := "Đặt lại mật khẩu", x.resetPassword
			if self {
				label, next = "Đổi mật khẩu", x.changePassword
			}
			look.Secondary(look.Action{Label: label, Icon: icon.Key, OnClick: func() {
				x.guard(func() { x.show(next(was.Peek())) })
			}}).Disabled(f.busy)
			lock.button()
		})
	}
	f.dialogs = func() {
		lock.dialog()
		look.Confirm(demoting, func() look.Confirmation {
			return look.Confirmation{
				Title:     "Bỏ vai trò quản lý của chính bạn?",
				Message:   "Màn Nhân viên sẽ đóng ngay và bạn không tự lấy lại được vai trò này. Chỉ một quản lý khác mới cấp lại được.",
				Action:    look.Action{Label: "Bỏ vai trò quản lý", Busy: f.saving, BusyLabel: "Đang lưu…", OnClick: sendEdits},
				Dangerous: true, Failure: f.failure,
			}
		})
	}
	return f
}

// update gửi các trường đã sửa của id: nhân viên không có version, nên gửi cả form sẽ ghi đè thay đổi của quản lý khác.
//
// Vai trò được gửi cả danh sách, nên phải đọc lại ngay trước khi ghi rồi chỉ áp các ô người dùng đã đổi. Dùng danh sách
// trên màn thì một quyền vừa bị thu hồi sẽ được cấp lại. Đọc lỗi thì không ghi.
func (x *screen) update(ctx context.Context, id client.ID, body client.StaffUpdate, edits roleEdits) (client.Staff, error) {
	if edits.none() {
		return x.api.UpdateStaff(ctx, id, body)
	}
	list, err := x.api.ListStaff(ctx)
	if err != nil {
		return client.Staff{}, unreadError{err}
	}
	i := slices.IndexFunc(list, func(v client.Staff) bool { return v.Id == id })
	if i < 0 {
		return client.Staff{}, unreadError{errors.New("không còn nhân viên này trên máy chủ")}
	}
	now := list[i]
	switch want := edits.apply(now.Roles); {
	case len(want) == 0:
		return client.Staff{}, &backend.Error{
			Code: string(client.ErrorCodeInvalidRequest), Field: "roles", Message: "Người khác vừa bỏ các vai trò còn lại. Hãy chọn lại vai trò.",
		}
	case !sameRoles(want, now.Roles):
		body.Roles = &want
	case body.DisplayName == nil:
		return now, nil // Người khác vừa làm đúng việc này.
	}
	return x.api.UpdateStaff(ctx, id, body)
}

// resetPassword là khung đặt mật khẩu mới cho người khác.
func (x *screen) resetPassword(v client.Staff) *form {
	f := x.newForm(v.Id, "Đặt lại mật khẩu", "Bỏ mật khẩu đang đặt cho "+named(v)+"?")
	password, active := ui.NewSignal(""), ui.NewSignal(v.Active)
	f.dirty = func() bool { return password.Get() != "" }
	f.received = func(now client.Staff) { active.Set(now.Active) }
	f.back = func() { x.openStaff(v.Id) }
	save := func() {
		next := password.Peek()
		if f.busy.Peek() || !f.check(map[string]string{"password": passwordProblem(next)}) {
			return
		}
		send(f, f.saving, func(ctx context.Context) (bool, error) { return true, x.api.ResetStaffPassword(ctx, v.Id, next) }, func(_ bool, err error) {
			if err != nil {
				f.report(err, unclearReset)
				return
			}
			said := ui.Toast{Title: "Đã đặt lại mật khẩu của " + v.DisplayName}
			if !active.Peek() {
				said.Description = "Tài khoản vẫn khóa."
			}
			x.c.AddToast(said)
			f.back()
		})
	}
	f.save = look.Action{Label: "Đặt lại mật khẩu", BusyLabel: "Đang đặt lại…", OnClick: save}
	f.body = func() {
		ui.Text(func() string {
			if active.Get() {
				return named(v) + " sẽ bị đăng xuất trên mọi máy và phải nhận mật khẩu mới từ bạn."
			}
			return named(v) + " đang bị khóa. Đặt lại mật khẩu xong tài khoản vẫn khóa, và phải mở khóa thì mới đăng nhập được."
		}).Style(look.Body, s.Width(s.Fill))
		ruled(lengthRule, func() *ui.TextInputElement {
			in := f.password("password", "Mật khẩu mới", password, passwordProblem, save).Autofill(ui.AutofillNewPassword)
			in.AutoFocus()
			return in
		})
	}
	return f
}

// changePassword là khung đổi mật khẩu của chính mình: đặt lại sẽ làm mất cả phiên đang dùng.
func (x *screen) changePassword(v client.Staff) *form {
	f := x.newForm(v.Id, "Đổi mật khẩu", "Bỏ mật khẩu đang đổi?")
	current, password := ui.NewSignal(""), ui.NewSignal("")
	f.dirty = func() bool { return current.Get() != "" || password.Get() != "" }
	f.back = func() { x.openStaff(v.Id) }
	// uncertain là đã có lần gửi không rõ kết quả, nên mật khẩu có thể đã đổi.
	uncertain := false
	save := func() {
		old, next := current.Peek(), password.Peek()
		if f.busy.Peek() || !f.check(map[string]string{"current_password": currentProblem(old), "new_password": passwordProblem(next)}) {
			return
		}
		send(f, f.saving, func(ctx context.Context) (bool, error) { return true, x.api.ChangeMyPassword(ctx, old, next) }, func(_ bool, err error) {
			if err != nil {
				uncertain = uncertain || backend.Unclear(err)
				var e *backend.Error
				if errors.As(err, &e) && uncertain && e.Code == string(client.ErrorCodeInvalidCredentials) {
					again := *e
					again.Message += ". Có thể lần trước đã đổi xong và mật khẩu mới đã dùng được."
					err = &again
				}
				f.report(err, unclearChange)
				return
			}
			x.c.Toast("Đã đổi mật khẩu")
			f.back()
		})
	}
	f.save = look.Action{Label: "Đổi mật khẩu", BusyLabel: "Đang đổi…", OnClick: save}
	f.body = func() {
		ui.Text("Các máy khác đang dùng tài khoản này sẽ bị đăng xuất.").Style(look.Body, s.Width(s.Fill))
		f.password("current_password", "Mật khẩu hiện tại", current, currentProblem, save).Autofill(ui.AutofillPassword).AutoFocus()
		ruled(lengthRule, func() *ui.TextInputElement {
			return f.password("new_password", "Mật khẩu mới", password, passwordProblem, save).Autofill(ui.AutofillNewPassword)
		})
	}
	return f
}
