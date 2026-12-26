package menu

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"golang.org/x/text/unicode/norm"

	"github.com/lehieu2003/coffee-pos/api/client"
	"github.com/lehieu2003/coffee-pos/desktop/internal/backend"
	"github.com/lehieu2003/coffee-pos/desktop/internal/icon"
	"github.com/lehieu2003/coffee-pos/desktop/internal/look"
	"github.com/lehieu2003/coffee-pos/desktop/internal/money"
)

const maxPosition = 10000

// form là nội dung đang sửa trong khung chi tiết: một món, một nhóm tùy chọn hoặc một danh mục.
type form struct {
	m *model
	// id là ID của mục đang sửa, rỗng khi thêm mới. subject là cách gọi trong câu báo, như "Món này".
	id      client.ID
	title   string
	subject string
	// discard là câu hỏi khi rời form lúc chưa lưu.
	discard string

	body func()
	// inputs là các ô theo thứ tự mắt nhìn, dựng lại mỗi lần vì số dòng thay đổi.
	inputs func() []*input
	// state là nội dung đang nhập, để biết có gì chưa lưu. Đọc signal bằng Get, vì unsaved theo dõi nó.
	state   func() string
	initial string
	send    func()
	// latest dựng lại form từ menu vừa tải, false khi mục không còn.
	latest func(client.Menu) (*form, bool)

	busy     *ui.Signal[bool]
	failure  *ui.Signal[string]
	conflict *ui.Signal[string]
	// sending là busy vì đang lưu, không phải vì đang tải bản mới. Đặt trước busy.
	sending bool
	// uncertain là lần lưu trước không có câu trả lời, nên có thể server đã ghi.
	uncertain bool
	refocus   func()
	save      ui.Element
	// notices là các lời báo chung ở đầu form.
	notices ui.Element
}

func (m *model) newForm(id client.ID, title, subject, discard string) *form {
	return &form{
		m: m, id: id, title: title, subject: subject, discard: discard,
		busy: ui.NewSignal(false), failure: ui.NewSignal(""), conflict: ui.NewSignal(""),
	}
}

// ready ghi nhớ nội dung ban đầu. Gọi khi đã điền xong mọi ô.
func (f *form) ready() *form {
	f.initial = ui.Untrack(f.state)
	return f
}

func (f *form) dirty() bool { return f.state() != f.initial }

// input là một ô có thể báo lỗi.
type input struct {
	// path là tên trường trong hợp đồng, như variants[0].price.
	path    string
	value   *ui.Signal[string]
	failure *ui.Signal[string]
	check   func() string // Câu báo lỗi, rỗng khi đúng.
	// duplicate là câu thay cho lỗi trùng tên của server khi form biết rõ hơn, rỗng thì dùng câu của server.
	duplicate func() string
	el        ui.Element
}

func newInput(path, value string, check func(string) string) *input {
	in := &input{path: path, value: ui.NewSignal(value), failure: ui.NewSignal("")}
	in.check = func() string { return check(in.value.Peek()) }
	return in
}

func (in *input) text() string { return strings.TrimSpace(in.value.Peek()) }

// now là text cho binding: nơi gọi nó chạy lại khi ô đổi.
func (in *input) now() string { return strings.TrimSpace(in.value.Get()) }

// watch xóa lỗi khi người dùng sửa ô.
func (in *input) watch() { ui.Watch(in.value.Get, func(string, string) { in.failure.Set("") }) }

// line dựng ô một dòng; Enter trong ô là "Lưu". label là chữ phía trên; name là tên đầy đủ cho trình đọc màn hình khi
// các dòng trùng nhãn, nil thì dùng label. onBlur chạy khi rời ô.
func (f *form) line(in *input, label string, name func() string, onBlur func()) {
	in.watch()
	look.Field(label, in.failure, func() ui.Element {
		el := ui.TextInput(in.value).Autocorrect(false).OnSubmit(f.submit)
		el.Style(look.Input).Ref(&in.el)
		el.OnFocus(func(on bool) {
			if !on {
				onBlur()
			}
		})
		return el.Element
	})
	if name != nil {
		in.el.Label(name)
	}
}

// leave kiểm tra ô khi rời khỏi nó. Ô còn trống thì chờ đến lúc lưu.
func (in *input) leave() {
	if in.text() != "" {
		in.failure.Set(in.check())
	}
}

func checkName(empty string) func(string) string {
	return func(text string) string {
		switch n := utf8.RuneCountInString(norm.NFC.String(strings.TrimSpace(text))); {
		case n == 0:
			return empty
		case n > 100:
			return "Tên dài tối đa 100 ký tự"
		}
		return ""
	}
}

// checkPrice chặn cả giá từ 1đ đến 999đ: gần như luôn là gõ thiếu ba số 0. 0đ thì hợp lệ.
func checkPrice(text string) string {
	n, err := money.Parse(text)
	switch {
	case err != nil:
		return err.Error()
	case 0 < n && n < 1000:
		return fmt.Sprintf("Giá này là %s. Nếu là %d nghìn, hãy nhập %s", money.Format(n), n, priceText(n*1000))
	}
	return ""
}

func priceText(n int64) string { return strings.TrimSuffix(money.Format(n), "đ") }

func checkCount(limit int32) func(string) string {
	return func(text string) string {
		if _, ok := count(text, limit); !ok {
			return fmt.Sprintf("Nhập số từ 0 đến %d", limit)
		}
		return ""
	}
}

func count(text string, limit int32) (int32, bool) {
	n, err := strconv.ParseUint(strings.TrimSpace(text), 10, 31)
	return int32(n), err == nil && int32(n) <= limit //nolint:gosec // ParseUint đã giới hạn 31 bit.
}

// view là khung chi tiết của f.
func (f *form) view() {
	leave := func() { f.m.guard(f.m.leaveForm) }
	look.Detail(f.title, leave, func() {
		// Đang lưu thì khóa cả form: sửa thêm lúc này sẽ mất khi lưu xong.
		ui.Column().Style(s.Width(s.Fill), s.Gap(look.Space16)).Disabled(f.busy).DimDisabled(false).Children(func() {
			ui.Show(func() bool { return f.conflict.Get() != "" || f.failure.Get() != "" }, func() {
				ui.Column().Ref(&f.notices).Style(s.Width(s.Fill), s.Gap(look.Space8), s.Align(s.Start)).Children(func() {
					ui.Show(func() bool { return f.conflict.Get() != "" }, func() {
						look.Notice(look.Warning, icon.WarningCircle, f.conflict)
						look.Secondary(look.Action{Label: "Tải bản mới", OnClick: f.replace})
					})
					ui.Show(func() bool { return f.failure.Get() != "" }, func() {
						look.Notice(look.Critical, icon.WarningCircle, f.failure)
					})
				})
			})
			f.body()
		})
	}, func() {
		look.Secondary(look.Action{Label: "Hủy", OnClick: leave}).Disabled(f.busy)
		f.save = look.Primary(look.Action{Label: "Lưu", Busy: f.busy, BusyLabel: "Đang lưu…", OnClick: f.submit})
	})
	// Ô bị khóa mất focus, nên chỉ trả focus sau khi đã mở khóa.
	ui.Watch(f.busy.Get, func(busy, _ bool) {
		if !busy && f.refocus != nil {
			f.refocus()
		}
	})
}

// first đưa focus vào ô đầu tiên.
func (f *form) first() { f.inputs()[0].el.Focus() }

func (f *form) submit() {
	if f.busy.Peek() {
		return
	}
	// Không sửa gì thì không gửi, để version không tăng và người khác không gặp xung đột vô cớ.
	if f.id != (client.ID{}) && !f.dirty() {
		f.m.leaveForm()
		return
	}
	f.failure.Set("")
	var first *input
	for _, in := range f.inputs() {
		message := in.check()
		in.failure.Set(message)
		if message != "" && first == nil {
			first = in
		}
	}
	if first != nil {
		first.el.Focus()
		return
	}
	f.send()
}

// save gửi nội dung của f. done nhận kết quả trước khi form đóng và trả về phần nói thêm của lời báo.
// Lần tải lại chạy riêng, nên lỗi của nó không bị hiểu thành chưa lưu.
func save[T any](f *form, name string, call func(context.Context) (T, error), done func(T) string) {
	f.sending = true
	f.busy.Set(true)
	backend.Run(f.m.c, call, func(v T, err error) {
		if err != nil {
			f.failed(err)
			return
		}
		f.busy.Set(false)
		f.m.c.AddToast(ui.Toast{Title: "Đã lưu " + name, Description: done(v)})
		f.m.leaveForm()
		f.m.load()
	})
}

func (f *form) failed(err error) {
	f.refocus = func() {
		f.save.Focus()
		// Form dài có thể đang cuộn ở dưới. Lời báo mới được dựng ở khung hình sau.
		f.m.c.After(0, func() { f.notices.ScrollIntoView(ui.ScrollIntoViewOptions{}) })
	}
	var e *backend.Error
	if errors.As(err, &e) && (e.Code == string(client.ErrorCodeVersionConflict) || e.Code == string(client.ErrorCodeNotFound)) {
		// Form giữ nội dung và version của nó; danh sách cần bản mới để đóng form rồi mở lại là sửa được.
		f.m.load()
	}
	switch {
	case errors.Is(err, backend.ErrOffline):
		f.uncertain = true
		f.m.reload(err)
		f.failure.Set("Không nhận được trả lời của máy chủ nên chưa chắc đã lưu. Hãy kiểm tra mạng rồi bấm Lưu lại.")
	case errors.As(err, &e) && e.Code == string(client.ErrorCodeVersionConflict):
		reason := " vừa được người khác sửa."
		if f.uncertain {
			reason = " đã thay đổi, có thể do lần lưu trước của bạn."
		}
		f.conflict.Set(f.subject + reason + " Tải bản mới sẽ bỏ nội dung đang nhập.")
	case errors.As(err, &e) && e.Field != "":
		// Dòng không còn trên server thì báo ở tên của dòng đó.
		path := e.Field
		if row, ok := strings.CutSuffix(path, ".id"); ok {
			path = row + ".name"
		}
		if in, ok := find(f.inputs(), func(in *input) bool { return in.path == path }); ok {
			in.failure.Set(f.explain(e, in))
			f.refocus = func() { in.el.Focus() }
			break
		}
		f.failure.Set(e.Message)
	default:
		f.failure.Set(err.Error())
	}
	f.busy.Set(false)
}

// explain là câu báo lỗi e ngay dưới ô in.
func (f *form) explain(e *backend.Error, in *input) string {
	if e.Code != string(client.ErrorCodeDuplicateName) {
		return e.Message
	}
	if f.uncertain && f.id == (client.ID{}) && in.path == "name" {
		f.m.load()
		return "Tên này đã có, có thể lần lưu trước đã xong. Hãy xem lại danh sách."
	}
	if in.duplicate != nil {
		return cmp.Or(in.duplicate(), e.Message)
	}
	return e.Message
}

// replace tải bản mới của mục đang sửa và bỏ nội dung đang nhập. Tải lỗi thì nội dung còn nguyên.
func (f *form) replace() {
	f.failure.Set("")
	f.refocus = nil
	f.sending = false
	f.busy.Set(true)
	m := f.m
	m.later()
	m.loads++ // Lần tải nào đang chạy thì cũ hơn lần này.
	m.steps++
	step := m.steps
	backend.Run(m.c, func(ctx context.Context) (client.Menu, error) { return m.api.GetMenu(ctx, true) }, func(v client.Menu, err error) {
		if err != nil {
			f.failure.Set(err.Error())
			f.busy.Set(false)
			// Lần tải bị bỏ ở trên có thể là lần duy nhất sẽ làm mới danh sách.
			m.reload(err)
			return
		}
		m.setMenu(v, step)
		m.stale.Set(false)
		next, ok := f.latest(v)
		if !ok {
			f.failure.Set(f.subject + " không còn trên máy chủ.")
			f.busy.Set(false)
			return
		}
		m.open(next)
	})
}

// row là một size của món hoặc một tùy chọn của nhóm.
type row struct {
	key         int
	id          *client.ID // nil là dòng mới.
	name, price *input
	soldOut     bool
	focus       bool // Đưa focus vào ô tên khi vừa thêm.
	up, down    ui.Element
}

// rows là danh sách size hoặc tùy chọn đang sửa. Dòng bị bỏ thì không gửi, và server cho ngừng dùng.
type rows struct {
	f *form
	// noun là "size" hoặc "tùy chọn"; path là tên danh sách trong hợp đồng.
	noun, path string
	// retired là cách gọi dòng đã bỏ, "ngừng bán" hoặc "ngừng dùng". priceLabel là nhãn của ô giá.
	retired, priceLabel string
	// price là giá điền sẵn của dòng mới, rỗng khi phải nhập.
	price string
	limit int
	list  *ui.Signal[[]*row]
	last  int
	// some là lỗi của cả danh sách, báo ngay trên nút thêm.
	some *input
}

func newRows(f *form, noun, path string, limit int) *rows {
	r := &rows{f: f, noun: noun, path: path, limit: limit, list: ui.NewSignalFunc[[]*row](nil, slices.Equal)}
	r.some = &input{path: path, failure: ui.NewSignal(""), check: func() string { return "" }}
	return r
}

func (r *rows) append(id *client.ID, name, price string, soldOut, focus bool) {
	r.last++
	x := &row{
		key: r.last, id: id, soldOut: soldOut, focus: focus,
		name: newInput("", name, checkName("Nhập tên "+r.noun)), price: newInput("", price, checkPrice),
	}
	x.name.duplicate = func() string { return r.duplicate(x) }
	r.list.Set(append(slices.Clone(r.list.Peek()), x))
}

// duplicate giải thích lỗi trùng tên ở dòng x. Không dòng nào đang hiện có tên đó thì tên thuộc về một dòng đã bỏ, mà
// form không hiện; server chỉ cho dùng lại nó bằng một dòng mới.
func (r *rows) duplicate(x *row) string {
	if x.id == nil {
		return ""
	}
	name := x.name.text()
	key := func(o *row) string {
		return strings.ToLower(strings.Join(strings.Fields(norm.NFC.String(o.name.text())), " "))
	}
	for _, o := range r.list.Peek() {
		if o != x && key(o) == key(x) {
			return ""
		}
	}
	return fmt.Sprintf("%s %q đã %s. Hãy bỏ dòng này rồi thêm %s mới tên %q", capitalize(r.noun), name, r.retired, r.noun, name)
}

func (r *rows) inputs() []*input {
	var out []*input
	for i, x := range r.list.Peek() {
		x.name.path, x.price.path = fmt.Sprintf("%s[%d].name", r.path, i), fmt.Sprintf("%s[%d].price", r.path, i)
		out = append(out, x.name, x.price)
	}
	return append(out, r.some)
}

func (r *rows) state() string {
	var b strings.Builder
	for _, x := range r.list.Get() {
		price := x.price.now()
		if n, err := money.Parse(price); err == nil {
			price = strconv.FormatInt(n, 10) // Viết 35.000 hay 35000 thì vẫn là một giá.
		}
		fmt.Fprintf(&b, "%d %q %q\n", x.key, x.name.now(), price)
	}
	return b.String()
}

// each gọi fn với từng dòng đã kiểm tra, theo thứ tự đang hiện.
func (r *rows) each(fn func(id *client.ID, name string, price int64, position int32)) {
	for i, x := range r.list.Peek() {
		price, _ := money.Parse(x.price.text())
		fn(x.id, x.name.text(), price, int32(i)) //nolint:gosec // Không quá r.limit dòng.
	}
}

func (r *rows) index(x *row) int { return slices.Index(r.list.Get(), x) }

func (r *rows) view() {
	ui.For(r.list, func(x *row) int { return x.key }, func(x *row) {
		label := func(format string) func() string {
			return func() string { return fmt.Sprintf(format, r.noun, r.index(x)+1) }
		}
		ui.Column().Role(ui.RoleGroup).Label(label("%s %d")).Style(s.Width(s.Fill), s.Gap(look.Space8)).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(look.Space8)).Children(func() {
				ui.Text(func() string { return capitalize(fmt.Sprintf("%s %d", r.noun, r.index(x)+1)) }).Style(look.Strong)
				ui.Row().Style(s.Grow(1)).Children(func() {
					if x.soldOut {
						look.Status(look.Warning, "Hết hàng")
					}
				})
				mover{
					label: func(verb string) func() string { return label(verb + " %s %d") }, c: r.f.m.c, up: &x.up, down: &x.down,
					index: func() int { return r.index(x) }, count: func() int { return len(r.list.Get()) },
					move: func(to int) { r.list.Set(moved(r.list.Peek(), slices.Index(r.list.Peek(), x), to)) },
					remove: func() {
						r.list.Set(slices.DeleteFunc(slices.Clone(r.list.Peek()), func(o *row) bool { return o == x }))
						r.f.m.c.After(0, func() { r.some.el.Focus() })
					},
				}.view()
			})
			ui.Row().Style(s.Width(s.Fill), s.Gap(look.Space12), s.Align(s.Start)).Children(func() {
				ui.Column().Style(s.Grow(1), s.Basis(0), s.MinWidth(0)).Children(func() { r.f.line(x.name, "Tên", label("Tên %s %d"), x.name.leave) })
				ui.Column().Style(s.Width(140), s.NoShrink(true)).Children(func() {
					r.f.line(x.price, r.priceLabel, label(r.priceLabel+" %s %d"), func() {
						x.price.leave()
						// Giá sai thì giữ nguyên chữ đã gõ: viết lại cũng xóa mất lời báo lỗi, xem watch.
						if n, err := money.Parse(x.price.text()); err == nil && x.price.check() == "" {
							x.price.value.Set(priceText(n))
						}
					})
					x.price.el.Style(look.Digits, s.TextAlign(s.End))
				})
			})
			if x.focus {
				x.focus = false
				x.name.el.Focus()
			}
		})
	})
	ui.Watch(func() int { return len(r.list.Get()) }, func(int, int) { r.some.failure.Set("") })
	ui.Show(func() bool { return r.some.failure.Get() != "" }, func() { look.Notice(look.Critical, icon.WarningCircle, r.some.failure) })
	r.some.el = look.Secondary(look.Action{Label: "Thêm " + r.noun, Icon: icon.Plus, OnClick: func() { r.append(nil, "", r.price, false, true) }}).
		Disabled(func() bool { return len(r.list.Get()) >= r.limit })
}

func capitalize(text string) string {
	first, size := utf8.DecodeRuneInString(text)
	return strings.ToUpper(string(first)) + text[size:]
}

func moved[T any](list []T, from, to int) []T {
	if from < 0 || to < 0 || to >= len(list) {
		return list
	}
	x := list[from]
	return slices.Insert(slices.Delete(slices.Clone(list), from, from+1), to, x)
}

// mover là ba nút chuyển lên, chuyển xuống và bỏ của một dòng.
type mover struct {
	c *ui.Context
	// label trả về nhãn của việc verb trên dòng này, như "Chuyển size 2 lên" với verb "Chuyển".
	label        func(verb string) func() string
	index, count func() int
	move         func(to int)
	remove       func()
	up, down     *ui.Element
}

func (v mover) view() {
	suffix := func(text func() string, end string) func() string { return func() string { return text() + end } }
	step := func(d int) func() {
		return func() {
			to := v.index() + d
			v.move(to)
			// Nút ở đầu hoặc cuối danh sách bị khóa và mất focus, nên chuyển sang nút còn lại.
			v.c.After(0, func() {
				if to == 0 {
					v.down.Focus()
				} else if to == ui.Untrack(v.count)-1 {
					v.up.Focus()
				}
			})
		}
	}
	*v.up = look.IconButton(icon.ArrowUp, suffix(v.label("Chuyển"), " lên"), step(-1)).Disabled(func() bool { return v.index() <= 0 })
	*v.down = look.IconButton(icon.ArrowDown, suffix(v.label("Chuyển"), " xuống"), step(1)).
		Disabled(func() bool { return v.index() >= v.count()-1 })
	look.Secondary(look.Action{Label: "Bỏ", OnClick: v.remove}).Label(v.label("Bỏ")).Style(s.NoShrink(true))
}
