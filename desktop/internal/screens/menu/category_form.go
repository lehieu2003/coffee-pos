package menu

import (
	"context"
	"fmt"
	"strconv"

	"github.com/egoist/mygo/ui"

	"github.com/lehieu2003/coffee-pos/api/client"
	"github.com/lehieu2003/coffee-pos/desktop/internal/icon"
	"github.com/lehieu2003/coffee-pos/desktop/internal/look"
)

// categoryForm là form thêm hoặc sửa danh mục; c nil là thêm mới.
func (m *model) categoryForm(c *client.Category) *form {
	f := m.newForm(client.ID{}, "Danh mục mới", "Danh mục này", "Bỏ danh mục đang nhập?")
	old := client.Category{Active: true}
	for _, x := range m.menu.Peek().Categories {
		old.Position = min(max(old.Position, x.Position+1), maxPosition)
	}
	if c != nil {
		old = *c
		f.id, f.title, f.discard = c.Id, "Sửa danh mục", "Bỏ thay đổi của "+c.Name+"?"
	}
	name := newInput("name", old.Name, checkName("Nhập tên danh mục"))
	position := newInput("position", strconv.Itoa(int(old.Position)), checkCount(maxPosition))
	active := ui.NewSignal(old.Active)

	f.inputs = func() []*input { return []*input{name, position} }
	f.state = func() string { return fmt.Sprintf("%q %q %v", name.now(), position.now(), active.Get()) }
	f.latest = func(v client.Menu) (*form, bool) {
		now, ok := categoryIn(v, f.id)
		if !ok {
			return nil, false
		}
		return m.categoryForm(&now), true
	}
	f.send = func() {
		at, _ := count(position.text(), maxPosition)
		body := client.CategoryUpdate{Name: name.text(), Position: at, Active: active.Peek(), Version: old.Version}
		save(f, body.Name, func(ctx context.Context) (client.Category, error) {
			if f.id != (client.ID{}) {
				return m.api.UpdateCategory(ctx, f.id, body)
			}
			return m.api.CreateCategory(ctx, client.CategoryCreate{Name: body.Name, Position: body.Position, Active: body.Active})
		}, func(c client.Category) string { m.putCategory(c); return "" })
	}
	f.body = func() {
		f.line(name, "Tên danh mục", nil, name.leave)
		if f.id == (client.ID{}) {
			name.el.Focus()
		}
		f.line(position, "Thứ tự", nil, position.leave)
		ui.Checkbox(active, "Đang bán").Style(look.Control)
		selling := func() int {
			n := 0
			for _, p := range m.menu.Get().Products {
				if p.CategoryId == f.id && p.Active {
					n++
				}
			}
			return n
		}
		ui.Show(func() bool { return !active.Get() && selling() > 0 }, func() {
			look.Notice(look.Warning, icon.EyeSlash, func() string { return fmt.Sprintf("%d món đang bán sẽ bị ẩn", selling()) })
		})
	}
	return f.ready()
}
