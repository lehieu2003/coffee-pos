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
	return a, nil
}

// owns cho biết lời gọi đến từ cửa sổ của app.
func (a *App) owns(ctx context.Context) bool {
	w := a.window.Load()
	return w != nil && mygo.CallerWindow(ctx) == w
}

// Open mở cửa sổ chính.
func (a *App) Open() *mygo.Window {
	w := mygo.NewWindow(mygo.WindowOptions{
		Title:           "Coffee POS",
		URL:             "/",
		Width:           1280,
		Height:          800,
		MinWidth:        1024,
		MinHeight:       720,
		StateKey:        "main",
		BackgroundColor: "light-dark(#ffffff, #18181b)",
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
	page.OnDidNavigate(func(string) { a.Bridge.PageGone() })
	page.OnRenderProcessGone(func(string) {
		a.Bridge.PageGone()
		page.Reload()
	})

	w.OnClose(func(e *mygo.CloseEvent) {
		a.Bridge.Closing(func() {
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
