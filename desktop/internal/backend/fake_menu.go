package backend

import (
	"cmp"
	"context"
	"fmt"
	"math"
	"slices"
	"strings"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"

	"github.com/lehieu2003/coffee-pos/api/client"
)

// nameKey là khóa so trùng tên của server: NFC, gộp khoảng trắng, chữ thường.
func nameKey(name string) string {
	return strings.ToLower(strings.Join(strings.Fields(norm.NFC.String(name)), " "))
}

func duplicateName(field string, inactive bool) error {
	message := "Tên này đã có."
	if inactive {
		message = "Tên này đã có ở một mục đang ngừng dùng."
	}
	return fakeError(client.ErrorCodeDuplicateName, message, field)
}

func checkRange(n, lo, hi int64, message, field string) error {
	if n < lo || n > hi {
		return invalid(message, field)
	}
	return nil
}

func checkPosition(n int32, field string) error {
	return checkRange(int64(n), 0, 10000, "Thứ tự phải từ 0 đến 10000.", field)
}

func checkVersion(n int64) error {
	return checkRange(n, 1, math.MaxInt64, "Phiên bản không hợp lệ. Hãy tải lại.", "version")
}

// child là một size hoặc một tùy chọn; hai loại theo cùng quy tắc.
type child struct {
	id       *client.ID // nil là dòng mới.
	name     string
	price    int64
	position int32
	active   bool
	soldOut  bool
}

// checkChildren kiểm tra các dòng gửi lên theo schema.
func checkChildren(field string, sent []child) error {
	for i := range sent {
		c := &sent[i]
		at := func(name string) string { return fmt.Sprintf("%s[%d].%s", field, i, name) }
		if err := cmp.Or(checkName(&c.name, at("name")),
			checkRange(c.price, 0, 100_000_000, "Giá phải từ 0 đến 100.000.000đ.", at("price")),
			checkPosition(c.position, at("position"))); err != nil {
			return err
		}
	}
	return nil
}

// mergeChildren trả về các dòng của món hoặc nhóm sau khi lưu: old là các dòng đang có, sent là các dòng gửi lên.
// Dòng không được gửi thì ngừng dùng; dòng mới trùng tên dòng ngừng dùng thì dùng lại dòng đó.
func (f *Fake) mergeChildren(field string, old, sent []child) ([]child, error) {
	kept, keys := map[client.ID]bool{}, map[string]bool{}
	for i, c := range sent {
		if c.id == nil {
			continue
		}
		if kept[*c.id] || !slices.ContainsFunc(old, func(o child) bool { return *o.id == *c.id }) {
			return nil, invalid("Mục này không còn. Hãy tải lại.", fmt.Sprintf("%s[%d].id", field, i))
		}
		kept[*c.id] = true
	}
	unsent := map[string]child{}
	for _, o := range old {
		if !kept[*o.id] {
			unsent[nameKey(o.name)] = o
		}
	}
	var out []child
	for i, c := range sent {
		key, at := nameKey(c.name), fmt.Sprintf("%s[%d].name", field, i)
		if keys[key] {
			return nil, duplicateName(at, false)
		}
		keys[key] = true
		o, taken := unsent[key]
		switch {
		case c.id != nil && taken:
			return nil, duplicateName(at, true)
		case c.id != nil:
			c.soldOut = old[slices.IndexFunc(old, func(o child) bool { return *o.id == *c.id })].soldOut
		case taken:
			c.id, c.soldOut = o.id, o.soldOut
			kept[*o.id] = true
		default:
			c.id = new(f.newID())
		}
		out = append(out, c)
	}
	for _, o := range old {
		if !kept[*o.id] {
			o.active = false
			out = append(out, o)
		}
	}
	slices.SortStableFunc(out, func(a, b child) int {
		return cmp.Or(cmp.Compare(a.position, b.position), cmp.Compare(a.name, b.name))
	})
	return out, nil
}

func activeCount(rows []child) int64 {
	var n int64
	for _, c := range rows {
		if c.active {
			n++
		}
	}
	return n
}

// visible bỏ mục ngừng dùng như menu mặc định.
func visible(m client.Menu) client.Menu {
	categories, groups := map[client.ID]bool{}, map[client.ID]bool{}
	m.Categories = slices.DeleteFunc(m.Categories, func(c client.Category) bool {
		categories[c.Id] = c.Active
		return !c.Active
	})
	m.ModifierGroups = slices.DeleteFunc(m.ModifierGroups, func(g client.ModifierGroup) bool {
		groups[g.Id] = g.Active
		return !g.Active
	})
	for i, g := range m.ModifierGroups {
		m.ModifierGroups[i].Modifiers = slices.DeleteFunc(g.Modifiers, func(m client.Modifier) bool { return !m.Active })
	}
	m.Products = slices.DeleteFunc(m.Products, func(p client.Product) bool { return !p.Active || !categories[p.CategoryId] })
	for i, p := range m.Products {
		m.Products[i].Variants = slices.DeleteFunc(p.Variants, func(v client.Variant) bool { return !v.Active })
		m.Products[i].ModifierGroupIds = slices.DeleteFunc(p.ModifierGroupIds, func(id client.ID) bool { return !groups[id] })
	}
	return m
}

// menuFor là menu mà người đang đăng nhập thấy, xếp như server.
func (f *Fake) menuFor(includeInactive bool) client.Menu {
	m := clone(f.menu)
	slices.SortStableFunc(m.Categories, func(a, b client.Category) int {
		return cmp.Or(cmp.Compare(a.Position, b.Position), cmp.Compare(a.Name, b.Name))
	})
	slices.SortStableFunc(m.Products, func(a, b client.Product) int {
		return cmp.Or(cmp.Compare(a.Position, b.Position), cmp.Compare(a.Name, b.Name))
	})
	slices.SortStableFunc(m.ModifierGroups, func(a, b client.ModifierGroup) int { return cmp.Compare(a.Name, b.Name) })
	for _, p := range m.Products {
		slices.SortStableFunc(p.Variants, func(a, b client.Variant) int {
			return cmp.Or(cmp.Compare(a.Position, b.Position), cmp.Compare(a.Name, b.Name))
		})
	}
	for _, g := range m.ModifierGroups {
		slices.SortStableFunc(g.Modifiers, func(a, b client.Modifier) int {
			return cmp.Or(cmp.Compare(a.Position, b.Position), cmp.Compare(a.Name, b.Name))
		})
	}
	if includeInactive && f.can(client.PermissionMenuManage) {
		return m
	}
	return visible(m)
}

// GetMenu trả menu. Mục ngừng dùng chỉ có khi includeInactive và người gọi có menu.manage.
func (f *Fake) GetMenu(ctx context.Context, includeInactive bool) (client.Menu, error) {
	return do(ctx, f, Call{Op: "GetMenu", Body: includeInactive}, func() (client.Menu, error) {
		return f.menuFor(includeInactive), nil
	})
}

func (f *Fake) categoryIndex(id client.ID) int {
	return slices.IndexFunc(f.menu.Categories, func(c client.Category) bool { return c.Id == id })
}

// checkCategory kiểm tra danh mục theo schema.
func checkCategory(c *client.Category) error {
	return cmp.Or(checkName(&c.Name, "name"), checkPosition(c.Position, "position"))
}

func (f *Fake) checkCategoryName(c client.Category) error {
	for _, o := range f.menu.Categories {
		if o.Id != c.Id && nameKey(o.Name) == nameKey(c.Name) {
			return duplicateName("name", !o.Active)
		}
	}
	return nil
}

// CreateCategory thêm danh mục.
func (f *Fake) CreateCategory(ctx context.Context, body client.CategoryCreate) (client.Category, error) {
	return do(ctx, f, Call{Op: "CreateCategory", Body: body}, func() (client.Category, error) {
		c := client.Category{Id: f.newID(), Name: body.Name, Position: body.Position, Active: body.Active, Version: 1}
		if err := checkCategory(&c); err != nil {
			return client.Category{}, err
		}
		if err := f.checkCategoryName(c); err != nil {
			return client.Category{}, err
		}
		f.menu.Categories = append(f.menu.Categories, c)
		return c, nil
	})
}

// UpdateCategory thay nội dung danh mục.
func (f *Fake) UpdateCategory(ctx context.Context, id client.ID, body client.CategoryUpdate) (client.Category, error) {
	return do(ctx, f, Call{Op: "UpdateCategory", ID: id, Body: body}, func() (client.Category, error) {
		c := client.Category{Id: id, Name: body.Name, Position: body.Position, Active: body.Active, Version: body.Version + 1}
		if err := cmp.Or(checkCategory(&c), checkVersion(body.Version)); err != nil {
			return client.Category{}, err
		}
		i := f.categoryIndex(id)
		if i < 0 {
			return client.Category{}, notFound()
		}
		if f.menu.Categories[i].Version != body.Version {
			return client.Category{}, conflict()
		}
		if err := f.checkCategoryName(c); err != nil {
			return client.Category{}, err
		}
		f.menu.Categories[i] = c
		return c, nil
	})
}

func (f *Fake) productIndex(id client.ID) int {
	return slices.IndexFunc(f.menu.Products, func(p client.Product) bool { return p.Id == id })
}

// checkProduct kiểm tra món theo schema.
func checkProduct(p *client.Product, sent []child) error {
	if err := cmp.Or(checkName(&p.Name, "name"), checkPosition(p.Position, "position")); err != nil {
		return err
	}
	if utf8.RuneCountInString(p.Description) > 500 {
		return invalid("Mô tả dài tối đa 500 ký tự.", "description")
	}
	seen := map[client.ID]bool{}
	for _, id := range p.ModifierGroupIds {
		if seen[id] {
			return invalid("Có nhóm tùy chọn bị trùng.", "modifier_group_ids")
		}
		seen[id] = true
	}
	if len(p.ModifierGroupIds) > 20 {
		return invalid("Mỗi món có tối đa 20 nhóm tùy chọn.", "modifier_group_ids")
	}
	if len(sent) == 0 {
		return invalid("Món cần ít nhất một size đang bán.", "variants")
	}
	if len(sent) > 20 {
		return invalid("Mỗi món có tối đa 20 size.", "variants")
	}
	return checkChildren("variants", sent)
}

// buildProduct kiểm tra phần còn lại, cần dữ liệu đang có, và gộp size với các size đang có.
func (f *Fake) buildProduct(p client.Product, old []client.Variant, sent []child) (client.Product, error) {
	none := client.Product{}
	if activeCount(sent) == 0 {
		return none, invalid("Món cần ít nhất một size đang bán.", "variants")
	}
	var rows []child
	for _, v := range old {
		rows = append(rows, child{id: new(v.Id), name: v.Name, price: v.Price, position: v.Position, active: v.Active})
	}
	rows, err := f.mergeChildren("variants", rows, sent)
	if err != nil {
		return none, err
	}
	if f.categoryIndex(p.CategoryId) < 0 {
		return none, invalid("Danh mục không còn. Hãy tải lại.", "category_id")
	}
	for _, o := range f.menu.Products {
		if o.Id != p.Id && o.CategoryId == p.CategoryId && nameKey(o.Name) == nameKey(p.Name) {
			return none, duplicateName("name", !o.Active)
		}
	}
	if slices.ContainsFunc(p.ModifierGroupIds, func(id client.ID) bool { return f.groupIndex(id) < 0 }) {
		return none, invalid("Nhóm tùy chọn không còn. Hãy tải lại.", "modifier_group_ids")
	}
	p.Variants = []client.Variant{}
	for _, c := range rows {
		p.Variants = append(p.Variants, client.Variant{Id: *c.id, Name: c.name, Price: c.price, Position: c.position, Active: c.active})
	}
	return p, nil
}

// CreateProduct thêm món.
func (f *Fake) CreateProduct(ctx context.Context, body client.ProductCreate) (client.Product, error) {
	return do(ctx, f, Call{Op: "CreateProduct", Body: body}, func() (client.Product, error) {
		var sent []child
		for _, v := range body.Variants {
			sent = append(sent, child{name: v.Name, price: v.Price, position: v.Position, active: v.Active})
		}
		p := client.Product{
			Id: f.newID(), CategoryId: body.CategoryId, Name: body.Name, Description: body.Description,
			Position: body.Position, Active: body.Active, Version: 1, ModifierGroupIds: slices.Clone(list(body.ModifierGroupIds)),
		}
		if err := checkProduct(&p, sent); err != nil {
			return client.Product{}, err
		}
		p, err := f.buildProduct(p, nil, sent)
		if err != nil {
			return p, err
		}
		f.menu.Products = append(f.menu.Products, p)
		return clone(p), nil
	})
}

// UpdateProduct thay nội dung món.
func (f *Fake) UpdateProduct(ctx context.Context, id client.ID, body client.ProductUpdate) (client.Product, error) {
	return do(ctx, f, Call{Op: "UpdateProduct", ID: id, Body: body}, func() (client.Product, error) {
		var sent []child
		for _, v := range body.Variants {
			sent = append(sent, child{id: v.Id, name: v.Name, price: v.Price, position: v.Position, active: v.Active})
		}
		p := client.Product{
			Id: id, CategoryId: body.CategoryId, Name: body.Name, Description: body.Description, Position: body.Position,
			Active: body.Active, Version: body.Version + 1, ModifierGroupIds: slices.Clone(list(body.ModifierGroupIds)),
		}
		if err := cmp.Or(checkProduct(&p, sent), checkVersion(body.Version)); err != nil {
			return client.Product{}, err
		}
		i := f.productIndex(id)
		if i < 0 {
			return client.Product{}, notFound()
		}
		old := f.menu.Products[i]
		if old.Version != body.Version {
			return client.Product{}, conflict()
		}
		p.SoldOut = old.SoldOut
		p, err := f.buildProduct(p, old.Variants, sent)
		if err != nil {
			return p, err
		}
		f.menu.Products[i] = p
		return clone(p), nil
	})
}

// SetProductAvailability đánh dấu món hết hàng hoặc còn hàng. Người không có menu.manage chỉ thấy
// phần có trong menu mặc định.
func (f *Fake) SetProductAvailability(ctx context.Context, id client.ID, soldOut bool) (client.Product, error) {
	return do(ctx, f, Call{Op: "SetProductAvailability", ID: id, Body: soldOut}, func() (client.Product, error) {
		find := func() int {
			return slices.IndexFunc(f.menuFor(true).Products, func(p client.Product) bool { return p.Id == id })
		}
		if find() < 0 {
			return client.Product{}, notFound()
		}
		f.menu.Products[f.productIndex(id)].SoldOut = soldOut
		return f.menuFor(true).Products[find()], nil
	})
}

func (f *Fake) groupIndex(id client.ID) int {
	return slices.IndexFunc(f.menu.ModifierGroups, func(g client.ModifierGroup) bool { return g.Id == id })
}

// checkGroup kiểm tra nhóm theo schema.
func checkGroup(g *client.ModifierGroup, sent []child) error {
	const count = "Số lượng chọn phải từ 0 đến 50."
	if err := cmp.Or(checkName(&g.Name, "name"), checkRange(int64(g.MinSelect), 0, 50, count, "min_select"),
		checkRange(int64(g.MaxSelect), 0, 50, count, "max_select")); err != nil {
		return err
	}
	if len(sent) > 50 {
		return invalid("Mỗi nhóm có tối đa 50 tùy chọn.", "modifiers")
	}
	return checkChildren("modifiers", sent)
}

// buildGroup kiểm tra phần còn lại, cần dữ liệu đang có, và gộp tùy chọn với các tùy chọn đang có.
func (f *Fake) buildGroup(g client.ModifierGroup, old []client.Modifier, sent []child) (client.ModifierGroup, error) {
	none := client.ModifierGroup{}
	if g.MinSelect > g.MaxSelect {
		return none, invalid("Số chọn tối thiểu không được lớn hơn tối đa.", "min_select")
	}
	if g.Active && activeCount(sent) < int64(g.MinSelect) {
		return none, invalid("Nhóm có ít tùy chọn đang dùng hơn số chọn tối thiểu.", "min_select")
	}
	var rows []child
	for _, m := range old {
		rows = append(rows, child{id: new(m.Id), name: m.Name, price: m.Price, position: m.Position, active: m.Active, soldOut: m.SoldOut})
	}
	rows, err := f.mergeChildren("modifiers", rows, sent)
	if err != nil {
		return none, err
	}
	for _, o := range f.menu.ModifierGroups {
		if o.Id != g.Id && nameKey(o.Name) == nameKey(g.Name) {
			return none, duplicateName("name", !o.Active)
		}
	}
	g.Modifiers = []client.Modifier{}
	for _, c := range rows {
		g.Modifiers = append(g.Modifiers, client.Modifier{
			Id: *c.id, Name: c.name, Price: c.price, Position: c.position, Active: c.active, SoldOut: c.soldOut,
		})
	}
	return g, nil
}

// CreateModifierGroup thêm nhóm tùy chọn.
func (f *Fake) CreateModifierGroup(ctx context.Context, body client.ModifierGroupCreate) (client.ModifierGroup, error) {
	return do(ctx, f, Call{Op: "CreateModifierGroup", Body: body}, func() (client.ModifierGroup, error) {
		var sent []child
		for _, m := range body.Modifiers {
			sent = append(sent, child{name: m.Name, price: m.Price, position: m.Position, active: m.Active})
		}
		g := client.ModifierGroup{
			Id: f.newID(), Name: body.Name, MinSelect: body.MinSelect, MaxSelect: body.MaxSelect, Active: body.Active, Version: 1,
		}
		if err := checkGroup(&g, sent); err != nil {
			return client.ModifierGroup{}, err
		}
		g, err := f.buildGroup(g, nil, sent)
		if err != nil {
			return g, err
		}
		f.menu.ModifierGroups = append(f.menu.ModifierGroups, g)
		return clone(g), nil
	})
}

// UpdateModifierGroup thay nội dung nhóm.
func (f *Fake) UpdateModifierGroup(ctx context.Context, id client.ID, body client.ModifierGroupUpdate) (client.ModifierGroup, error) {
	return do(ctx, f, Call{Op: "UpdateModifierGroup", ID: id, Body: body}, func() (client.ModifierGroup, error) {
		var sent []child
		for _, m := range body.Modifiers {
			sent = append(sent, child{id: m.Id, name: m.Name, price: m.Price, position: m.Position, active: m.Active})
		}
		g := client.ModifierGroup{
			Id: id, Name: body.Name, MinSelect: body.MinSelect, MaxSelect: body.MaxSelect, Active: body.Active, Version: body.Version + 1,
		}
		if err := cmp.Or(checkGroup(&g, sent), checkVersion(body.Version)); err != nil {
			return client.ModifierGroup{}, err
		}
		i := f.groupIndex(id)
		if i < 0 {
			return client.ModifierGroup{}, notFound()
		}
		old := f.menu.ModifierGroups[i]
		if old.Version != body.Version {
			return client.ModifierGroup{}, conflict()
		}
		g, err := f.buildGroup(g, old.Modifiers, sent)
		if err != nil {
			return g, err
		}
		f.menu.ModifierGroups[i] = g
		return clone(g), nil
	})
}

// SetModifierAvailability đánh dấu tùy chọn hết hàng hoặc còn hàng. Người không có menu.manage chỉ đổi được
// tùy chọn có trong menu mặc định.
func (f *Fake) SetModifierAvailability(ctx context.Context, id client.ID, soldOut bool) (client.Modifier, error) {
	return do(ctx, f, Call{Op: "SetModifierAvailability", ID: id, Body: soldOut}, func() (client.Modifier, error) {
		for _, g := range f.menuFor(true).ModifierGroups {
			for _, m := range g.Modifiers {
				if m.Id != id {
					continue
				}
				modifiers := f.menu.ModifierGroups[f.groupIndex(g.Id)].Modifiers
				i := slices.IndexFunc(modifiers, func(m client.Modifier) bool { return m.Id == id })
				modifiers[i].SoldOut = soldOut
				return modifiers[i], nil
			}
		}
		return client.Modifier{}, notFound()
	})
}
