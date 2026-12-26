// Package menu là màn hình menu: món, danh mục và nhóm tùy chọn.
package menu

import (
	"context"
	"fmt"
	"slices"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/lehieu2003/coffee-pos/api/client"
	"github.com/lehieu2003/coffee-pos/desktop/internal/backend"
	"github.com/lehieu2003/coffee-pos/desktop/internal/icon"
	"github.com/lehieu2003/coffee-pos/desktop/internal/look"
)

const (
	railWidth         = 200
	priceWidth        = 160
	availabilityWidth = 160
	// compactBelow là bề rộng cửa sổ mà khung chi tiết đang mở thì bảng không còn chỗ cho cột giá; giá nằm dưới tên món.
	compactBelow = 1200
)

var (
	fill    = s.Of(s.Width(s.Fill), s.Grow(1), s.MinHeight(0))
	listRow = s.Of(s.Width(s.Fill), s.MinHeight(look.TouchLarge), s.Align(s.Center), s.Gap(look.Space12))
	railRow = s.Of(look.Option, s.Width(s.Fill), s.NoShrink(true), s.Justify(s.Start), s.Radius(look.Radius), s.Padding(look.Space8, look.Space12),
		s.Hover(s.Background(s.Palette.SurfaceHover)), s.Pressed(s.Background(s.Palette.SurfacePressed)))
	railPicked = s.Of(s.Background(look.AccentTint), s.TextColor(s.Palette.Accent), s.FontWeight(s.Semibold), s.Hover(s.Background(look.AccentTint)))
)

// View là màn hình menu. Người có menu.manage sửa được mọi thứ; người có menu.availability chỉ đổi được hết hàng.
func View(api backend.API, session *backend.Session) func() {
	return func() {
		m := newModel(api, session)
		ui.Row().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
			ui.Column().Style(look.Screen, s.Width(s.Auto), s.Grow(1), s.Basis(0), s.MinWidth(0), s.Gap(look.Space16)).Children(func() {
				look.Header("Menu", m.headerAction)
				m.tabs()
				ui.Show(m.loaded, func() {
					ui.DynamicOn(m.tab.Get, func(tab int) {
						if tab == groupsTab {
							m.groupList()
						} else {
							m.products()
						}
						m.footer(tab)
					})
				}, func() {
					ui.Show(func() bool { return m.failure.Get() != "" }, func() {
						look.LoadError(m.failure.Peek(), m.retry)
					}, func() { look.Loading() })
				})
			})
			ui.DynamicOn(m.form.Get, func(f *form) {
				if f != nil {
					f.view()
				}
			})
		})
		look.Confirm(m.asking, func() look.Confirmation {
			return look.Confirmation{
				Title: m.form.Peek().discard, Message: "Nội dung chưa lưu sẽ mất.", Dangerous: true,
				Action: look.Action{Label: "Bỏ thay đổi", OnClick: func() { m.afterward() }},
			}
		})
	}
}

func (m *model) tabs() {
	tabs := ui.Tabs(m.shownTab, "Món", "Nhóm tùy chọn")
	tabs.Choice(productsTab).Style(look.Control)
	tabs.Choice(groupsTab).Style(look.Control)
	tabs.OnChange(func() {
		want := m.shownTab.Peek()
		m.shownTab.Set(m.tab.Peek())
		m.guard(func() {
			m.closeForm()
			m.tab.Set(want)
			m.shownTab.Set(want)
		})
	})
}

// main là nút chính của màn hình; khung chi tiết đang mở thì "Lưu" là nút chính, nên nó thành nút phụ.
func (m *model) main(a look.Action, keep *ui.Element) {
	ui.DynamicOn(func() bool { return m.form.Get() != nil }, func(open bool) {
		build := look.Primary
		if open {
			build = look.Secondary
		}
		el := build(a)
		if keep != nil {
			*keep = el
		}
	})
}

// empty là trạng thái trống, có nút thêm khi người dùng được sửa menu.
func (m *model) empty(text, label string, add func()) {
	look.Empty(text, func() {
		ui.Show(m.manage, func() { m.main(look.Action{Label: label, Icon: icon.Plus, OnClick: add}, &m.add) })
	})
}

// headerAction là nút thêm ở đầu màn hình. Danh sách còn trống thì nút đó nằm ngay trong chỗ trống.
func (m *model) headerAction() {
	shown := func() bool {
		v := m.menu.Get()
		if !m.manage.Get() {
			return false
		}
		if m.tab.Get() == groupsTab {
			return len(v.ModifierGroups) > 0
		}
		return len(v.Categories) > 0 && len(v.Products) > 0
	}
	ui.Show(shown, func() {
		ui.DynamicOn(m.tab.Get, func(tab int) {
			a := look.Action{Label: "Thêm món", Icon: icon.Plus, OnClick: m.addProduct}
			if tab == groupsTab {
				a.Label, a.OnClick = "Thêm nhóm", func() { m.guard(func() { m.open(m.groupForm(nil)) }) }
			}
			m.main(a, &m.add)
		})
	})
}

func (m *model) addProduct()  { m.guard(func() { m.open(m.productForm(nil)) }) }
func (m *model) addCategory() { m.guard(func() { m.open(m.categoryForm(nil)) }) }

// products là tab món: danh mục bên trái, bảng món bên phải.
func (m *model) products() {
	ui.Show(func() bool { return len(m.menu.Get().Categories) == 0 }, func() {
		m.empty("Chưa có danh mục", "Thêm danh mục", m.addCategory)
	}, func() {
		ui.Row().Style(fill, s.Gap(look.Space24)).Children(func() {
			// Khung chi tiết cần chỗ, nên danh mục chuyển thành ô chọn ở hàng tìm kiếm.
			ui.Show(func() bool { return m.form.Get() == nil }, m.rail)
			ui.Column().Style(s.Grow(1), s.Basis(0), s.MinWidth(0), s.Height(s.Fill), s.Gap(look.Space16)).Children(func() {
				ui.Show(func() bool { return len(m.menu.Get().Products) == 0 }, func() {
					m.empty("Chưa có món", "Thêm món", m.addProduct)
				}, func() {
					m.filters()
					m.table()
				})
			})
		})
	})
}

func (m *model) rail() {
	ui.Column().Style(s.Width(railWidth), s.NoShrink(true), s.Height(s.Fill), s.Gap(look.Space12)).Children(func() {
		ui.ScrollView().Style(fill).Children(func() {
			ui.Column().Role(ui.RoleGroup).Label("Danh mục").Style(s.Width(s.Fill), s.Gap(look.Space8)).Children(func() {
				m.railItem(client.Category{Name: "Tất cả", Active: true})
				ui.For(func() []client.Category { return m.menu.Get().Categories }, func(c client.Category) client.ID { return c.Id }, m.railItem)
			})
		})
		ui.Show(m.manage, func() {
			ui.Show(func() bool { _, ok := categoryIn(m.menu.Get(), m.category.Get()); return ok }, func() {
				look.Secondary(look.Action{Label: "Sửa danh mục", Icon: icon.PencilSimple, OnClick: func() {
					if c, ok := categoryIn(m.menu.Peek(), m.category.Peek()); ok {
						m.guard(func() { m.open(m.categoryForm(&c)) })
					}
				}})
			})
			look.Secondary(look.Action{Label: "Thêm danh mục", Icon: icon.Plus, OnClick: m.addCategory})
		})
	})
}

func (m *model) railItem(c client.Category) {
	picked := func() bool { return m.category.Get() == c.Id }
	el := ui.ButtonBase().Label(c.Name).OnClick(func() { m.category.Set(c.Id) }).Style(railRow, s.When(picked, railPicked))
	ui.Effect(func() {
		if picked() {
			el.Current(ui.CurrentItem)
			return
		}
		el.Current(ui.CurrentNone)
	})
	el.Children(func() {
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(look.Space4)).Children(func() {
			ui.Text(c.Name)
			if !c.Active {
				look.Status(look.Neutral, "Ngừng dùng")
			}
		})
	})
}

func (m *model) filters() {
	none := ui.NewSignal("")
	ui.Row().Style(s.Width(s.Fill), s.NoShrink(true), s.Align(s.End), s.Gap(look.Space8)).Children(func() {
		ui.Column().Style(s.Grow(1), s.Basis(0), s.MinWidth(0)).Children(func() {
			look.Field("Tìm món", none, func() ui.Element {
				in := ui.TextInput(m.query).Search().Autocorrect(false)
				in.OnKey(func(k ui.KeyEvent) bool {
					if k.Key != ui.KeyEscape || m.query.Peek() == "" {
						return false
					}
					m.query.Set("")
					return true
				})
				return in.Style(look.Input)
			})
		})
		ui.Show(func() bool { return m.form.Get() != nil }, func() {
			ui.Column().Style(s.Grow(1), s.Basis(0), s.MinWidth(0)).Children(func() {
				look.Select("Lọc danh mục", m.category, nil, func() []client.ID {
					ids := []client.ID{{}}
					for _, c := range m.menu.Get().Categories {
						ids = append(ids, c.Id)
					}
					return ids
				}, func(id client.ID) string {
					if c, ok := categoryIn(m.menu.Peek(), id); ok {
						return marked(c.Name, c.Active)
					}
					return "Tất cả"
				})
			})
		})
	})
}

// item là phần của món mà một hàng hiện. Trạng thái hết hàng để riêng, vì hàng được dựng lại mỗi khi item đổi
// và công tắc đang bấm sẽ mất focus.
type item struct {
	id          client.ID
	name, price string
	// hidden là món đang bán nhưng không ai thấy, vì danh mục ngừng dùng.
	active, hidden bool
}

func (m *model) visible() []item {
	v, only, query, manage := m.menu.Get(), m.category.Get(), m.query.Get(), m.manage.Get()
	place, using := map[client.ID]int{}, map[client.ID]bool{}
	for i, c := range v.Categories {
		place[c.Id], using[c.Id] = i, c.Active
	}
	_, known := place[only]
	products := slices.DeleteFunc(slices.Clone(v.Products), func(p client.Product) bool {
		return known && p.CategoryId != only || !manage && (!p.Active || !using[p.CategoryId]) || !matches(p.Name, query)
	})
	slices.SortStableFunc(products, func(a, b client.Product) int { return place[a.CategoryId] - place[b.CategoryId] })
	out := make([]item, 0, len(products))
	for _, p := range products {
		out = append(out, item{id: p.Id, name: p.Name, price: priceRange(p), active: p.Active, hidden: p.Active && !using[p.CategoryId]})
	}
	return out
}

func (m *model) table() {
	items := ui.NewMemoFunc(m.visible, slices.Equal)
	size := m.c.Size()
	compact := ui.NewMemo(func() bool { return m.form.Get() != nil && size.Get().Width < compactBelow })
	ui.Show(func() bool { return len(items.Get()) == 0 }, func() {
		look.Empty("Không tìm thấy món nào", func() {
			look.Secondary(look.Action{Label: "Xem tất cả món", OnClick: func() {
				m.query.Set("")
				m.category.Set(client.ID{})
			}})
		})
	}, func() {
		type layout struct{ compact, manage bool }
		ui.DynamicOn(func() layout { return layout{compact.Get(), m.manage.Get()} }, func(l layout) { m.rows(items, l.compact, l.manage) })
	})
}

func (m *model) rows(items *ui.Memo[[]item], compact, manage bool) {
	columns := []ui.TableColumn{
		{Title: "Món", Fixed: true},
		{Title: "Giá", Width: priceWidth, Align: s.End, Fixed: true},
		{Title: "Hết hàng", Width: availabilityWidth, Fixed: true},
	}
	if compact {
		columns = slices.Delete(columns, 1, 2)
	}
	table := ui.Table(items, func(x item) client.ID { return x.id }, columns, func(x item, col int) {
		switch {
		case col == 0:
			ui.Column().Style(s.Width(s.Fill), s.MinWidth(0), s.Gap(look.Space4)).Children(func() {
				ui.Text(x.name).Style(look.Strong)
				if compact {
					ui.Text(x.price).Style(look.Small, look.Digits)
				}
				if x.hidden {
					look.Status(look.Warning, "Ẩn theo danh mục")
				} else if !x.active {
					look.Status(look.Neutral, "Ngừng bán")
				}
			})
		case col == 1 && !compact:
			ui.Text(x.price).Style(look.Body, look.Digits)
		default:
			m.availability(x.id, x.name, func(ctx context.Context, soldOut bool) (bool, error) {
				v, err := m.api.SetProductAvailability(ctx, x.id, soldOut)
				return v.SoldOut, err
			})
		}
	}).RowHeight(0).RowLabel(func(x item) string { return x.name }).Label("Danh sách món").Style(fill)
	m.list = table.Rows.Element
	if !manage {
		return
	}
	table.Rows.SelectionColor(look.AccentTint)
	table.Select(m.picked).OnActivate(func(x item) {
		if f := m.form.Peek(); f != nil && f.id == x.id {
			f.first()
		}
	})
	table.OnChange(func() {
		want, now := m.picked.Peek(), client.ID{}
		if f := m.form.Peek(); f != nil {
			now = f.id
		}
		m.picked.Set(now)
		m.guard(func() {
			if p, ok := productIn(m.menu.Peek(), want); ok {
				m.open(m.productForm(&p))
			}
		})
	})
	// Bảng vừa được dựng lại vì khung chi tiết mở ra: cuộn về món đang sửa.
	if i := slices.IndexFunc(items.Peek(), func(x item) bool { return x.id == m.picked.Peek() }); i >= 0 {
		table.Rows.ScrollTo(i, s.Center)
	}
}

// availability là công tắc hết hàng của một món hoặc tùy chọn, hoặc chỉ là nhãn khi người dùng không được đổi.
func (m *model) availability(id client.ID, name string, send func(context.Context, bool) (bool, error)) ui.Element {
	soldOut := func() bool { return m.soldOut.Get()[id] }
	return ui.Row().Style(s.MinHeight(look.Touch), s.Align(s.Center), s.Gap(look.Space8)).Children(func() {
		ui.Show(m.adjust, func() {
			on := ui.NewSignal(m.soldOut.Peek()[id])
			ui.Watch(soldOut, func(now, _ bool) { on.Set(now) })
			look.Switch(on, "Hết hàng: "+name).OnChange(func() { m.setSoldOut(id, name, on.Peek(), send) })
		})
		ui.Show(soldOut, func() { look.Status(look.Warning, "Hết hàng") })
	})
}

// footer giữ sẵn một dòng dưới danh sách cho số món và lời báo dữ liệu cũ, để lời báo không xô nội dung.
func (m *model) footer(tab int) {
	ui.Row().Style(s.Width(s.Fill), s.NoShrink(true), s.MinHeight(look.Touch), s.Align(s.Center), s.Gap(look.Space12)).Children(func() {
		ui.Show(m.stale, func() {
			ui.Text("Danh sách có thể đã cũ").Role(ui.RoleStatus).Style(s.FontSize(14), s.TextColor(s.Palette.Warning), s.MinWidth(0))
			look.Secondary(look.Action{Label: "Thử lại", OnClick: m.load})
		}, func() {
			if tab == productsTab {
				ui.Text(func() string {
					if n := len(m.visible()); n > 0 {
						return fmt.Sprintf("%d món", n)
					}
					return ""
				}).Role(ui.RoleStatus).Style(look.Small)
			}
		})
	})
}
