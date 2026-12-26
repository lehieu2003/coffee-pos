package menu

import (
	"cmp"
	"context"
	"errors"
	"maps"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/egoist/mygo/ui"
	"golang.org/x/text/unicode/norm"

	"github.com/lehieu2003/coffee-pos/api/client"
	"github.com/lehieu2003/coffee-pos/desktop/internal/backend"
	"github.com/lehieu2003/coffee-pos/desktop/internal/unsaved"
)

// errorToast là thời gian hiện lời báo lỗi, dài hơn lời báo thành công để người đang vội kịp thấy.
const errorToast = 8 * time.Second

// reloadEvery là thời gian chờ trước khi tự tải lại, tính từ lúc lần tải trước bị lỗi.
const reloadEvery = 5 * time.Second

// Các tab của màn hình.
const (
	productsTab = iota
	groupsTab
)

// model là trạng thái của màn menu trong lúc nó mở. Mọi hàm chạy trên luồng chính.
type model struct {
	c      *ui.Context
	api    backend.API
	online func() bool
	manage *ui.Memo[bool]
	adjust *ui.Memo[bool]

	menu    *ui.Signal[client.Menu]
	loaded  *ui.Signal[bool]
	failure *ui.Signal[string] // Lỗi của lần tải đầu tiên.
	stale   *ui.Signal[bool]   // Lần tải gần nhất lỗi, hoặc có việc không rõ đã xong chưa.
	loads   int                // Chỉ lần tải mới nhất được dùng.
	later   func()             // Hủy lần tự tải lại đã hẹn.

	soldOut *ui.Signal[map[client.ID]bool] // Trạng thái đang hiện của món và tùy chọn.
	taps    map[client.ID]*tap             // Các lần bấm công tắc đang gửi.
	// steps đếm các việc theo thứ tự; settled là bước mà server xác nhận trạng thái hết hàng của một mục.
	steps   int
	settled map[client.ID]int

	tab, shownTab *ui.Signal[int] // shownTab là của ui.Tabs; tab chỉ đổi sau khi đã hỏi nội dung chưa lưu.
	category      *ui.Signal[client.ID]
	query         *ui.Signal[string]
	picked        *ui.Signal[client.ID] // Hàng đang chọn trong bảng món.

	form *ui.Signal[*form]

	list, add ui.Element
}

type tap struct {
	want, before bool
}

func newModel(api backend.API, session *backend.Session) *model {
	m := &model{
		c: ui.Current(), api: api, online: session.Online.Peek,
		manage:   ui.NewMemo(func() bool { return session.Can(string(client.PermissionMenuManage)) }),
		adjust:   ui.NewMemo(func() bool { return session.Can(string(client.PermissionMenuAvailability)) }),
		menu:     ui.NewSignalFunc(client.Menu{}, nil),
		loaded:   ui.NewSignal(false),
		failure:  ui.NewSignal(""),
		stale:    ui.NewSignal(false),
		soldOut:  ui.NewSignalFunc(map[client.ID]bool{}, maps.Equal),
		taps:     map[client.ID]*tap{},
		settled:  map[client.ID]int{},
		tab:      ui.NewSignal(productsTab),
		shownTab: ui.NewSignal(productsTab),
		category: ui.NewSignal(client.ID{}),
		query:    ui.NewSignal(""),
		picked:   ui.NewSignal(client.ID{}),
		form:     ui.NewSignal[*form](nil),
		later:    func() {},
	}
	ui.OnCleanup(func() { m.later() })
	unsaved.Declare(m.unsaved)
	// Chạy ngay một lần, là lần tải đầu tiên.
	ui.Watch(m.manage.Get, func(manage, _ bool) {
		if !manage {
			m.closeForm()
		}
		m.load()
	})
	ui.Watch(session.Online.Get, func(online, _ bool) {
		if online && (m.stale.Peek() || m.failure.Peek() != "") {
			m.load()
		}
	})
	return m
}

// load tải menu. Đã có dữ liệu thì dữ liệu đó còn hiện trong lúc tải và khi tải lỗi. Tải lỗi thì tự tải lại sau
// reloadEvery; lần sau chỉ được hẹn khi lần này đã xong, nên các lần tải không dồn lại.
func (m *model) load() {
	m.later()
	m.loads++
	m.steps++
	load, step, all := m.loads, m.steps, m.manage.Peek()
	backend.Run(m.c, func(ctx context.Context) (client.Menu, error) { return m.api.GetMenu(ctx, all) }, func(v client.Menu, err error) {
		if load != m.loads {
			return
		}
		if err == nil {
			m.stale.Set(false)
			m.failure.Set("")
			m.setMenu(v, step)
			m.loaded.Set(true)
			return
		}
		if m.loaded.Peek() {
			m.stale.Set(true)
		} else {
			m.failure.Set(err.Error())
		}
		m.later = m.c.After(reloadEvery, func() {
			// Đang mất mạng thì chờ có mạng lại, xem newModel.
			if m.online() {
				m.load()
			}
		})
	})
}

// retry tải lại sau khi lần tải đầu tiên lỗi, và hiện lại trạng thái đang tải.
func (m *model) retry() {
	m.failure.Set("")
	m.load()
}

// setMenu hiện v, đọc từ server ở bước step. Công tắc bấm hoặc được server xác nhận sau bước đó thì giữ trạng thái
// đang hiện.
func (m *model) setMenu(v client.Menu, step int) {
	shown, soldOut := m.soldOut.Peek(), map[client.ID]bool{}
	put := func(id client.ID, now bool) {
		t, newer := m.taps[id], m.settled[id] > step
		if t != nil && !newer {
			t.before = now
		}
		if t != nil || newer {
			now = shown[id]
		}
		soldOut[id] = now
	}
	for _, p := range v.Products {
		put(p.Id, p.SoldOut)
	}
	for _, g := range v.ModifierGroups {
		for _, x := range g.Modifiers {
			put(x.Id, x.SoldOut)
		}
	}
	m.soldOut.Set(soldOut)
	m.menu.Set(v)
}

// change đưa kết quả của một lần lưu vào menu đang hiện, để danh sách đúng cả khi lần tải lại sau đó bị lỗi.
func (m *model) change(edit func(*client.Menu)) {
	v := m.menu.Peek()
	v.Categories, v.Products, v.ModifierGroups = slices.Clone(v.Categories), slices.Clone(v.Products), slices.Clone(v.ModifierGroups)
	edit(&v)
	// Trạng thái hết hàng trong v còn từ lần tải trước, cũ hơn mọi công tắc đã được xác nhận.
	m.setMenu(v, 0)
}

// put thay phần tử cùng ID hoặc thêm vào cuối, rồi xếp lại.
func put[T any](list []T, v T, id func(T) client.ID, order func(a, b T) int) []T {
	if i := slices.IndexFunc(list, func(x T) bool { return id(x) == id(v) }); i >= 0 {
		list[i] = v
	} else {
		list = append(list, v)
	}
	slices.SortStableFunc(list, order)
	return list
}

func (m *model) putCategory(v client.Category) {
	m.change(func(menu *client.Menu) {
		menu.Categories = put(menu.Categories, v, func(c client.Category) client.ID { return c.Id }, func(a, b client.Category) int {
			return cmp.Or(cmp.Compare(a.Position, b.Position), cmp.Compare(a.Name, b.Name))
		})
	})
}

func (m *model) putProduct(v client.Product) {
	m.change(func(menu *client.Menu) {
		menu.Products = put(menu.Products, v, func(p client.Product) client.ID { return p.Id }, func(a, b client.Product) int {
			return cmp.Or(cmp.Compare(a.Position, b.Position), cmp.Compare(a.Name, b.Name))
		})
	})
}

func (m *model) putGroup(v client.ModifierGroup) {
	m.change(func(menu *client.Menu) {
		menu.ModifierGroups = put(menu.ModifierGroups, v, func(g client.ModifierGroup) client.ID { return g.Id },
			func(a, b client.ModifierGroup) int { return cmp.Compare(a.Name, b.Name) })
	})
}

func find[T any](list []T, match func(T) bool) (T, bool) {
	if i := slices.IndexFunc(list, match); i >= 0 {
		return list[i], true
	}
	var zero T
	return zero, false
}

func categoryIn(v client.Menu, id client.ID) (client.Category, bool) {
	return find(v.Categories, func(c client.Category) bool { return c.Id == id })
}

func productIn(v client.Menu, id client.ID) (client.Product, bool) {
	return find(v.Products, func(p client.Product) bool { return p.Id == id })
}

func groupIn(v client.Menu, id client.ID) (client.ModifierGroup, bool) {
	return find(v.ModifierGroups, func(g client.ModifierGroup) bool { return g.Id == id })
}

func (m *model) showSoldOut(id client.ID, on bool) {
	next := maps.Clone(m.soldOut.Peek())
	next[id] = on
	m.soldOut.Set(next)
}

// setSoldOut đổi công tắc ngay rồi mới gửi. Mỗi mục chỉ có một yêu cầu đang chạy: bấm thêm trong lúc chờ thì
// trạng thái cuối cùng được gửi sau, để hai yêu cầu không đến server ngược thứ tự.
func (m *model) setSoldOut(id client.ID, name string, want bool, send func(context.Context, bool) (bool, error)) {
	t := m.taps[id]
	if t != nil {
		t.want = want
		m.showSoldOut(id, want)
		return
	}
	t = &tap{want: want, before: m.soldOut.Peek()[id]}
	m.taps[id] = t
	m.showSoldOut(id, want)
	m.sendSoldOut(id, name, t, send)
}

func (m *model) sendSoldOut(id client.ID, name string, t *tap, send func(context.Context, bool) (bool, error)) {
	sent := t.want
	backend.Run(m.c, func(ctx context.Context) (bool, error) { return send(ctx, sent) }, func(now bool, err error) {
		if err == nil && t.want != sent {
			t.before = now
			m.steps++
			m.settled[id] = m.steps
			m.sendSoldOut(id, name, t, send)
			return
		}
		delete(m.taps, id)
		m.steps++
		if err != nil {
			m.showSoldOut(id, t.before)
			m.c.AddToast(ui.Toast{Title: "Chưa đổi được " + name, Description: err.Error(), Type: "error", Timeout: errorToast})
			// Không rõ server đã ghi chưa, hoặc món vừa bị người khác đổi: đọc lại mới biết.
			m.reload(err)
			return
		}
		m.settled[id] = m.steps
		m.showSoldOut(id, now)
	})
}

// reload đọc lại menu sau khi một việc bị lỗi err. Một yêu cầu rơi chưa phải là mất mạng, nên vẫn tải ngay; đang mất
// mạng thật thì chờ có mạng lại, xem newModel.
func (m *model) reload(err error) {
	if errors.Is(err, backend.ErrOffline) {
		m.stale.Set(true)
		if !m.online() {
			return
		}
	}
	m.load()
}

// guard chạy next ngay, hoặc sau khi người dùng đồng ý bỏ nội dung chưa lưu. Đang lưu thì không rời form được,
// vì server có thể đã ghi. Chỉ gọi từ handler, vì nó mở hộp thoại.
func (m *model) guard(next func()) {
	if f := m.form.Peek(); f == nil || !f.busy.Peek() {
		unsaved.Ask(m.c, next)
	}
}

// unsaved là câu hỏi trước khi bỏ nội dung của form đang mở.
func (m *model) unsaved() unsaved.Question {
	f := m.form.Get()
	switch {
	case f == nil:
		return unsaved.Question{}
	case f.busy.Get() && f.sending:
		return unsaved.Question{Title: "Rời đi khi đang lưu?", Message: "Rời đi lúc này thì không biết đã lưu được chưa.", Action: "Vẫn rời đi"}
	case f.dirty():
		return unsaved.Question{Title: f.discard}
	}
	return unsaved.Question{}
}

func (m *model) open(f *form) {
	m.picked.Set(f.id)
	m.form.Set(f)
}

// closeForm đóng khung chi tiết mà không hỏi.
func (m *model) closeForm() {
	m.picked.Set(client.ID{})
	m.form.Set(nil)
}

// leaveForm đóng khung chi tiết và đưa bàn phím về danh sách, hoặc về nút thêm khi không có danh sách.
func (m *model) leaveForm() {
	m.closeForm()
	m.c.After(0, func() {
		if m.tab.Peek() == productsTab && m.list.Valid() {
			m.list.Focus()
			return
		}
		m.add.Focus()
	})
}

// fold đưa chữ về dạng để tìm: không dấu, chữ thường.
func fold(text string) string {
	return strings.Map(func(r rune) rune {
		switch {
		case unicode.Is(unicode.Mn, r):
			return -1
		case r == 'đ' || r == 'Đ':
			return 'd'
		}
		return unicode.ToLower(r)
	}, norm.NFD.String(text))
}

// matches cho biết name có đủ mọi từ của query không, bỏ qua dấu và thứ tự từ.
func matches(name, query string) bool {
	name = fold(name)
	for word := range strings.FieldsSeq(fold(query)) {
		if !strings.Contains(name, word) {
			return false
		}
	}
	return true
}
