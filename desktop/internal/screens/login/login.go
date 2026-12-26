// Package login có màn đăng nhập và hộp thoại đăng nhập lại khi hết phiên.
package login

import (
	"context"
	"errors"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/lehieu2003/coffee-pos/api/client"
	"github.com/lehieu2003/coffee-pos/desktop/internal/backend"
	"github.com/lehieu2003/coffee-pos/desktop/internal/look"
)

// checkEvery là khoảng cách giữa hai lần kiểm tra kết nối.
const checkEvery = 10 * time.Second

// Options là những gì màn đăng nhập cần. Chỉ API và Session là bắt buộc.
type Options struct {
	API     backend.API
	Session *backend.Session
	// Restore mở lại phiên đã lưu; nil thì luôn bắt đầu ở màn đăng nhập.
	Restore func(context.Context) error
	// ServerURL là địa chỉ đang dùng. SetServer đổi địa chỉ, trả lỗi khi không nhận; nil thì ẩn mục "Máy chủ".
	ServerURL string
	SetServer func(url string) error
}

var (
	page = s.Of(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center), s.Justify(s.Center), s.Padding(24), s.Background(s.Palette.Surface))
	card = s.Of(s.Width(400), s.Padding(32), s.Gap(20), s.Radius(12), s.Background(s.Palette.Background), s.BorderWidth(1), s.BorderColor(s.Palette.Border))
	// message giữ sẵn chỗ hai dòng cho câu báo lỗi hoặc mất kết nối, để form không nhảy.
	message = s.Of(s.Width(s.Fill), s.MinHeight(48))
	cover   = s.Of(s.Position(s.Absolute), s.Top(0), s.Left(0), s.Width(s.Fill), s.Height(s.Fill),
		s.Align(s.Center), s.Justify(s.Center), s.Background(s.RGBA(0, 0, 0, 0.5)))
)

// View hiện màn đăng nhập, và hiện app khi đã đăng nhập. Hết phiên thì hộp thoại đăng nhập đè lên app
// mà không đóng nó; người khác đăng nhập thì app được dựng lại từ đầu.
func View(o Options, app func()) func() {
	return func() {
		o.Session.Attach(ui.Current())
		starting, typing := ui.NewSignal(o.Restore != nil), ui.NewSignal(false)
		watchConnection(o, starting, typing)

		ui.DynamicOn(func() string {
			if staff := o.Session.Staff.Get(); staff != nil {
				return staff.Id.String()
			}
			return ""
		}, func(id string) {
			if id != "" {
				app()
				return
			}
			ui.Column().Style(page).Children(func() {
				ui.Show(starting, func() {
					ui.Spinner().Label("Đang mở").Style(s.FontSize(24))
				}, func() {
					ui.Column().Style(card).Children(func() {
						form(o, "Coffee POS", "", typing)
						if o.SetServer != nil {
							server(o)
						}
					})
				})
			})
		})

		ui.Show(func() bool { return o.Session.NeedsLogin.Get() && o.Session.Staff.Get() != nil }, func() {
			ui.Overlay(func() {
				ui.Column().Style(cover).Modal().Children(func() {
					ui.Column().Role(ui.RoleDialog).Label("Đăng nhập lại").Style(card).Children(func() {
						form(o, "Phiên đăng nhập đã hết hạn", o.Session.Staff.Peek().Username, typing)
					})
				})
			})
		})
	}
}

// watchConnection hỏi server mỗi 10 giây. Lần đầu liên lạc được thì mở lại phiên đã lưu, trừ khi
// form đang có nội dung: người đang gõ có thể không phải chủ của phiên cũ.
func watchConnection(o Options, starting, typing *ui.Signal[bool]) {
	c := ui.Current()
	ctx, cancel := context.WithCancel(context.Background())
	stop := func() {}
	ui.OnCleanup(func() {
		cancel()
		stop()
	})

	restored := o.Restore == nil
	ui.Watch(func() bool { return o.Session.Staff.Get() != nil }, func(signedIn, _ bool) {
		restored = restored || signedIn
	})

	stopRestore := func() {}
	ui.Watch(typing.Get, func(now, _ bool) {
		if now {
			stopRestore()
		}
	})

	var check func()
	next := func() {
		starting.Set(false)
		stop = c.After(checkEvery, check)
	}
	check = func() {
		backend.RunContext(ctx, c, o.API.GetMeta, func(_ client.Meta, err error) {
			if err != nil || restored || typing.Peek() || o.Session.RequiredVersion.Peek() != "" {
				next()
				return
			}
			restoring, cancelRestore := context.WithCancel(ctx)
			stopRestore = cancelRestore
			backend.RunContext(ctx, c, func(context.Context) (bool, error) {
				return true, o.Restore(restoring)
			}, func(_ bool, err error) {
				cancelRestore()
				restored = restored || err == nil
				next()
			})
		})
	}
	check()
}

// form là nội dung chung của màn đăng nhập và hộp thoại đăng nhập lại; username rỗng ở màn đăng nhập.
func form(o Options, title, username string, typing *ui.Signal[bool]) {
	c := ui.Current()
	ui.Text(title).Style(look.Title)
	ui.Show(func() bool { return o.Session.RequiredVersion.Get() != "" }, func() {
		ui.Column().Style(s.Gap(8), s.FontSize(16)).Children(func() {
			ui.Text("Cần cập nhật ứng dụng").Style(s.FontWeight(s.Semibold))
			ui.Text(func() string {
				return "Hãy báo quản lý cài bản " + o.Session.RequiredVersion.Get() + " trở lên."
			})
		})
		if username != "" {
			// App cũ không đăng nhập lại được, nên đây là lối ra duy nhất khỏi hộp thoại.
			ui.Button("Đăng xuất").Style(look.Control).OnClick(func() {
				backend.RunContext(context.Background(), c, func(ctx context.Context) (bool, error) {
					return true, o.Session.Logout(ctx)
				}, func(bool, error) {})
			})
		}
	}, func() { credentials(o, username, typing) })
}

func credentials(o Options, initial string, typing *ui.Signal[bool]) {
	c := ui.Current()
	ctx, cancel := context.WithCancel(context.Background())
	ui.OnCleanup(cancel)

	username, password := ui.NewSignal(initial), ui.NewSignal("")
	usernameError, passwordError, failure := ui.NewSignal(""), ui.NewSignal(""), ui.NewSignal("")
	busy := ui.NewSignal(false)
	ui.Watch(func() bool { return username.Get() != "" || password.Get() != "" }, func(now, _ bool) { typing.Set(now) })
	ui.OnCleanup(func() { typing.Set(false) })

	// Có mạng lại thì câu báo lỗi mạng không còn đúng.
	failedOffline := false
	ui.Watch(o.Session.Online.Get, func(online, _ bool) {
		if online && failedOffline {
			failure.Set("")
		}
	})
	var usernameInput, passwordInput ui.Element

	submit := func() {
		if busy.Peek() {
			return
		}
		name, secret := strings.TrimSpace(username.Peek()), password.Peek()
		usernameError.Set("")
		passwordError.Set("")
		failure.Set("")
		if secret == "" {
			passwordError.Set("Nhập mật khẩu")
			passwordInput.Focus()
		}
		if name == "" {
			usernameError.Set("Nhập tên đăng nhập")
			usernameInput.Focus()
		}
		if name == "" || secret == "" {
			return
		}
		busy.Set(true)
		backend.RunContext(ctx, c, func(ctx context.Context) (client.Staff, error) {
			return o.API.Login(ctx, name, secret)
		}, func(_ client.Staff, err error) {
			busy.Set(false)
			failedOffline = errors.Is(err, backend.ErrOffline)
			if err == nil {
				return
			}
			var e *backend.Error
			if errors.As(err, &e) && e.Code == string(client.ErrorCodeInvalidCredentials) {
				failure.Set("Tên đăng nhập hoặc mật khẩu không đúng")
				password.Set("")
				passwordInput.Focus()
				return
			}
			failure.Set(err.Error())
		})
	}

	ui.Field("Tên đăng nhập", func() {
		in := ui.TextInput(username).InputMethod(false).Capitalize(ui.CapitalizeNone).Autocorrect(false).
			Autofill(ui.AutofillUsername).ReturnKey(ui.ReturnNext).ReadOnly(busy).
			OnSubmit(func() {
				if password.Peek() == "" && strings.TrimSpace(username.Peek()) != "" {
					passwordInput.Focus()
					return
				}
				submit()
			})
		in.Ref(&usernameInput).Style(look.Control)
		if initial == "" {
			in.Focus()
		}
	}).Error(usernameError).Style(s.FontSize(16))
	ui.Field("Mật khẩu", func() {
		in := ui.TextInput(password).Password(true).Autofill(ui.AutofillPassword).ReturnKey(ui.ReturnGo).
			ReadOnly(busy).OnSubmit(submit)
		in.Ref(&passwordInput).Style(look.Control)
		if initial != "" {
			in.Focus()
		}
	}).Error(passwordError).Style(s.FontSize(16))
	ui.PrimaryButton(func() string {
		if busy.Get() {
			return "Đang đăng nhập…"
		}
		return "Đăng nhập"
	}).Disabled(busy).OnClick(submit).Style(look.Control)
	ui.Column().Style(message).Children(func() {
		ui.Show(func() bool { return failure.Get() != "" }, func() {
			ui.Text(failure).Role(ui.RoleAlert).Style(look.Failure, s.FontSize(16))
		}, func() {
			ui.Show(o.Session.Online, func() {}, func() {
				ui.Text("Mất kết nối").Role(ui.RoleStatus).Style(s.FontSize(16), s.FontWeight(s.Semibold))
			})
		})
	})
}

// server là mục sửa địa chỉ máy chủ, đóng sẵn vì chỉ dùng khi cài đặt.
func server(o Options) {
	open := ui.NewSignal(false)
	ui.Button("Máy chủ").OnClick(func() { open.Update(func(v bool) bool { return !v }) }).
		Style(look.Control, look.Muted, s.AlignSelf(s.Center), s.Background(s.Transparent), s.BorderWidth(0))
	ui.Show(open, func() {
		address, failure := ui.NewSignal(o.ServerURL), ui.NewSignal("")
		save := func() {
			if err := o.SetServer(address.Peek()); err != nil {
				failure.Set(err.Error())
				return
			}
			failure.Set("")
			open.Set(false)
		}
		ui.Field("Địa chỉ máy chủ", func() {
			ui.TextInput(address).Keyboard(ui.KeyboardURL).InputMethod(false).Autocorrect(false).
				OnSubmit(save).Style(look.Control)
		}).Error(failure).Style(s.FontSize(16))
		ui.Button("Lưu").OnClick(save).Style(look.Control)
	})
}
