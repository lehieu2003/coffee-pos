// Package staff là màn quản lý nhân viên (UC-24): danh sách bên trái, khung thêm và sửa bên phải.
package staff

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"golang.org/x/text/unicode/norm"

	"github.com/lehieu2003/coffee-pos/api/client"
	"github.com/lehieu2003/coffee-pos/desktop/internal/backend"
	"github.com/lehieu2003/coffee-pos/desktop/internal/icon"
	"github.com/lehieu2003/coffee-pos/desktop/internal/look"
)

// narrowWidth là bề rộng mà bảng nhỏ hơn thì bỏ cột phụ: cửa sổ nhỏ nhất với khung chi tiết đang mở.
const narrowWidth = 560

// retryDelay là thời gian chờ trước khi tự tải lại một danh sách bị lỗi.
const retryDelay = 5 * time.Second

// mode là việc mà khung chi tiết đang làm.
type mode int

const (
	closed mode = iota
	adding
	editing
	settingPassword
)

// detail là nội dung của khung chi tiết; id rỗng khi đóng hoặc đang thêm.
type detail struct {
	mode mode
	id   client.ID
}

// row là một hàng của bảng: một nhân viên, hoặc tiêu đề nhóm khi title có chữ.
type row struct {
	title string
	staff client.Staff
}

func (r row) key() string {
	if r.title != "" {
		return r.title
	}
	return r.staff.Id.String()
}

func (r row) label() string {
	switch {
	case r.title != "":
		return r.title
	case !r.staff.Active:
		return r.staff.DisplayName + ", đã khóa"
	default:
		return r.staff.DisplayName
	}
}

// screen là màn hình đang mở. Mọi trường chỉ dùng trên luồng chính.
type screen struct {
	c       *ui.Context
	api     backend.API
	session *backend.Session

	staff   *ui.Signal[[]client.Staff]
	ready   *ui.Signal[bool]
	loading *ui.Signal[bool]
	failure *ui.Signal[string]
	// reloads tăng mỗi lần tải và mỗi lần lưu, để bỏ danh sách cũ về muộn.
	reloads int

	query *ui.Signal[string]
	// picked là khóa của hàng đang chọn, luôn khớp với detail.
	picked *ui.Signal[string]
	detail *ui.Signal[detail]
	// form là nội dung khung chi tiết, nil khi khung đóng.
	form *form
	// next là nơi người dùng muốn đến, trong lúc hỏi có bỏ thay đổi không.
	next    detail
	leaving *ui.Signal[bool]

	table, add ui.Element
	scrollTo   func(key string)
	// reveal là khóa của hàng vừa lưu, phải còn thấy sau khi danh sách tải lại; rỗng thì không có.
	reveal string
}

func newScreen(api backend.API, session *backend.Session) *screen {
	return &screen{
		api: api, session: session,
		staff: ui.NewSignalFunc[[]client.Staff](nil, nil),
		ready: ui.NewSignal(false), loading: ui.NewSignal(true), failure: ui.NewSignal(""),
		query: ui.NewSignal(""), picked: ui.NewSignal(""), detail: ui.NewSignal(detail{}), leaving: ui.NewSignal(false),
		scrollTo: func(string) {}, // Chưa tải được danh sách thì chưa có bảng.
	}
}

// View là màn nhân viên. Màn cần session để biết tài khoản nào là của chính người dùng, và để cập nhật phiên khi
// họ tự đổi tên hoặc vai trò. Mỗi lần mở là một trạng thái mới, tải lại từ server.
func View(api backend.API, session *backend.Session) func() {
	return func() { newScreen(api, session).view() }
}

func (x *screen) view() {
	x.c = ui.Current()
	x.fetch()
	// Có mạng lại thì tự tải phần còn thiếu.
	ui.Watch(x.session.Online.Get, func(online, _ bool) {
		if online && x.failure.Peek() != "" {
			x.load()
		}
	})

	root := ui.Row().Style(s.Width(s.Fill), s.Height(s.Fill))
	narrow := ui.NewMemo(func() bool {
		width := root.Size().Get().Width
		if width == 0 {
			return false
		}
		if x.detail.Get().mode != closed {
			width -= look.DetailWidth
		}
		return width-2*look.Space24 < narrowWidth
	})
	root.Children(func() {
		ui.Column().Style(look.Screen, s.Grow(1), s.MinWidth(0)).Children(func() {
			look.Header("Nhân viên", x.addButton)
			ui.Show(x.ready, func() { x.list(narrow) }, func() {
				ui.Show(func() bool { return x.failure.Get() != "" }, func() {
					ui.Dynamic(func() { look.LoadError(x.failure.Get(), x.load) })
				}, func() { look.Loading() })
			})
		})
		ui.DynamicOn(x.detail.Get, x.open)
	})
	look.Confirm(x.leaving, func() look.Confirmation {
		return look.Confirmation{
			Title: "Bỏ thay đổi chưa lưu?", Message: "Nội dung bạn vừa nhập sẽ mất.", Dangerous: true,
			Action: look.Action{Label: "Bỏ thay đổi", OnClick: func() { x.show(x.next) }},
		}
	})
}

// addButton là nút chính của màn hình, trừ khi khung chi tiết đang mở: lúc đó nút chính nằm trong khung.
func (x *screen) addButton() {
	action := look.Action{Label: "Thêm nhân viên", Icon: icon.Plus, OnClick: func() { x.goTo(detail{mode: adding}) }}
	ui.Show(func() bool { return x.detail.Get().mode == closed },
		func() { x.add = look.Primary(action) }, func() { look.Secondary(action) })
}

func (x *screen) list(narrow ui.Reader[bool]) {
	rows := ui.NewMemoFunc(x.rows, nil)
	ui.Show(func() bool { return len(x.staff.Get()) == 0 }, func() {
		look.Empty("Chưa có nhân viên", func() {
			look.Secondary(look.Action{Label: "Thêm nhân viên đầu tiên", OnClick: func() { x.goTo(detail{mode: adding}) }})
		})
	}, func() {
		look.Field("Tìm nhân viên", ui.NewSignal(""), func() ui.Element {
			in := ui.TextInput(x.query).Placeholder("Tên hoặc tên đăng nhập").Autocorrect(false).Search()
			in.Style(look.Input, s.MaxWidth(look.DetailWidth))
			return in.Element
		}).Style(s.NoShrink(true))
		ui.Show(func() bool { return len(rows.Get()) == 0 }, func() {
			look.Empty("Không tìm thấy nhân viên nào", func() {
				look.Secondary(look.Action{Label: "Xóa tìm kiếm", OnClick: func() { x.query.Set("") }})
			})
		}, func() {
			ui.DynamicOn(narrow.Get, func(narrow bool) { x.rowsTable(rows, narrow) })
		})
	})
	// Dưới cùng, để báo lỗi không xô bảng.
	ui.Show(func() bool { return x.failure.Get() != "" }, func() {
		ui.Row().Style(s.Width(s.Fill), s.NoShrink(true), s.Align(s.Center), s.Gap(look.Space12)).Children(func() {
			look.Notice(look.Warning, icon.WarningCircle, "Chưa tải lại được danh sách").Style(s.Grow(1), s.MinWidth(0), s.Width(s.Auto))
			look.Secondary(look.Action{Label: "Thử lại", Busy: x.loading, BusyLabel: "Đang tải…", OnClick: x.load})
		})
	})
}

func (x *screen) rowsTable(rows ui.Reader[[]row], narrow bool) {
	columns := []ui.TableColumn{
		{Title: "Tên", Fixed: true},
		{Title: "Tên đăng nhập", Fixed: true},
		{Title: "Vai trò", Width: 176, Fixed: true},
		{Title: "Trạng thái", Width: 136, Fixed: true},
	}
	cells := []func(client.Staff){
		func(v client.Staff) { cellText(v.DisplayName, look.Strong) },
		func(v client.Staff) { cellText(v.Username, look.Body) },
		func(v client.Staff) { cellText(roleNames(v.Roles), look.Body) },
		func(v client.Staff) { status(v.Active) },
	}
	if narrow {
		columns, cells = slices.Delete(columns, 1, 3), slices.Delete(cells, 1, 3)
	}
	table := ui.Table(rows.Get, row.key, columns, func(r row, column int) {
		if r.title != "" {
			// MyGo chỉ tô nền tiêu đề nhóm rộng bằng nội dung, nên nội dung phải rộng bằng bảng.
			ui.Text(r.title).Style(look.Body, s.TextColor(s.Palette.TextMuted), s.Padding(look.Space8, 0), s.NoShrink(true),
				s.Width(func() float32 { return x.table.Size().Get().Width }))
			return
		}
		ui.Row().Style(s.Width(s.Fill), s.MinHeight(look.RowHeight-look.Space12), s.Align(s.Center)).
			Children(func() { cells[column](r.staff) })
	}).Label("Nhân viên").RowHeight(0).RowLabel(row.label).Header(func(r row) bool { return r.title != "" }).Select(x.picked).
		OnActivate(func(row) {
			if x.form != nil {
				x.form.focus()
			}
		})
	table.Rows.RowStyle(s.Of(s.BorderWidth(0, 0, 1, 0), s.BorderColor(s.Palette.Border))).SelectionColor(look.AccentTint)
	table.OnChange(func() { x.pick(x.picked.Peek()) })
	table.Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0))
	x.table = table.Rows.Element
	x.scrollTo = func(key string) {
		if i := slices.IndexFunc(rows.Peek(), func(r row) bool { return r.key() == key }); i >= 0 {
			table.Rows.ScrollTo(i, 0)
		}
	}
}

func cellText(text string, style s.Attr) {
	ui.Text(text).Style(style, s.NoWrap(false), s.Grow(1), s.MinWidth(0))
}

func status(active bool) ui.Element {
	if active {
		return look.Status(look.Success, "Đang làm việc")
	}
	return look.Status(look.Neutral, "Đã khóa")
}

// rows là các hàng khớp với ô tìm, người đã khóa nằm trong nhóm riêng ở cuối.
func (x *screen) rows() []row {
	var active, locked []row
	query := fold(x.query.Get())
	for _, v := range x.staff.Get() {
		switch {
		case !matches(v, query):
		case v.Active:
			active = append(active, row{staff: v})
		default:
			locked = append(locked, row{staff: v})
		}
	}
	var out []row
	if len(active) > 0 {
		out = append(append(out, row{title: fmt.Sprintf("Đang làm việc (%d)", len(active))}), active...)
	}
	if len(locked) > 0 {
		out = append(append(out, row{title: fmt.Sprintf("Đã khóa (%d)", len(locked))}), locked...)
	}
	return out
}

func matches(v client.Staff, query string) bool {
	return strings.Contains(fold(v.DisplayName), query) || strings.Contains(fold(v.Username), query)
}

// fold bỏ dấu, hoa thường và khoảng trắng thừa để so khi tìm.
func fold(text string) string {
	bare := strings.Map(func(r rune) rune {
		switch {
		case unicode.Is(unicode.Mn, r):
			return -1
		case r == 'đ':
			return 'd'
		}
		return r
	}, norm.NFD.String(strings.ToLower(text)))
	return strings.Join(strings.Fields(bare), " ")
}

// load tải danh sách. Lỗi khi đã có danh sách thì giữ danh sách cũ.
func (x *screen) load() {
	x.loading.Set(true)
	if !x.ready.Peek() {
		x.failure.Set("")
	}
	x.fetch()
}

// fetch là phần của load không ghi signal, để gọi được trong lúc dựng màn.
func (x *screen) fetch() {
	x.reloads++
	reload := x.reloads
	backend.Run(x.c, x.api.ListStaff, func(list []client.Staff, err error) { x.received(reload, list, err) })
}

// received nhận kết quả của lần tải số reload. Có lần lưu hoặc lần tải mới hơn thì kết quả này đã cũ.
func (x *screen) received(reload int, list []client.Staff, err error) {
	if reload != x.reloads {
		return
	}
	x.loading.Set(false)
	if err != nil {
		x.failure.Set(err.Error())
		// Một yêu cầu rơi mà vẫn có mạng thì Online không đổi, nên phải tự hẹn lần sau. Mất mạng thì chờ có lại.
		x.c.After(retryDelay, func() {
			if reload == x.reloads && x.session.Online.Peek() {
				x.loading.Set(true)
				x.fetch()
			}
		})
		return
	}
	x.failure.Set("")
	x.staff.Set(list)
	x.ready.Set(true)
	if v, ok := x.find(x.detail.Peek().id); ok && x.form != nil {
		x.form.rebase(v)
	}
	// Danh sách mới đến ngay sau lệnh cuộn thì bảng bỏ lệnh đó, nên phải cuộn lại.
	if key := x.reveal; key != "" {
		x.reveal = ""
		x.c.Post(func() { x.scrollTo(key) })
	}
}

// saved đưa kết quả của một lần lưu vào bảng ngay, không chờ tải lại: việc đã xong dù tải lại có lỗi. Người gọi
// cuộn đến hàng đó bằng scrollTo sau khi bảng đã nhận danh sách mới.
func (x *screen) saved(v client.Staff) {
	x.reloads++
	x.loading.Set(false)
	list := slices.DeleteFunc(slices.Clone(x.staff.Peek()), func(o client.Staff) bool { return o.Id == v.Id })
	// Vị trí gần đúng; thứ tự chuẩn đến cùng lần tải lại.
	i := slices.IndexFunc(list, func(o client.Staff) bool {
		return cmp.Or(cmp.Compare(fold(o.DisplayName), fold(v.DisplayName)), cmp.Compare(o.Username, v.Username)) > 0
	})
	if i < 0 {
		i = len(list)
	}
	x.staff.Set(slices.Insert(list, i, v))
	x.reveal = v.Id.String()
	if !matches(v, fold(x.query.Peek())) {
		x.query.Set("")
	}
}

func (x *screen) find(id client.ID) (client.Staff, bool) {
	list := x.staff.Peek()
	if i := slices.IndexFunc(list, func(v client.Staff) bool { return v.Id == id }); i >= 0 {
		return list[i], true
	}
	return client.Staff{}, false
}

// self cho biết id có phải tài khoản đang đăng nhập không.
func (x *screen) self(id client.ID) bool {
	me := x.session.Staff.Peek()
	return me != nil && me.Id == id
}

// pick mở nhân viên của hàng key mà người dùng vừa chọn trong bảng.
func (x *screen) pick(key string) {
	for _, v := range x.staff.Peek() {
		if v.Id.String() == key {
			x.goTo(detail{editing, v.Id})
			// Bảng có thể được dựng lại vì hẹp đi. Giữ focus để phím mũi tên đi tiếp được.
			x.c.Post(func() {
				if x.form != nil && !x.leaving.Peek() && !x.form.panel.FocusWithin() {
					x.table.Focus()
					x.scrollTo(key)
				}
			})
			return
		}
	}
}

// goTo đổi nội dung khung chi tiết, và hỏi trước nếu có nội dung chưa lưu. Đang gửi thì không đi đâu cả, để kết quả
// còn chỗ hiện.
func (x *screen) goTo(to detail) {
	if to == x.detail.Peek() {
		return
	}
	if x.unsaved() {
		x.syncPicked()
		if !x.form.busy.Peek() {
			x.next = to
			x.leaving.Set(true)
		}
		return
	}
	x.show(to)
}

// show đổi khung chi tiết mà không hỏi.
func (x *screen) show(to detail) {
	from := x.detail.Peek()
	x.form = nil
	x.detail.Set(to)
	x.syncPicked()
	if to.mode != closed {
		return
	}
	x.c.Post(func() {
		if from.mode == adding || !x.table.Valid() {
			x.add.Focus()
			return
		}
		x.table.Focus()
	})
}

// unsaved cho biết khung chi tiết có nội dung chưa lưu, hoặc đang gửi mà chưa có câu trả lời.
func (x *screen) unsaved() bool { return x.form != nil && (x.form.busy.Peek() || x.form.dirty()) }

func (x *screen) syncPicked() {
	key := ""
	if d := x.detail.Peek(); d.id != (client.ID{}) {
		key = d.id.String()
	}
	x.picked.Set(key)
}

// open dựng khung chi tiết.
func (x *screen) open(d detail) {
	x.form = nil
	v, found := x.find(d.id)
	switch {
	case d.mode == adding:
		x.create()
	case !found:
	case d.mode == editing:
		x.edit(v)
	case x.self(v.Id):
		x.changePassword()
	default:
		x.resetPassword(v)
	}
}
