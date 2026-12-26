package menu

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/lehieu2003/coffee-pos/api/client"
	"github.com/lehieu2003/coffee-pos/desktop/internal/icon"
	"github.com/lehieu2003/coffee-pos/desktop/internal/look"
	"github.com/lehieu2003/coffee-pos/desktop/internal/money"
)

const (
	maxModifiers = 50
	maxSelect    = 50

	groupsWidth  = 720 // Rộng hơn thì giá và công tắc nằm quá xa tên.
	switchColumn = 144
)

// entry là một hàng của danh sách nhóm: tên nhóm, hoặc một tùy chọn bên trong.
type entry struct {
	id         client.ID
	group      bool
	name, note string
	active     bool
}

func entries(v client.Menu) []entry {
	var out []entry
	for _, g := range v.ModifierGroups {
		out = append(out, entry{id: g.Id, group: true, name: g.Name, note: selectRule(g), active: g.Active})
		for _, x := range g.Modifiers {
			if x.Active {
				out = append(out, entry{id: x.Id, name: x.Name, note: money.Format(x.Price), active: true})
			}
		}
	}
	return out
}

func selectRule(g client.ModifierGroup) string {
	switch g.MinSelect {
	case g.MaxSelect:
		return fmt.Sprintf("Chọn %d", g.MinSelect)
	case 0:
		return fmt.Sprintf("Chọn tối đa %d", g.MaxSelect)
	}
	return fmt.Sprintf("Chọn %d đến %d", g.MinSelect, g.MaxSelect)
}

// groupList là tab nhóm tùy chọn.
func (m *model) groupList() {
	items := ui.NewMemoFunc(func() []entry { return entries(m.menu.Get()) }, nil)
	ui.Show(func() bool { return len(items.Get()) == 0 }, func() {
		m.empty("Chưa có nhóm tùy chọn", "Ví dụ: Đường, đá, topping", "Thêm nhóm", func() { m.guard(func() { m.open(m.groupForm(nil)) }) })
	}, func() {
		// Tiêu đề cột nói công tắc bên dưới để làm gì; trình đọc màn hình đã có nhãn đầy đủ ở từng công tắc.
		ui.Row().AccessHidden(true).Style(s.Width(s.Fill), s.MaxWidth(groupsWidth), s.NoShrink(true), s.Gap(look.Space12),
			s.Padding(0, look.Space12), s.FontWeight(s.Semibold), s.TextColor(s.Palette.TextMuted)).Children(func() {
			ui.Text("Tùy chọn").Style(s.Grow(1))
			ui.Text("Giá thêm")
			ui.Text("Hết hàng").Style(s.Width(switchColumn), s.NoShrink(true))
		})
		ui.List(items, func(e entry) client.ID { return e.id }, func(e entry, _ ui.ListRow) {
			if e.group {
				m.groupRow(e)
				return
			}
			ui.Row().Style(listRow, s.Padding(look.Space4, look.Space12, look.Space4, look.Space24)).Children(func() {
				ui.Text(e.name).Style(look.Body, s.Grow(1), s.MinWidth(0))
				ui.Text(e.note).Style(look.Body, look.Digits, s.NoShrink(true))
				m.availability(e.id, e.name, func(ctx context.Context, soldOut bool) (bool, error) {
					v, err := m.api.SetModifierAvailability(ctx, e.id, soldOut)
					return v.SoldOut, err
				}).Style(s.Width(switchColumn), s.NoShrink(true))
			})
		}).RowLabel(func(e entry) string { return e.name }).Label("Danh sách nhóm tùy chọn").
			Style(s.Width(s.Fill), s.MaxWidth(groupsWidth), s.Grow(1), s.MinHeight(0))
	})
}

func (m *model) groupRow(e entry) {
	ui.Row().Style(listRow, s.Padding(look.Space12, look.Space12, look.Space8), s.BorderWidth(1, 0, 0, 0), s.BorderColor(s.Palette.Border)).Children(func() {
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(look.Space4)).Children(func() {
			ui.Text(e.name).Role(ui.RoleHeading).Level(2).Style(look.Heading)
			ui.Text(e.note).Style(look.Small)
			if !e.active {
				look.Status(look.Neutral, "Ngừng dùng")
			}
		})
		ui.Show(m.manage, func() {
			look.IconButton(icon.PencilSimple, "Sửa nhóm "+e.name, func() {
				m.guard(func() {
					if g, ok := groupIn(m.menu.Peek(), e.id); ok {
						m.open(m.groupForm(&g))
					}
				})
			})
		})
	})
}

// groupForm là form thêm hoặc sửa nhóm tùy chọn; g nil là thêm mới.
func (m *model) groupForm(g *client.ModifierGroup) *form {
	f := m.newForm(client.ID{}, "Nhóm mới", "Nhóm này", "Bỏ nhóm đang nhập?")
	old := client.ModifierGroup{Active: true, MaxSelect: 1}
	if g != nil {
		old = *g
		f.id, f.title, f.discard = g.Id, "Sửa nhóm", "Bỏ thay đổi của "+g.Name+"?"
	}
	name := newInput("name", old.Name, checkName("Nhập tên nhóm"))
	least := newInput("min_select", strconv.Itoa(int(old.MinSelect)), checkCount(maxSelect))
	most := newInput("max_select", strconv.Itoa(int(old.MaxSelect)), checkCount(maxSelect))
	checkLeast := least.check
	least.check = func() string {
		lo, _ := count(least.text(), maxSelect)
		if hi, ok := count(most.text(), maxSelect); checkLeast() == "" && ok && lo > hi {
			return "Không được lớn hơn số nhiều nhất"
		}
		return checkLeast()
	}
	active := ui.NewSignal(old.Active)
	options := newRows(f, "tùy chọn", "modifiers", maxModifiers)
	options.retired, options.priceLabel = "ngừng dùng", "Giá thêm"
	options.price = "0" // Phần lớn tùy chọn không cộng tiền.
	before := map[client.ID]bool{}
	for _, x := range old.Modifiers {
		if x.Active {
			before[x.Id] = true
			options.append(new(x.Id), x.Name, priceText(x.Price), m.soldOut.Peek()[x.Id], false)
		}
	}
	if g == nil {
		options.append(nil, "", options.price, false, false)
	}

	f.inputs = func() []*input { return append([]*input{name, least, most}, options.inputs()...) }
	f.state = func() string {
		return fmt.Sprintf("%q %q %q %v\n%s", name.now(), least.now(), most.now(), active.Get(), options.state())
	}
	f.latest = func(v client.Menu) (*form, bool) {
		now, ok := groupIn(v, f.id)
		if !ok {
			return nil, false
		}
		return m.groupForm(&now), true
	}
	f.send = func() {
		body := client.ModifierGroupUpdate{Name: name.text(), Active: active.Peek(), Version: old.Version}
		body.MinSelect, _ = count(least.text(), maxSelect)
		body.MaxSelect, _ = count(most.text(), maxSelect)
		options.each(func(id *client.ID, name string, price int64, position int32) {
			body.Modifiers = append(body.Modifiers, client.ModifierUpdate{Id: id, Name: name, Price: price, Position: position, Active: true})
		})
		save(f, body.Name, func(ctx context.Context) (client.ModifierGroup, error) {
			if f.id != (client.ID{}) {
				return m.api.UpdateModifierGroup(ctx, f.id, body)
			}
			create := client.ModifierGroupCreate{Name: body.Name, MinSelect: body.MinSelect, MaxSelect: body.MaxSelect, Active: body.Active}
			for _, x := range body.Modifiers {
				create.Modifiers = append(create.Modifiers, client.ModifierCreate{Name: x.Name, Price: x.Price, Position: x.Position, Active: x.Active})
			}
			return m.api.CreateModifierGroup(ctx, create)
		}, func(g client.ModifierGroup) string {
			m.putGroup(g)
			// Thêm lại một tùy chọn cũ thì server dùng lại dòng cũ, có thể vẫn đang hết hàng.
			var out []string
			for _, x := range g.Modifiers {
				if x.Active && x.SoldOut && !before[x.Id] {
					out = append(out, x.Name)
				}
			}
			if len(out) == 0 {
				return ""
			}
			return "Đang hết hàng: " + strings.Join(out, ", ")
		})
	}
	f.body = func() {
		f.line(name, "Tên nhóm", nil, name.leave)
		name.el.Focus()
		ui.Row().Style(s.Width(s.Fill), s.Gap(look.Space12), s.Align(s.Start)).Children(func() {
			for _, x := range []struct {
				label string
				in    *input
			}{{"Chọn ít nhất", least}, {"Chọn nhiều nhất", most}} {
				ui.Column().Style(s.Grow(1), s.Basis(0), s.MinWidth(0)).Children(func() { f.line(x.in, x.label, nil, x.in.leave) })
			}
		})
		ui.Checkbox(active, "Đang dùng").Style(look.Control)
		section("Tùy chọn và giá thêm", options.view)
	}
	return f.ready()
}
