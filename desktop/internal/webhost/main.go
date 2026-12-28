// Lệnh webhost chạy giao diện React trong trình duyệt thường, để Playwright thử nó với server thật mà không cần cửa sổ
// MyGo. Trang và package bridge giống hệt app; chỉ window.mygo được thay bằng shim.js, gọi qua HTTP trên máy này.
//
// Chỉ dùng cho test: app không import package này, nên nó không có trong bản phát hành.
package main

import (
	"bytes"
	"context"
	"crypto/rand"
	_ "embed"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"time"

	"github.com/lehieu2003/coffee-pos/desktop/internal/bridge"
)

//go:embed shim.js
var shim []byte

const cookie = "app"

func main() {
	address := flag.String("listen", "127.0.0.1:5180", "địa chỉ nghe, chỉ trên máy này")
	server := flag.String("server", "http://127.0.0.1:8080", "máy chủ mặc định của app")
	dist := flag.String("dist", "frontend/dist", "giao diện đã build")
	flag.Parse()
	dir, err := os.MkdirTemp("", "coffee-webhost-")
	if err != nil {
		log.Fatal(err)
	}
	log.Printf("giao diện ở http://%s, máy chủ %s, dữ liệu ở %s", *address, *server, dir)
	s := &http.Server{Addr: *address, Handler: newHost(*server, dir, os.DirFS(*dist)), ReadHeaderTimeout: 10 * time.Second}
	log.Fatal(s.ListenAndServe())
}

// host giữ một app cho mỗi trình duyệt, phân biệt bằng cookie, để các test chạy song song không dùng chung phiên.
type host struct {
	server, dir string
	mu          sync.Mutex
	apps        map[string]*app
}

// app là một máy bán hàng: bridge đang chạy, cùng thư mục dữ liệu và kho bí mật còn lại khi mở lại app.
type app struct {
	dir     string
	secrets *secrets
	cancel  context.CancelFunc
	bridge  *bridge.Bridge

	mu        sync.Mutex
	listeners map[chan event]struct{}
}

type event struct {
	Name    string `json:"name"`
	Payload any    `json:"payload"`
}

type secrets struct{ values sync.Map }

func (s *secrets) Get(key string) (string, error) {
	if v, ok := s.values.Load(key); ok {
		return v.(string), nil
	}
	return "", errors.New("không có")
}
func (s *secrets) Set(key, value string) error { s.values.Store(key, value); return nil }
func (s *secrets) Delete(key string) error     { s.values.Delete(key); return nil }

func newHost(server, dir string, dist fs.FS) http.Handler {
	h := &host{server: server, dir: dir, apps: map[string]*app{}}
	files := http.FileServerFS(dist)
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		if _, err := h.app(r); err != nil {
			id := rand.Text()
			if err := h.open(id, &app{dir: filepath.Join(h.dir, id), secrets: &secrets{}}); err != nil {
				http.Error(w, err.Error(), http.StatusInternalServerError)
				return
			}
			//nolint:gosec // Chỉ chạy qua http trên máy này, nên cookie không đặt Secure được.
			http.SetCookie(w, &http.Cookie{Name: cookie, Value: id, Path: "/", HttpOnly: true, SameSite: http.SameSiteStrictMode})
		}
		page, err := fs.ReadFile(dist, "index.html")
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		// Shim là file riêng đứng trước script của app, nên CSP của trang giữ nguyên.
		_, _ = w.Write(bytes.Replace(page, []byte("<script"), []byte(`<script src="/webhost/shim.js"></script><script`), 1))
	})
	mux.Handle("/", files)
	mux.HandleFunc("GET /webhost/shim.js", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
		_, _ = w.Write(shim)
	})
	mux.HandleFunc("POST /webhost/call", h.with(func(a *app, w http.ResponseWriter, r *http.Request) {
		var in struct {
			Method string            `json:"method"`
			Args   []json.RawMessage `json:"args"`
		}
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		out, err := a.call(r.Context(), in.Method, in.Args)
		if err != nil {
			http.Error(w, err.Error(), http.StatusUnprocessableEntity)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(out)
	}))
	mux.HandleFunc("GET /webhost/events", h.with((*app).events))
	// Người dùng bấm nút đóng cửa sổ. Trả về true khi cửa sổ đóng ngay.
	mux.HandleFunc("POST /webhost/close", h.with(func(a *app, w http.ResponseWriter, _ *http.Request) {
		closed := true
		a.bridge.Closing(func() { closed = false }, func() { a.emit("webhost:closed", true) })
		_ = json.NewEncoder(w).Encode(closed)
	}))
	// Tắt rồi mở lại app, với dữ liệu và bí mật đã lưu trên máy.
	mux.HandleFunc("POST /webhost/restart", func(w http.ResponseWriter, r *http.Request) {
		old, err := h.app(r)
		if err == nil {
			old.cancel()
			c, _ := r.Cookie(cookie)
			err = h.open(c.Value, &app{dir: old.dir, secrets: old.secrets})
		}
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
		}
	})
	// Token phiên trong kho bí mật, để test tìm nó trong log của server và gọi thẳng API như người bỏ qua giao diện. Trang
	// không bao giờ gọi lối này.
	mux.HandleFunc("GET /webhost/token", h.with(func(a *app, w http.ResponseWriter, _ *http.Request) {
		a.secrets.values.Range(func(_, token any) bool { _, _ = io.WriteString(w, token.(string)); return false })
	}))
	// Lối thay cho scheme pos.
	mux.Handle("/pos/", h.with(func(a *app, w http.ResponseWriter, r *http.Request) {
		http.StripPrefix("/pos", a.bridge.API()).ServeHTTP(w, r)
	}))
	return mux
}

func (h *host) open(id string, a *app) error {
	if err := os.MkdirAll(a.dir, 0o700); err != nil {
		return err
	}
	a.listeners = map[chan event]struct{}{}
	b, err := bridge.New(bridge.Options{
		DefaultURL: h.server, Dir: a.dir, Secrets: a.secrets, Version: "0.1.0",
		OnState:   func(s bridge.State) { a.emit("session", s) },
		OnChange:  func(c bridge.Change) { a.emit("changed", c) },
		OnClosing: func() { a.emit("closing", true) },
	})
	if err != nil {
		return err
	}
	ctx, cancel := context.WithCancel(context.Background())
	a.bridge, a.cancel = b, cancel
	b.Start(ctx)
	h.mu.Lock()
	defer h.mu.Unlock()
	h.apps[id] = a
	return nil
}

func (h *host) app(r *http.Request) (*app, error) {
	c, err := r.Cookie(cookie)
	if err != nil {
		return nil, err
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if a := h.apps[c.Value]; a != nil {
		return a, nil
	}
	return nil, errors.New("không có app này")
}

func (h *host) with(handle func(*app, http.ResponseWriter, *http.Request)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		a, err := h.app(r)
		if err != nil {
			http.Error(w, err.Error(), http.StatusForbidden)
			return
		}
		handle(a, w, r)
	}
}

// call gọi một hàm được bind, như "Session.Login", theo đúng cách MyGo đọc tham số và kết quả.
func (a *app) call(ctx context.Context, method string, args []json.RawMessage) (any, error) {
	services := map[string]any{"Session": a.bridge.Session, "Files": a.bridge.Files, "Window": a.bridge.Window}
	service, name, _ := strings.Cut(method, ".")
	fn := reflect.ValueOf(services[service])
	if fn.IsValid() {
		fn = fn.MethodByName(name)
	}
	if !fn.IsValid() {
		return nil, fmt.Errorf("không có hàm %s", method)
	}
	var in []reflect.Value
	for i := range fn.Type().NumIn() {
		if i == 0 && fn.Type().In(0) == reflect.TypeFor[context.Context]() {
			in = append(in, reflect.ValueOf(ctx))
			continue
		}
		v := reflect.New(fn.Type().In(i))
		if len(args) == 0 {
			return nil, fmt.Errorf("%s thiếu tham số", method)
		}
		if err := json.Unmarshal(args[0], v.Interface()); err != nil {
			return nil, err
		}
		args, in = args[1:], append(in, v.Elem())
	}
	var out any
	for _, v := range fn.Call(in) {
		if v.Type() == reflect.TypeFor[error]() {
			if err, _ := v.Interface().(error); err != nil {
				return nil, err
			}
			continue
		}
		out = v.Interface()
	}
	return out, nil
}

func (a *app) emit(name string, payload any) {
	a.mu.Lock()
	defer a.mu.Unlock()
	for l := range a.listeners {
		select {
		case l <- event{name, payload}:
		default: // Trang không còn đọc.
		}
	}
}

// events gửi mọi sự kiện đến trang. Trạng thái có thể đã đổi trước khi trang kịp nối, nên nó luôn được gửi trước.
func (a *app) events(w http.ResponseWriter, r *http.Request) {
	l := make(chan event, 64)
	a.mu.Lock()
	a.listeners[l] = struct{}{}
	a.mu.Unlock()
	defer func() {
		a.mu.Lock()
		delete(a.listeners, l)
		a.mu.Unlock()
	}()
	w.Header().Set("Content-Type", "text/event-stream")
	next := event{"session", a.bridge.Session.State()}
	for {
		data, err := json.Marshal(next)
		if err != nil {
			return
		}
		_, _ = fmt.Fprintf(w, "data: %s\n\n", data)
		if http.NewResponseController(w).Flush() != nil {
			return
		}
		select {
		case <-r.Context().Done():
			return
		case next = <-l:
		}
	}
}
