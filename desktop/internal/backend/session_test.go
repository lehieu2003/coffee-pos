package backend

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/lehieu2003/coffee-pos/api/client"
)

// window thay cho luồng chính của cửa sổ: thay đổi signal chỉ chạy trong wait, trên goroutine của test.
type window struct {
	mu    sync.Mutex
	queue []func()
}

func openWindow(s *Session) *window {
	w := &window{}
	s.attach(func(fn func()) {
		w.mu.Lock()
		defer w.mu.Unlock()
		w.queue = append(w.queue, fn)
	})
	return w
}

func (w *window) flush() {
	w.mu.Lock()
	queue := w.queue
	w.queue = nil
	w.mu.Unlock()
	for _, fn := range queue {
		fn()
	}
}

func (w *window) wait(t *testing.T, what string, cond func() bool) {
	t.Helper()
	for end := time.Now().Add(5 * time.Second); ; time.Sleep(time.Millisecond) {
		w.flush()
		if cond() {
			return
		}
		if time.Now().After(end) {
			t.Fatalf("chờ mãi không thấy %s", what)
		}
	}
}

// slowSecrets là kho đang hỏi quyền: thao tác trong hold chờ đến khi kênh của nó đóng.
type slowSecrets struct {
	memorySecrets
	holding sync.Mutex
	hold    map[string]chan struct{}
	entered chan string
}

func newSlowSecrets(values map[string]string) *slowSecrets {
	return &slowSecrets{memorySecrets: memorySecrets{values: values}, hold: map[string]chan struct{}{}, entered: make(chan string, 10)}
}

func (s *slowSecrets) block(op string) (release func()) {
	ch := make(chan struct{})
	s.holding.Lock()
	defer s.holding.Unlock()
	s.hold[op] = ch
	return sync.OnceFunc(func() { close(ch) })
}

func (s *slowSecrets) enter(op string) {
	s.holding.Lock()
	ch := s.hold[op]
	delete(s.hold, op)
	s.holding.Unlock()
	if ch != nil {
		s.entered <- op
		<-ch
	}
}

func (s *slowSecrets) Get(key string) (string, error) {
	v, err := s.memorySecrets.Get(key)
	s.enter("Get")
	return v, err
}

func (s *slowSecrets) Set(key, value string) error {
	s.enter("Set")
	return s.memorySecrets.Set(key, value)
}

func (s *slowSecrets) Delete(key string) error {
	s.enter("Delete")
	return s.memorySecrets.Delete(key)
}

func unauthenticated(w http.ResponseWriter, _ *http.Request) {
	respond(w, 401, errorJSON("unauthenticated", "Hết phiên"))
}

// Phiên đã lưu hết hạn, nhưng người dùng đăng nhập xong trong lúc kho đang xóa token cũ.
func TestRestoreExpiryAfterLogin(t *testing.T) {
	secrets := newSlowSecrets(nil)
	b := serve(t, secrets, map[string]http.HandlerFunc{
		"POST /v1/auth/login": loginAs("tok-moi"),
		"GET /v1/me":          unauthenticated,
	})
	_ = secrets.memorySecrets.Set(b.secretKey(), "tok-cu")
	w := openWindow(b.Session)
	release := secrets.block("Delete")
	defer release()
	restored := make(chan error)
	go func() { restored <- b.Restore(t.Context()) }()
	<-secrets.entered
	loggedIn := make(chan error)
	go func() { _, err := b.Login(t.Context(), "lan", "x"); loggedIn <- err }()
	w.wait(t, "đăng nhập", func() bool { return b.Session.Staff.Peek() != nil })
	release()
	if err := errors.Join(<-restored, <-loggedIn); err != nil {
		t.Fatal(err)
	}
	w.flush()
	if b.Session.NeedsLogin.Peek() || b.Session.Staff.Peek() == nil {
		t.Error("401 của phiên cũ làm phiên mới hết hạn")
	}
	if got := secrets.all()[b.secretKey()]; got != "tok-moi" {
		t.Errorf("kho giữ %q", got)
	}
}

// Màn hình gửi yêu cầu lúc phiên đã hết hạn; 401 của nó đến khi người dùng vừa đăng nhập lại.
func TestExpiryWithoutTokenIgnored(t *testing.T) {
	secrets := newSlowSecrets(nil)
	b := serve(t, secrets, map[string]http.HandlerFunc{
		"POST /v1/auth/login": loginAs("tok"),
		"GET /v1/staff":       unauthenticated,
	})
	w := openWindow(b.Session)
	if _, err := b.Login(t.Context(), "lan", "x"); err != nil {
		t.Fatal(err)
	}
	_, _ = b.ListStaff(t.Context())
	w.flush()
	if !b.Session.NeedsLogin.Peek() {
		t.Fatal("phiên phải hết hạn")
	}

	release := secrets.block("Delete")
	defer release()
	late := make(chan error)
	go func() { _, err := b.ListStaff(t.Context()); late <- err }()
	var lateErr error
	select {
	case <-secrets.entered:
	case lateErr = <-late:
	}
	loggedIn := make(chan error)
	go func() { _, err := b.Login(t.Context(), "lan", "x"); loggedIn <- err }()
	w.wait(t, "đăng nhập lại", func() bool { return !b.Session.NeedsLogin.Peek() })
	release()
	if lateErr == nil {
		lateErr = <-late
	}
	if err := <-loggedIn; err != nil || !errors.Is(lateErr, ErrUnauthenticated) {
		t.Fatal(err, lateErr)
	}
	w.flush()
	if b.Session.NeedsLogin.Peek() {
		t.Error("401 của yêu cầu không có token làm phiên mới hết hạn")
	}
}

// Kho đang hỏi quyền để lưu token thì vẫn đăng xuất được, và token không ở lại trong kho.
func TestLogoutWhileSecretsWait(t *testing.T) {
	secrets := newSlowSecrets(nil)
	notified := make(chan string, 1)
	b := serve(t, secrets, map[string]http.HandlerFunc{
		"POST /v1/auth/login": loginAs("tok"),
		"POST /v1/auth/logout": func(w http.ResponseWriter, r *http.Request) {
			notified <- r.Header.Get("Authorization")
			w.WriteHeader(204)
		},
	})
	w := openWindow(b.Session)
	release := secrets.block("Set")
	defer release()
	done := make(chan error, 2)
	go func() { _, err := b.Login(t.Context(), "lan", "x"); done <- err }()
	<-secrets.entered
	w.wait(t, "đăng nhập", func() bool { return b.Session.Staff.Peek() != nil })
	go func() { done <- b.Logout(t.Context()) }()
	w.wait(t, "đăng xuất", func() bool { return b.Session.Staff.Peek() == nil })
	select {
	case got := <-notified:
		if got != "Bearer tok" {
			t.Error("báo đăng xuất bằng token khác")
		}
	case <-time.After(5 * time.Second):
		t.Error("server không được báo khi kho đang chờ")
	}
	release()
	if err := errors.Join(<-done, <-done); err != nil {
		t.Fatal(err)
	}
	if n := len(secrets.all()); n != 0 {
		t.Errorf("đăng xuất còn để lại %d mục trong kho", n)
	}
}

// Kho trả lời chậm token cũ, sau khi người dùng đã đăng nhập rồi đăng xuất.
func TestSlowRestoreDoesNotReopenSession(t *testing.T) {
	secrets := newSlowSecrets(nil)
	asked := make(chan struct{}, 1)
	b := serve(t, secrets, map[string]http.HandlerFunc{
		"POST /v1/auth/login":  loginAs("tok-moi"),
		"POST /v1/auth/logout": func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(204) },
		"GET /v1/me":           func(w http.ResponseWriter, _ *http.Request) { asked <- struct{}{}; respond(w, 200, lanJSON) },
	})
	_ = secrets.memorySecrets.Set(b.secretKey(), "tok-cu")
	w := openWindow(b.Session)
	release := secrets.block("Get")
	defer release()
	restored := make(chan error)
	go func() { restored <- b.Restore(t.Context()) }()
	<-secrets.entered
	if _, err := b.Login(t.Context(), "lan", "x"); err != nil {
		t.Fatal(err)
	}
	if err := b.Logout(t.Context()); err != nil {
		t.Fatal(err)
	}
	release()
	if err := <-restored; err != nil {
		t.Fatal(err)
	}
	w.flush()
	if b.Session.Staff.Peek() != nil || len(asked) != 0 {
		t.Error("phiên cũ tự mở lại sau khi đăng xuất")
	}
}

func TestCanceledRestoreDoesNotSignIn(t *testing.T) {
	secrets := newSlowSecrets(nil)
	b := serve(t, secrets, map[string]http.HandlerFunc{
		"GET /v1/me": func(w http.ResponseWriter, _ *http.Request) { respond(w, 200, lanJSON) },
	})
	_ = secrets.memorySecrets.Set(b.secretKey(), "tok")
	w := openWindow(b.Session)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	_ = b.Restore(ctx)
	w.flush()
	if b.Session.Staff.Peek() != nil {
		t.Error("đã hủy mà vẫn mở phiên cũ")
	}
	if len(secrets.all()) != 1 {
		t.Error("hủy làm mất phiên đã lưu")
	}
}

func TestRejectsEmptyTokenOrStaff(t *testing.T) {
	noID := strings.Replace(lanJSON, "11111111-1111-1111-1111-111111111111", "00000000-0000-0000-0000-000000000000", 1)
	for name, body := range map[string]string{
		"token rỗng":     `{"token":"","expires_at":"2030-01-01T00:00:00Z","staff":` + lanJSON + `}`,
		"thiếu token":    `{"staff":` + lanJSON + `}`,
		"thiếu staff":    `{"token":"tok"}`,
		"staff không ID": `{"token":"tok","staff":` + noID + `}`,
	} {
		secrets := &memorySecrets{}
		b := serve(t, secrets, map[string]http.HandlerFunc{
			"POST /v1/auth/login": func(w http.ResponseWriter, _ *http.Request) { respond(w, 200, body) },
		})
		if _, err := b.Login(t.Context(), "lan", "x"); errorCode(err) != "internal" {
			t.Errorf("%s: err = %v", name, err)
		}
		if b.Session.Staff.Peek() != nil || len(secrets.all()) != 0 {
			t.Errorf("%s: vẫn mở phiên", name)
		}
	}

	secrets := &memorySecrets{}
	b := serve(t, secrets, map[string]http.HandlerFunc{
		"GET /v1/me": func(w http.ResponseWriter, _ *http.Request) { respond(w, 200, `{}`) },
	})
	_ = secrets.Set(b.secretKey(), "tok")
	if err := b.Restore(t.Context()); errorCode(err) != "internal" || b.Session.Staff.Peek() != nil {
		t.Errorf("Restore: err = %v, Staff = %v", err, b.Session.Staff.Peek())
	}
}

// drop ngắt kết nối giữa chừng, như khi mạng chập chờn.
func drop(http.ResponseWriter, *http.Request) { panic(http.ErrAbortHandler) }

func TestOneFailedRequestIsNotOffline(t *testing.T) {
	asked := make(chan struct{}, 10)
	b := serve(t, &memorySecrets{}, map[string]http.HandlerFunc{
		"GET /v1/staff": drop,
		"GET /v1/meta": func(w http.ResponseWriter, _ *http.Request) {
			respond(w, 200, `{"version":"1.0.0","min_desktop_version":"9.0.0"}`)
			asked <- struct{}{}
		},
	})
	b.Session.AppVersion = "1.0.0"
	w := openWindow(b.Session)
	if _, err := b.ListStaff(t.Context()); !errors.Is(err, ErrOffline) {
		t.Fatalf("err = %v", err)
	}
	select {
	case <-asked:
	case <-time.After(5 * time.Second):
		t.Fatal("không hỏi lại getMeta ngay")
	}
	w.wait(t, "kết quả getMeta", func() bool {
		if !b.Session.Online.Peek() {
			t.Fatal("báo mất mạng dù getMeta trả lời")
		}
		return b.Session.RequiredVersion.Peek() != ""
	})
}

func TestOfflineWhenMetaAlsoFails(t *testing.T) {
	b := serve(t, &memorySecrets{}, map[string]http.HandlerFunc{"GET /v1/staff": drop, "GET /v1/meta": drop})
	w := openWindow(b.Session)
	_, _ = b.ListStaff(t.Context())
	w.wait(t, "mất mạng", func() bool { return !b.Session.Online.Peek() })
}

func TestCodedErrorMeansOnline(t *testing.T) {
	for _, tc := range []struct {
		status int
		body   string
		want   bool
	}{
		{403, errorJSON("forbidden", "Không có quyền"), true},
		{401, errorJSON("unauthenticated", "Hết phiên"), true},
		{503, errorJSON("unavailable", "Đang bảo trì"), true},
		{502, "bad gateway", false},
		{200, "<h1>Wi-Fi quán</h1>", false},
	} {
		b := serve(t, &memorySecrets{}, map[string]http.HandlerFunc{
			"GET /v1/staff": func(w http.ResponseWriter, _ *http.Request) { respond(w, tc.status, tc.body) },
		})
		b.Session.Online.Set(false)
		_, _ = b.ListStaff(t.Context())
		if got := b.Session.Online.Peek(); got != tc.want {
			t.Errorf("%d %q: Online = %v, muốn %v", tc.status, tc.body, got, tc.want)
		}
	}
}

func TestServerAddress(t *testing.T) {
	for in, want := range map[string]string{
		"https://pos.example.com:443":   "https://pos.example.com",
		"https://pos.example.com:0443/": "https://pos.example.com",
		"https://pos.example.com:8443":  "https://pos.example.com:8443",
		"http://localhost:80":           "http://localhost",
		"HTTPS://POS.example.com/":      "https://pos.example.com",
		"https://pos.example.com:":      "https://pos.example.com",
	} {
		b, err := New(in, &memorySecrets{})
		if err != nil || b.URL() != want {
			t.Errorf("New(%q) = %v, %v, muốn %q", in, b, err, want)
		}
	}
	for _, in := range []string{
		"https://pos.example.com/v1", "https://pos.example.com/a/", "https://pos.example.com//",
		"https://pos.example.com:0", "https://pos.example.com:65536", "https://pos.example.com:99999", "https://pos.example.com:abc",
		"https://pos.example.com?", "https://pos.example.com/#",
	} {
		if b, err := New(in, &memorySecrets{}); err == nil {
			t.Errorf("New(%q) nhận thành %q", in, b.URL())
		}
	}
}

func TestCan(t *testing.T) {
	s := NewFake().Session
	if s.Can("menu.read") || !s.Can("") {
		t.Error("chưa đăng nhập thì không có quyền nào")
	}
	s.Staff.Set(&client.Staff{Permissions: []client.Permission{client.PermissionMenuRead}})
	if !s.Can("menu.read") || s.Can("menu.manage") || s.Can("Menu.Read") {
		t.Error("quyền không khớp với danh sách của nhân viên")
	}
}
