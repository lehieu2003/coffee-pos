package backend

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/lehieu2003/coffee-pos/api/client"
)

const lanJSON = `{"id":"11111111-1111-1111-1111-111111111111","username":"lan","display_name":"Lan",
	"roles":["manager"],"permissions":["staff.manage","menu.read"],"active":true}`

// memorySecrets là kho bí mật trong bộ nhớ; err khác nil thì mọi thao tác đều lỗi.
type memorySecrets struct {
	mu     sync.Mutex
	values map[string]string
	err    error
}

func (m *memorySecrets) Get(key string) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.err != nil {
		return "", m.err
	}
	v, ok := m.values[key]
	if !ok {
		return "", errors.New("không có")
	}
	return v, nil
}

func (m *memorySecrets) Set(key, value string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.err != nil {
		return m.err
	}
	if m.values == nil {
		m.values = map[string]string{}
	}
	m.values[key] = value
	return nil
}

func (m *memorySecrets) Delete(key string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.err != nil {
		return m.err
	}
	delete(m.values, key)
	return nil
}

func (m *memorySecrets) all() map[string]string {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := map[string]string{}
	for k, v := range m.values {
		out[k] = v
	}
	return out
}

func respond(w http.ResponseWriter, status int, body string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_, _ = io.WriteString(w, body)
}

func errorJSON(code, message string) string {
	return `{"code":"` + code + `","message":"` + message + `","request_id":"r1"}`
}

// serve chạy server HTTP thật và trả về Backend gọi đến nó.
func serve(t *testing.T, secrets SecretStore, routes map[string]http.HandlerFunc) *Backend {
	t.Helper()
	mux := http.NewServeMux()
	for pattern, h := range routes {
		mux.HandleFunc(pattern, h)
	}
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return connect(t, srv.URL, secrets)
}

func connect(t *testing.T, url string, secrets SecretStore) *Backend {
	t.Helper()
	b, err := New(url, secrets)
	if err != nil {
		t.Fatal(err)
	}
	// Không có cửa sổ, nên signal được ghi ngay trong goroutine của test.
	b.Session.attach(func(fn func()) { fn() })
	return b
}

func loginAs(token string) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		respond(w, 200, `{"token":"`+token+`","expires_at":"2030-01-01T00:00:00Z","staff":`+lanJSON+`}`)
	}
}

func TestRejectsPlainHTTP(t *testing.T) {
	for _, url := range []string{
		"https://pos.example.com", "https://pos.example.com:8443", "http://localhost", "http://localhost:8080", "http://127.0.0.1:8080",
		" https://pos.example.com/ ",
	} {
		if _, err := New(url, &memorySecrets{}); err != nil {
			t.Errorf("New(%q) = %v, muốn nhận", url, err)
		}
	}
	for _, url := range []string{
		"http://pos.example.com", "http://localhost.example.com", "http://127.0.0.1.example.com", "http://localhost@pos.example.com",
		"https://user:pass@pos.example.com", "https://pos.example.com?a=b", "https://pos.example.com#x",
		"ftp://localhost", "pos.example.com", "localhost:8080", "https://", "",
	} {
		if _, err := New(url, &memorySecrets{}); err == nil {
			t.Errorf("New(%q) nhận địa chỉ không an toàn", url)
		}
	}
}

func TestSameServerSameSecret(t *testing.T) {
	a := connect(t, "https://POS.example.com/", &memorySecrets{})
	b := connect(t, " https://pos.example.com", &memorySecrets{})
	if a.URL() != b.URL() {
		t.Errorf("%q khác %q", a.URL(), b.URL())
	}
}

func TestTokenKeptInSecrets(t *testing.T) {
	secrets := &memorySecrets{}
	var got []string
	routes := map[string]http.HandlerFunc{
		"POST /v1/auth/login": loginAs("tok-1"),
		"GET /v1/me": func(w http.ResponseWriter, r *http.Request) {
			got = append(got, r.Header.Get("Authorization"))
			respond(w, 200, lanJSON)
		},
		"POST /v1/auth/logout": func(w http.ResponseWriter, r *http.Request) {
			got = append(got, r.Header.Get("Authorization"))
			w.WriteHeader(204)
		},
	}
	b := serve(t, secrets, routes)
	if _, err := b.Login(t.Context(), "lan", "mat-khau-dai"); err != nil {
		t.Fatal(err)
	}
	if v := secrets.all(); len(v) != 1 || v["session:"+b.URL()] != "tok-1" {
		t.Fatalf("kho bí mật có %d mục", len(v))
	}

	// Mở lại app.
	b2 := connect(t, b.URL(), secrets)
	if err := b2.Restore(t.Context()); err != nil {
		t.Fatal(err)
	}
	if s := b2.Session.Staff.Peek(); s == nil || s.DisplayName != "Lan" {
		t.Fatalf("Staff = %v", s)
	}
	if err := b2.Logout(t.Context()); err != nil {
		t.Fatal(err)
	}
	if v := secrets.all(); len(v) != 0 {
		t.Errorf("đăng xuất còn để lại %d mục trong kho", len(v))
	}
	if b2.Session.Staff.Peek() != nil {
		t.Error("đăng xuất rồi vẫn còn Staff")
	}
	if len(got) != 2 || got[0] != "Bearer tok-1" || got[1] != "Bearer tok-1" {
		t.Errorf("số yêu cầu có token đúng không đủ, có %d yêu cầu", len(got))
	}
}

func TestLogoutOffline(t *testing.T) {
	secrets := &memorySecrets{}
	srv := httptest.NewServer(loginAs("tok"))
	b := connect(t, srv.URL, secrets)
	if _, err := b.Login(t.Context(), "lan", "x"); err != nil {
		t.Fatal(err)
	}
	srv.Close()
	w := openWindow(b.Session)
	if err := b.Logout(t.Context()); !errors.Is(err, ErrOffline) {
		t.Errorf("err = %v", err)
	}
	w.wait(t, "mất mạng", func() bool { return !b.Session.Online.Peek() })
	if len(secrets.all()) != 0 || b.Session.Staff.Peek() != nil {
		t.Error("mất mạng thì không đăng xuất được trên máy này")
	}
}

// Màn hình đóng khi đăng xuất và hủy ngữ cảnh; server vẫn phải nhận yêu cầu.
func TestLogoutReachesServerWhenCanceled(t *testing.T) {
	called := false
	b := serve(t, &memorySecrets{}, map[string]http.HandlerFunc{
		"POST /v1/auth/login":  loginAs("tok"),
		"POST /v1/auth/logout": func(w http.ResponseWriter, _ *http.Request) { called = true; w.WriteHeader(204) },
	})
	if _, err := b.Login(t.Context(), "lan", "x"); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := b.Logout(ctx); err != nil || !called {
		t.Errorf("err = %v, server nhận = %v", err, called)
	}
}

func TestSecretStoreUnavailable(t *testing.T) {
	var auth string
	b := serve(t, &memorySecrets{err: errors.New("kho bị khóa")}, map[string]http.HandlerFunc{
		"POST /v1/auth/login": loginAs("tok-1"),
		"GET /v1/staff": func(w http.ResponseWriter, r *http.Request) {
			auth = r.Header.Get("Authorization")
			respond(w, 200, `{"staff":[`+lanJSON+`]}`)
		},
	})
	if err := b.Restore(t.Context()); err != nil {
		t.Errorf("Restore = %v, muốn coi như chưa đăng nhập", err)
	}
	if _, err := b.Login(t.Context(), "lan", "x"); err != nil {
		t.Fatal(err)
	}
	staff, err := b.ListStaff(t.Context())
	if err != nil || len(staff) != 1 || auth != "Bearer tok-1" {
		t.Errorf("ListStaff = %v, %v", staff, err)
	}
}

func TestExpiredSession(t *testing.T) {
	secrets := &memorySecrets{}
	token := "tok-1"
	b := serve(t, secrets, map[string]http.HandlerFunc{
		"POST /v1/auth/login": func(w http.ResponseWriter, r *http.Request) { loginAs(token)(w, r) },
		"GET /v1/staff": func(w http.ResponseWriter, _ *http.Request) {
			respond(w, 401, errorJSON("unauthenticated", "Hết phiên"))
		},
	})
	if _, err := b.Login(t.Context(), "lan", "x"); err != nil {
		t.Fatal(err)
	}
	if _, err := b.ListStaff(t.Context()); !errors.Is(err, ErrUnauthenticated) {
		t.Fatalf("err = %v", err)
	}
	if !b.Session.NeedsLogin.Peek() || b.Session.Staff.Peek() == nil {
		t.Error("hết phiên phải bật NeedsLogin và giữ Staff để màn hình không bị đóng")
	}
	if len(secrets.all()) != 0 {
		t.Error("token hết hạn còn trong kho")
	}
	token = "tok-2"
	if _, err := b.Login(t.Context(), "lan", "x"); err != nil {
		t.Fatal(err)
	}
	if b.Session.NeedsLogin.Peek() {
		t.Error("đăng nhập lại rồi vẫn NeedsLogin")
	}
}

// Yêu cầu gửi bằng token cũ, trả về 401 sau khi đã đăng nhập lại, không được đá người dùng ra.
func TestLateExpiryIgnored(t *testing.T) {
	arrived, release := make(chan struct{}), make(chan struct{})
	token := "tok-1"
	b := serve(t, &memorySecrets{}, map[string]http.HandlerFunc{
		"POST /v1/auth/login": func(w http.ResponseWriter, r *http.Request) { loginAs(token)(w, r) },
		"GET /v1/staff": func(w http.ResponseWriter, _ *http.Request) {
			close(arrived)
			<-release
			respond(w, 401, errorJSON("unauthenticated", "Hết phiên"))
		},
	})
	if _, err := b.Login(t.Context(), "lan", "x"); err != nil {
		t.Fatal(err)
	}
	done := make(chan error)
	go func() { _, err := b.ListStaff(t.Context()); done <- err }()
	<-arrived
	token = "tok-2"
	if _, err := b.Login(t.Context(), "lan", "x"); err != nil {
		t.Fatal(err)
	}
	close(release)
	if err := <-done; !errors.Is(err, ErrUnauthenticated) {
		t.Errorf("err = %v", err)
	}
	if b.Session.NeedsLogin.Peek() {
		t.Error("401 của token cũ làm phiên mới hết hạn")
	}
}

func TestWrongPasswordIsNotExpiry(t *testing.T) {
	b := serve(t, &memorySecrets{}, map[string]http.HandlerFunc{
		"POST /v1/auth/login": func(w http.ResponseWriter, _ *http.Request) {
			respond(w, 401, errorJSON("invalid_credentials", "Sai"))
		},
	})
	_, err := b.Login(t.Context(), "lan", "x")
	var e *Error
	if !errors.As(err, &e) || e.Code != "invalid_credentials" || errors.Is(err, ErrUnauthenticated) {
		t.Errorf("err = %#v", err)
	}
	if b.Session.NeedsLogin.Peek() {
		t.Error("sai mật khẩu không phải hết phiên")
	}
}

func TestOffline(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		respond(w, 200, `{"version":"1.0.0","min_desktop_version":"0.1.0"}`)
	}))
	b := connect(t, srv.URL, &memorySecrets{})
	if _, err := b.GetMeta(t.Context()); err != nil || !b.Session.Online.Peek() {
		t.Fatalf("err = %v, Online = %v", err, b.Session.Online.Peek())
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := b.GetMeta(ctx); !errors.Is(err, context.Canceled) || !b.Session.Online.Peek() {
		t.Errorf("hủy yêu cầu không phải mất mạng: err = %v, Online = %v", err, b.Session.Online.Peek())
	}
	srv.Close()
	if _, err := b.GetMeta(t.Context()); !errors.Is(err, ErrOffline) || b.Session.Online.Peek() {
		t.Errorf("err = %v, Online = %v", err, b.Session.Online.Peek())
	}
}

func TestTimeoutIsOffline(t *testing.T) {
	release := make(chan struct{})
	b := serve(t, &memorySecrets{}, map[string]http.HandlerFunc{
		"GET /v1/meta": func(http.ResponseWriter, *http.Request) { <-release },
	})
	defer close(release)
	if b.http.Timeout != 10*time.Second {
		t.Errorf("timeout = %v", b.http.Timeout)
	}
	b.http.Timeout = 20 * time.Millisecond
	if _, err := b.GetMeta(t.Context()); !errors.Is(err, ErrOffline) {
		t.Errorf("err = %v", err)
	}
}

// Proxy còn sống nhưng server sau nó đã dừng.
func TestMetaFromBrokenProxyIsOffline(t *testing.T) {
	b := serve(t, &memorySecrets{}, map[string]http.HandlerFunc{
		"GET /v1/meta": func(w http.ResponseWriter, _ *http.Request) { http.Error(w, "bad gateway", http.StatusBadGateway) },
	})
	if _, err := b.GetMeta(t.Context()); err == nil || b.Session.Online.Peek() {
		t.Errorf("err = %v, Online = %v", err, b.Session.Online.Peek())
	}
}

// Trang chào của Wi-Fi hoặc một máy chủ khác cũng có thể trả JSON hợp lệ.
func TestMetaWithoutVersionIsUnreadable(t *testing.T) {
	for _, body := range []string{`{}`, `null`, `{"min_desktop_version":"9.0.0"}`, `{"version":""}`} {
		b := serve(t, &memorySecrets{}, map[string]http.HandlerFunc{
			"GET /v1/meta": func(w http.ResponseWriter, _ *http.Request) { respond(w, 200, body) },
		})
		b.Session.AppVersion = "1.0.0"
		if _, err := b.GetMeta(t.Context()); errorCode(err) != "internal" || b.Session.Online.Peek() || b.Session.RequiredVersion.Peek() != "" {
			t.Errorf("%s: err = %v, Online = %v, RequiredVersion = %q", body, err, b.Session.Online.Peek(), b.Session.RequiredVersion.Peek())
		}
	}
}

func TestRequiredVersion(t *testing.T) {
	for _, tc := range []struct{ app, min, want string }{
		{"0.1.0", "0.1.0", ""},
		{"0.1.0", "0.2.0", "0.2.0"},
		{"0.10.0", "0.9.0", ""},
		{"0.2.0-beta.1", "0.2.0", "0.2.0"},
		{"", "0.2.0", ""}, // bản chạy bằng go run không có phiên bản
		{"0.1.0", "dev", ""},
	} {
		b := serve(t, &memorySecrets{}, map[string]http.HandlerFunc{
			"GET /v1/meta": func(w http.ResponseWriter, _ *http.Request) {
				respond(w, 200, `{"version":"1.0.0","min_desktop_version":"`+tc.min+`"}`)
			},
		})
		b.Session.AppVersion = tc.app
		if _, err := b.GetMeta(t.Context()); err != nil {
			t.Fatal(err)
		}
		if got := b.Session.RequiredVersion.Peek(); got != tc.want {
			t.Errorf("app %q, tối thiểu %q: RequiredVersion = %q, muốn %q", tc.app, tc.min, got, tc.want)
		}
	}
}

func TestRedirectNotFollowed(t *testing.T) {
	followed := false
	b := serve(t, &memorySecrets{}, map[string]http.HandlerFunc{
		"POST /v1/auth/login": func(w http.ResponseWriter, r *http.Request) {
			http.Redirect(w, r, "/other", http.StatusTemporaryRedirect)
		},
		"/other": func(http.ResponseWriter, *http.Request) { followed = true },
	})
	if _, err := b.Login(t.Context(), "lan", "x"); err == nil || followed {
		t.Errorf("err = %v, gửi mật khẩu đến địa chỉ khác = %v", err, followed)
	}
}

func TestNilSlicesSentAsArrays(t *testing.T) {
	var body map[string]json.RawMessage
	read := func(status int, reply string) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			body = nil
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Error(err)
			}
			respond(w, status, reply)
		}
	}
	b := serve(t, &memorySecrets{}, map[string]http.HandlerFunc{
		"POST /v1/products":            read(201, `{}`),
		"PUT /v1/products/{id}":        read(200, `{}`),
		"POST /v1/modifier-groups":     read(201, `{}`),
		"PUT /v1/modifier-groups/{id}": read(200, `{}`),
		"POST /v1/staff":               read(201, `{}`),
		"PATCH /v1/staff/{id}":         read(200, `{}`),
	})
	ctx := t.Context()
	var id client.ID
	var noRoles []client.Role
	for _, tc := range []struct {
		name   string
		call   func() error
		fields []string
	}{
		{"CreateProduct", func() error { _, err := b.CreateProduct(ctx, client.ProductCreate{}); return err }, []string{"variants", "modifier_group_ids"}},
		{"UpdateProduct", func() error { _, err := b.UpdateProduct(ctx, id, client.ProductUpdate{}); return err }, []string{"variants", "modifier_group_ids"}},
		{"CreateModifierGroup", func() error { _, err := b.CreateModifierGroup(ctx, client.ModifierGroupCreate{}); return err }, []string{"modifiers"}},
		{"UpdateModifierGroup", func() error { _, err := b.UpdateModifierGroup(ctx, id, client.ModifierGroupUpdate{}); return err }, []string{"modifiers"}},
		{"CreateStaff", func() error { _, err := b.CreateStaff(ctx, client.StaffCreate{}); return err }, []string{"roles"}},
		{"UpdateStaff", func() error { _, err := b.UpdateStaff(ctx, id, client.StaffUpdate{Roles: &noRoles}); return err }, []string{"roles"}},
	} {
		if err := tc.call(); err != nil {
			t.Errorf("%s: %v", tc.name, err)
		}
		for _, f := range tc.fields {
			if string(body[f]) != "[]" {
				t.Errorf("%s gửi %s = %s, muốn []", tc.name, f, body[f])
			}
		}
	}
}

func TestUndeclaredStatus(t *testing.T) {
	for _, tc := range []struct {
		status        int
		contentType   string
		body          string
		code, message string
	}{
		{413, "application/json", errorJSON("payload_too_large", "Nội dung quá lớn"), "payload_too_large", "Nội dung quá lớn"},
		{501, "application/json", errorJSON("not_implemented", "Chưa có"), "not_implemented", "Chưa có"},
		{503, "application/json", errorJSON("unavailable", "Đang bảo trì"), "unavailable", "Đang bảo trì"},
		{409, "application/json", errorJSON("ma_moi", "Mã lạ"), "ma_moi", "Mã lạ"},
		{502, "text/html", "<h1>Bad gateway</h1>", "internal", serverTrouble},
		{503, "application/json", "{hỏng", "internal", serverTrouble},
		{500, "application/json", `{}`, "internal", serverTrouble},
		{401, "text/html", "proxy", "internal", serverTrouble},
		{302, "text/html", "", "internal", serverTrouble},
		{200, "text/html", "<h1>Wi-Fi quán</h1>", "internal", serverTrouble},
	} {
		b := serve(t, &memorySecrets{}, map[string]http.HandlerFunc{
			"GET /v1/menu": func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Content-Type", tc.contentType)
				w.WriteHeader(tc.status)
				_, _ = io.WriteString(w, tc.body)
			},
		})
		_, err := b.GetMenu(t.Context(), false)
		var e *Error
		if !errors.As(err, &e) || e.Code != tc.code || e.Message != tc.message {
			t.Errorf("%d %q: err = %#v", tc.status, tc.body, err)
		}
		if b.Session.NeedsLogin.Peek() {
			t.Errorf("%d %q bị hiểu là hết phiên", tc.status, tc.body)
		}
	}
}

func TestErrorField(t *testing.T) {
	b := serve(t, &memorySecrets{}, map[string]http.HandlerFunc{
		"POST /v1/staff": func(w http.ResponseWriter, _ *http.Request) {
			respond(w, 409, `{"code":"duplicate_name","message":"Trùng","field":"username","request_id":"r"}`)
		},
	})
	_, err := b.CreateStaff(t.Context(), client.StaffCreate{Password: "bi-mat-123"})
	var e *Error
	if !errors.As(err, &e) || e.Field != "username" {
		t.Fatalf("err = %#v", err)
	}
	if strings.Contains(err.Error(), "bi-mat") {
		t.Error("lỗi chứa mật khẩu")
	}
}

// Mỗi operation đi đúng phương thức, đường dẫn và đọc đúng trạng thái thành công.
func TestOperations(t *testing.T) {
	id := client.ID{1}
	path := id.String()
	var got string
	reply, status := "", 200
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r.Method + " " + r.URL.RequestURI()
		if status == 204 {
			w.WriteHeader(204)
			return
		}
		respond(w, status, reply)
	}))
	defer srv.Close()
	b := connect(t, srv.URL, &memorySecrets{})
	ctx := t.Context()
	for _, tc := range []struct {
		want   string
		status int
		call   func() error
	}{
		{"GET /v1/me", 200, func() error { _, err := b.GetMe(ctx); return err }},
		{"POST /v1/me/password", 204, func() error { return b.ChangeMyPassword(ctx, "a", "b") }},
		{"PATCH /v1/staff/" + path, 200, func() error { _, err := b.UpdateStaff(ctx, id, client.StaffUpdate{}); return err }},
		{"POST /v1/staff/" + path + "/password", 204, func() error { return b.ResetStaffPassword(ctx, id, "a") }},
		{"GET /v1/menu?include_inactive=true", 200, func() error { _, err := b.GetMenu(ctx, true); return err }},
		{"POST /v1/categories", 201, func() error { _, err := b.CreateCategory(ctx, client.CategoryCreate{}); return err }},
		{"PUT /v1/categories/" + path, 200, func() error { _, err := b.UpdateCategory(ctx, id, client.CategoryUpdate{}); return err }},
		{"PATCH /v1/products/" + path + "/availability", 200, func() error { _, err := b.SetProductAvailability(ctx, id, true); return err }},
		{"PATCH /v1/modifiers/" + path + "/availability", 200, func() error { _, err := b.SetModifierAvailability(ctx, id, true); return err }},
	} {
		status, reply = tc.status, `{}`
		if err := tc.call(); err != nil || got != tc.want {
			t.Errorf("%s: gọi %q, err = %v", tc.want, got, err)
		}
	}
}
