package main

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/lehieu2003/coffee-pos/desktop/internal/uitest"
)

type memorySecrets map[string]string

func (m memorySecrets) Get(key string) (string, error) {
	if v, ok := m[key]; ok {
		return v, nil
	}
	return "", errors.New("không có")
}
func (m memorySecrets) Set(key, value string) error { m[key] = value; return nil }
func (m memorySecrets) Delete(key string) error     { delete(m, key); return nil }

// server là server HTTP giả viết theo api/openapi.yaml, chỉ có một nhân viên tên name.
func server(t *testing.T, name string) string {
	t.Helper()
	staff := `{"id":"11111111-1111-1111-1111-111111111111","username":"lan","display_name":"` + name +
		`","roles":["manager"],"permissions":["staff.manage","menu.read","menu.manage"],"active":true}`
	reply := func(body string) http.HandlerFunc {
		return func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			_, _ = io.WriteString(w, body)
		}
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /v1/meta", reply(`{"version":"0.1.0","min_desktop_version":"0.1.0"}`))
	mux.HandleFunc("POST /v1/auth/login", reply(`{"token":"tok-`+name+`","expires_at":"2030-01-01T00:00:00Z","staff":`+staff+`}`))
	mux.HandleFunc("GET /v1/me", reply(staff))
	mux.HandleFunc("GET /v1/menu", reply(`{"categories":[],"products":[],"modifier_groups":[]}`))
	mux.HandleFunc("POST /v1/auth/logout", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(204) })
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv.URL
}

func newTestApp(t *testing.T, defaultURL, config string, secrets memorySecrets) *app {
	t.Helper()
	a, err := newApp(defaultURL, config, secrets, "0.1.0")
	if err != nil {
		t.Fatal(err)
	}
	return a
}

func TestLoginThenReopen(t *testing.T) {
	url, config, secrets := server(t, "Lan"), filepath.Join(t.TempDir(), "config.json"), memorySecrets{}
	tt := uitest.New(t, newTestApp(t, url, config, secrets).view)
	uitest.WaitText(t, tt, "Mật khẩu")
	uitest.Fill(t, tt, "Tên đăng nhập", "lan")
	uitest.Fill(t, tt, "Mật khẩu", "mat-khau-dai")
	uitest.Click(t, tt, "Đăng nhập")
	uitest.WaitText(t, tt, "Lan")
	uitest.WaitText(t, tt, "Quản lý")

	again := uitest.New(t, newTestApp(t, url, config, memorySecrets{"session:" + url: "tok-Lan"}).view)
	uitest.WaitText(t, again, "Quản lý")
	uitest.Click(t, again, "Đăng xuất")
	uitest.WaitText(t, again, "Mật khẩu")
}

func TestChangeServerIsRemembered(t *testing.T) {
	first, second := server(t, "Lan"), server(t, "Hoa")
	config := filepath.Join(t.TempDir(), "config.json")
	tt := uitest.New(t, newTestApp(t, first, config, memorySecrets{}).view)
	uitest.WaitText(t, tt, "Mật khẩu")
	uitest.Click(t, tt, "Máy chủ")
	uitest.Fill(t, tt, "Địa chỉ máy chủ", "http://pos.example.com")
	uitest.Click(t, tt, "Lưu")
	uitest.WaitText(t, tt, "phải bắt đầu bằng https://")
	uitest.Fill(t, tt, "Địa chỉ máy chủ", second+"/")
	uitest.Click(t, tt, "Lưu")
	uitest.WaitFor(t, tt, "mục Máy chủ đóng", func() bool { return tt.HasText("Mật khẩu") && !tt.HasText("Địa chỉ máy chủ") })
	uitest.Fill(t, tt, "Tên đăng nhập", "hoa")
	uitest.Fill(t, tt, "Mật khẩu", "mat-khau-dai")
	uitest.Click(t, tt, "Đăng nhập")
	uitest.WaitText(t, tt, "Hoa")

	if a := newTestApp(t, first, config, memorySecrets{}); a.backend.Peek().URL() != second {
		t.Errorf("mở lại dùng %q, muốn %q", a.backend.Peek().URL(), second)
	}
	data, err := os.ReadFile(config) //nolint:gosec // File tạm của test.
	if err != nil || strings.Contains(string(data), "tok-") {
		t.Errorf("config.json không được chứa token: %v", err)
	}
}

func TestBadConfigUsesDefault(t *testing.T) {
	for _, content := range []string{"{hỏng", `{"server_url":"http://pos.example.com"}`, `{}`, `{"server_url":""}`} {
		config := filepath.Join(t.TempDir(), "config.json")
		if err := os.WriteFile(config, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		if a := newTestApp(t, "https://pos.example.com", config, memorySecrets{}); a.backend.Peek().URL() != "https://pos.example.com" {
			t.Errorf("%s: dùng %q", content, a.backend.Peek().URL())
		}
	}
}

func TestSaveFailureKeepsServer(t *testing.T) {
	config := filepath.Join(t.TempDir(), "khong-co", "config.json")
	a := newTestApp(t, "https://pos.example.com", config, memorySecrets{})
	if err := a.setServer("https://moi.example.com"); err == nil {
		t.Error("không lưu được mà không báo")
	}
	if a.backend.Peek().URL() != "https://pos.example.com" {
		t.Error("đổi máy chủ dù không lưu được")
	}
}

func TestBuiltInServerAccepted(t *testing.T) {
	newTestApp(t, defaultServerURL, filepath.Join(t.TempDir(), "config.json"), memorySecrets{})
}

// Đóng cửa sổ và thoát app đi chung một đường: hỏi khi có nội dung chưa lưu, đồng ý thì việc đó được làm lại.
func TestClosingAsksAboutUnsaved(t *testing.T) {
	url := server(t, "Lan")
	a := newTestApp(t, url, filepath.Join(t.TempDir(), "config.json"), memorySecrets{"session:" + url: "tok-Lan"})
	tt := uitest.New(t, a.view)
	prevented, again := 0, 0
	closeWindow := func() {
		a.closing(func() { prevented++ }, func() { again++ })
		tt.Frame()
	}
	expect := func(step string, wantPrevented, wantAgain int) {
		t.Helper()
		if prevented != wantPrevented || again != wantAgain {
			t.Errorf("%s: chặn %d lần, làm lại %d lần; muốn %d và %d", step, prevented, again, wantPrevented, wantAgain)
		}
	}
	closeWindow()
	expect("màn đăng nhập", 0, 0)
	uitest.WaitText(t, tt, "Thêm danh mục")
	closeWindow()
	expect("không có gì chưa lưu", 0, 0)

	uitest.Click(t, tt, "Thêm danh mục")
	uitest.Fill(t, tt, "Tên danh mục", "Trà")
	closeWindow()
	uitest.WaitText(t, tt, "Bỏ danh mục đang nhập?")
	uitest.Click(t, tt, "Hủy")
	expect("bấm Hủy", 1, 0)
	if v := uitest.Value(t, tt, "Tên danh mục"); v != "Trà" {
		t.Errorf("tên = %q", v)
	}
	closeWindow()
	uitest.Click(t, tt, "Bỏ thay đổi")
	expect("đồng ý", 2, 1)
	closeWindow() // Lần làm lại không bị hỏi nữa.
	expect("làm lại", 2, 1)
	closeWindow() // Có gì đó giữ cửa sổ lại thì lần sau vẫn phải hỏi.
	expect("lần sau", 3, 1)
}
