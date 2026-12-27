//go:build window

// Package windowtest thử những gì giao diện React dựa vào ở MyGo, trong cửa sổ thật của hệ điều hành: trang gọi scheme
// pos kèm header, sự kiện Go đến trang, và trang không ra khỏi app. Chạy bằng: make test-window
package windowtest

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"runtime"
	"testing"
	"testing/fstest"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/protocol"
)

// timeout đủ cho lần mở cửa sổ đầu tiên trên máy CI chậm.
const timeout = 30 * time.Second

const page = `<!doctype html><html lang="vi"><head><meta charset="utf-8">
<meta http-equiv="Content-Security-Policy" content="default-src 'none'; script-src 'self'; connect-src 'self' pos: http://pos.localhost">
<title>thử</title><script type="module" src="/page.js"></script></head><body>
<script>window.inlineRan = true</script></body></html>`

const script = `window.heard = []; window.mygo.on("windowtest", (v) => window.heard.push(v)); window.ready = true;`

var heard = mygo.NewEvent[string]("windowtest")

// Probe là service được bind để thử.
type Probe struct{}

// Hello trả lại name và cho biết cửa sổ nào gọi.
func (Probe) Hello(ctx context.Context, name string) (string, error) {
	if mygo.CallerWindow(ctx) == nil {
		return "", fmt.Errorf("không rõ cửa sổ gọi")
	}
	return "chào " + name, nil
}

type received struct {
	Method, Path, Key, Type, Body, Origin string
	FromWindow                            bool
}

var requests = make(chan received, 16)

func TestMain(m *testing.M) {
	files := fstest.MapFS{"index.html": {Data: []byte(page)}, "page.js": {Data: []byte(script)}}
	mygo.SetFrontend(files)
	mygo.Bind(Probe{})
	err := protocol.HandleFunc("pos", func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		requests <- received{
			r.Method, r.URL.RequestURI(), r.Header.Get("Idempotency-Key"), r.Header.Get("Content-Type"), string(body), r.Header.Get("Origin"),
			mygo.CallerWindow(r.Context()) != nil,
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusConflict)
		_, _ = w.Write([]byte(`{"code":"version_conflict","message":"Đã đổi"}`))
	})
	if err != nil {
		panic(err)
	}
	mygo.App.OnWindowAllClosed(func() {})
	code := make(chan int, 1)
	mygo.App.WhenReady(func() {
		go func() {
			code <- m.Run()
			mygo.App.Quit()
		}()
	})
	if err := mygo.App.Run(); err != nil {
		panic(err)
	}
	os.Exit(<-code)
}

// open mở một cửa sổ và chờ trang chạy xong script.
func open(t *testing.T) *mygo.Window {
	t.Helper()
	w := mygo.NewWindow(mygo.WindowOptions{URL: "/", Width: 640, Height: 480})
	t.Cleanup(w.Close)
	for end := time.Now().Add(timeout); ; time.Sleep(100 * time.Millisecond) {
		ready, err := mygo.EvalAs[bool](w.Page(), "window.ready === true")
		if err == nil && ready {
			return w
		}
		if time.Now().After(end) {
			t.Fatalf("trang %s không chạy: %v", w.Page().URL(), err)
		}
	}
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

func base() string {
	if runtime.GOOS == "windows" {
		return "http://pos.localhost"
	}
	return "pos://localhost"
}

func check(t *testing.T, w *mygo.Window) {
	t.Helper()
	got := eval(t, w, `const r = await fetch("`+base()+`/v1/orders?ngày=1", {method: "POST", headers: {"Content-Type": "application/json", "Idempotency-Key": "k-1"},
		body: JSON.stringify({note: "ít đá"})}); return [r.status, await r.json()]`)
	if got != `[409,{"code":"version_conflict","message":"Đã đổi"}]` {
		t.Errorf("trang nhận %s", got)
	}
	select {
	case r := <-requests:
		t.Logf("%s, trang %s: %+v", runtime.GOOS, w.Page().URL(), r)
		if r.Method != http.MethodPost || r.Path != "/v1/orders?ng%C3%A0y=1" || r.Key != "k-1" || r.Type != "application/json" || r.Body != `{"note":"ít đá"}` || !r.FromWindow {
			t.Errorf("Go nhận %+v", r)
		}
	case <-time.After(timeout):
		t.Fatal("Go không nhận được yêu cầu")
	}
	if err := heard.Emit(w, "món đã đổi"); err != nil {
		t.Fatal(err)
	}
	if got := eval(t, w, `for (let i = 0; i < 100 && !window.heard.length; i++) await new Promise((r) => setTimeout(r, 50)); return window.heard`); got != `["món đã đổi"]` {
		t.Errorf("trang nghe %s", got)
	}
	if got := eval(t, w, `window.mygo.call("Probe.Hello", "Lan")`); got != `"chào Lan"` {
		t.Errorf("hàm bind trả %s", got)
	}
	if got := eval(t, w, `window.inlineRan === undefined`); got != "true" {
		t.Error("CSP không chặn script inline")
	}
}

func TestBuiltPage(t *testing.T) { check(t, open(t)) }

// TestDevPage lấy trang từ một server trên máy, như khi chạy mygo dev với Vite.
func TestDevPage(t *testing.T) {
	server := httptest.NewServer(http.FileServerFS(fstest.MapFS{"index.html": {Data: []byte(page)}, "page.js": {Data: []byte(script)}}))
	defer server.Close()
	t.Setenv("MYGO_DEV_URL", server.URL)
	check(t, open(t))
}
