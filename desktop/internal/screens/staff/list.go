// Package staff là màn quản lý nhân viên (UC-24): danh sách bên trái, khung thêm và sửa bên phải.
package staff

import (
	"cmp"
	"fmt"
	"slices"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/lehieu2003/coffee-pos/api/client"
	"github.com/lehieu2003/coffee-pos/desktop/internal/backend"
	"github.com/lehieu2003/coffee-pos/desktop/internal/icon"
	"github.com/lehieu2003/coffee-pos/desktop/internal/look"
	"github.com/lehieu2003/coffee-pos/desktop/internal/search"
	"github.com/lehieu2003/coffee-pos/desktop/internal/unsaved"
)

// narrowWidth là bề rộng mà bảng nhỏ hơn thì bỏ cột phụ: cửa sổ nhỏ nhất với khung chi tiết đang mở.
const narrowWidth = 560

// retryDelay là thời gian chờ trước khi tự tải lại, tính từ lúc lần tải trước bị lỗi.
const retryDelay = 5 * time.Second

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

	staff *ui.Signal[[]client.Staff]
	ready *ui.Signal[bool]
	// failure là lỗi của lần tải gần nhất, rỗng khi tải được. retrying là người dùng đã bấm "Thử lại" và đang chờ.
	failure  *ui.Signal[string]
	retrying *ui.Signal[bool]
	// reloads tăng mỗi lần tải và mỗi lần lưu, để bỏ danh sách cũ về muộn. loading là lần tải số reloads đang chạy, và
	// again là phải tải thêm một lần khi nó xong, xem refresh.
	reloads        int
	loading, again bool
	later          func() // Hủy lần tự tải lại đã hẹn.

	query *ui.Signal[string]
	// picked là khóa của hàng đang chọn, luôn khớp với form.
	picked *ui.Signal[string]
	// form là nội dung khung chi tiết, nil khi khung đóng.
	form *ui.Signal[*form]

	table, add ui.Element
	scrollTo   func(key string)
	// shown là khóa của hàng vừa mở hoặc vừa lưu, phải còn thấy khi bảng được dựng lại. scrolling là khung hình tới phải
	// cuộn đến nó. moved là nó vừa được lưu, và lần tải tới có thể xếp nó vào chỗ khác.
	shown            string
	scrolling, moved bool
}

func newScreen(api backend.API, session *backend.Session) *screen {
	return &screen{
		api: api, session: session,
		staff: ui.NewSignalFunc[[]client.Staff](nil, nil),
		ready: ui.NewSignal(false), failure: ui.NewSignal(""), retrying: ui.NewSignal(false),
		query: ui.NewSignal(""), picked: ui.NewSignal(""), form: ui.NewSignal[*form](nil),
		later:    func() {},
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
	ui.OnCleanup(func() { x.later() })
	unsaved.Declare(x.unsaved)
	ui.AfterFrame(func() {
		if x.scrolling {
			x.scrolling = false
			x.scrollTo(x.shown)
		}
	})
	x.load()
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
		if x.form.Get() != nil {
			width -= look.DetailWidth
		}
		return width-2*look.Space24 < narrowWidth
	})
	root.Children(func() {
		ui.Column().Style(look.Screen, s.Grow(1), s.MinWidth(0)).Children(func() {
			look.Header("Nhân viên", x.addButton)
			ui.Show(x.ready, func() { x.list(narrow) }, func() {
				ui.Show(func() bool { return x.failure.Get() != "" }, func() {
					ui.Dynamic(func() { look.LoadError(x.failure.Get(), x.retryFirst) })
				}, func() { look.Loading() })
			})
		})
		ui.DynamicOn(x.form.Get, func(f *form) {
			if f != nil {
				f.view()
			}
		})
	})
}

// addButton là nút chính của màn hình, trừ khi khung chi tiết đang mở: lúc đó nút chính nằm trong khung.
func (x *screen) addButton() {
	action := look.Action{Label: "Thêm nhân viên", Icon: icon.Plus, OnClick: x.addStaff}
	ui.Show(func() bool { return x.form.Get() == nil },
		func() { x.add = look.Primary(action) }, func() { look.Secondary(action) })
}

func (x *screen) addStaff() { x.guard(func() { x.show(x.create()) }) }

func (x *screen) list(narrow ui.Reader[bool]) {
	rows := ui.NewMemoFunc(x.rows, nil)
	ui.Show(func() bool { return len(x.staff.Get()) == 0 }, func() {
		look.Empty("Chưa có nhân viên", func() {
			look.Secondary(look.Action{Label: "Thêm nhân viên đầu tiên", OnClick: x.addStaff})
		})
	}, func() {
		look.Search("Tìm nhân viên", "Tên hoặc tên đăng nhập", x.query).Style(s.NoShrink(true), s.MaxWidth(look.DetailWidth))
		ui.Show(func() bool { return len(rows.Get()) == 0 }, func() {
			look.Empty("Không tìm thấy nhân viên nào", func() {
				look.Secondary(look.Action{Label: "Xóa tìm kiếm", OnClick: func() { x.query.Set("") }})
			})
		}, func() {
			ui.DynamicOn(narrow.Get, func(narrow bool) { x.rowsTable(rows, narrow) })
		})
	})
	// Dưới cùng, để báo lỗi không xô bảng.
	ui.Show(func() bool { return x.failure.Get() != "" }, func() { look.Stale(x.retrying, x.load) })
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
			if f := x.form.Peek(); f != nil {
				f.focus()
			}
		})
	table.Rows.RowStyle(s.Of(s.BorderWidth(0, 0, 1, 0), s.BorderColor(s.Palette.Border))).SelectionColor(look.AccentTint)
	table.OnChange(func() { x.pick(x.picked.Peek()) })
	table.Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0))
	x.table = look.IgnoreHeld(table.Rows.Element, ui.KeyEnter)
	x.scrollTo = func(key string) {
		if i := slices.IndexFunc(rows.Peek(), func(r row) bool { return r.key() == key }); i >= 0 {
			table.Rows.ScrollTo(i, 0)
		}
	}
	// Bảng vừa được dựng lại vì khung chi tiết mở hoặc đóng: giữ hàng đang xem trong tầm nhìn.
	x.scrollTo(x.shown)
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
	query := x.query.Get()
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
	return search.Matches(v.DisplayName+" "+v.Username, query)
}

// load tải danh sách. Đã có danh sách thì nó còn hiện trong lúc tải và khi tải lỗi. Tải lỗi thì tự tải lại sau
// retryDelay; lần sau chỉ được hẹn khi lần này đã xong, nên các lần tải không dồn lại.
func (x *screen) load() {
	x.later()
	x.reloads++
	x.loading, x.again = true, false
	reload := x.reloads
	backend.Run(x.c, x.api.ListStaff, func(list []client.Staff, err error) { x.received(reload, list, err) })
}

// refresh là load, nhưng đang tải thì chỉ tải thêm một lần khi lần đó xong. Dùng khi mở từng người bằng phím mũi tên.
func (x *screen) refresh() {
	if x.loading {
		x.again = true
		return
	}
	x.load()
}

// retryFirst tải lại sau khi lần tải đầu tiên lỗi, và hiện lại trạng thái đang tải.
func (x *screen) retryFirst() {
	x.failure.Set("")
	x.load()
}

// received nhận kết quả của lần tải số reload. Có lần lưu hoặc lần tải mới hơn thì kết quả này đã cũ.
func (x *screen) received(reload int, list []client.Staff, err error) {
	if reload != x.reloads {
		return
	}
	again := x.again
	x.loading, x.again = false, false
	x.retrying.Set(false)
	if err != nil {
		x.failure.Set(err.Error())
		if backend.Forbidden(err) {
			return // shell đóng màn này khi đọc xong quyền mới; tải lại cũng bị từ chối.
		}
		// Một yêu cầu rơi mà vẫn có mạng thì Online không đổi, nên phải tự hẹn lần sau. Mất mạng thì chờ có lại.
		x.later = x.c.After(retryDelay, func() {
			if x.session.Online.Peek() {
				x.load()
			}
		})
		return
	}
	x.failure.Set("")
	x.staff.Set(list)
	x.ready.Set(true)
	if f := x.form.Peek(); f != nil {
		if v, ok := x.find(f.id); ok {
			f.received(v)
		}
	}
	if x.moved {
		x.moved = false
		x.reveal(x.shown)
	}
	if again {
		x.load()
	}
}

// saved đưa kết quả của một lần lưu vào bảng ngay, không chờ tải lại: việc đã xong dù tải lại có lỗi.
func (x *screen) saved(v client.Staff) {
	x.reloads++
	x.loading, x.again = false, false
	x.retrying.Set(false)
	list := slices.DeleteFunc(slices.Clone(x.staff.Peek()), func(o client.Staff) bool { return o.Id == v.Id })
	// Vị trí gần đúng; thứ tự chuẩn đến cùng lần tải lại.
	i := slices.IndexFunc(list, func(o client.Staff) bool {
		return cmp.Or(cmp.Compare(search.Fold(o.DisplayName), search.Fold(v.DisplayName)), cmp.Compare(o.Username, v.Username)) > 0
	})
	if i < 0 {
		i = len(list)
	}
	x.staff.Set(slices.Insert(list, i, v))
	if !matches(v, x.query.Peek()) {
		x.query.Set("")
	}
	x.moved = true
	x.reveal(v.Id.String())
}

// reveal cuộn đến hàng key sau khi bảng đã bố cục xong với danh sách mới. Cuộn sớm hơn thì MyGo dùng vị trí cũ của hàng:
// hàng vừa chuyển xuống nhóm cuối bị coi là đang thấy, và bảng không cuộn.
func (x *screen) reveal(key string) {
	x.shown, x.scrolling = key, true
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
	x.syncPicked() // Người dùng có thể chọn ở lại form đang mở.
	for _, v := range x.staff.Peek() {
		if v.Id.String() != key {
			continue
		}
		if f := x.form.Peek(); f == nil || f.id != v.Id || !f.editing {
			x.guard(func() { x.openStaff(v.Id) })
		}
		return
	}
}

// openStaff mở khung sửa của id theo danh sách đang hiện, rồi đọc lại danh sách: người khác có thể vừa đổi.
func (x *screen) openStaff(id client.ID) {
	v, ok := x.find(id)
	if !ok {
		return
	}
	x.show(x.edit(v))
	x.reveal(id.String())
	x.focusTable() // Để phím mũi tên đi tiếp được.
	x.refresh()
}

// focusTable đưa focus về bảng, ở hàng đang chọn. Bảng có thể được dựng lại vì khung chi tiết vừa mở hoặc đóng, và chưa
// tải được danh sách thì không có bảng.
func (x *screen) focusTable() {
	x.c.Post(func() {
		if x.table.Valid() {
			x.table.Focus()
			return
		}
		x.add.Focus()
	})
}

// guard chạy next ngay, hoặc sau khi người dùng đồng ý bỏ nội dung chưa lưu. Đang gửi thì không rời khung được, để kết
// quả còn chỗ hiện. Chỉ gọi từ handler, vì nó mở hộp thoại.
func (x *screen) guard(next func()) {
	if f := x.form.Peek(); f == nil || !f.busy.Peek() {
		unsaved.Ask(x.c, next)
	}
}

// unsaved là câu hỏi trước khi bỏ nội dung của khung đang mở.
func (x *screen) unsaved() unsaved.Question {
	f := x.form.Get()
	switch {
	case f == nil:
		return unsaved.Question{}
	case f.busy.Get():
		return unsaved.Question{Title: "Rời đi khi đang lưu?", Message: "Rời đi lúc này thì không biết đã lưu được chưa.", Action: "Vẫn rời đi"}
	case f.dirty():
		return unsaved.Question{Title: f.discard}
	}
	return unsaved.Question{}
}

// show đổi khung chi tiết mà không hỏi; nil là đóng.
func (x *screen) show(f *form) {
	x.form.Set(f)
	x.syncPicked()
}

// leave đóng khung chi tiết mà không hỏi, và đưa focus về nơi đã mở nó.
func (x *screen) leave() {
	added := x.form.Peek().id == client.ID{}
	x.show(nil)
	if added {
		x.c.Post(func() { x.add.Focus() })
		return
	}
	x.focusTable()
}

func (x *screen) syncPicked() {
	key := ""
	if f := x.form.Peek(); f != nil && f.id != (client.ID{}) {
		key = f.id.String()
	}
	x.picked.Set(key)
}
