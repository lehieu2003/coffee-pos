// Package app ghép các màn hình, phiên và cài đặt thành app Coffee POS. main chỉ thêm cửa sổ và kho khóa của hệ điều hành.
package app

import (
	"errors"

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

// App giữ kết nối đến máy chủ đang dùng; đổi máy chủ thì dựng lại toàn bộ giao diện.
type App struct {
	configPath, version string
	secrets             backend.SecretStore
	backend             *ui.Signal[*backend.Backend]
	// window là cửa sổ đang hiện view, nil trước khi view được dựng.
	window *ui.Context
	// leaving là người dùng vừa đồng ý bỏ nội dung chưa lưu, nên lần đóng kế tiếp không hỏi nữa.
	leaving bool
}

// New dựng app nối đến máy chủ đã lưu trong configPath, hoặc defaultURL khi chưa lưu máy chủ nào dùng được.
func New(defaultURL, configPath string, secrets backend.SecretStore, version string) (*App, error) {
	a := &App{configPath: configPath, version: version, secrets: secrets}
	b, err := a.connect(readConfig(configPath).ServerURL)
	if err != nil {
		if b, err = a.connect(defaultURL); err != nil {
			return nil, err
		}
	}
	a.backend = ui.NewSignal(b)
	return a, nil
}

func (a *App) connect(url string) (*backend.Backend, error) {
	b, err := backend.New(url, a.secrets)
	if err != nil {
		return nil, err
	}
	b.Session.AppVersion = a.version
	return b, nil
}

func (a *App) setServer(url string) error {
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

// Closing chạy khi cửa sổ sắp đóng, kể cả vì thoát app. Có nội dung chưa lưu thì prevent giữ cửa sổ lại, và again đóng
// lại lần nữa sau khi người dùng đồng ý bỏ.
func (a *App) Closing(prevent, again func()) {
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

// View là toàn bộ giao diện của một cửa sổ.
func (a *App) View() {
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
