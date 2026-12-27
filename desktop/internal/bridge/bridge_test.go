package bridge

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

const (
	lanID   = "0198c0de-0000-7000-8000-000000000001"
	hoaID   = "0198c0de-0000-7000-8000-000000000002"
	expired = `{"code":"unauthenticated","message":"Phiên đăng nhập đã hết hạn.","request_id":"r1"}`
	denied  = `{"code":"forbidden","message":"Bạn không có quyền làm việc này.","request_id":"r1"}`
)

// secrets thay kho khóa của hệ điều hành.
type secrets struct {
	mu     sync.Mutex
	values map[string]string
	broken bool
	// deleting nhận mỗi lần Delete được gọi, rồi Delete chờ đến khi nó nhận lần nữa. nil thì không chờ.
	deleting chan struct{}
}

func (s *secrets) Get(key string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if v, ok := s.values[key]; ok && !s.broken {
		return v, nil
	}
	return "", errors.New("không có")
}

func (s *secrets) Set(key, value string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.broken {
		return errors.New("kho bị khóa")
	}
	if s.values == nil {
		s.values = map[string]string{}
	}
	s.values[key] = value
	return nil
}

func (s *secrets) Delete(key string) error {
	if s.deleting != nil {
		s.deleting <- struct{}{}
		s.deleting <- struct{}{}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.values, key)
	return nil
}

func (s *secrets) count() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.values)
}

// server là máy chủ giả: đăng nhập bằng tên nào cũng được với mật khẩu "dung", token là "token-<tên>-<lần>".
type server struct {
	*httptest.Server
	mu     sync.Mutex
	logins int
	valid  map[string]string // token đến tên
	perms  string
	min    string
	// handle nhận các yêu cầu khác của /v1, sau khi token đã được kiểm tra.
	handle http.HandlerFunc
	seen   []*http.Request
	bodies []string
}

func newServer(t *testing.T) *server {
	t.Helper()
	s := &server{valid: map[string]string{}, perms: `"menu.read"`, min: "0.0.1"}
	s.Server = httptest.NewServer(http.HandlerFunc(s.serve))
	t.Cleanup(s.Close)
	return s
}

func (s *server) staff(name string) string {
	id := lanID
	if name == "hoa" {
		id = hoaID
	}
	return `{"id":"` + id + `","username":"` + name + `","display_name":"` + strings.ToUpper(name) + `","roles":["cashier"],"permissions":[` + s.perms + `],"active":true}`
}

func (s *server) serve(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	s.mu.Lock()
	s.seen, s.bodies = append(s.seen, r), append(s.bodies, string(body))
	token := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
	name, ok := s.valid[token]
	handle := s.handle
	w.Header().Set("Content-Type", "application/json")
	reply := func(status int, body string) {
		s.mu.Unlock()
		w.WriteHeader(status)
		_, _ = io.WriteString(w, body)
	}
	switch {
	case r.URL.Path == "/v1/meta":
		reply(200, `{"version":"1.0.0","min_desktop_version":"`+s.min+`"}`)
	case r.URL.Path == "/v1/auth/login":
		var in struct{ Username, Password string }
		_ = json.Unmarshal(body, &in)
		if in.Password != "dung" {
			reply(401, `{"code":"invalid_credentials","message":"Tên đăng nhập hoặc mật khẩu không đúng.","request_id":"r1"}`)
			return
		}
		s.logins++
		token := "token-" + in.Username + "-" + strconv.Itoa(s.logins)
		s.valid[token] = in.Username
		reply(200, `{"token":"`+token+`","staff":`+s.staff(in.Username)+`}`)
	case !ok:
		reply(401, expired)
	case r.URL.Path == "/v1/auth/logout":
		delete(s.valid, token)
		reply(204, "")
	case r.URL.Path == "/v1/me":
		reply(200, s.staff(name))
	default:
		s.mu.Unlock()
		if handle != nil {
			r.Body = io.NopCloser(bytes.NewReader(body))
			handle(w, r)
			return
		}
		_, _ = io.WriteString(w, `{"ok":true}`)
	}
}

func (s *server) set(fn func()) {
	s.mu.Lock()
	defer s.mu.Unlock()
	fn()
}

// expireAll làm mọi phiên hết hạn.
func (s *server) expireAll() { s.set(func() { s.valid = map[string]string{} }) }

// requests trả các yêu cầu đến path.
func (s *server) requests(path string) (out []*http.Request, bodies []string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i, r := range s.seen {
		if r.URL.Path == path {
			out, bodies = append(out, r), append(bodies, s.bodies[i])
		}
	}
	return out, bodies
}

func newBridge(t *testing.T, url string, store SecretStore) *Bridge {
	t.Helper()
	b, err := New(Options{DefaultURL: url, Dir: t.TempDir(), Secrets: store, Version: "0.1.0"})
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func login(t *testing.T, b *Bridge, name string) State {
	t.Helper()
	got := b.Session.Login(t.Context(), name, "dung")
	if got.Error != nil {
		t.Fatalf("đăng nhập %s: %+v", name, got.Error)
	}
	return got.State
}

// send gọi API như trang làm, theo lượt dùng hiện tại.
func send(t *testing.T, b *Bridge, method, path, body string, header ...string) *httptest.ResponseRecorder {
	t.Helper()
	return sendAs(t, b, b.Session.State().Visit, method, path, body, header...)
}

func sendAs(t *testing.T, b *Bridge, visit int, method, path, body string, header ...string) *httptest.ResponseRecorder {
	t.Helper()
	r := httptest.NewRequestWithContext(t.Context(), method, "http://pos.localhost/", strings.NewReader(body))
	// url.Parse giữ nguyên "." và "..", còn httptest thì gộp chúng.
	u, err := url.Parse("http://pos.localhost" + path)
	if err != nil {
		t.Fatal(err)
	}
	r.URL = u
	r.Header.Set(VisitHeader, strconv.Itoa(visit))
	for i := 0; i+1 < len(header); i += 2 {
		r.Header.Set(header[i], header[i+1])
	}
	w := httptest.NewRecorder()
	b.API().ServeHTTP(w, r)
	return w
}

func code(t *testing.T, w *httptest.ResponseRecorder) string {
	t.Helper()
	var e struct{ Code, Message string }
	if err := json.Unmarshal(w.Body.Bytes(), &e); err != nil || e.Message == "" {
		t.Fatalf("lỗi không theo hợp đồng: %d %q", w.Code, w.Body)
	}
	return e.Code
}

func TestForwardsWithToken(t *testing.T) {
	s := newServer(t)
	b := newBridge(t, s.URL, &secrets{})
	login(t, b, "lan")
	s.set(func() {
		s.handle = func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Set-Cookie", "a=b")
			w.Header().Set("X-Internal", "1")
			w.WriteHeader(201)
			_, _ = io.WriteString(w, `{"id":"1"}`)
		}
	})
	const body = `{"note":"ít đá",  "n": 1}`
	w := send(t, b, "POST", "/v1/orders?from=2026-12-27&number=0%2042", body,
		"Content-Type", "application/json", "Idempotency-Key", "k-1",
		"Authorization", "Bearer giả", "Cookie", "x=y", "Origin", "mygo://localhost")
	if w.Code != 201 || w.Body.String() != `{"id":"1"}` {
		t.Fatalf("trang nhận %d %s", w.Code, w.Body)
	}
	got, bodies := s.requests("/v1/orders")
	if len(got) != 1 || bodies[0] != body || got[0].URL.RawQuery != "from=2026-12-27&number=0%2042" {
		t.Fatalf("server nhận %d yêu cầu, thân %q", len(got), bodies)
	}
	h := got[0].Header
	if h.Get("Authorization") != "Bearer token-lan-1" || h.Get("Idempotency-Key") != "k-1" || h.Get("Content-Type") != "application/json" {
		t.Errorf("header đến server: %v", h)
	}
	for _, name := range []string{"Cookie", "Origin", VisitHeader} {
		if h.Get(name) != "" {
			t.Errorf("header %s không được chuyển tiếp", name)
		}
	}
	for _, name := range []string{"Set-Cookie", "X-Internal"} {
		if w.Header().Get(name) != "" {
			t.Errorf("header %s không được đến trang", name)
		}
	}
	if w.Header().Get("X-Content-Type-Options") != "nosniff" || w.Header().Get("Cache-Control") != "no-store" {
		t.Errorf("header của phản hồi: %v", w.Header())
	}
}

// TestTokenNeverReachesPage đọc mọi thứ trang có thể thấy: trạng thái, kết quả, phản hồi, lỗi và log.
func TestTokenNeverReachesPage(t *testing.T) {
	s := newServer(t)
	var seen bytes.Buffer
	var mu sync.Mutex
	log.SetOutput(&seen)
	defer log.SetOutput(os.Stderr)
	b, err := New(Options{DefaultURL: s.URL, Dir: t.TempDir(), Secrets: &secrets{}, Version: "0.1.0", OnState: func(v State) {
		mu.Lock()
		defer mu.Unlock()
		_ = json.NewEncoder(&seen).Encode(v)
	}})
	if err != nil {
		t.Fatal(err)
	}
	show := func(v any) {
		mu.Lock()
		defer mu.Unlock()
		_ = json.NewEncoder(&seen).Encode(v)
	}
	show(b.Session.Login(t.Context(), "lan", "dung"))
	show(b.Session.State())
	show(b.Session.Refresh(t.Context()))
	s.set(func() {
		s.handle = func(w http.ResponseWriter, r *http.Request) {
			_, _ = io.WriteString(w, `{"echo":"`+r.Header.Get("Authorization")+`"}`) //nolint:gosec // Server giả, trả JSON.
		}
	})
	w := send(t, b, "GET", "/v1/menu", "")
	if w.Code != 502 || code(t, w) != "internal" {
		t.Errorf("phản hồi chứa token phải bị chặn, nhận %d", w.Code)
	}
	show(w.Header())
	show(w.Body.String())
	s.CloseClientConnections()
	s.Close()
	show(send(t, b, "GET", "/v1/menu", "").Body.String())
	show(b.Session.Logout())
	mu.Lock()
	defer mu.Unlock()
	if strings.Contains(seen.String(), "token-lan") || strings.Contains(seen.String(), "dung\"") {
		t.Errorf("token hoặc mật khẩu lộ ra:\n%s", seen.String())
	}
}

func TestOnlyForwardsAPI(t *testing.T) {
	s := newServer(t)
	b := newBridge(t, s.URL, &secrets{})
	login(t, b, "lan")
	s.set(func() { s.seen = nil })
	for _, path := range []string{
		"/", "/r/abc", "/v1", "/v1/", "/v2/menu", "/V1/menu", "/v1/../r/abc", "/v1/menu/../auth/login", "/v1/%2e%2e/r", "/v1/a%2fb", "/v1/a%5cb",
		`/v1/a\b`, "/v1//menu", "/v1/./menu", "//v1/menu", "/v1/menu/", "/v1/auth/login", "/v1/auth/logout", "/v1/auth", "/v1/auth/x",
	} {
		if w := send(t, b, "POST", path, "{}"); w.Code != 404 || code(t, w) != "not_found" {
			t.Errorf("%s: %d %s", path, w.Code, w.Body)
		}
	}
	for _, method := range []string{"CONNECT", "TRACE", "HEAD", "OPTIONS", "LẠ"} {
		r := httptest.NewRequestWithContext(t.Context(), "GET", "/v1/menu", nil)
		r.Method = method
		w := httptest.NewRecorder()
		b.API().ServeHTTP(w, r)
		if w.Code != 405 {
			t.Errorf("%s: %d", method, w.Code)
		}
	}
	if w := send(t, b, "POST", "/v1/orders", strings.Repeat("x", maxRequestSize+1)); w.Code != 413 {
		t.Errorf("thân quá lớn: %d", w.Code)
	}
	if len(s.seen) != 0 {
		t.Errorf("server vẫn nhận %d yêu cầu, đầu tiên là %s", len(s.seen), s.seen[0].URL)
	}
}

func TestRedirectNotFollowed(t *testing.T) {
	other := newServer(t)
	s := newServer(t)
	b := newBridge(t, s.URL, &secrets{})
	login(t, b, "lan")
	s.set(func() {
		s.handle = func(w http.ResponseWriter, r *http.Request) {
			http.Redirect(w, r, other.URL+"/v1/menu", http.StatusTemporaryRedirect)
		}
	})
	if w := send(t, b, "GET", "/v1/menu", ""); w.Code != 502 || w.Header().Get("Location") != "" {
		t.Errorf("nhận %d %v", w.Code, w.Header())
	}
	if len(other.seen) != 0 {
		t.Error("token đã đi theo chuyển hướng")
	}
}

func TestServerAddress(t *testing.T) {
	for in, want := range map[string]string{
		"https://pos.example": "https://pos.example", " HTTPS://Pos.Example:443/ ": "https://pos.example", "https://pos.example:8443": "https://pos.example:8443",
		"http://localhost:8080": "http://localhost:8080", "http://127.0.0.1:80": "http://127.0.0.1", "https://[::1]:8443": "https://[::1]:8443",
		"http://pos.example": "", "http://localhost.evil.example": "", "https://a@pos.example": "", "https://pos.example/x": "", "https://pos.example?a": "",
		"ftp://localhost": "", "pos.example": "", "": "", "https://pos.example:0": "",
	} {
		got, err := normalizeURL(in)
		if got != want || (err == nil) != (want != "") {
			t.Errorf("%q: %q, %v; muốn %q", in, got, err, want)
		}
	}
}

func TestOfflineAndTimeout(t *testing.T) {
	s := newServer(t)
	b := newBridge(t, s.URL, &secrets{})
	login(t, b, "lan")
	release := make(chan struct{})
	defer close(release)
	s.set(func() { s.handle = func(http.ResponseWriter, *http.Request) { <-release } })
	b.http.Timeout = 50 * time.Millisecond
	if w := send(t, b, "POST", "/v1/orders", "{}"); w.Code != 504 || code(t, w) != CodeOffline {
		t.Errorf("quá giờ: %d %s", w.Code, w.Body)
	}
	if got, _ := s.requests("/v1/orders"); len(got) != 1 {
		t.Errorf("việc ghi được gửi %d lần", len(got))
	}
}

// TestLostAnswerNotResent chặn việc net/http tự gửi lại yêu cầu có Idempotency-Key khi kết nối cũ bị đứt.
func TestLostAnswerNotResent(t *testing.T) {
	for _, body := range []string{`{"a":1}`, ""} {
		s := newServer(t)
		b := newBridge(t, s.URL, &secrets{})
		login(t, b, "lan")
		// Yêu cầu trước để lại một kết nối dùng lại được.
		if w := send(t, b, "GET", "/v1/menu", ""); w.Code != 200 {
			t.Fatal(w.Code)
		}
		s.set(func() {
			s.handle = func(w http.ResponseWriter, _ *http.Request) {
				c, _, err := http.NewResponseController(w).Hijack()
				if err != nil {
					t.Error(err)
					return
				}
				_ = c.Close()
			}
		})
		if w := send(t, b, "POST", "/v1/orders", body, "Idempotency-Key", "k-1"); code(t, w) != CodeOffline {
			t.Errorf("thân %q: %s", body, w.Body)
		}
		if got, _ := s.requests("/v1/orders"); len(got) != 1 {
			t.Errorf("thân %q: việc ghi được gửi %d lần", body, len(got))
		}
	}
}

func TestUnreadableAnswers(t *testing.T) {
	s := newServer(t)
	b := newBridge(t, s.URL, &secrets{})
	login(t, b, "lan")
	for _, tc := range []struct {
		status, want int
		body, code   string
	}{
		{200, 502, "<html>Wi-Fi</html>", "internal"},
		{200, 502, "", "internal"},
		{502, 502, "<html>Bad Gateway</html>", "internal"},
		{404, 502, "nginx", "internal"},
		{504, 504, denied, "forbidden"},
		{409, 409, `{"code":"version_conflict","message":"Đã đổi","request_id":"r","field":"name"}`, "version_conflict"},
		{500, 500, `{"code":"internal","message":"Lỗi","request_id":"r"}`, "internal"},
	} {
		s.set(func() {
			s.handle = func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(tc.status)
				_, _ = io.WriteString(w, tc.body)
			}
		})
		w := send(t, b, "PUT", "/v1/settings", "{}")
		if w.Code != tc.want || code(t, w) != tc.code {
			t.Errorf("%d %q: trang nhận %d %s", tc.status, tc.body, w.Code, w.Body)
		}
		if tc.want == tc.status && w.Body.String() != tc.body && tc.status != 502 {
			t.Errorf("lỗi của server phải đi qua nguyên vẹn: %s", w.Body)
		}
	}
	s.set(func() { s.handle = func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(204) } })
	if w := send(t, b, "POST", "/v1/me/password", "{}"); w.Code != 204 || w.Body.Len() != 0 {
		t.Errorf("204: %d %q", w.Code, w.Body)
	}
}

func TestSessionLifecycle(t *testing.T) {
	s := newServer(t)
	store := &secrets{}
	b := newBridge(t, s.URL, store)
	if v := b.Session.State(); v.Staff != nil || !v.Starting || !v.Online || v.ServerURL != s.URL || v.Version != "0.1.0" {
		t.Fatalf("lúc mở: %+v", v)
	}
	if w := send(t, b, "GET", "/v1/menu", ""); w.Code != 401 || code(t, w) != "unauthenticated" {
		t.Errorf("chưa đăng nhập: %d", w.Code)
	}
	wrong := b.Session.Login(t.Context(), "lan", "sai")
	if wrong.Error == nil || wrong.Error.Code != "invalid_credentials" || wrong.State.Staff != nil {
		t.Fatalf("sai mật khẩu: %+v", wrong)
	}
	first := login(t, b, " lan ")
	if first.Staff.DisplayName != "LAN" || first.Staff.ID != lanID || first.Starting || store.count() != 1 {
		t.Fatalf("đăng nhập: %+v", first)
	}

	s.expireAll()
	if w := send(t, b, "GET", "/v1/menu", ""); w.Code != 401 {
		t.Fatalf("hết phiên: %d", w.Code)
	}
	late := b.Session.State()
	if !late.NeedsLogin || late.Staff == nil || late.Visit != first.Visit || late.Seq <= first.Seq || store.count() != 0 {
		t.Fatalf("hết phiên: %+v, kho có %d", late, store.count())
	}

	again := login(t, b, "lan")
	if again.NeedsLogin || again.Visit != first.Visit {
		t.Errorf("đăng nhập lại vẫn là lượt cũ: %+v", again)
	}
	other := login(t, b, "hoa")
	if other.Visit == first.Visit || other.Staff.ID != hoaID {
		t.Errorf("người khác là lượt mới: %+v", other)
	}
	// Yêu cầu còn sót của Lan không được mang tên Hoa.
	if w := sendAs(t, b, first.Visit, "POST", "/v1/orders", "{}"); w.Code != 409 || code(t, w) != CodeSessionChanged {
		t.Errorf("yêu cầu của lượt cũ: %d %s", w.Code, w.Body)
	}
	if got, _ := s.requests("/v1/orders"); len(got) != 0 {
		t.Error("server nhận yêu cầu của lượt cũ")
	}

	out := b.Session.Logout()
	b.wait.Wait()
	if out.Staff != nil || out.NeedsLogin || out.Visit == other.Visit || store.count() != 0 {
		t.Errorf("đăng xuất: %+v", out)
	}
	if got, _ := s.requests("/v1/auth/logout"); len(got) != 1 {
		t.Errorf("server nhận %d lời đăng xuất", len(got))
	}
}

// TestLateExpiryIgnored: 401 của token cũ đến muộn không được đóng phiên mới.
func TestLateExpiryIgnored(t *testing.T) {
	s := newServer(t)
	b := newBridge(t, s.URL, &secrets{})
	login(t, b, "lan")
	arrived, release := make(chan struct{}), make(chan struct{})
	s.set(func() {
		s.handle = func(w http.ResponseWriter, _ *http.Request) {
			close(arrived)
			<-release
			w.WriteHeader(401)
			_, _ = io.WriteString(w, expired)
		}
	})
	done := make(chan int, 1)
	go func() { done <- send(t, b, "GET", "/v1/menu", "").Code }()
	<-arrived
	login(t, b, "lan")
	close(release)
	if got := <-done; got != 401 {
		t.Errorf("trang nhận %d", got)
	}
	if v := b.Session.State(); v.NeedsLogin {
		t.Error("phiên mới bị đóng")
	}
}

func TestSecretStoreUnavailable(t *testing.T) {
	s := newServer(t)
	b := newBridge(t, s.URL, &secrets{broken: true})
	login(t, b, "lan")
	if w := send(t, b, "GET", "/v1/menu", ""); w.Code != 200 {
		t.Errorf("kho lỗi thì phiên vẫn dùng được: %d", w.Code)
	}
}

func TestRestore(t *testing.T) {
	s := newServer(t)
	store := &secrets{}
	login(t, newBridge(t, s.URL, store), "lan")

	b := newBridge(t, s.URL, store)
	b.check(t.Context())
	if v := b.Session.State(); v.Staff == nil || v.Staff.Username != "lan" || v.Starting {
		t.Errorf("mở lại app: %+v", v)
	}

	typing := newBridge(t, s.URL, store)
	typing.Session.SetTyping(true)
	typing.check(t.Context())
	if v := typing.Session.State(); v.Staff != nil || v.Starting {
		t.Errorf("đang gõ thì không mở phiên cũ: %+v", v)
	}
	typing.Session.SetTyping(false)
	typing.check(t.Context())
	if v := typing.Session.State(); v.Staff == nil {
		t.Error("xóa chữ rồi thì lần kiểm tra sau mở lại phiên")
	}

	s.set(func() { s.min = "9.0.0" })
	old := newBridge(t, s.URL, store)
	old.check(t.Context())
	if v := old.Session.State(); v.Staff != nil || v.RequiredVersion != "9.0.0" {
		t.Errorf("app cũ: %+v", v)
	}
	s.set(func() { s.min = "0.0.1" })

	s.expireAll()
	gone := newBridge(t, s.URL, store)
	gone.check(t.Context())
	if v := gone.Session.State(); v.Staff != nil || v.NeedsLogin || store.count() != 0 {
		t.Errorf("phiên lưu đã hết hạn: %+v, kho có %d", v, store.count())
	}
}

func TestRestoreAfterOffline(t *testing.T) {
	s := newServer(t)
	store := &secrets{}
	login(t, newBridge(t, s.URL, store), "lan")
	b := newBridge(t, s.URL, store)
	real := b.http.Transport
	b.http.Transport = roundTrip(func(*http.Request) (*http.Response, error) { return nil, errors.New("mất mạng") })
	b.check(t.Context())
	if v := b.Session.State(); v.Online || v.Starting || v.Staff != nil {
		t.Fatalf("mất mạng: %+v", v)
	}
	b.http.Transport = real
	b.check(t.Context())
	if v := b.Session.State(); !v.Online || v.Staff == nil {
		t.Errorf("có mạng lại: %+v", v)
	}
}

// TestRestoreOvertaken: người khác đăng nhập, hoặc bắt đầu gõ, khi server đã trả lời mà phiên đã lưu chưa kịp mở.
func TestRestoreOvertaken(t *testing.T) {
	for name, overtake := range map[string]func(b *Bridge){
		"đăng nhập": func(b *Bridge) { login(t, b, "hoa") },
		"đang gõ":   func(b *Bridge) { b.Session.SetTyping(true) },
	} {
		t.Run(name, func(t *testing.T) {
			s := newServer(t)
			store := &secrets{}
			login(t, newBridge(t, s.URL, store), "lan")
			b := newBridge(t, s.URL, store)
			b.http.Transport = roundTrip(func(r *http.Request) (*http.Response, error) {
				resp, err := http.DefaultTransport.RoundTrip(r)
				if r.URL.Path != "/v1/me" || err != nil {
					return resp, err
				}
				content, err := io.ReadAll(resp.Body)
				_ = resp.Body.Close()
				resp.Body = io.NopCloser(&atEOF{Reader: bytes.NewReader(content), do: func() { overtake(b) }})
				return resp, err
			})
			b.check(t.Context())
			if v := b.Session.State(); v.Staff != nil && v.Staff.Username == "lan" {
				t.Errorf("phiên cũ vẫn được mở: %+v", v)
			}
		})
	}
}

// atEOF gọi do một lần khi đã đọc hết.
type atEOF struct {
	io.Reader
	once sync.Once
	do   func()
}

func (r *atEOF) Read(p []byte) (int, error) {
	n, err := r.Reader.Read(p)
	if err != nil {
		r.once.Do(r.do)
	}
	return n, err
}

type roundTrip func(*http.Request) (*http.Response, error)

func (f roundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestRefreshPermissions(t *testing.T) {
	s := newServer(t)
	b := newBridge(t, s.URL, &secrets{})
	before := login(t, b, "lan")
	s.set(func() { s.perms = `"menu.read","menu.manage"` })
	after := b.Session.Refresh(t.Context())
	if len(after.Staff.Permissions) != 2 || after.Visit != before.Visit {
		t.Errorf("quyền mới: %+v", after.Staff)
	}
	s.expireAll()
	if v := b.Session.Refresh(t.Context()); !v.NeedsLogin {
		t.Errorf("hết phiên lúc đọc quyền: %+v", v)
	}
}

func TestLateRefreshIgnored(t *testing.T) {
	for name, tc := range map[string]struct {
		meanwhile  func(s *server, b *Bridge)
		user, perm string
	}{
		"người khác đăng nhập": {func(_ *server, b *Bridge) { login(t, b, "hoa") }, "hoa", "menu.read"},
		"đăng nhập lại với quyền mới": {func(s *server, b *Bridge) {
			s.set(func() { s.perms = `"staff.manage"` })
			login(t, b, "lan")
		}, "lan", "staff.manage"},
	} {
		t.Run(name, func(t *testing.T) {
			s := newServer(t)
			b := newBridge(t, s.URL, &secrets{})
			login(t, b, "lan")
			b.http.Transport = roundTrip(func(r *http.Request) (*http.Response, error) {
				resp, err := http.DefaultTransport.RoundTrip(r)
				if r.URL.Path != "/v1/me" || err != nil {
					return resp, err
				}
				content, err := io.ReadAll(resp.Body)
				_ = resp.Body.Close()
				resp.Body = io.NopCloser(&atEOF{Reader: bytes.NewReader(content), do: func() { tc.meanwhile(s, b) }})
				return resp, err
			})
			b.Session.Refresh(t.Context())
			if v := b.Session.State(); v.Staff.Username != tc.user || v.Staff.Permissions[0] != tc.perm {
				t.Errorf("câu trả lời cũ đè lên: %+v", v.Staff)
			}
		})
	}
	t.Run("server trả người khác", func(t *testing.T) {
		s := newServer(t)
		b := newBridge(t, s.URL, &secrets{})
		login(t, b, "lan")
		s.set(func() {
			for token := range s.valid {
				s.valid[token] = "hoa"
			}
		})
		if v := b.Session.Refresh(t.Context()); v.Staff.Username != "lan" {
			t.Errorf("đổi người mà không đăng nhập: %+v", v.Staff)
		}
	})
}

func TestLogoutBeforeSecretStore(t *testing.T) {
	s := newServer(t)
	store := &secrets{}
	b := newBridge(t, s.URL, store)
	login(t, b, "lan")
	store.deleting = make(chan struct{})
	done := make(chan struct{})
	go func() { b.Session.Logout(); close(done) }()
	<-store.deleting
	// Kho đang treo.
	told := func() bool { r, _ := s.requests("/v1/auth/logout"); return len(r) == 1 }
	for end := time.Now().Add(2 * time.Second); !told() && time.Now().Before(end); time.Sleep(5 * time.Millisecond) {
	}
	if !told() {
		t.Error("server chưa biết đã đăng xuất khi kho bí mật treo")
	}
	<-store.deleting
	<-done
}

func TestSetServer(t *testing.T) {
	first, second := newServer(t), newServer(t)
	store := &secrets{}
	dir := t.TempDir()
	open := func() *Bridge {
		b, err := New(Options{DefaultURL: first.URL, Dir: dir, Secrets: store, Version: "0.1.0"})
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	b := open()
	before := login(t, b, "lan")
	if bad := b.Session.SetServer("http://pos.example"); bad.Error == nil || bad.State.ServerURL != first.URL {
		t.Fatalf("địa chỉ sai: %+v", bad)
	}
	if same := b.Session.SetServer(first.URL + "/"); same.Error != nil || same.State.Staff == nil {
		t.Fatalf("địa chỉ cũ: %+v", same)
	}
	got := b.Session.SetServer(second.URL)
	if got.Error != nil || got.State.ServerURL != second.URL || got.State.Staff != nil || got.State.Visit == before.Visit {
		t.Fatalf("đổi máy chủ: %+v", got)
	}
	if store.count() != 0 {
		t.Error("token của máy chủ cũ còn trong kho")
	}
	if w := send(t, b, "GET", "/v1/menu", ""); w.Code != 401 || len(second.seen) != 0 {
		t.Errorf("token cũ đến máy chủ mới: %d, %d yêu cầu", w.Code, len(second.seen))
	}
	if v := open().Session.State(); v.ServerURL != second.URL {
		t.Errorf("mở lại app: %s", v.ServerURL)
	}
	if err := os.WriteFile(filepath.Join(dir, "config.json"), []byte("{hỏng"), 0o600); err != nil {
		t.Fatal(err)
	}
	if v := open().Session.State(); v.ServerURL != first.URL {
		t.Errorf("cài đặt hỏng: %s", v.ServerURL)
	}
}

// TestLoginToOldServerIgnored: câu trả lời đăng nhập của máy chủ cũ đến sau khi đã đổi máy chủ.
func TestLoginToOldServerIgnored(t *testing.T) {
	first, second := newServer(t), newServer(t)
	store := &secrets{}
	b := newBridge(t, first.URL, store)
	b.http.Transport = roundTrip(func(r *http.Request) (*http.Response, error) {
		resp, err := http.DefaultTransport.RoundTrip(r)
		if r.URL.Path == "/v1/auth/login" {
			if got := b.Session.SetServer(second.URL); got.Error != nil {
				t.Error(got.Error)
			}
		}
		return resp, err
	})
	if got := b.Session.Login(t.Context(), "lan", "dung"); got.Error == nil || got.State.Staff != nil || store.count() != 0 {
		t.Errorf("phiên của máy chủ cũ được mở: %+v", got)
	}
}

func TestClosing(t *testing.T) {
	asked := 0
	b, err := New(Options{DefaultURL: "http://localhost", Dir: t.TempDir(), Secrets: &secrets{}, OnClosing: func() { asked++ }})
	if err != nil {
		t.Fatal(err)
	}
	closed, prevented := 0, 0
	var press func()
	press = func() {
		kept := false
		b.Closing(func() { kept = true; prevented++ }, func() { press() })
		if !kept {
			closed++
		}
	}
	press()
	if closed != 1 || asked != 0 {
		t.Fatalf("không có gì chưa lưu: đóng %d, hỏi %d", closed, asked)
	}
	b.Window.SetUnsaved(true)
	press()
	press()
	if closed != 1 || asked != 2 || prevented != 2 {
		t.Fatalf("có nội dung chưa lưu: đóng %d, hỏi %d", closed, asked)
	}
	b.Window.Leave()
	if closed != 2 {
		t.Error("đồng ý bỏ thì cửa sổ phải đóng")
	}
	press()
	if closed != 2 {
		t.Error("lần đóng sau phải hỏi lại")
	}
	b.PageGone()
	press()
	if closed != 3 {
		t.Error("trang đã hỏng thì không giữ cửa sổ")
	}
}

func TestFiles(t *testing.T) {
	dir := t.TempDir()
	b, err := New(Options{DefaultURL: "http://localhost", Dir: dir, Secrets: &secrets{}})
	if err != nil {
		t.Fatal(err)
	}
	if v, err := b.Files.Load("cart"); v != nil || err != nil {
		t.Errorf("chưa có file: %v, %v", v, err)
	}
	for _, text := range []string{`{"a":"món"}`, `[]`} {
		if err := b.Files.Save("cart-1.a_b", text); err != nil {
			t.Fatal(err)
		}
		if v, err := b.Files.Load("cart-1.a_b"); err != nil || v == nil || *v != text {
			t.Errorf("đọc lại: %v, %v", v, err)
		}
	}
	entries, err := os.ReadDir(filepath.Join(dir, "files"))
	if err != nil || len(entries) != 1 {
		t.Fatalf("còn file tạm: %v, %v", entries, err)
	}
	info, err := entries[0].Info()
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 && os.PathSeparator == '/' {
		t.Errorf("quyền của file là %v", info.Mode())
	}
	for _, name := range []string{
		"", ".", "..", "../config", "a/b", `a\b`, "/etc/passwd", "C:x", ".an", "a.", "a ", "Cart", "món", "con", "nul.x", "com1", strings.Repeat("a", 101), "a\x00",
	} {
		if err := b.Files.Save(name, "{}"); err == nil {
			t.Errorf("Save nhận tên %q", name)
		}
		if _, err := b.Files.Load(name); err == nil {
			t.Errorf("Load nhận tên %q", name)
		}
	}
	if err := b.Files.Save("cart", "{hỏng"); err == nil {
		t.Error("nhận nội dung không phải JSON")
	}
	if err := b.Files.Save("cart", `"`+strings.Repeat("a", maxFileSize)+`"`); err == nil {
		t.Error("nhận file quá lớn")
	}
	// File hỏng vẫn đọc được, để màn hình giữ lại bản hỏng.
	if err := os.WriteFile(filepath.Join(dir, "files", "cart.json"), []byte("{hỏng"), 0o600); err != nil {
		t.Fatal(err)
	}
	if v, err := b.Files.Load("cart"); err != nil || *v != "{hỏng" {
		t.Errorf("file hỏng: %v, %v", v, err)
	}
}

func TestFilesReportFailure(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "files"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	b, err := New(Options{DefaultURL: "http://localhost", Dir: dir, Secrets: &secrets{}})
	if err != nil {
		t.Fatal(err)
	}
	if err := b.Files.Save("cart", "{}"); err == nil || strings.Contains(err.Error(), dir) {
		t.Errorf("lỗi phải có và không lộ đường dẫn: %v", err)
	}
}

func TestStartChecksAgain(t *testing.T) {
	s := newServer(t)
	states := make(chan State, 16)
	b, err := New(Options{DefaultURL: s.URL, Dir: t.TempDir(), Secrets: &secrets{}, Version: "0.1.0", OnState: func(v State) { states <- v }})
	if err != nil {
		t.Fatal(err)
	}
	b.every = 10 * time.Millisecond
	b.Start(t.Context())
	wait := func(what string, ok func(State) bool) {
		t.Helper()
		for {
			select {
			case v := <-states:
				if ok(v) {
					return
				}
			case <-time.After(5 * time.Second):
				t.Fatalf("không thấy: %s", what)
			}
		}
	}
	wait("hết lúc mở", func(v State) bool { return !v.Starting && v.Online })
	s.CloseClientConnections()
	s.Close()
	wait("mất kết nối", func(v State) bool { return !v.Online })
}

func TestCheckReportsOnlyChanges(t *testing.T) {
	s := newServer(t)
	reported := 0
	b, err := New(Options{DefaultURL: s.URL, Dir: t.TempDir(), Secrets: &secrets{}, Version: "0.1.0", OnState: func(State) { reported++ }})
	if err != nil {
		t.Fatal(err)
	}
	for _, step := range []struct {
		name string
		do   func()
		want int
	}{
		{"xong lúc mở", func() {}, 1},
		{"không có gì đổi", func() {}, 0},
		{"cần bản mới", func() { s.set(func() { s.min = "0.2.0" }) }, 1},
		{"vẫn cần bản mới", func() {}, 0},
		{"mất kết nối", s.Close, 1},
		{"vẫn mất kết nối", func() {}, 0},
	} {
		step.do()
		reported = 0
		b.check(t.Context())
		if reported != step.want {
			t.Errorf("%s: báo %d lần, cần %d", step.name, reported, step.want)
		}
	}
}

func TestSetServerStopsOldCheck(t *testing.T) {
	arrived := make(chan struct{}, 1)
	hung := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		arrived <- struct{}{}
		<-r.Context().Done()
	}))
	defer hung.Close()
	s := newServer(t)
	states := make(chan State, 16)
	b, err := New(Options{DefaultURL: hung.URL, Dir: t.TempDir(), Secrets: &secrets{}, Version: "0.1.0", OnState: func(v State) { states <- v }})
	if err != nil {
		t.Fatal(err)
	}
	b.Start(t.Context())
	<-arrived
	if r := b.Session.SetServer(s.URL); r.Error != nil {
		t.Fatal(r.Error)
	}
	late := time.After(3 * time.Second)
	for {
		select {
		case v := <-states:
			if v.ServerURL != b.current().ServerURL || !v.Online {
				t.Fatalf("lần kiểm tra máy chủ cũ còn được báo: %+v", v)
			}
			if !v.Starting {
				return
			}
		case <-late:
			t.Fatal("máy chủ mới phải chờ lần kiểm tra máy chủ cũ")
		}
	}
}
