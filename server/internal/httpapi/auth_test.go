package httpapi_test

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/crypto/argon2"
	"golang.org/x/text/unicode/norm"

	"github.com/lehieu2003/coffee-pos/server/internal/apierr"
	"github.com/lehieu2003/coffee-pos/server/internal/auth/authtest"
	"github.com/lehieu2003/coffee-pos/server/internal/config"
	"github.com/lehieu2003/coffee-pos/server/internal/dbtest"
	"github.com/lehieu2003/coffee-pos/server/internal/httpapi"
)

const (
	password    = "đúng-mật-khẩu" //nolint:gosec // mật khẩu giả cho test
	newPassword = "mật-khẩu-mới"  //nolint:gosec // mật khẩu giả cho test
	wrong       = "sai-mật-khẩu"
	proxyAddr   = "10.0.0.2:40000"
)

// logs giữ log của server; server ghi từ nhiều goroutine.
type logs struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (l *logs) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.buf.Write(p)
}

func (l *logs) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.buf.String()
}

type server struct {
	http.Handler
	pool *pgxpool.Pool
	logs *logs
}

func newServer(t *testing.T) server {
	t.Helper()
	pool, out := dbtest.New(t), &logs{}
	cfg := config.Config{
		MinDesktopVersion: "1.2.3",
		TransferMode:      config.TransferOff,
		TrustedProxies:    []netip.Prefix{netip.MustParsePrefix("10.0.0.0/8")},
	}
	logger := slog.New(slog.NewJSONHandler(out, &slog.HandlerOptions{Level: slog.LevelDebug}))
	return server{httpapi.NewWithHasher(pool, cfg, logger, authtest.NewHasher()), pool, out}
}

func (s server) exec(t *testing.T, sql string, args ...any) {
	t.Helper()
	if _, err := s.pool.Exec(t.Context(), sql, args...); err != nil {
		t.Fatal(err)
	}
}

func (s server) queryInt(t *testing.T, sql string, args ...any) int {
	t.Helper()
	var n int
	if err := s.pool.QueryRow(t.Context(), sql, args...).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// addUser thêm nhân viên có mật khẩu là password. Tham số băm nhỏ để test nhanh.
func (s server) addUser(t *testing.T, username string, roles ...string) uuid.UUID {
	t.Helper()
	salt := []byte("0123456789abcdef")
	key := argon2.IDKey([]byte(password), salt, 1, 64, 1, 32)
	hash := fmt.Sprintf("$argon2id$v=19$m=64,t=1,p=1$%s$%s",
		base64.RawStdEncoding.EncodeToString(salt), base64.RawStdEncoding.EncodeToString(key))
	var id uuid.UUID
	err := s.pool.QueryRow(t.Context(),
		"INSERT INTO users (username, display_name, password_hash) VALUES ($1, $1, $2) RETURNING id",
		username, hash).Scan(&id)
	if err != nil {
		t.Fatal(err)
	}
	for _, role := range roles {
		s.exec(t, "INSERT INTO user_roles (user_id, role) VALUES ($1, $2)", id, role)
	}
	return id
}

// session tạo phiên mà không cần đăng nhập.
func (s server) session(t *testing.T, id uuid.UUID) string {
	t.Helper()
	token := rand.Text()
	s.exec(t, "INSERT INTO sessions (user_id, token_hash, expires_at) VALUES ($1, sha256($2::bytea), now() + interval '1 hour')",
		id, []byte(token))
	return token
}

type request struct {
	method, path, token string
	body                string // JSON
	contentType         string // mặc định là application/json khi có body
	remote, forwarded   string
	idempotencyKey      string
}

type response struct {
	*http.Response
	body []byte
}

func (s server) do(t *testing.T, in request) response {
	t.Helper()
	var body io.Reader
	if in.body != "" {
		body = strings.NewReader(in.body)
	}
	r := httptest.NewRequestWithContext(t.Context(), in.method, in.path, body)
	if in.body != "" && in.contentType == "" {
		in.contentType = "application/json"
	}
	if in.contentType != "" {
		r.Header.Set("Content-Type", in.contentType)
	}
	if in.token != "" {
		r.Header.Set("Authorization", "Bearer "+in.token)
	}
	if in.idempotencyKey != "" {
		r.Header.Set("Idempotency-Key", in.idempotencyKey)
	}
	if in.remote != "" {
		r.RemoteAddr = in.remote
	}
	if in.forwarded != "" {
		r.Header.Set("X-Forwarded-For", in.forwarded)
	}
	w := httptest.NewRecorder()
	s.ServeHTTP(w, r)
	res := w.Result()
	defer func() { _ = res.Body.Close() }()
	data, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatal(err)
	}
	return response{res, data}
}

func (r response) want(t *testing.T, status int) response {
	t.Helper()
	if r.StatusCode != status {
		t.Errorf("trạng thái = %d, cần %d: %s", r.StatusCode, status, r.body)
	}
	return r
}

func (r response) error(t *testing.T) httpapi.Error {
	t.Helper()
	var e httpapi.Error
	if err := json.Unmarshal(r.body, &e); err != nil {
		t.Fatalf("phản hồi %d không phải JSON Error: %q", r.StatusCode, r.body)
	}
	return e
}

func (r response) wantError(t *testing.T, status int, code, field string) {
	t.Helper()
	r.want(t, status)
	e := r.error(t)
	got := ""
	if e.Field != nil {
		got = *e.Field
	}
	if string(e.Code) != code || got != field {
		t.Errorf("lỗi = %s field=%q, cần %s field=%q", e.Code, got, code, field)
	}
	if !e.Code.Valid() || e.Message == "" || e.RequestId == "" || e.RequestId != r.Header.Get("X-Request-ID") {
		t.Errorf("lỗi thiếu thông tin: %s", r.body)
	}
	if ct := r.Header.Get("Content-Type"); ct != "application/json" {
		t.Errorf("Content-Type = %q", ct)
	}
}

func toJSON(t *testing.T, v any) string {
	t.Helper()
	data, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func loginBody(t *testing.T, username, password string) string {
	t.Helper()
	return toJSON(t, map[string]string{"username": username, "password": password})
}

func (s server) login(t *testing.T, username, password string) response {
	t.Helper()
	return s.do(t, request{method: "POST", path: "/v1/auth/login", body: loginBody(t, username, password)})
}

func (s server) token(t *testing.T, username string) string {
	t.Helper()
	var result httpapi.LoginResult
	if err := json.Unmarshal(s.login(t, username, password).want(t, http.StatusOK).body, &result); err != nil {
		t.Fatal(err)
	}
	return result.Token
}

func (s server) me(t *testing.T, token string) response {
	t.Helper()
	return s.do(t, request{method: "GET", path: "/v1/me", token: token})
}

func (s server) changePassword(t *testing.T, token, current string) response {
	t.Helper()
	return s.do(t, request{method: "POST", path: "/v1/me/password", token: token, body: toJSON(t,
		map[string]string{"current_password": current, "new_password": newPassword})})
}

func TestLoginSuccess(t *testing.T) {
	t.Parallel()
	s := newServer(t)
	id := s.addUser(t, "lan", "barista")

	res := s.login(t, "  LAN ", password).want(t, http.StatusOK)
	var login httpapi.LoginResult
	if err := json.Unmarshal(res.body, &login); err != nil {
		t.Fatal(err)
	}
	if raw, err := base64.RawURLEncoding.DecodeString(login.Token); err != nil || len(raw) != 32 {
		t.Errorf("token phải là 32 byte ngẫu nhiên: %d byte, %v", len(raw), err)
	}

	var staff httpapi.Staff
	if err := json.Unmarshal(s.me(t, login.Token).want(t, http.StatusOK).body, &staff); err != nil {
		t.Fatal(err)
	}
	for name, got := range map[string]httpapi.Staff{"login": login.Staff, "getMe": staff} {
		if got.Id != id || got.Username != "lan" || !got.Active ||
			!slices.Equal(got.Roles, []httpapi.Role{httpapi.RoleBarista}) ||
			!slices.Equal(got.Permissions, []httpapi.Permission{httpapi.PermissionMenuAvailability, httpapi.PermissionMenuRead}) {
			t.Errorf("%s: %+v", name, got)
		}
	}
	if n := s.queryInt(t, "SELECT count(*) FROM sessions WHERE position($1::bytea IN convert_to(sessions::text, 'UTF8')) > 0 OR token_hash = $1",
		[]byte(login.Token)); n != 0 {
		t.Error("database có token gốc")
	}
}

func TestStaffWithoutRoles(t *testing.T) {
	t.Parallel()
	s := newServer(t)
	res := s.me(t, s.session(t, s.addUser(t, "lan"))).want(t, http.StatusOK)
	if !bytes.Contains(res.body, []byte(`"roles":[]`)) || !bytes.Contains(res.body, []byte(`"permissions":[]`)) {
		t.Errorf("danh sách rỗng phải là []: %s", res.body)
	}
}

func TestLoginSameErrorForUnknownUser(t *testing.T) {
	t.Parallel()
	s := newServer(t)
	s.addUser(t, "lan")
	s.addUser(t, "khoa")
	s.exec(t, "UPDATE users SET active = false WHERE username = 'khoa'")

	messages := map[string]bool{}
	for _, in := range [][2]string{{"lan", wrong}, {"khong-co", wrong}, {"tên có dấu", wrong}, {"khoa", password}} {
		res := s.login(t, in[0], in[1])
		res.wantError(t, http.StatusUnauthorized, "invalid_credentials", "")
		messages[res.error(t).Message] = true
	}
	if len(messages) != 1 {
		t.Errorf("thông báo khác nhau: %v", messages)
	}
}

func TestLoginThrottled(t *testing.T) {
	t.Parallel()
	s := newServer(t)
	s.addUser(t, "lan")

	for range 5 {
		s.login(t, "lan", wrong).wantError(t, http.StatusUnauthorized, "invalid_credentials", "")
	}
	s.login(t, "LAN", wrong).wantError(t, http.StatusTooManyRequests, "too_many_attempts", "")
	s.do(t, request{
		method: "POST", path: "/v1/auth/login", body: loginBody(t, "lan", password), remote: "192.0.2.99:1000",
	}).want(t, http.StatusOK)
}

func TestSpoofedForwardedForIgnored(t *testing.T) {
	t.Parallel()
	s := newServer(t)
	s.addUser(t, "lan")
	attempt := func(remote, forwarded string) response {
		return s.do(t, request{
			method: "POST", path: "/v1/auth/login", body: loginBody(t, "lan", wrong), remote: remote, forwarded: forwarded,
		})
	}

	// Kết nối thẳng: header bị bỏ qua.
	for i := range 5 {
		attempt("192.0.2.1:1000", fmt.Sprintf("198.51.100.%d", i+1)).want(t, http.StatusUnauthorized)
	}
	attempt("192.0.2.1:1000", "198.51.100.9").want(t, http.StatusTooManyRequests)

	// Qua proxy: phần client tự thêm nằm bên trái, địa chỉ proxy thấy nằm bên phải.
	for i := range 5 {
		attempt(proxyAddr, fmt.Sprintf("198.51.100.%d, 203.0.113.7, 10.0.0.3", i+1)).want(t, http.StatusUnauthorized)
	}
	attempt(proxyAddr, "198.51.100.9, 203.0.113.7").want(t, http.StatusTooManyRequests)
	attempt(proxyAddr, "203.0.113.8").want(t, http.StatusUnauthorized)
	if n := s.queryInt(t, "SELECT count(*) FROM login_attempts WHERE ip = '203.0.113.7'"); n != 5 {
		t.Errorf("ghi %d lần sai cho IP thật, cần 5", n)
	}
}

func TestLoginIPNormalized(t *testing.T) {
	t.Parallel()
	s := newServer(t)
	s.addUser(t, "lan")
	attempt := func(remote, forwarded string) response {
		return s.do(t, request{
			method: "POST", path: "/v1/auth/login", body: loginBody(t, "lan", wrong), remote: remote, forwarded: forwarded,
		})
	}

	for i := range 6 {
		want := http.StatusUnauthorized
		if i == 5 {
			want = http.StatusTooManyRequests
		}
		same := []struct{ remote, forwarded string }{
			{"192.0.2.1:1000", ""},
			{"[::ffff:192.0.2.1]:1000", ""},
			{proxyAddr, "::ffff:192.0.2.1"},
			{"[::ffff:10.0.0.2]:40000", "192.0.2.1"},
		}[i%4]
		attempt(same.remote, same.forwarded).want(t, want)

		zone := []string{"[fe80::1%eth0]:1000", "[fe80::2%eth1]:1000"}[i%2]
		attempt(zone, "").want(t, want)
	}
	// IPv6 được đếm theo /64.
	for _, addr := range []string{"192.0.2.1", "fe80::"} {
		if n := s.queryInt(t, "SELECT count(*) FROM login_attempts WHERE ip = $1", netip.MustParseAddr(addr)); n != 5 {
			t.Errorf("%s: ghi %d lần sai, cần 5", addr, n)
		}
	}
}

func TestInactiveStaffRejectedImmediately(t *testing.T) {
	t.Parallel()
	s := newServer(t)
	s.addUser(t, "lan", "manager")
	token := s.token(t, "lan")
	s.me(t, token).want(t, http.StatusOK)

	s.exec(t, "UPDATE users SET active = false")
	s.me(t, token).wantError(t, http.StatusUnauthorized, "unauthenticated", "")
}

func TestRolesReadOnEveryRequest(t *testing.T) {
	t.Parallel()
	s := newServer(t)
	token := s.session(t, s.addUser(t, "lan", "manager"))
	list := request{method: "GET", path: "/v1/staff", token: token}
	if code := s.do(t, list).StatusCode; code == http.StatusForbidden {
		t.Fatal("quản lý bị từ chối")
	}
	s.exec(t, "UPDATE user_roles SET role = 'cashier'")
	s.do(t, list).wantError(t, http.StatusForbidden, "forbidden", "")
}

func TestExpiredSession(t *testing.T) {
	t.Parallel()
	s := newServer(t)
	s.addUser(t, "lan")
	token := s.token(t, "lan")
	s.exec(t, "UPDATE sessions SET expires_at = now()")
	s.me(t, token).wantError(t, http.StatusUnauthorized, "unauthenticated", "")
}

func TestLogoutRevokesToken(t *testing.T) {
	t.Parallel()
	s := newServer(t)
	s.addUser(t, "lan")
	token, other := s.token(t, "lan"), s.token(t, "lan")

	s.do(t, request{method: "POST", path: "/v1/auth/logout", token: token}).want(t, http.StatusNoContent)
	s.me(t, token).wantError(t, http.StatusUnauthorized, "unauthenticated", "")
	s.me(t, other).want(t, http.StatusOK)
}

func TestChangePasswordRevokesOtherSessions(t *testing.T) {
	t.Parallel()
	s := newServer(t)
	id := s.addUser(t, "lan")
	current, other := s.token(t, "lan"), s.token(t, "lan")

	s.changePassword(t, current, wrong).wantError(t, http.StatusBadRequest, "invalid_credentials", "current_password")
	s.me(t, other).want(t, http.StatusOK)

	s.changePassword(t, current, password).want(t, http.StatusNoContent)
	s.me(t, current).want(t, http.StatusOK)
	s.me(t, other).wantError(t, http.StatusUnauthorized, "unauthenticated", "")
	s.login(t, "lan", password).want(t, http.StatusUnauthorized)
	s.login(t, "lan", newPassword).want(t, http.StatusOK)
	if n := s.queryInt(t, "SELECT count(*) FROM audit_logs WHERE action = 'staff.change_password' AND actor_id = $1 AND entity_id = $1 AND request_id <> ''", id); n != 1 {
		t.Errorf("có %d dòng nhật ký, cần 1", n)
	}
}

func TestChangePasswordThrottled(t *testing.T) {
	t.Parallel()
	s := newServer(t)
	token := s.session(t, s.addUser(t, "lan"))
	for range 5 {
		s.changePassword(t, token, wrong).wantError(t, http.StatusBadRequest, "invalid_credentials", "current_password")
	}
	s.changePassword(t, token, wrong).wantError(t, http.StatusTooManyRequests, "too_many_attempts", "")
}

// Bảng quyền trong kế hoạch bước 1, Task 2 và bước 2, Task 1 và 15.
var permissions = map[string]string{ //nolint:gosec // đường dẫn API, không phải bí mật
	"GET /v1/meta":                          "công khai",
	"POST /v1/auth/login":                   "công khai",
	"POST /v1/auth/logout":                  "đăng nhập",
	"GET /v1/me":                            "đăng nhập",
	"POST /v1/me/password":                  "đăng nhập",
	"GET /v1/staff":                         "manager",
	"POST /v1/staff":                        "manager",
	"PATCH /v1/staff/{id}":                  "manager",
	"POST /v1/staff/{id}/password":          "manager",
	"GET /v1/menu":                          "cashier barista server manager",
	"POST /v1/categories":                   "manager",
	"PUT /v1/categories/{id}":               "manager",
	"POST /v1/products":                     "manager",
	"PUT /v1/products/{id}":                 "manager",
	"PUT /v1/products/{id}/image":           "manager",
	"DELETE /v1/products/{id}/image":        "manager",
	"GET /v1/product-images/{id}":           "cashier barista server manager",
	"POST /v1/modifier-groups":              "manager",
	"PUT /v1/modifier-groups/{id}":          "manager",
	"PATCH /v1/products/{id}/availability":  "barista manager",
	"PATCH /v1/modifiers/{id}/availability": "barista manager",
	"POST /v1/orders/quote":                 "cashier manager",
	"POST /v1/orders":                       "cashier manager",
	"POST /v1/orders/{id}/payment":          "cashier manager",
	"POST /v1/orders/{id}/cancel":           "cashier manager",
	"GET /v1/orders":                        "cashier manager",
	"GET /v1/orders/{id}":                   "cashier manager",
	"GET /v1/settings":                      "cashier manager",
	"PUT /v1/settings":                      "manager",
	"GET /v1/shifts/current":                "cashier manager",
	"POST /v1/shifts":                       "cashier manager",
	"POST /v1/shifts/{id}/movements":        "cashier manager",
	"POST /v1/shifts/{id}/counts":           "cashier manager",
	"POST /v1/shifts/{id}/close":            "cashier manager",
	"GET /v1/shifts":                        "manager",
	"GET /v1/events":                        "đăng nhập",
}

func TestEveryOperationEnforcesPermission(t *testing.T) {
	t.Parallel()
	s := newServer(t)
	spec, err := httpapi.GetSpec()
	if err != nil {
		t.Fatal(err)
	}
	users := map[string]uuid.UUID{"không vai trò": s.addUser(t, "khong-vai-tro")}
	for _, role := range []string{"cashier", "barista", "server", "manager"} {
		users[role] = s.addUser(t, role, role)
	}

	seen := 0
	for path, item := range spec.Paths.Map() {
		for method := range item.Operations() {
			route := method + " " + path
			seen++
			allowed, ok := permissions[route]
			if !ok {
				t.Errorf("%s chưa có trong bảng quyền", route)
				continue
			}
			// ID sai dạng và không có body: quyền phải được kiểm tra trước nội dung.
			in := request{method: method, path: strings.ReplaceAll(path, "{id}", "sai")}
			if allowed == "công khai" {
				if res := s.do(t, in); res.StatusCode == http.StatusUnauthorized || res.StatusCode == http.StatusForbidden {
					t.Errorf("%s: %d", route, res.StatusCode)
				}
				continue
			}
			s.do(t, in).wantError(t, http.StatusUnauthorized, "unauthenticated", "")
			for role, id := range users {
				in.token = s.session(t, id)
				res := s.do(t, in)
				if allowed == "đăng nhập" || slices.Contains(strings.Fields(allowed), role) {
					if res.StatusCode == http.StatusUnauthorized || res.StatusCode == http.StatusForbidden || res.StatusCode == http.StatusInternalServerError {
						t.Errorf("%s với %s: %d", route, role, res.StatusCode)
					}
				} else {
					res.wantError(t, http.StatusForbidden, "forbidden", "")
				}
			}
		}
	}
	if seen != len(permissions) {
		t.Errorf("hợp đồng có %d operation, bảng quyền có %d", seen, len(permissions))
	}
}

func TestErrorCodesMatchContract(t *testing.T) {
	t.Parallel()
	spec, err := httpapi.GetSpec()
	if err != nil {
		t.Fatal(err)
	}
	var want []string
	for _, code := range spec.Components.Schemas["ErrorCode"].Value.Enum {
		want = append(want, code.(string))
	}
	got := apierr.Codes()
	slices.Sort(got)
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Errorf("mã lỗi = %v, hợp đồng có %v", got, want)
	}
}

func TestValidationUsesContract(t *testing.T) {
	t.Parallel()
	s := newServer(t)
	token := s.session(t, s.addUser(t, "quanly", "manager"))
	id := uuid.NewString()
	product := func(change func(p, variant map[string]any)) string {
		variant := map[string]any{"name": "M", "price": 35000, "position": 0, "active": true}
		p := map[string]any{
			"category_id": id, "name": "Bạc xỉu", "description": "", "position": 0, "active": true, "version": 1,
			"variants": []any{variant}, "modifier_group_ids": []any{},
		}
		change(p, variant)
		return toJSON(t, p)
	}
	put := func(body string) request {
		return request{method: "PUT", path: "/v1/products/" + id, body: body}
	}
	staff := func(username, name, password string) request {
		return request{method: "POST", path: "/v1/staff", body: toJSON(t, map[string]any{
			"username": username, "display_name": name, "password": password, "roles": []string{"cashier"},
		})}
	}
	patch := func(body string) request { return request{method: "PATCH", path: "/v1/staff/" + id, body: body} }

	tests := map[string]struct {
		in    request
		field string
	}{
		"thiếu giá":             {put(product(func(_, v map[string]any) { delete(v, "price") })), "variants[0].price"},
		"giá lẻ":                {put(product(func(_, v map[string]any) { v["price"] = 35.5 })), "variants[0].price"},
		"giá âm":                {put(product(func(_, v map[string]any) { v["price"] = -1 })), "variants[0].price"},
		"giá là chữ":            {put(product(func(_, v map[string]any) { v["price"] = "35000" })), "variants[0].price"},
		"giá null":              {put(product(func(_, v map[string]any) { v["price"] = nil })), "variants[0].price"},
		"giá quá lớn":           {put(product(func(_, v map[string]any) { v["price"] = json.Number("1e400") })), "variants[0].price"},
		"version tràn int64":    {put(product(func(p, _ map[string]any) { p["version"] = json.Number("9223372036854775808") })), "version"},
		"UUID trong body sai":   {put(product(func(p, _ map[string]any) { p["category_id"] = "sai" })), "category_id"},
		"UUID trong mảng sai":   {put(product(func(p, _ map[string]any) { p["modifier_group_ids"] = []any{id, "sai"} })), "modifier_group_ids[1]"},
		"UUID size sai":         {put(product(func(_, v map[string]any) { v["id"] = "sai" })), "variants[0].id"},
		"tên size trắng":        {put(product(func(_, v map[string]any) { v["name"] = " \u00a0\t" })), "variants[0].name"},
		"tên khác hoa thường":   {put(product(func(_, v map[string]any) { delete(v, "name"); v["Name"] = "M" })), "variants[0].name"},
		"NUL trong mô tả":       {put(product(func(p, _ map[string]any) { p["description"] = "a\x00b" })), "description"},
		"xuống dòng trong tên":  {patch(`{"display_name":"Chị\nLan"}`), "display_name"},
		"tab trong tên":         {patch(`{"display_name":"Chị\tLan"}`), "display_name"},
		"ký tự điều khiển":      {patch(`{"display_name":"Lan\u0085x"}`), "display_name"},
		"ngắt dòng Unicode":     {patch(`{"display_name":"Lan\u2028x"}`), "display_name"},
		"đổi hướng chữ":         {patch(`{"display_name":"\u202enaL"}`), "display_name"},
		"cô lập hướng chữ":      {patch(`{"display_name":"Lan\u2066x"}`), "display_name"},
		"chỉ có khoảng rỗng":    {patch(`{"display_name":" \u200b\u2060\ufeff "}`), "display_name"},
		"chỉ có ký tự nối":      {patch(`{"display_name":"\u200d\ufe0f"}`), "display_name"},
		"chỉ có ký tự đệm":      {patch(`{"display_name":"\u3164"}`), "display_name"},
		"tên dài 101 chữ":       {patch(`{"display_name":"` + strings.Repeat("ă", 101) + `"}`), "display_name"},
		"tên món đổi hướng":     {put(product(func(p, _ map[string]any) { p["name"] = "a\u202eb" })), "name"},
		"tên size xuống dòng":   {put(product(func(_, v map[string]any) { v["name"] = "M\nL" })), "variants[0].name"},
		"không có size":         {put(product(func(p, _ map[string]any) { p["variants"] = []any{} })), "variants"},
		"UUID đường dẫn sai":    {request{method: "PUT", path: "/v1/products/sai", body: product(func(_, _ map[string]any) {})}, "id"},
		"tham số query sai":     {request{method: "GET", path: "/v1/menu?include_inactive=co"}, "include_inactive"},
		"tên trắng":             {staff("lan", "   ", password), "display_name"},
		"tên đăng nhập trắng":   {staff("  ", "Lan", password), "username"},
		"tên đăng nhập lạ":      {staff("chị lan", "Lan", password), "username"},
		"mật khẩu ngắn":         {staff("lan", "Lan", strings.Repeat("ă", 9)), "password"},
		"NUL trong mật khẩu":    {staff("lan", "Lan", "0123456789\x00"), "password"},
		"mật khẩu ngắn khi NFC": {staff("lan", "Lan", norm.NFD.String("ééééé")), "password"},
		"vai trò lạ":            {patch(`{"roles":["boss"]}`), "roles[0]"},
		"vai trò trùng":         {patch(`{"roles":["cashier","cashier"]}`), "roles"},
		"không có trường nào":   {patch(`{}`), ""},
		"chỉ có trường lạ":      {patch(`{"la":1}`), ""},
		"không phải object":     {patch(`[]`), ""},
		"JSON hỏng":             {patch(`{"active":`), ""},
		"JSON thừa":             {patch(`{"active":true} {}`), ""},
		"thiếu body":            {patch(""), ""},
		"sai Content-Type":      {request{method: "PATCH", path: "/v1/staff/" + id, body: `{"active":true}`, contentType: "text/plain"}, ""},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			tt.in.token = ""
			s.do(t, tt.in).wantError(t, http.StatusUnauthorized, "unauthenticated", "")
			tt.in.token = token
			s.do(t, tt.in).wantError(t, http.StatusBadRequest, "invalid_request", tt.field)
		})
	}

	valid := map[string]request{
		"món":                         put(product(func(_, _ map[string]any) {})),
		"tên có hai đầu":              staff(" lan ", " Lan ", password),
		"tên dài 100 chữ":             staff("lan", " "+strings.Repeat("ă", 100)+" ", password),
		"mật khẩu 128 chữ ở dạng NFD": staff("lan", "Lan", norm.NFD.String(strings.Repeat("ế", 128))),
		"tên 100 chữ ở dạng NFD":      staff("lan", norm.NFD.String(strings.Repeat("ế", 100)), password),
		"tên 100 emoji":               staff("lan", strings.Repeat("☕", 99)+"😀", password),
		"mô tả xuống dòng":            put(product(func(p, _ map[string]any) { p["description"] = "Dòng 1\nDòng 2" })),
		"trường lạ":                   patch(`{"active":true,"la":"\u0000"}`),
		"có charset":                  {method: "PATCH", path: "/v1/staff/" + id, body: `{"active":true}`, contentType: "application/json; charset=utf-8"},
	}
	for name, in := range valid {
		in.token = token
		if res := s.do(t, in); res.StatusCode == http.StatusBadRequest {
			t.Errorf("%s bị từ chối: %s", name, res.body)
		}
	}
}

func TestNamesNormalized(t *testing.T) {
	t.Parallel()
	s := newServer(t)
	manager := s.session(t, s.addUser(t, "quanly", "manager"))
	id := s.addUser(t, "lan", "cashier")
	for in, want := range map[string]string{
		norm.NFD.String("Chị Lan"):    norm.NFC.String("Chị Lan"),
		"\ufeff Chị\u200b Lan\u2060 ": "Chị Lan",
		"Lan\n":                       "Lan",
		"e\u200b\u0301":               "é", // bỏ ký tự rỗng xong mới ghép dấu
		"👩\u200d🍳 Lan ❤\ufe0f":        "👩\u200d🍳 Lan ❤\ufe0f",
	} {
		res := s.updateStaff(t, manager, id, toJSON(t, map[string]string{"display_name": in})).want(t, http.StatusOK)
		if got := res.staff(t).DisplayName; got != want {
			t.Errorf("%+q lưu thành %+q, cần %+q", in, got, want)
		}
	}

	category := func(name string) response {
		return s.call(t, manager, "POST", "/v1/categories", map[string]any{"name": name, "position": 0, "active": true})
	}
	category("Trà sữa").want(t, http.StatusCreated)
	category("Trà\u200b sữa").wantError(t, http.StatusConflict, "duplicate_name", "name")
}

func TestUnknownRoutes(t *testing.T) {
	t.Parallel()
	s := newServer(t)
	for _, path := range []string{"/", "/v1/khong-co", "/v1/me/", "/v1/staff/a/b/c", "//khong-co"} {
		s.do(t, request{method: "GET", path: path}).wantError(t, http.StatusNotFound, "not_found", "")
	}
	res := s.do(t, request{method: "DELETE", path: "/v1/staff"})
	res.wantError(t, http.StatusMethodNotAllowed, "invalid_request", "")
	if allow := res.Header.Get("Allow"); !strings.Contains(allow, "GET") || !strings.Contains(allow, "POST") {
		t.Errorf("Allow = %q", allow)
	}
}

func TestBodyTooLarge(t *testing.T) {
	t.Parallel()
	s := newServer(t)
	body := loginBody(t, "lan", strings.Repeat("a", 1<<20))
	s.do(t, request{method: "POST", path: "/v1/auth/login", body: body}).
		wantError(t, http.StatusRequestEntityTooLarge, "payload_too_large", "")
}

func TestSecretsNotLogged(t *testing.T) {
	t.Parallel()
	s := newServer(t)
	s.addUser(t, "lan", "manager")
	const invalid = "ngắn-quá"

	token := s.token(t, "lan")
	s.login(t, "lan", wrong).want(t, http.StatusUnauthorized)
	s.changePassword(t, token, wrong).want(t, http.StatusBadRequest)
	s.do(t, request{method: "POST", path: "/v1/staff", token: token, body: toJSON(t, map[string]any{
		"username": "minh", "display_name": "Minh", "roles": []string{"cashier"}, "password": invalid,
	})}).want(t, http.StatusBadRequest)
	s.do(t, request{method: "POST", path: "/v1/auth/login", body: `{"username":"lan","password":"` + invalid}).want(t, http.StatusBadRequest)
	s.me(t, "token-sai-bi-mat").want(t, http.StatusUnauthorized)
	s.changePassword(t, token, password).want(t, http.StatusNoContent)

	// Lỗi database cũng không được mang theo bí mật.
	s.exec(t, "ALTER TABLE sessions RENAME TO sessions_moved")
	s.me(t, token).wantError(t, http.StatusInternalServerError, "internal", "")
	s.login(t, "lan", newPassword).wantError(t, http.StatusInternalServerError, "internal", "")

	out := s.logs.String()
	if !strings.Contains(out, "/v1/auth/login") || !strings.Contains(out, "sessions") {
		t.Fatalf("log thiếu yêu cầu hoặc chi tiết lỗi:\n%s", out)
	}
	for _, secret := range []string{password, newPassword, wrong, invalid, token, "token-sai-bi-mat", "argon2id"} {
		if strings.Contains(out, secret) {
			t.Errorf("log có bí mật %q", secret)
		}
	}
	for line := range strings.Lines(out) {
		if !json.Valid([]byte(line)) {
			t.Errorf("dòng log không phải JSON: %s", line)
		}
	}
}

func TestReadyzFailsWithoutDatabase(t *testing.T) {
	t.Parallel()
	s := newServer(t)
	for _, path := range []string{"/healthz", "/readyz"} {
		s.do(t, request{method: "GET", path: path}).want(t, http.StatusOK)
	}
	s.pool.Close()
	s.do(t, request{method: "GET", path: "/healthz"}).want(t, http.StatusOK)
	s.do(t, request{method: "GET", path: "/readyz"}).wantError(t, http.StatusServiceUnavailable, "unavailable", "")
}

func TestExpiredDeadlineIsUnavailable(t *testing.T) {
	t.Parallel()
	s := newServer(t)
	ctx, cancel := context.WithTimeout(t.Context(), 0)
	defer cancel()
	r := httptest.NewRequestWithContext(ctx, http.MethodGet, "/v1/me", nil)
	r.Header.Set("Authorization", "Bearer x")
	w := httptest.NewRecorder()
	s.ServeHTTP(w, r)
	if w.Code != http.StatusServiceUnavailable {
		t.Errorf("trạng thái = %d, cần 503: %s", w.Code, w.Body)
	}
}

// outage giả lập mất mạng đến database: ngắt mọi kết nối đang có và từ chối kết nối mới.
type outage struct {
	mu    sync.Mutex
	down  bool
	conns []net.Conn
}

func (o *outage) dial(ctx context.Context, network, address string) (net.Conn, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.down {
		return nil, &net.OpError{Op: "dial", Net: network, Err: errors.New("mất mạng")}
	}
	conn, err := (&net.Dialer{}).DialContext(ctx, network, address)
	if err == nil {
		o.conns = append(o.conns, conn)
	}
	return conn, err
}

func (o *outage) start() {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.down = true
	for _, conn := range o.conns {
		_ = conn.Close()
	}
}

func TestDatabaseOutageIsUnavailable(t *testing.T) {
	t.Parallel()
	s := newServer(t)
	s.addUser(t, "lan")
	token := s.token(t, "lan")

	var network outage
	cfg := s.pool.Config()
	cfg.ConnConfig.DialFunc = network.dial
	pool, err := pgxpool.NewWithConfig(t.Context(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	s.Handler = httpapi.NewWithHasher(pool, config.Config{}, slog.New(slog.NewJSONHandler(s.logs, nil)), authtest.NewHasher())
	s.me(t, token).want(t, http.StatusOK)

	network.start()
	// Lần đầu gặp kết nối đã đứt, các lần sau không mở được kết nối mới.
	for range 3 {
		s.me(t, token).wantError(t, http.StatusServiceUnavailable, "unavailable", "")
	}
	s.login(t, "lan", password).wantError(t, http.StatusServiceUnavailable, "unavailable", "")
	if !strings.Contains(s.logs.String(), "mất mạng") {
		t.Error("log thiếu nguyên nhân")
	}
}

// PostgreSQL đang tắt hoặc hết chỗ cũng là không phục vụ được, còn câu SQL sai là lỗi server.
func TestDatabaseErrorStatus(t *testing.T) {
	t.Parallel()
	s := newServer(t)
	token := s.session(t, s.addUser(t, "lan"))
	for state, want := range map[string]int{"57P01": 503, "57P03": 503, "53300": 503, "08006": 503, "22012": 500} {
		cfg := s.pool.Config()
		cfg.PrepareConn = func(context.Context, *pgx.Conn) (bool, error) { return false, &pgconn.PgError{Code: state} }
		pool, err := pgxpool.NewWithConfig(t.Context(), cfg)
		if err != nil {
			t.Fatal(err)
		}
		s.Handler = httpapi.NewWithHasher(pool, config.Config{}, slog.New(slog.DiscardHandler), authtest.NewHasher())
		s.me(t, token).want(t, want)
		pool.Close()
	}
}

func TestResponsesNotCached(t *testing.T) {
	t.Parallel()
	s := newServer(t)
	s.addUser(t, "lan")
	for name, res := range map[string]response{"đăng nhập": s.login(t, "lan", password), "lỗi": s.me(t, "sai")} {
		if got := res.Header.Get("Cache-Control"); got != "no-store" {
			t.Errorf("%s: Cache-Control = %q", name, got)
		}
	}
}

func TestLogOmitsQueryAndLongPaths(t *testing.T) {
	t.Parallel()
	s := newServer(t)
	s.do(t, request{method: "GET", path: "/v1/meta?token=bi-mat-trong-query"}).want(t, http.StatusOK)
	s.do(t, request{method: "GET", path: "/v1/" + strings.Repeat("ă", 5000)}).want(t, http.StatusNotFound)

	out := s.logs.String()
	if !strings.Contains(out, `"path":"/v1/meta"`) || strings.Contains(out, "bi-mat-trong-query") || strings.Contains(out, "token=") {
		t.Errorf("log sai: %.500s", out)
	}
	for line := range strings.Lines(out) {
		if len(line) > 1000 {
			t.Errorf("dòng log dài %d byte", len(line))
		}
		if strings.Contains(line, "\ufffd") || strings.Contains(line, "\uFFFD") || strings.Contains(line, "�") {
			t.Error("đường dẫn bị cắt giữa một ký tự")
		}
	}
}

// Mật khẩu đổi bằng bộ gõ này phải đăng nhập được bằng bộ gõ khác.
func TestPasswordFormsAcrossAPI(t *testing.T) {
	t.Parallel()
	s := newServer(t)
	token := s.session(t, s.addUser(t, "lan"))
	s.do(t, request{method: "POST", path: "/v1/me/password", token: token, body: toJSON(t, map[string]string{
		"current_password": norm.NFD.String(password), "new_password": norm.NFD.String(newPassword),
	})}).want(t, http.StatusNoContent)
	s.login(t, "lan", norm.NFC.String(newPassword)).want(t, http.StatusOK)
}

func TestGetMeta(t *testing.T) {
	t.Parallel()
	s := newServer(t)
	res := s.do(t, request{method: "GET", path: "/v1/meta"}).want(t, http.StatusOK)
	var meta httpapi.Meta
	if err := json.Unmarshal(res.body, &meta); err != nil {
		t.Fatal(err)
	}
	if meta.Version != "dev" || meta.MinDesktopVersion != "1.2.3" {
		t.Errorf("meta = %+v", meta)
	}
}
