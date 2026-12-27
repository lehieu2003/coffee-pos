package menu

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"golang.org/x/text/unicode/norm"

	"github.com/lehieu2003/coffee-pos/api/client"
	"github.com/lehieu2003/coffee-pos/desktop/internal/icon"
	"github.com/lehieu2003/coffee-pos/desktop/internal/look"
	"github.com/lehieu2003/coffee-pos/desktop/internal/search"
)

const (
	maxVariants = 20
	maxGroups   = 20
)

// productForm là form thêm hoặc sửa món; p nil là thêm mới.
func (m *model) productForm(p *client.Product) *form {
	f := m.newForm(client.ID{}, "Món mới", "Món này", "Bỏ món đang nhập?")
	old := client.Product{Active: true, Position: m.nextProductPosition(), CategoryId: m.category.Peek()}
	if p != nil {
		old = *p
		f.id, f.title, f.discard = p.Id, "Sửa món", "Bỏ thay đổi của "+p.Name+"?"
	}
	name := newInput("name", old.Name, checkName("Nhập tên món"))
	description := newInput("description", old.Description, func(text string) string {
		if utf8.RuneCountInString(norm.NFC.String(text)) > 500 {
			return "Mô tả dài tối đa 500 ký tự"
		}
		return ""
	})
	category := ui.NewSignal(old.CategoryId)
	// Ô chọn dùng chung cách báo lỗi với ô nhập, nhưng giá trị nằm ở category.
	picked := &input{path: "category_id", failure: ui.NewSignal(""), check: func() string {
		if category.Peek() == (client.ID{}) {
			return "Chọn một danh mục"
		}
		return ""
	}}
	active := ui.NewSignal(old.Active)
	sizes := newRows(f, "size", "variants", maxVariants)
	sizes.retired, sizes.priceLabel = "ngừng bán", "Giá"
	sizes.some.check = func() string {
		if len(sizes.list.Peek()) == 0 {
			return "Món cần ít nhất một size"
		}
		return ""
	}
	for _, v := range old.Variants {
		if v.Active {
			sizes.append(new(v.Id), v.Name, priceText(v.Price), false, false)
		}
	}
	if p == nil {
		sizes.append(nil, "", "", false, false)
	}
	groups := ui.NewSignalFunc(slices.Clone(old.ModifierGroupIds), slices.Equal)

	f.inputs = func() []*input { return append([]*input{name, picked, description}, sizes.inputs()...) }
	f.state = func() string {
		return fmt.Sprintf("%q %v %q %v %v\n%s", name.now(), category.Get(), description.now(), active.Get(), groups.Get(), sizes.state())
	}
	f.latest = func(v client.Menu) (*form, bool) {
		now, ok := productIn(v, f.id)
		if !ok {
			return nil, false
		}
		return m.productForm(&now), true
	}
	f.send = func() {
		body := client.ProductUpdate{
			Name: name.text(), CategoryId: category.Peek(), Description: description.text(), Position: old.Position, Active: active.Peek(),
			Version: old.Version, ModifierGroupIds: slices.Clone(groups.Peek()),
		}
		sizes.each(func(id *client.ID, name string, price int64, position int32) {
			body.Variants = append(body.Variants, client.VariantUpdate{Id: id, Name: name, Price: price, Position: position, Active: true})
		})
		save(f, body.Name, func(ctx context.Context) (client.Product, error) {
			if f.id != (client.ID{}) {
				return m.api.UpdateProduct(ctx, f.id, body)
			}
			create := client.ProductCreate{
				Name: body.Name, CategoryId: body.CategoryId, Description: body.Description, Position: body.Position, Active: body.Active,
				ModifierGroupIds: body.ModifierGroupIds,
			}
			for _, v := range body.Variants {
				create.Variants = append(create.Variants, client.VariantCreate{Name: v.Name, Price: v.Price, Position: v.Position, Active: v.Active})
			}
			return m.api.CreateProduct(ctx, create)
		}, func(p client.Product) string {
			m.putProduct(p)
			m.reveal(p)
			return ""
		})
	}
	f.body = func() {
		f.line(name, "Tên món", nil, name.leave)
		if f.id == (client.ID{}) {
			name.el.Focus()
		}
		ui.Column().Style(s.Width(s.Fill), s.Gap(look.Space8)).Children(func() {
			ui.Watch(category.Get, func(client.ID, client.ID) { picked.failure.Set("") })
			picked.el = look.Select("Danh mục", category, picked.failure, func() []client.ID {
				var ids []client.ID
				for _, c := range m.menu.Get().Categories {
					ids = append(ids, c.Id)
				}
				return ids
			}, func(id client.ID) string {
				c, ok := categoryIn(m.menu.Peek(), id)
				if !ok {
					return "Chọn danh mục"
				}
				return marked(c.Name, c.Active, "ngừng bán")
			})
			ui.Show(func() bool {
				c, ok := categoryIn(m.menu.Get(), category.Get())
				return ok && !c.Active && active.Get()
			}, func() {
				look.Notice(look.Warning, icon.EyeSlash, "Danh mục ngừng bán nên món này đang bị ẩn")
			})
		})
		description.watch()
		look.Field("Mô tả", description.failure, func() ui.Element {
			el := ui.TextArea(description.value).Lines(2, 5)
			el.Style(look.Input).Ref(&description.el)
			el.OnFocus(func(on bool) {
				if !on {
					description.leave()
				}
			})
			return el.Element
		})
		ui.Checkbox(active, "Đang bán").Style(look.Control)
		section("Size và giá", sizes.view)
		section("Nhóm tùy chọn", func() { m.groupLinks(groups) })
	}
	return f.ready()
}

// section là một phần của form, có tiêu đề và cách phần trên bằng một đường kẻ.
func section(title string, body func()) {
	ui.Column().Role(ui.RoleGroup).Label(title).Style(s.Width(s.Fill), s.Gap(look.Space16), s.Padding(look.Space16, 0, 0),
		s.BorderWidth(1, 0, 0, 0), s.BorderColor(s.Palette.Border), s.Align(s.Start)).Children(func() {
		ui.Text(title).Role(ui.RoleHeading).Level(3).Style(look.Heading)
		body()
	})
}

// marked ghi thêm retired, là "ngừng bán" hoặc "ngừng dùng", sau tên của mục không còn dùng.
func marked(name string, active bool, retired string) string {
	if active {
		return name
	}
	return name + " (" + retired + ")"
}

// groupLinks là các nhóm tùy chọn của món, theo thứ tự khách chọn.
func (m *model) groupLinks(groups *ui.Signal[[]client.ID]) {
	group := func(id client.ID) client.ModifierGroup { g, _ := groupIn(m.menu.Get(), id); return g }
	var picker ui.Element
	ui.For(groups, func(id client.ID) client.ID { return id }, func(id client.ID) {
		var up, down ui.Element
		name := func() string { return group(id).Name }
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(look.Space8)).Children(func() {
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(look.Space4)).Children(func() {
				ui.Text(name).Style(look.Body)
				ui.Show(func() bool { return !group(id).Active }, func() { look.Status(look.Neutral, "Ngừng dùng") })
			})
			mover{
				label: func(verb string) func() string { return func() string { return verb + " nhóm " + name() } }, c: m.c, up: &up, down: &down,
				index: func() int { return slices.Index(groups.Get(), id) }, count: func() int { return len(groups.Get()) },
				move: func(to int) { groups.Set(moved(groups.Peek(), slices.Index(groups.Peek(), id), to)) },
				remove: func() {
					groups.Set(slices.DeleteFunc(slices.Clone(groups.Peek()), func(x client.ID) bool { return x == id }))
					m.c.After(0, func() { picker.Focus() })
				},
			}.view()
		})
	})
	rest := func() []client.ID {
		var ids []client.ID
		for _, g := range m.menu.Get().ModifierGroups {
			if !slices.Contains(groups.Get(), g.Id) {
				ids = append(ids, g.Id)
			}
		}
		return ids
	}
	ui.Show(func() bool { return len(rest()) > 0 && len(groups.Get()) < maxGroups }, func() {
		chosen := ui.NewSignal(client.ID{})
		ui.Watch(chosen.Get, func(id, _ client.ID) {
			if id != (client.ID{}) {
				groups.Set(append(slices.Clone(groups.Peek()), id))
				chosen.Set(client.ID{})
			}
		})
		picker = look.Select("Thêm nhóm tùy chọn", chosen, nil, rest, func(id client.ID) string {
			if id == (client.ID{}) {
				return "Chọn nhóm"
			}
			g, _ := groupIn(m.menu.Peek(), id)
			return marked(g.Name, g.Active, "ngừng dùng")
		})
	})
}

// nextProductPosition xếp món mới cùng lượt với các món cuối, nên quán chưa đặt thứ tự thì món vẫn theo tên.
func (m *model) nextProductPosition() int32 {
	var last int32
	for _, p := range m.menu.Peek().Products {
		last = max(last, p.Position)
	}
	return last
}

// reveal bỏ bộ lọc đang che món vừa lưu.
func (m *model) reveal(p client.Product) {
	if c := m.category.Peek(); c != (client.ID{}) && c != p.CategoryId {
		m.category.Set(p.CategoryId)
	}
	if !search.Matches(p.Name, m.query.Peek()) {
		m.query.Set("")
	}
}

// priceRange là giá thấp nhất của các size đang bán, thêm "Từ" khi có nhiều giá.
func priceRange(p client.Product) string {
	var prices []int64
	for _, v := range p.Variants {
		if v.Active {
			prices = append(prices, v.Price)
		}
	}
	if len(prices) == 0 {
		return ""
	}
	low := priceText(slices.Min(prices)) + "đ"
	if slices.Min(prices) == slices.Max(prices) {
		return low
	}
	return strings.Join([]string{"Từ", low}, " ")
}
