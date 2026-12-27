// Lệnh desktop là app bán hàng Coffee POS.
package main

import (
	"errors"
	"log"
	"path/filepath"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"github.com/lehieu2003/coffee-pos/api/client"
	"github.com/lehieu2003/coffee-pos/desktop/internal/backend"
	"github.com/lehieu2003/coffee-pos/desktop/internal/icon"
	"github.com/lehieu2003/coffee-pos/desktop/internal/look"
	"github.com/lehieu2003/coffee-pos/desktop/internal/screens/login"
	"github.com/lehieu2003/coffee-pos/desktop/internal/screens/menu"
	"github.com/lehieu2003/coffee-pos/desktop/internal/screens/shell"
	"github.com/lehieu2003/coffee-pos/desktop/internal/screens/staff"
	"github.com/lehieu2003/coffee-pos/desktop/internal/unsaved"
)

const (
	windowWidth  = 1280
	windowHeight = 800
)

// defaultServerURL là máy chủ dùng khi máy này chưa chọn máy chủ nào.
// Bản phát hành gán bằng -ldflags "-X main.defaultServerURL=https://...".
var defaultServerURL = "http://localhost:8080"

// systemSecrets là kho bí mật của hệ điều hành.
type systemSecrets struct{}

func (systemSecrets) Get(key string) (string, error) {
	v, err := mygo.Secrets.Get(key)
	return string(v), err
}

func (systemSecrets) Set(key, value string) error { return mygo.Secrets.Set(key, []byte(value)) }

func (systemSecrets) Delete(key string) error { return mygo.Secrets.Delete(key) }

// app giữ kết nối đến máy chủ đang dùng; đổi máy chủ thì dựng lại toàn bộ giao diện.
type app struct {
	configPath, version string
	secrets             backend.SecretStore
	backend             *ui.Signal[*backend.Backend]
	// window là cửa sổ đang hiện view, nil trước khi view được dựng.
	window *ui.Context
	// leaving là người dùng vừa đồng ý bỏ nội dung chưa lưu, nên lần đóng kế tiếp không hỏi nữa.
	leaving bool
}

func newApp(defaultURL, configPath string, secrets backend.SecretStore, version string) (*app, error) {
	a := &app{configPath: configPath, version: version, secrets: secrets}
	b, err := a.connect(readConfig(configPath).ServerURL)
	if err != nil {
		if b, err = a.connect(defaultURL); err != nil {
			return nil, err
		}
	}
	a.backend = ui.NewSignal(b)
	return a, nil
}

func (a *app) connect(url string) (*backend.Backend, error) {
	b, err := backend.New(url, a.secrets)
	if err != nil {
		return nil, err
	}
	b.Session.AppVersion = a.version
	return b, nil
}

func (a *app) setServer(url string) error {
	b, err := a.connect(url)
	if err != nil {
		return err
	}
	if b.URL() == a.backend.Peek().URL() {
		return nil
	}
	if writeConfig(a.configPath, config{ServerURL: b.URL()}) != nil {
		return errors.New("Không lưu được địa chỉ. Hãy kiểm tra dung lượng ổ đĩa rồi thử lại.") //nolint:staticcheck // Câu hiện cho người dùng.
	}
	a.backend.Set(b)
	return nil
}

// closing chạy khi cửa sổ sắp đóng, kể cả vì thoát app. Có nội dung chưa lưu thì prevent giữ cửa sổ lại, và again đóng
// lại lần nữa sau khi người dùng đồng ý bỏ.
func (a *app) closing(prevent, again func()) {
	if a.leaving {
		a.leaving = false
		return
	}
	if a.window == nil || !unsaved.Pending(a.window) {
		return
	}
	prevent()
	// Post để hộp hỏi được mở như từ một handler, sau khi MyGo xử lý xong lần đóng này.
	a.window.Post(func() {
		unsaved.Ask(a.window, func() {
			a.leaving = true
			again()
		})
	})
}

func (a *app) view() {
	a.window = ui.Current()
	look.Theme(a.window)
	ui.DynamicOn(a.backend.Get, func(b *backend.Backend) {
		login.View(login.Options{
			API: b, Session: b.Session, Restore: b.Restore,
			ServerURL: b.URL(), SetServer: a.setServer,
		}, shell.View(b.Session, screens(b, b.Session)))()
	})
}

// screens là các màn hình của app, theo thứ tự ở thanh bên. Màn hình hỏi quyền bằng session.Can ngay trong
// binding, để đổi vai trò có hiệu lực mà không phải dựng lại màn đang mở.
func screens(api backend.API, session *backend.Session) []shell.Screen {
	return []shell.Screen{
		{ID: "menu", Title: "Menu", Permission: string(client.PermissionMenuRead), Icon: icon.Coffee, View: menu.View(api, session)},
		{ID: "staff", Title: "Nhân viên", Permission: string(client.PermissionStaffManage), Icon: icon.Users, View: staff.View(api, session)},
	}
}

func main() {
	mygo.App.WhenReady(func() {
		dir, err := mygo.App.Path(mygo.PathUserData)
		if err != nil {
			log.Fatal(err)
		}
		a, err := newApp(defaultServerURL, filepath.Join(dir, "config.json"), systemSecrets{}, mygo.App.Version())
		if err != nil {
			log.Fatal(err)
		}
		w := mygo.NewWindow(mygo.WindowOptions{
			Title:     "Coffee POS",
			Width:     windowWidth,
			Height:    windowHeight,
			MinWidth:  1024,
			MinHeight: 720,
			StateKey:  "main",
			Content:   ui.View(a.view),
		})
		w.OnClose(func(e *mygo.CloseEvent) {
			a.closing(func() {
				e.PreventDefault()
				if w.IsMinimized() {
					w.Restore()
				}
				w.Show()
			}, func() {
				if e.Quitting {
					mygo.App.Quit()
					return
				}
				w.Close()
			})
		})
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
