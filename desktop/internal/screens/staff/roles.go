package staff

import (
	"slices"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/lehieu2003/coffee-pos/api/client"
	"github.com/lehieu2003/coffee-pos/desktop/internal/look"
)

type roleInfo struct {
	role       client.Role
	name, does string
}

// roles là các vai trò theo thứ tự hiện, kèm việc mà vai trò đó làm được.
var roles = []roleInfo{
	{client.RoleCashier, "Thu ngân", "Bán hàng, thu tiền, giao đồ, tra cứu đơn"},
	{client.RoleBarista, "Pha chế", "Làm món, báo món hết hàng, còn hàng"},
	{client.RoleServer, "Giao đồ", "Giao đồ, gọi và thu thiết bị báo"},
	{client.RoleManager, "Quản lý", "Làm mọi việc, gồm quản lý nhân viên và menu"},
}

func roleNames(have []client.Role) string {
	var names []string
	for _, r := range roles {
		if slices.Contains(have, r.role) {
			names = append(names, r.name)
		}
	}
	return strings.Join(names, ", ")
}

// sameRoles so hai danh sách vai trò, không kể thứ tự.
func sameRoles(a, b []client.Role) bool {
	a, b = slices.Clone(a), slices.Clone(b)
	slices.Sort(a)
	slices.Sort(b)
	return slices.Equal(a, b)
}

// roleEdits là các vai trò mà người dùng đã thêm và bỏ.
type roleEdits struct{ add, remove []client.Role }

func (e roleEdits) none() bool { return len(e.add)+len(e.remove) == 0 }

// apply áp thay đổi lên have. Vai trò mà bản app này chưa biết thì giữ nguyên.
func (e roleEdits) apply(have []client.Role) []client.Role {
	out := []client.Role{}
	for _, r := range roles {
		if slices.Contains(e.add, r.role) || slices.Contains(have, r.role) && !slices.Contains(e.remove, r.role) {
			out = append(out, r.role)
		}
	}
	for _, r := range have {
		if !slices.ContainsFunc(roles, func(known roleInfo) bool { return known.role == r }) {
			out = append(out, r)
		}
	}
	return out
}

// roleBoxes là các ô đánh dấu vai trò của một form, theo thứ tự của roles.
type roleBoxes []*ui.Signal[bool]

func newRoleBoxes(have []client.Role) roleBoxes {
	var out roleBoxes
	for _, r := range roles {
		out = append(out, ui.NewSignal(slices.Contains(have, r.role)))
	}
	return out
}

// edits là phần các ô khác với have.
func (b roleBoxes) edits(have []client.Role) roleEdits {
	var out roleEdits
	for i, on := range b {
		switch now, was := on.Get(), slices.Contains(have, roles[i].role); {
		case now && !was:
			out.add = append(out.add, roles[i].role)
		case was && !now:
			out.remove = append(out.remove, roles[i].role)
		}
	}
	return out
}

// rebase đưa các ô chưa sửa so với was về giá trị trong now.
func (b roleBoxes) rebase(was, now []client.Role) {
	for i, on := range b {
		if on.Peek() == slices.Contains(was, roles[i].role) {
			on.Set(slices.Contains(now, roles[i].role))
		}
	}
}

// build dựng các ô, mỗi ô kèm một câu nói vai trò đó làm được gì.
func (b roleBoxes) build(f *form) {
	v := f.field("roles")
	ui.Column().Role(ui.RoleGroup).Label("Vai trò").Style(s.Width(s.Fill), s.Gap(look.Space8)).Children(func() {
		ui.Text("Vai trò").Style(look.Body, s.FontWeight(s.Medium))
		// Trên các ô, để cửa sổ thấp không che mất.
		message := ui.Text(v.failure).Role(ui.RoleAlert).Style(s.FontSize(14), s.TextColor(s.Palette.Danger)).
			Hidden(func() bool { return v.failure.Get() == "" })
		for i, on := range b {
			box := ui.Checkbox(on, "").Label(roles[i].name).Description(roles[i].does).Disabled(f.busy).DimDisabled(false).
				Style(look.Control, s.Width(s.Fill), s.Gap(look.Space12)).Children(func() {
				ui.Column().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
					ui.Text(roles[i].name).Style(look.Body)
					ui.Text(roles[i].does).Style(look.Small)
				})
			})
			ui.Watch(on.Get, func(bool, bool) { v.failure.Set("") })
			if i == 0 {
				v.input = box
			}
		}
		v.input.ErrorMessage(message).Invalid(func() bool { return v.failure.Get() != "" })
	})
}
