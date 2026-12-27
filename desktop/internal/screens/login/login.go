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
	"github.com/lehieu2003/coffee-pos/desktop/internal/icon"
	"github.com/lehieu2003/coffee-pos/desktop/internal/look"
	"github.com/lehieu2003/coffee-pos/desktop/internal/unsaved"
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
	page = s.Of(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center), s.Justify(s.Center), s.Padding(look.Space24), s.Background(s.Palette.Surface))
	card = s.Of(look.Card, s.Width(400))
	// message giữ sẵn chỗ cho câu báo lỗi hai dòng hoặc mất kết nối, để form không nhảy.
	message = s.Of(s.Width(s.Fill), s.MinHeight(64))
	cover   = s.Of(s.Position(s.Absolute), s.Top(0), s.Left(0), s.Width(s.Fill), s.Height(s.Fill),
		s.Align(s.Center), s.Justify(s.Center), s.Background(look.Scrim))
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
				ui.Show(starting, func() { look.Loading() }, func() {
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
	busy := ui.NewSignal(false)
	style, level := look.Title, 1
	if username != "" {
		style, level = look.Heading, 2
	}
	ui.Text(title).Role(ui.RoleHeading).Level(level).Style(style)
	ui.Show(func() bool { return o.Session.RequiredVersion.Get() != "" }, func() {
		look.Notice(look.Warning, icon.WarningCircle, "Cần cập nhật ứng dụng")
		ui.Text(func() string {
			return "Hãy báo quản lý cài bản " + o.Session.RequiredVersion.Get() + " trở lên."
		}).Style(look.Body)
	}, func() { credentials(o, username, typing, busy) })
	if username == "" {
		return
	}
	// Người bị khóa, người khác đến dùng máy và app quá cũ đều không đăng nhập lại được, mà hộp này không đóng được.
	if unsaved.Pending(c) {
		ui.Text("Đăng xuất sẽ bỏ nội dung chưa lưu.").Style(look.Body)
	}
	look.Secondary(look.Action{Label: "Đăng xuất", Icon: icon.SignOut, OnClick: func() {
		backend.RunContext(context.Background(), c, func(ctx context.Context) (bool, error) {
			return true, o.Session.Logout(ctx)
		}, func(bool, error) {})
	}}).Disabled(busy)
}

// credentials là hai ô và nút đăng nhập. busy là true trong lúc đang gửi.
func credentials(o Options, initial string, typing, busy *ui.Signal[bool]) {
	c := ui.Current()
	ctx, cancel := context.WithCancel(context.Background())
	ui.OnCleanup(cancel)

	username, password := ui.NewSignal(initial), ui.NewSignal("")
	usernameError, passwordError, failure := ui.NewSignal(""), ui.NewSignal(""), ui.NewSignal("")
	ui.OnCleanup(func() { busy.Set(false) })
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

	look.Field("Tên đăng nhập", usernameError, func() ui.Element {
		in := ui.TextInput(username).InputMethod(false).Capitalize(ui.CapitalizeNone).Autocorrect(false).
			Autofill(ui.AutofillUsername).ReturnKey(ui.ReturnNext).ReadOnly(busy).
			OnSubmit(func() {
				if password.Peek() == "" && strings.TrimSpace(username.Peek()) != "" {
					passwordInput.Focus()
					return
				}
				submit()
			})
		in.Ref(&usernameInput).Style(look.Input)
		if initial == "" {
			in.Focus()
		}
		return in.Element
	})
	in := look.Password("Mật khẩu", password, passwordError)
	in.Autofill(ui.AutofillPassword).ReturnKey(ui.ReturnGo).ReadOnly(busy).OnSubmit(submit)
	in.Ref(&passwordInput)
	if initial != "" {
		in.Focus()
	}
	look.Primary(look.Action{Label: "Đăng nhập", Busy: busy, BusyLabel: "Đang đăng nhập…", OnClick: submit})
	ui.Column().Style(message).Children(func() {
		ui.Show(func() bool { return failure.Get() != "" }, func() {
			look.Notice(look.Critical, icon.WarningCircle, failure)
		}, func() {
			ui.Show(o.Session.Online, func() {}, func() {
				look.Notice(look.Warning, icon.WifiSlash, "Mất kết nối")
			})
		})
	})
}

// server là mục sửa địa chỉ máy chủ, đóng sẵn vì chỉ dùng khi cài đặt.
func server(o Options) {
	open := ui.NewSignal(false)
	ui.Button("Máy chủ").OnClick(func() { open.Update(func(v bool) bool { return !v }) }).
		Style(look.Control, s.TextColor(s.Palette.TextMuted), s.AlignSelf(s.Center), s.Background(s.Transparent), s.BorderWidth(0))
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
		look.Field("Địa chỉ máy chủ", failure, func() ui.Element {
			return ui.TextInput(address).Keyboard(ui.KeyboardURL).InputMethod(false).Autocorrect(false).
				OnSubmit(save).Style(look.Input)
		})
		look.Secondary(look.Action{Label: "Lưu", OnClick: save})
	})
}
