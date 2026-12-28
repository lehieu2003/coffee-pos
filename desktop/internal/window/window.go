// Package window gắn bridge và giao diện React vào cửa sổ thật của MyGo.
package window

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"os"
	"runtime"
	"strings"
	"sync/atomic"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/protocol"

	"github.com/lehieu2003/coffee-pos/desktop/internal/bridge"
)

// Scheme là scheme mà trang gọi API: pos://localhost/v1/..., hoặc http://pos.localhost/v1/... trên Windows.
const Scheme = "pos"

var (
	// sessionChanged báo trạng thái đăng nhập và kết nối vừa đổi.
	sessionChanged = mygo.NewEvent[bridge.State]("session")
	// changed báo những nhóm dữ liệu vừa đổi trên server. Màn hình nghe bằng useChanges.
	changed = mygo.NewEvent[bridge.Change]("changed")
	// closing báo cửa sổ sắp đóng mà còn nội dung chưa lưu; trang hỏi người dùng rồi gọi Window.Leave.
	closing = mygo.NewEvent[bool]("closing")
)

// App là cửa sổ chính cùng bridge của nó.
type App struct {
	Bridge *bridge.Bridge
	window atomic.Pointer[mygo.Window]
}

// New tạo bridge và đăng ký mọi thứ trang gọi được. Gọi một lần, trước App.Run, vì mygo generate chỉ chạy đến đó.
func New(o bridge.Options) (*App, error) {
	a := &App{}
	o.OnState = func(s bridge.State) {
		if w := a.window.Load(); w != nil {
			_ = sessionChanged.Emit(w, s) // Cửa sổ đã đóng thì không còn ai nghe.
		}
	}
	o.OnChange = func(c bridge.Change) {
		if w := a.window.Load(); w != nil {
			_ = changed.Emit(w, c)
		}
	}
	o.OnClosing = func() {
		if w := a.window.Load(); w != nil {
			_ = closing.Emit(w, true)
		}
	}
	b, err := bridge.New(o)
	if err != nil {
		return nil, err
	}
	a.Bridge = b
	api := b.API()
	if err := protocol.HandleFunc(Scheme, func(w http.ResponseWriter, r *http.Request) {
		if !a.owns(r.Context()) {
			http.NotFound(w, r)
			return
		}
		api.ServeHTTP(w, r)
	}); err != nil {
		return nil, err
	}
	mygo.Intercept(func(ctx context.Context, call mygo.CallInfo, next func(context.Context) (any, error)) (any, error) {
		if !strings.Contains(call.Method, ":") && !a.owns(ctx) {
			return nil, errors.New("cửa sổ này không được gọi " + call.Method)
		}
		return next(ctx)
	})
	mygo.Bind(b.Session)
	mygo.Bind(b.Files)
	mygo.Bind(b.Window)
	if runtime.GOOS == "darwin" && !underDev() {
		mygo.App.SetMenu(menu())
	}
	return a, nil
}

// OnlyInstance trả về false khi app đang chạy sẵn; bản đó đưa cửa sổ của nó lên trước, còn bản này phải thoát. Hai bản
// cùng chạy sẽ ghi đè file của nhau. Khóa đi theo tên app, cũng là thứ đặt tên thư mục dữ liệu.
func (a *App) OnlyInstance() bool {
	if !mygo.App.RequestSingleInstanceLock() {
		return false
	}
	mygo.App.OnSecondInstance(func([]string, string) {
		if w := a.window.Load(); w != nil {
			bringForward(w)
			w.Focus()
		}
	})
	return true
}

func bringForward(w *mygo.Window) {
	if w.IsMinimized() {
		w.Restore()
	}
	w.Show()
}

// owns cho biết lời gọi đến từ cửa sổ của app.
func (a *App) owns(ctx context.Context) bool {
	w := a.window.Load()
	return w != nil && mygo.CallerWindow(ctx) == w
}

// Open mở cửa sổ chính.
//
// Tải lại trang làm mất nội dung chưa lưu mà không hỏi được, nên chỉ mygo dev có lối làm việc đó. Phím F5 và Ctrl+R của
// WebView2 đi cùng công cụ kiểm tra; WKWebView và WebKitGTK không có phím tải lại.
func (a *App) Open() *mygo.Window {
	devTools := mygo.DevToolsDisabled
	if underDev() {
		devTools = mygo.DevToolsAuto
	}
	w := mygo.NewWindow(mygo.WindowOptions{
		Title:           "Coffee POS",
		URL:             "/",
		Width:           1280,
		Height:          800,
		MinWidth:        1024,
		MinHeight:       720,
		StateKey:        "main",
		BackgroundColor: "light-dark(#ffffff, #18181b)",
		Page:            mygo.PageOptions{DevTools: devTools},
	})
	a.window.Store(w)

	page := w.Page()
	page.OnWillNavigate(func(e *mygo.NavigateEvent) {
		if !own(e.URL) {
			e.PreventDefault()
		}
	})
	page.SetWindowOpenHandler(func(mygo.WindowOpenRequest) *mygo.WindowOptions { return nil })
	page.OnWillDownload(func(e *mygo.DownloadEvent) { e.PreventDefault() })
	page.SetPermissionHandler(func(mygo.PermissionRequest) bool { return false })
	if !underDev() {
		page.OnContextMenu(trimContextMenu)
	}
	page.OnDidNavigate(func(string) { a.Bridge.PageGone() })
	page.OnRenderProcessGone(func(string) {
		a.Bridge.PageGone()
		page.Reload()
	})

	w.OnClose(func(e *mygo.CloseEvent) {
		a.Bridge.Closing(func() {
			e.PreventDefault()
			bringForward(w)
		}, func() {
			if e.Quitting {
				mygo.App.Quit()
				return
			}
			w.Close()
		})
	})
	return w
}

// own cho biết address là trang của chính app: bản đã build, hoặc server của Vite khi chạy mygo dev.
func own(address string) bool {
	u, err := url.Parse(address)
	if err != nil {
		return false
	}
	origin := strings.ToLower(u.Scheme + "://" + u.Host)
	if mygo.IsDev() {
		if dev, err := url.Parse(os.Getenv("MYGO_DEV_URL")); err == nil && dev.Host != "" && origin == strings.ToLower(dev.Scheme+"://"+dev.Host) {
			return true
		}
	}
	// WebView2 phục vụ scheme riêng dưới dạng http://<scheme>.localhost.
	return origin == "mygo://localhost" || runtime.GOOS == "windows" && origin == "http://mygo.localhost"
}

// underDev cho biết app đang chạy bằng mygo dev.
func underDev() bool { return mygo.IsDev() && os.Getenv("MYGO_DEV_URL") != "" }

// menu thay menu mặc định của macOS, vốn có mục tải lại trang. Windows và Linux không có menu mặc định, và phím sửa chữ
// ở đó là của chính webview.
func menu() *mygo.Menu {
	return mygo.NewMenu([]*mygo.MenuItem{
		{Role: mygo.RoleAppMenu, Submenu: []*mygo.MenuItem{
			{Role: mygo.RoleAbout, Label: "Giới thiệu Coffee POS"},
			mygo.Separator(),
			{Role: mygo.RoleHide, Label: "Ẩn Coffee POS"},
			{Role: mygo.RoleHideOthers, Label: "Ẩn các ứng dụng khác"},
			{Role: mygo.RoleUnhide, Label: "Hiện tất cả"},
			mygo.Separator(),
			{Role: mygo.RoleQuit, Label: "Thoát Coffee POS"},
		}},
		{Role: mygo.RoleEditMenu, Label: "Sửa", Submenu: []*mygo.MenuItem{
			{Role: mygo.RoleUndo, Label: "Hoàn tác"},
			{Role: mygo.RoleRedo, Label: "Làm lại"},
			mygo.Separator(),
			{Role: mygo.RoleCut, Label: "Cắt"},
			{Role: mygo.RoleCopy, Label: "Sao chép"},
			{Role: mygo.RolePaste, Label: "Dán"},
			{Role: mygo.RoleDelete, Label: "Xóa"},
			{Role: mygo.RoleSelectAll, Label: "Chọn tất cả"},
		}},
		{Role: mygo.RoleViewMenu, Label: "Xem", Submenu: []*mygo.MenuItem{
			{Role: mygo.RoleResetZoom, Label: "Cỡ gốc"},
			{Role: mygo.RoleZoomIn, Label: "Phóng to"},
			{Role: mygo.RoleZoomOut, Label: "Thu nhỏ"},
			mygo.Separator(),
			{Role: mygo.RoleToggleFullScreen, Label: "Toàn màn hình"},
		}},
		{Role: mygo.RoleWindowMenu, Label: "Cửa sổ", Submenu: []*mygo.MenuItem{
			{Role: mygo.RoleMinimize, Label: "Thu cửa sổ xuống Dock"},
			{Role: mygo.RoleZoom, Label: "Thu phóng cửa sổ"},
			{Role: mygo.RoleClose, Label: "Đóng cửa sổ"},
		}},
	})
}

// trimContextMenu bỏ các mục rời hoặc tải lại trang khỏi menu chuột phải.
func trimContextMenu(e *mygo.ContextMenuEvent) {
	e.Menu.Remove(mygo.ContextMenuReload, mygo.ContextMenuBack, mygo.ContextMenuForward)
}
