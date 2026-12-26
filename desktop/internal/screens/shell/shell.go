// Package shell là khung app sau khi đăng nhập: danh sách màn hình, người dùng và trạng thái kết nối.
package shell

import (
	"context"
	"slices"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/lehieu2003/coffee-pos/api/client"
	"github.com/lehieu2003/coffee-pos/desktop/internal/backend"
	"github.com/lehieu2003/coffee-pos/desktop/internal/look"
)

// Screen là một mục ở thanh bên. Permission rỗng thì ai cũng thấy.
// View được dựng lại mỗi lần mở màn hình; yêu cầu gọi bằng backend.Run bị hủy khi rời màn hình.
type Screen struct {
	ID, Title, Permission string
	View                  func()
}

var (
	frame   = s.Of(s.Width(s.Fill), s.Height(s.Fill))
	side    = s.Of(s.Width(220), s.Height(s.Fill), s.Padding(12), s.Gap(12), s.Background(s.Palette.Surface), s.BorderWidth(0, 1, 0, 0), s.BorderColor(s.Palette.Border))
	content = s.Of(s.Grow(1), s.MinWidth(0), s.Height(s.Fill))
	body    = s.Of(s.Grow(1), s.MinHeight(0))
	status  = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Width(s.Fill), s.MinHeight(36), s.Gap(8), s.Padding(0, 8))
	dot     = s.Of(s.Width(8), s.Height(8), s.Radius(4), s.Background(s.Palette.Success))
)

var roleNames = map[client.Role]string{
	client.RoleCashier: "Thu ngân",
	client.RoleBarista: "Pha chế",
	client.RoleServer:  "Giao đồ",
	client.RoleManager: "Quản lý",
}

// View hiện các màn hình mà nhân viên đang đăng nhập được dùng, màn đầu tiên mở sẵn.
func View(session *backend.Session, screens []Screen) func() {
	return func() {
		session.Attach(ui.Current())
		allowed := ui.NewMemoFunc(func() []string {
			var ids []string
			for _, screen := range screens {
				if session.Can(screen.Permission) {
					ids = append(ids, screen.ID)
				}
			}
			return ids
		}, slices.Equal)
		find := func(id string) Screen {
			i := slices.IndexFunc(screens, func(screen Screen) bool { return screen.ID == id })
			return screens[i]
		}

		current := ui.NewSignal("")
		ui.WatchFunc(allowed.Get, func(ids, _ []string) {
			if slices.Contains(ids, current.Peek()) {
				return
			}
			if len(ids) == 0 {
				current.Set("")
				return
			}
			current.Set(ids[0])
		}, slices.Equal)

		ui.Row().Style(frame).Children(func() {
			ui.Column().Style(side).Children(func() {
				ui.Sidebar(current, func() {
					ui.For(allowed, func(id string) string { return id }, func(id string) {
						ui.SidebarItem(id, nil, find(id).Title).Style(look.Control)
					})
				}).Label("Màn hình").Style(s.Grow(1), s.Width(s.Fill), s.Padding(0), s.Background(s.Transparent))
				account(session)
			})
			ui.Column().Style(content).Children(func() {
				ui.Column().Style(body).Children(func() {
					ui.DynamicOn(current.Get, func(id string) {
						if id == "" {
							ui.Column().Style(frame, s.Align(s.Center), s.Justify(s.Center)).Children(func() {
								ui.Text("Tài khoản này chưa có màn hình nào").Style(look.Muted, s.FontSize(16))
							})
							return
						}
						backend.BindScreen(ui.Current())
						find(id).View()
					})
				})
			})
		})
	}
}

// account là góc dưới thanh bên: trạng thái app, người đang dùng và nút đăng xuất.
// Trạng thái nằm ở đây, trên một chỗ giữ sẵn, để báo mất kết nối không xô nội dung đang làm dở.
func account(session *backend.Session) {
	c := ui.Current()
	staff := func(text func(*client.Staff) string) func() string {
		return func() string {
			if v := session.Staff.Get(); v != nil {
				return text(v)
			}
			return ""
		}
	}
	ui.Show(func() bool { return session.RequiredVersion.Get() != "" }, func() {
		ui.Text("Cần cập nhật ứng dụng").Role(ui.RoleStatus).Style(status, look.Banner)
	})
	ui.Show(session.Online, func() {
		ui.Row().Style(status).Children(func() {
			ui.Box().Style(dot)
			ui.Text("Đã kết nối").Style(look.Muted)
		})
	}, func() {
		ui.Text("Mất kết nối").Role(ui.RoleStatus).Style(status, look.Banner)
	})
	ui.Column().Style(s.Gap(2), s.Padding(0, 8)).Children(func() {
		name := staff(func(v *client.Staff) string { return v.DisplayName })
		ui.Text(name).Tooltip(name).Style(s.FontSize(16), s.FontWeight(s.Semibold), s.MaxLines(2))
		ui.Text(staff(func(v *client.Staff) string { return roles(v.Roles) })).Style(look.Muted)
	})
	ui.Button("Đăng xuất").Style(look.Control).OnClick(func() {
		// Lỗi được bỏ qua: máy này đã đăng xuất, kể cả khi không báo được cho server.
		backend.Run(c, func(ctx context.Context) (bool, error) { return true, session.Logout(ctx) }, func(bool, error) {})
	})
}

func roles(roles []client.Role) string {
	var names []string
	for _, r := range roles {
		if name := roleNames[r]; name != "" {
			names = append(names, name)
		}
	}
	return strings.Join(names, ", ")
}
