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
	"github.com/lehieu2003/coffee-pos/desktop/internal/icon"
	"github.com/lehieu2003/coffee-pos/desktop/internal/look"
	"github.com/lehieu2003/coffee-pos/desktop/internal/unsaved"
)

// Screen là một mục ở thanh bên. Permission rỗng thì ai cũng thấy. Icon lấy từ package icon.
// View được dựng lại mỗi lần mở màn hình; yêu cầu gọi bằng backend.Run bị hủy khi rời màn hình.
type Screen struct {
	ID, Title, Permission string
	Icon                  *ui.SVG
	View                  func()
}

var (
	frame = s.Of(s.Width(s.Fill), s.Height(s.Fill))
	side  = s.Of(s.Width(look.SidebarWidth), s.NoShrink(true), s.Height(s.Fill), s.Padding(look.Space12), s.Gap(look.Space12),
		s.Background(s.Palette.Surface), s.BorderWidth(0, 1, 0, 0), s.BorderColor(s.Palette.Border))
	item = s.Of(look.Option, s.Width(s.Fill), s.Justify(s.Start), s.Radius(look.Radius), s.FontWeight(s.Medium),
		s.Hover(s.Background(s.Palette.SurfaceHover)), s.Pressed(s.Background(s.Palette.SurfacePressed)))
	picked  = s.Of(s.Background(look.AccentTint), s.TextColor(s.Palette.Accent), s.Hover(s.Background(look.AccentTint)))
	content = s.Of(s.Grow(1), s.MinWidth(0), s.Height(s.Fill))
	body    = s.Of(s.Grow(1), s.MinHeight(0))
	line    = s.Of(s.Width(s.Fill), s.Height(1), s.Background(s.Palette.Border))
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
		unsaved.Host(session)
		look.Toasts()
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

		// closed là tên màn vừa phải đóng vì người dùng mất quyền, rỗng khi không có hoặc đã đọc lời báo.
		current, closed := ui.NewSignal(""), ui.NewSignal("")
		ui.WatchFunc(allowed.Get, func(ids, _ []string) {
			if slices.Contains(ids, current.Peek()) {
				return
			}
			if id := current.Peek(); id != "" {
				closed.Set(find(id).Title)
			}
			if len(ids) == 0 {
				current.Set("")
				return
			}
			current.Set(ids[0])
		}, slices.Equal)

		ui.Row().Style(frame).Children(func() {
			ui.Column().Style(side).Children(func() {
				ui.Column().Role(ui.RoleNavigation).Label("Màn hình").Style(s.Grow(1), s.Width(s.Fill), s.Gap(look.Space8)).Children(func() {
					ui.For(allowed, func(id string) string { return id }, func(id string) { navItem(find(id), current) })
				})
				ui.Box().Style(line)
				account(session, closed)
			})
			ui.Column().Style(content).Children(func() {
				ui.Column().Style(body).Children(func() {
					ui.DynamicOn(current.Get, func(id string) {
						if id == "" {
							ui.Column().Style(frame, s.Align(s.Center), s.Justify(s.Center)).Children(func() {
								ui.Text("Tài khoản này chưa có màn hình nào").Style(look.Body, s.TextColor(s.Palette.TextMuted))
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

// navItem là một mục ở thanh bên. Không dùng ui.SidebarItem vì nó cố định biểu tượng ở 16 và cắt tên dài.
func navItem(screen Screen, current *ui.Signal[string]) {
	c := ui.Current()
	selected := func() bool { return current.Get() == screen.ID }
	el := ui.ButtonBase().Label(screen.Title).OnClick(func() {
		if current.Peek() != screen.ID {
			unsaved.Ask(c, func() { current.Set(screen.ID) })
		}
	}).
		Style(item, s.When(selected, picked))
	ui.Effect(func() {
		if selected() {
			el.Current(ui.CurrentPage)
			return
		}
		el.Current(ui.CurrentNone)
	})
	el.Children(func() {
		if screen.Icon != nil {
			look.Icon(screen.Icon)
		}
		ui.Text(screen.Title).Style(s.Grow(1), s.MinWidth(0))
	})
}

// account là góc dưới thanh bên: trạng thái app, người đang dùng và nút đăng xuất.
// Trạng thái nằm ở đây, trên một chỗ giữ sẵn, để báo mất kết nối không xô nội dung đang làm dở.
// closed là tên màn vừa đóng vì mất quyền.
func account(session *backend.Session, closed *ui.Signal[string]) {
	c := ui.Current()
	staff := func(text func(*client.Staff) string) func() string {
		return func() string {
			if v := session.Staff.Get(); v != nil {
				return text(v)
			}
			return ""
		}
	}
	ui.Show(func() bool { return session.Refused.Get() || closed.Get() != "" }, func() {
		look.Notice(look.Critical, icon.WarningCircle, func() string {
			if session.Refused.Get() {
				return "Bạn không còn quyền làm việc vừa gửi, nên việc đó chưa được thực hiện."
			}
			return "Bạn không còn quyền dùng màn " + closed.Get() + ", nên màn đó đã đóng."
		})
		look.Secondary(look.Action{Label: "Đóng", OnClick: func() {
			session.Refused.Set(false)
			closed.Set("")
		}})
	})
	ui.Show(func() bool { return session.RequiredVersion.Get() != "" }, func() {
		look.Notice(look.Warning, icon.WarningCircle, "Cần cập nhật ứng dụng")
	})
	ui.Show(session.Online, func() {
		look.Notice(look.Neutral, icon.CheckCircle, "Đã kết nối")
	}, func() {
		look.Notice(look.Warning, icon.WifiSlash, "Mất kết nối")
	})
	ui.Column().Style(s.Gap(look.Space4), s.Padding(0, look.Space8)).Children(func() {
		name := staff(func(v *client.Staff) string { return v.DisplayName })
		ui.Text(name).Tooltip(name).Style(look.Strong, s.MaxLines(2))
		ui.Text(staff(func(v *client.Staff) string { return roles(v.Roles) })).Style(look.Small)
	})
	look.Secondary(look.Action{Label: "Đăng xuất", Icon: icon.SignOut, OnClick: func() {
		unsaved.Ask(c, func() {
			// Lỗi được bỏ qua: máy này đã đăng xuất, kể cả khi không báo được cho server.
			backend.Run(c, func(ctx context.Context) (bool, error) { return true, session.Logout(ctx) }, func(bool, error) {})
		})
	}})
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
