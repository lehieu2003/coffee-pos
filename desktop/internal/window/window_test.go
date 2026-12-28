//go:build window

// Các test ở đây mở app trong cửa sổ thật của hệ điều hành, với giao diện đã build ở frontend/dist và một server giả.
// Chạy bằng: make test-window
package window

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo"

	"github.com/lehieu2003/coffee-pos/desktop/internal/bridge"
)

const (
	// timeout đủ cho lần mở cửa sổ đầu tiên trên máy CI chậm.
	timeout = 30 * time.Second
	token   = "token-bi-mat-cua-server" //nolint:gosec // Token giả của test.
	dist    = "../../frontend/dist"
)

var (
	app      *App
	requests = make(chan *http.Request, 16)
)

type secrets struct{ sync.Map }

func (s *secrets) Get(key string) (string, error) {
	v, ok := s.Load(key)
	if !ok {
		return "", errors.New("không có")
	}
	return v.(string), nil
}
func (s *secrets) Set(key, value string) error { s.Store(key, value); return nil }
func (s *secrets) Delete(key string) error     { s.Map.Delete(key); return nil }

// server trả lời như server thật, vừa đủ để đăng nhập và thử một việc ghi.
func server() http.Handler {
	reply := func(status int, body string) http.HandlerFunc {
		return func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(status)
			_, _ = io.WriteString(w, body)
		}
	}
	const staff = `{"id":"1","username":"lan","display_name":"Lan Nguyễn","roles":["cashier"],"permissions":["menu.read"]}`
	mux := http.NewServeMux()
	mux.Handle("GET /v1/meta", reply(http.StatusOK, `{"version":"1.0.0","min_desktop_version":"0.0.0"}`))
	mux.Handle("POST /v1/auth/login", reply(http.StatusOK, `{"token":"`+token+`","staff":`+staff+`}`))
	mux.Handle("POST /v1/auth/logout", reply(http.StatusNoContent, ""))
	mux.Handle("GET /v1/me", reply(http.StatusOK, staff))
	mux.Handle("GET /v1/staff", reply(http.StatusUnauthorized, `{"code":"unauthenticated","message":"Hết phiên"}`))
	mux.HandleFunc("GET /v1/events", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = io.WriteString(w, ":\n\n")
		_ = http.NewResponseController(w).Flush()
		<-r.Context().Done()
	})
	mux.HandleFunc("POST /v1/categories", func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		r.Body = io.NopCloser(strings.NewReader(string(body)))
		requests <- r
		reply(http.StatusConflict, `{"code":"version_conflict","message":"Đã đổi"}`)(w, r)
	})
	serveImages(mux)
	return mux
}

// secondInstance là biến môi trường báo chương trình test này đóng vai bản app mở lần hai.
const secondInstance = "COFFEE_TEST_SECOND_INSTANCE"

func TestMain(m *testing.M) {
	if _, err := os.Stat(dist + "/index.html"); err != nil {
		panic("chưa có frontend/dist, chạy make build-frontend trước")
	}
	mygo.SetFrontend(os.DirFS(dist))
	dir, err := os.MkdirTemp("", "coffee-window-")
	if err != nil {
		panic(err)
	}
	api := httptest.NewServer(server())
	app, err = New(bridge.Options{DefaultURL: strings.Replace(api.URL, "127.0.0.1", "localhost", 1), Dir: dir, Secrets: &secrets{}})
	if err != nil {
		panic(err)
	}
	if first := app.OnlyInstance(); os.Getenv(secondInstance) != "" {
		if first {
			panic("bản thứ hai không thấy bản đang chạy")
		}
		os.Exit(0)
	} else if !first {
		panic("đang có một lượt test-window khác")
	}
	mygo.App.OnWindowAllClosed(func() {})
	code := make(chan int, 1)
	mygo.App.WhenReady(func() {
		app.Bridge.Start(context.Background())
		go func() {
			code <- m.Run()
			mygo.App.Quit()
		}()
	})
	err = mygo.App.Run()
	api.Close()
	_ = os.RemoveAll(dir)
	if err != nil {
		panic(err)
	}
	os.Exit(<-code)
}

func eval(t *testing.T, w *mygo.Window, code string) string {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	v, err := w.Page().EvalContext(ctx, code)
	if err != nil {
		t.Fatalf("%s: %v", code, err)
	}
	out, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(out)
}

// waitFor chờ biểu thức JavaScript expr thành true.
func waitFor(t *testing.T, w *mygo.Window, expr string) {
	t.Helper()
	var err error
	for end := time.Now().Add(timeout); time.Now().Before(end); time.Sleep(100 * time.Millisecond) {
		var ok bool
		if ok, err = mygo.EvalAs[bool](w.Page(), "Boolean("+expr+")"); err == nil && ok {
			return
		}
	}
	text, _ := mygo.EvalAs[string](w.Page(), "document.body.innerText")
	t.Fatalf("chờ mãi không thấy %s ở %s (%v), trang có:\n%s", expr, w.Page().URL(), err, text)
}

const (
	loginShown = `document.querySelector("input[autocomplete=username]")`
	appShown   = `document.querySelector("nav")`
	// fill gõ vào một ô do React quản lý.
	fill = `const fill = (selector, value) => {
		const input = document.querySelector(selector);
		Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, "value").set.call(input, value);
		input.dispatchEvent(new Event("input", {bubbles: true}));
	};`
)

// open mở app, đăng nhập và ghi lại mọi vi phạm CSP từ đó.
func open(t *testing.T) *mygo.Window {
	t.Helper()
	w := app.Open()
	t.Cleanup(func() {
		app.Bridge.Window.SetUnsaved(false)
		app.Bridge.Session.Logout()
		w.Close()
	})
	waitFor(t, w, loginShown)
	eval(t, w, `window.violations = []; document.addEventListener("securitypolicyviolation", (e) => window.violations.push(e.violatedDirective + " " + e.blockedURI)); return true`)
	eval(t, w, fill+`fill("input[autocomplete=username]", "lan"); fill("input[type=password]", "mat-khau"); return true`)
	eval(t, w, `document.querySelector("button[type=submit]").click(); return true`)
	waitFor(t, w, appShown)
	return w
}

func origin() string {
	if runtime.GOOS == "windows" {
		return "http://pos.localhost"
	}
	return "pos://localhost"
}

// send gửi một việc ghi từ trang, đúng cách mà platform/api.ts gửi: qua Request rồi đọc lại thân.
func send(visit string) string {
	return `const request = new Request("http://pos.localhost/v1/categories?ngày=1", {method: "POST", headers: {"Content-Type": "application/json", "Idempotency-Key": "k-1"}, body: JSON.stringify({name: "Cà phê"})});
		const headers = new Headers(request.headers); headers.set("X-Pos-Visit", ` + visit + `);
		const r = await fetch("` + origin() + `/v1/categories" + new URL(request.url).search, {method: "POST", headers, body: await request.text()});
		return [r.status, await r.text()]`
}

const visit = `String((await window.mygo.call("Session.State")).visit)`

func checkPage(t *testing.T) *mygo.Window {
	t.Helper()
	w := open(t)
	if got := eval(t, w, send(visit)); got != `[409,"{\"code\":\"version_conflict\",\"message\":\"Đã đổi\"}"]` {
		t.Errorf("trang nhận %s", got)
	}
	select {
	case r := <-requests:
		body, _ := io.ReadAll(r.Body)
		t.Logf("%s, trang %s: %s %s", runtime.GOOS, w.Page().URL(), r.Method, r.RequestURI)
		if r.Header.Get("Authorization") != "Bearer "+token || r.Header.Get("Idempotency-Key") != "k-1" ||
			string(body) != `{"name":"Cà phê"}` || r.URL.RawQuery != "ng%C3%A0y=1" {
			t.Errorf("server nhận %s %s %v", r.RequestURI, body, r.Header)
		}
	case <-time.After(timeout):
		t.Fatal("server không nhận được yêu cầu")
	}
	if got := eval(t, w, `JSON.stringify(await window.mygo.call("Session.State")) + document.documentElement.outerHTML + JSON.stringify({...localStorage, ...sessionStorage})`); strings.Contains(got, token) {
		t.Error("trang thấy token")
	}
	if got := eval(t, w, `document.fonts.ready.then(() => [...document.fonts].some((f) => f.family.includes("Be Vietnam Pro") && f.status === "loaded"))`); got != "true" {
		t.Error("font Be Vietnam Pro không tải được")
	}
	return w
}

func TestBuiltPage(t *testing.T) {
	w := checkPage(t)

	// Phiên hết hạn: Go báo bằng sự kiện, và hộp đăng nhập lại hiện trên app.
	eval(t, w, `window.changes = []; window.mygo.on("changed", (c) => window.changes.push(c.topics.join())); return true`)
	eval(t, w, `(await fetch("`+origin()+`/v1/staff", {headers: {"X-Pos-Visit": `+visit+`}})).status`)
	waitFor(t, w, `document.querySelector("[role=dialog] input[type=password]") && `+appShown)
	eval(t, w, fill+`fill("[role=dialog] input[type=password]", "mat-khau"); document.querySelector("[role=dialog] button[type=submit]").click(); return true`)
	waitFor(t, w, `!document.querySelector("[role=dialog]")`)
	// Đăng nhập lại thì luồng sự kiện nối lại, và trang được báo mọi nhóm dữ liệu.
	waitFor(t, w, `window.changes.includes("menu,orders,settings,shifts")`)
	if got := eval(t, w, `window.violations`); got != "[]" {
		t.Errorf("giao diện vi phạm CSP: %s", got)
	}

	// Script chèn vào trang không chạy.
	eval(t, w, `const s = document.createElement("script"); s.textContent = "window.injected = true"; document.head.append(s); return true`)
	if got := eval(t, w, `window.injected === undefined`); got != "true" {
		t.Error("CSP không chặn script inline")
	}
}

// Khi chạy mygo dev, trang đến từ server của Vite trên máy này.
func TestDevPage(t *testing.T) {
	dev := httptest.NewServer(http.FileServerFS(os.DirFS(dist)))
	defer dev.Close()
	t.Setenv("MYGO_DEV_URL", dev.URL)
	w := checkPage(t)
	if !strings.HasPrefix(w.Page().URL(), dev.URL) {
		t.Errorf("trang là %s", w.Page().URL())
	}
}

func TestPageStaysInApp(t *testing.T) {
	w := open(t)
	before := w.Page().URL()
	for _, leave := range []string{
		`location.href = "https://example.invalid/"`,
		`const a = document.createElement("a"); a.href = "https://example.invalid/"; document.body.append(a); a.click()`,
		`const a = document.createElement("a"); a.href = "https://example.invalid/"; a.target = "_blank"; document.body.append(a); a.click()`,
	} {
		eval(t, w, leave+`; return true`)
		time.Sleep(300 * time.Millisecond)
		if got := w.Page().URL(); got != before {
			t.Fatalf("%s đưa trang đến %s", leave, got)
		}
	}
	if got := eval(t, w, `window.open("https://example.invalid/") === null`); got != "true" {
		t.Error("window.open mở được cửa sổ")
	}
	if n := len(mygo.Windows()); n != 1 {
		t.Errorf("có %d cửa sổ", n)
	}
	waitFor(t, w, appShown)
}

func TestOtherWindowRefused(t *testing.T) {
	open(t)
	other := mygo.NewWindow(mygo.WindowOptions{URL: "/licenses.md", Width: 400, Height: 300})
	defer other.Close()
	waitFor(t, other, `document.readyState === "complete" && window.mygo`)
	if got := eval(t, other, `window.mygo.call("Session.State").then(() => "được", () => "không")`); got != `"không"` {
		t.Errorf("cửa sổ khác gọi hàm bind: %s", got)
	}
	if got := eval(t, other, `fetch("`+origin()+`/v1/categories", {headers: {"X-Pos-Visit": "1"}}).then((r) => r.status, () => 404)`); got != "404" {
		t.Errorf("cửa sổ khác gọi API: %s", got)
	}
}

func TestCloseAsksAboutUnsaved(t *testing.T) {
	w := open(t)
	closed := make(chan struct{})
	w.OnClosed(func() { close(closed) })
	// Trang bận hai giây rồi mới đồng ý, nên trong lúc đó cửa sổ phải được giữ lại.
	eval(t, w, `await window.mygo.call("Window.SetUnsaved", true);
		setTimeout(() => { const from = Date.now(); while (Date.now() - from < 2000); }, 50); return true`)
	time.Sleep(200 * time.Millisecond)
	w.Close()
	select {
	case <-closed:
		t.Fatal("cửa sổ đóng khi trang chưa đồng ý")
	case <-time.After(time.Second):
	}
	select {
	case <-closed:
	case <-time.After(timeout):
		t.Fatal("trang đồng ý mà cửa sổ không đóng")
	}
}

// roles trả vai trò của mọi mục trong menu, kể cả menu con.
func roles(m *mygo.Menu) (out []mygo.MenuRole) {
	if m == nil {
		return nil
	}
	var walk func([]*mygo.MenuItem)
	walk = func(items []*mygo.MenuItem) {
		for _, item := range items {
			out = append(out, item.Role)
			walk(item.Submenu)
		}
	}
	walk(m.Items())
	return out
}

func TestMenuCannotReload(t *testing.T) {
	got := roles(mygo.App.Menu())
	for _, role := range []mygo.MenuRole{mygo.RoleReload, mygo.RoleForceReload, mygo.RoleToggleDevTools} {
		if slices.Contains(got, role) {
			t.Errorf("menu có %s", role)
		}
	}
	if runtime.GOOS != "darwin" {
		return
	}
	// macOS chỉ có các phím tắt này khi menu có mục của chúng.
	for _, role := range []mygo.MenuRole{mygo.RoleUndo, mygo.RoleRedo, mygo.RoleCut, mygo.RoleCopy, mygo.RolePaste, mygo.RoleSelectAll, mygo.RoleQuit} {
		if !slices.Contains(got, role) {
			t.Errorf("menu thiếu %s", role)
		}
	}
}

func TestContextMenuCannotReload(t *testing.T) {
	e := &mygo.ContextMenuEvent{Menu: mygo.NewMenu([]*mygo.MenuItem{
		{ID: mygo.ContextMenuBack}, {ID: mygo.ContextMenuForward}, {ID: mygo.ContextMenuReload}, {ID: mygo.ContextMenuPaste},
	})}
	trimContextMenu(e)
	if items := e.Menu.Items(); len(items) != 1 || items[0].ID != mygo.ContextMenuPaste {
		t.Errorf("menu chuột phải còn %d mục", len(items))
	}
}

// Phím F5 và Ctrl+R của WebView2 chỉ có tác dụng khi trang có công cụ kiểm tra.
func TestInspectorOnlyInDev(t *testing.T) {
	w := open(t)
	w.Page().OpenDevTools()
	time.Sleep(time.Second)
	if w.Page().IsDevToolsOpened() {
		w.Page().CloseDevTools()
		t.Error("mở được công cụ kiểm tra")
	}
}

func TestSecondInstanceShowsWindow(t *testing.T) {
	w := open(t)
	w.Minimize()
	for end := time.Now().Add(timeout); !w.IsMinimized(); time.Sleep(50 * time.Millisecond) {
		if time.Now().After(end) {
			t.Skip("hệ điều hành này không thu nhỏ cửa sổ")
		}
	}
	ctx, cancel := context.WithTimeout(t.Context(), timeout)
	defer cancel()
	second := exec.CommandContext(ctx, os.Args[0]) //nolint:gosec // Chính chương trình test này.
	second.Env = append(os.Environ(), secondInstance+"=1")
	if out, err := second.CombinedOutput(); err != nil {
		t.Fatalf("bản thứ hai không tự thoát: %v\n%s", err, out)
	}
	for end := time.Now().Add(timeout); w.IsMinimized(); time.Sleep(50 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal("cửa sổ đang có không được đưa lên trước")
		}
	}
	if n := len(mygo.Windows()); n != 1 {
		t.Errorf("có %d cửa sổ", n)
	}
}
