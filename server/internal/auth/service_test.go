package auth

import (
	"context"
	"crypto/sha256"
	"errors"
	"net/netip"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/lehieu2003/coffee-pos/server/internal/apierr"
	"github.com/lehieu2003/coffee-pos/server/internal/audit"
	"github.com/lehieu2003/coffee-pos/server/internal/platform/db"
	"github.com/lehieu2003/coffee-pos/server/internal/platform/dbtest"
)

const (
	password = "đúng-mật-khẩu" //nolint:gosec // mật khẩu giả cho test
	wrong    = "sai-mật-khẩu"
)

var ip = netip.MustParseAddr("192.0.2.1")

// cheapParams băm nhanh để test không tốn thời gian. Tham số nằm trong chuỗi băm nên vẫn kiểm tra được.
var cheapParams = HashParams{Memory: 64, Time: 1, Threads: 1}

// newHasher tạo bộ băm nhanh, riêng cho một test.
func newHasher(limit int, wait time.Duration) *Hasher { return NewHasher(cheapParams, limit, wait) }

// newService không dùng bộ băm chung của tiến trình: nó chỉ chờ 5 giây, nên các test sẽ làm nhau hỏng trên máy chậm.
func newService(pool *pgxpool.Pool) *Service { return NewService(pool, newHasher(4, time.Minute)) }

func cheapHash(t *testing.T, password string) string {
	t.Helper()
	hash, err := cheapParams.hash(password)
	if err != nil {
		t.Fatal(err)
	}
	return hash
}

func addUser(t *testing.T, pool *pgxpool.Pool, username string, roles ...string) uuid.UUID {
	t.Helper()
	var id uuid.UUID
	err := pool.QueryRow(t.Context(),
		"INSERT INTO users (username, display_name, password_hash) VALUES ($1, $1, $2) RETURNING id",
		username, cheapHash(t, password)).Scan(&id)
	if err != nil {
		t.Fatal(err)
	}
	for _, role := range roles {
		exec(t, pool, "INSERT INTO user_roles (user_id, role) VALUES ($1, $2)", id, role)
	}
	return id
}

func exec(t *testing.T, pool *pgxpool.Pool, sql string, args ...any) {
	t.Helper()
	if _, err := pool.Exec(t.Context(), sql, args...); err != nil {
		t.Fatal(err)
	}
}

func queryInt(t *testing.T, pool *pgxpool.Pool, sql string, args ...any) int {
	t.Helper()
	var n int
	if err := pool.QueryRow(t.Context(), sql, args...).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func code(err error) string {
	var e apierr.Error
	if errors.As(err, &e) {
		return e.Code
	}
	if err != nil {
		return "lỗi khác: " + err.Error()
	}
	return ""
}

func wantCode(t *testing.T, err error, want string) {
	t.Helper()
	if got := code(err); got != want {
		t.Errorf("mã lỗi = %q, cần %q", got, want)
	}
}

// together chạy fn n lần cùng lúc và đếm kết quả theo mã lỗi.
func together(n int, fn func(i int) error) map[string]int {
	var (
		wg     sync.WaitGroup
		mu     sync.Mutex
		counts = map[string]int{}
		start  = make(chan struct{})
	)
	for i := range n {
		wg.Go(func() {
			<-start
			got := code(fn(i))
			mu.Lock()
			defer mu.Unlock()
			counts[got]++
		})
	}
	close(start)
	wg.Wait()
	return counts
}

func TestHashPassword(t *testing.T) {
	t.Parallel()
	a, err := DefaultHasher().Hash(t.Context(), password)
	if err != nil {
		t.Fatal(err)
	}
	// Mã băm giả phải tốn công như mã băm thật.
	for name, hash := range map[string]string{"mật khẩu": a, "tên không tồn tại": DefaultHasher().dummy} {
		if !strings.HasPrefix(hash, "$argon2id$v=19$m=65536,t=3,p=2$") {
			t.Errorf("%s: tham số băm sai: %s", name, hash)
		}
	}
	b, err := DefaultHasher().Hash(t.Context(), password)
	if err != nil {
		t.Fatal(err)
	}
	if a == b {
		t.Error("hai lần băm phải khác nhau vì salt ngẫu nhiên")
	}
	for input, want := range map[string]bool{password: true, wrong: false} {
		if ok, err := verify(a, input); err != nil || ok != want {
			t.Errorf("verify(%q) = %v, %v", input, ok, err)
		}
	}
	for _, bad := range []string{"", "x", "$argon2id$v=19$m=1,t=0,p=0$AA$AA", "$argon2i$v=19$m=64,t=1,p=1$AAAA$AAAA"} {
		if ok, err := verify(bad, password); err == nil || ok {
			t.Errorf("verify với chuỗi băm hỏng %q = %v, %v", bad, ok, err)
		}
	}
}

func TestHashingIsBounded(t *testing.T) {
	t.Parallel()
	h := newHasher(1, 50*time.Millisecond)
	release, err := h.acquire(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	_, err = h.Hash(t.Context(), password)
	wantCode(t, err, apierr.CodeUnavailable)

	canceled, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := h.Hash(canceled, password); !errors.Is(err, context.Canceled) {
		t.Errorf("err = %v, cần dừng theo context", err)
	}

	release()
	if _, err := h.Hash(t.Context(), password); err != nil {
		t.Errorf("có chỗ trống mà vẫn lỗi: %v", err)
	}
}

func TestPermissionsFor(t *testing.T) {
	t.Parallel()
	tests := []struct {
		roles []string
		want  []Permission
	}{
		{nil, []Permission{}},
		{[]string{"lạ"}, []Permission{}},
		{[]string{"cashier"}, []Permission{MenuRead, OrdersSell, OrdersRead, ShiftsOperate}},
		{[]string{"server"}, []Permission{MenuRead}},
		{[]string{"barista"}, []Permission{MenuAvailability, MenuRead}},
		{[]string{"barista", "cashier"}, []Permission{MenuAvailability, MenuRead, OrdersSell, OrdersRead, ShiftsOperate}},
		{[]string{"manager"}, []Permission{
			StaffManage, MenuManage, MenuAvailability, MenuRead,
			SettingsManage, OrdersSell, OrdersRead, ShiftsOperate, ShiftsRead,
		}},
	}
	for _, tt := range tests {
		got := PermissionsFor(tt.roles)
		if got == nil || !slices.Equal(got, tt.want) {
			t.Errorf("PermissionsFor(%v) = %#v, cần %v", tt.roles, got, tt.want)
		}
	}
}

func TestLoginAndAuthenticate(t *testing.T) {
	t.Parallel()
	pool := dbtest.New(t)
	id := addUser(t, pool, "Lan", "manager", "barista")
	s := newService(pool)

	got, err := s.Login(t.Context(), "LAN", password, ip)
	if err != nil {
		t.Fatal(err)
	}
	if left := time.Until(got.ExpiresAt); left < 11*time.Hour+59*time.Minute || left > 12*time.Hour+time.Minute {
		t.Errorf("phiên còn %v, cần 12 giờ", left)
	}
	hash := sha256.Sum256([]byte(got.Token))
	if n := queryInt(t, pool, "SELECT count(*) FROM sessions WHERE token_hash = $1", hash[:]); n != 1 {
		t.Error("database phải lưu SHA-256 của token")
	}

	session, err := s.Authenticate(t.Context(), got.Token)
	if err != nil {
		t.Fatal(err)
	}
	p := session.Principal
	if p.StaffID != id || p.Username != "Lan" || p.DisplayName != "Lan" || !slices.Equal(p.Roles, []string{"barista", "manager"}) {
		t.Errorf("principal = %+v", p)
	}
	if !p.Can(StaffManage) {
		t.Error("quản lý phải có staff.manage")
	}

	_, err = s.Authenticate(t.Context(), "không phải token")
	wantCode(t, err, apierr.CodeUnauthenticated)
}

// Khi mọi chỗ băm đều bận, lần đăng nhập nào cần băm sẽ báo quá tải. Nhờ vậy biết được cả ba trường
// hợp sai đều chạy phép băm, nên thời gian trả lời không cho biết tên đăng nhập có tồn tại hay không.
func TestEveryFailedLoginHashes(t *testing.T) {
	t.Parallel()
	pool := dbtest.New(t)
	addUser(t, pool, "lan")
	addUser(t, pool, "khoa")
	exec(t, pool, "UPDATE users SET active = false WHERE username = 'khoa'")
	s := newService(pool)
	s.hasher = newHasher(1, 10*time.Millisecond)
	names := []string{"lan", "khoa", "khong-co"}

	release, err := s.hasher.acquire(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range names {
		_, err := s.Login(t.Context(), name, wrong, ip)
		wantCode(t, err, apierr.CodeUnavailable)
	}
	release()

	if n := queryInt(t, pool, "SELECT count(*) FROM login_attempts"); n != 0 {
		t.Errorf("chưa kiểm tra mật khẩu mà đã tính %d lần sai", n)
	}
	for _, name := range names {
		_, err := s.Login(t.Context(), name, wrong, ip)
		wantCode(t, err, apierr.CodeInvalidCredentials)
	}
	_, err = s.Login(t.Context(), "khoa", password, ip)
	wantCode(t, err, apierr.CodeInvalidCredentials)
}

// Hai Service dùng chung database như hai tiến trình server lúc triển khai.
func TestConcurrentWrongLoginsAreLimited(t *testing.T) {
	t.Parallel()
	pool := dbtest.New(t)
	addUser(t, pool, "lan")
	services := []*Service{newService(pool), newService(pool)}
	for _, s := range services {
		s.ips.wait = time.Minute
	}

	counts := together(30, func(i int) error {
		_, err := services[i%2].Login(t.Context(), "lan", wrong, ip)
		return err
	})
	if counts[apierr.CodeInvalidCredentials] != 5 || counts[apierr.CodeTooManyAttempts] != 25 {
		t.Errorf("kết quả = %v, cần đúng 5 lần được thử", counts)
	}
	_, err := services[0].Login(t.Context(), "lan", password, ip)
	wantCode(t, err, apierr.CodeTooManyAttempts)
}

func TestConcurrentCorrectLoginsAllSucceed(t *testing.T) {
	t.Parallel()
	pool := dbtest.New(t)
	addUser(t, pool, "lan")
	s := newService(pool)
	s.ips.wait = time.Minute

	counts := together(20, func(int) error {
		_, err := s.Login(t.Context(), "lan", password, ip)
		return err
	})
	if counts[""] != 20 {
		t.Errorf("kết quả = %v, cần 20 lần thành công", counts)
	}
	if n := queryInt(t, pool, "SELECT count(*) FROM login_attempts"); n != 0 {
		t.Errorf("còn %d lần sai dù mật khẩu đúng", n)
	}
}

func TestOldAttemptsDoNotCount(t *testing.T) {
	t.Parallel()
	pool := dbtest.New(t)
	addUser(t, pool, "lan")
	s := newService(pool)
	exec(t, pool, `INSERT INTO login_attempts (kind, username, ip, created_at)
		SELECT 'login', 'lan', $1, now() - interval '16 minutes' FROM generate_series(1, 9)`, ip)

	if _, err := s.Login(t.Context(), "lan", password, ip); err != nil {
		t.Error(err)
	}
}

func TestChangePasswordLimitedAcrossIPs(t *testing.T) {
	t.Parallel()
	pool := dbtest.New(t)
	addUser(t, pool, "lan")
	s := newService(pool)
	login, err := s.Login(t.Context(), "lan", password, ip)
	if err != nil {
		t.Fatal(err)
	}
	session, err := s.Authenticate(t.Context(), login.Token)
	if err != nil {
		t.Fatal(err)
	}
	ctx := WithSession(t.Context(), session)

	from := ip
	for range 5 {
		wantCode(t, s.ChangePassword(ctx, wrong, "mật-khẩu-mới", from), apierr.CodeInvalidCredentials)
		from = from.Next()
	}
	wantCode(t, s.ChangePassword(ctx, password, "mật-khẩu-mới", from), apierr.CodeTooManyAttempts)
}

func TestRevokeSessions(t *testing.T) {
	t.Parallel()
	pool := dbtest.New(t)
	lan, minh := addUser(t, pool, "lan"), addUser(t, pool, "minh")
	s := newService(pool)
	for _, name := range []string{"lan", "lan", "minh"} {
		if _, err := s.Login(t.Context(), name, password, ip); err != nil {
			t.Fatal(err)
		}
	}
	err := db.InTx(t.Context(), pool, func(tx pgx.Tx) error { return RevokeSessions(t.Context(), tx, lan) })
	if err != nil {
		t.Fatal(err)
	}
	if n := queryInt(t, pool, "SELECT count(*) FROM sessions WHERE user_id = $1", lan); n != 0 {
		t.Errorf("lan còn %d phiên", n)
	}
	if n := queryInt(t, pool, "SELECT count(*) FROM sessions WHERE user_id = $1", minh); n != 1 {
		t.Errorf("minh còn %d phiên, cần 1", n)
	}
}

// Vai trò đổi trong lúc đang băm: phản hồi phải có vai trò mới. Thay đổi chưa commit nên lần đọc đầu thấy vai trò cũ,
// rồi bước tạo phiên dừng ở khóa dòng.
func TestLoginReturnsCurrentRoles(t *testing.T) {
	t.Parallel()
	pool := dbtest.New(t)
	id := addUser(t, pool, "lan", "manager")
	tx, err := pool.Begin(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(context.WithoutCancel(t.Context())) }()
	for _, sql := range []string{
		"UPDATE users SET display_name = 'Chị Lan' WHERE id = $1",
		"UPDATE user_roles SET role = 'cashier' WHERE user_id = $1",
	} {
		if _, err := tx.Exec(t.Context(), sql, id); err != nil {
			t.Fatal(err)
		}
	}
	type outcome struct {
		LoginResult
		error
	}
	done := make(chan outcome, 1)
	go func() {
		result, err := newService(pool).Login(t.Context(), "lan", password, ip)
		done <- outcome{result, err}
	}()
	for deadline := time.Now().Add(20 * time.Second); ; time.Sleep(5 * time.Millisecond) {
		if queryInt(t, pool, `SELECT count(*) FROM pg_stat_activity
			WHERE datname = current_database() AND wait_event_type = 'Lock'`) == 1 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("đăng nhập không chờ khóa dòng của nhân viên")
		}
	}
	if err := tx.Commit(t.Context()); err != nil {
		t.Fatal(err)
	}
	got := <-done
	if got.error != nil {
		t.Fatal(got.error)
	}
	if p := got.Principal; !slices.Equal(p.Roles, []string{"cashier"}) || p.DisplayName != "Chị Lan" || p.StaffID != id {
		t.Errorf("principal = %+v", p)
	}
}

// Cleanup bỏ qua dòng người khác đang khóa. Nếu chờ, nó và RevokeSessions có thể khóa chéo nhau.
func TestCleanupDoesNotWait(t *testing.T) {
	t.Parallel()
	pool := dbtest.New(t)
	id := addUser(t, pool, "lan")
	exec(t, pool, `INSERT INTO sessions (user_id, token_hash, expires_at) VALUES
		($1, sha256('a'), now() - interval '1 second'), ($1, sha256('b'), now() - interval '1 second')`, id)
	exec(t, pool, `INSERT INTO login_attempts (kind, username, ip, created_at) VALUES
		('login', 'a', $1, now() - interval '16 minutes'), ('login', 'b', $1, now() - interval '16 minutes')`, ip)
	tx, err := pool.Begin(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(context.WithoutCancel(t.Context())) }()
	for _, sql := range []string{
		"SELECT FROM sessions WHERE token_hash = sha256('a') FOR UPDATE",
		"SELECT FROM login_attempts WHERE username = 'a' FOR UPDATE",
	} {
		if _, err := tx.Exec(t.Context(), sql); err != nil {
			t.Fatal(err)
		}
	}

	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	if err := Cleanup(ctx, pool); err != nil {
		t.Fatal(err)
	}
	for _, table := range []string{"sessions", "login_attempts"} {
		if n := queryInt(t, pool, "SELECT count(*) FROM "+table); n != 1 {
			t.Errorf("%s còn %d dòng, cần 1 dòng đang bị khóa", table, n)
		}
	}
}

func TestCleanup(t *testing.T) {
	t.Parallel()
	pool := dbtest.New(t)
	id := addUser(t, pool, "lan")
	exec(t, pool, `INSERT INTO sessions (user_id, token_hash, expires_at) VALUES
		($1, sha256('cũ'), now() - interval '1 second'), ($1, sha256('mới'), now() + interval '1 hour')`, id)
	exec(t, pool, `INSERT INTO login_attempts (kind, username, ip, created_at) VALUES
		('login', 'lan', $1, now() - interval '16 minutes'), ('login', 'lan', $1, now() - interval '14 minutes')`, ip)

	if err := Cleanup(t.Context(), pool); err != nil {
		t.Fatal(err)
	}
	if n := queryInt(t, pool, "SELECT count(*) FROM sessions WHERE token_hash = sha256('mới')"); n != 1 {
		t.Error("mất phiên còn hạn")
	}
	if n := queryInt(t, pool, "SELECT count(*) FROM sessions"); n != 1 {
		t.Errorf("còn %d phiên, cần 1", n)
	}
	if n := queryInt(t, pool, "SELECT count(*) FROM login_attempts"); n != 1 {
		t.Errorf("còn %d lần sai, cần 1", n)
	}
}

func TestCreateManager(t *testing.T) {
	t.Parallel()
	pool := dbtest.New(t)

	if err := createManager(t.Context(), pool, newHasher(1, time.Minute), " quanly ", " Chị Lan ", password); err != nil {
		t.Fatal(err)
	}
	s := newService(pool)
	got, err := s.Login(t.Context(), "quanly", password, ip)
	if err != nil {
		t.Fatal(err)
	}
	if p := got.Principal; p.DisplayName != "Chị Lan" || !slices.Equal(p.Roles, []string{"manager"}) {
		t.Errorf("principal = %+v", p)
	}

	if err := createManager(t.Context(), pool, newHasher(1, time.Minute), "QuanLy", "Khác", "mật-khẩu-khác"); err == nil {
		t.Error("tên đã có thì phải báo lỗi")
	}
	if _, err := s.Login(t.Context(), "quanly", password, ip); err != nil {
		t.Errorf("mật khẩu cũ không dùng được nữa: %v", err)
	}

	var after string
	err = pool.QueryRow(t.Context(), `SELECT after::text FROM audit_logs
		WHERE action = 'staff.create' AND actor_id IS NULL AND entity_type = 'staff' AND entity_id = $1`,
		got.Principal.StaffID).Scan(&after)
	if err != nil {
		t.Fatalf("nhật ký: %v", err)
	}
	if strings.Contains(after, "argon2") || strings.Contains(after, "password") {
		t.Errorf("nhật ký có mật khẩu: %s", after)
	}
	if n := queryInt(t, pool, "SELECT count(*) FROM audit_logs"); n != 1 {
		t.Errorf("có %d dòng nhật ký, cần 1", n)
	}
}

func TestCreateManagerRejectsInvalidInput(t *testing.T) {
	t.Parallel()
	pool := dbtest.New(t)
	tests := map[string][3]string{
		"tên đăng nhập ngắn": {"a", "Lan", password},
		"tên đăng nhập lạ":   {"chị lan", "Lan", password},
		"thiếu tên hiển thị": {"lan", "  ", password},
		"tên hiển thị dài":   {"lan", strings.Repeat("ă", 101), password},
		"mật khẩu ngắn":      {"lan", "Lan", strings.Repeat("ă", 9)},
		"mật khẩu dài":       {"lan", "Lan", strings.Repeat("a", 129)},
		"mật khẩu có NUL":    {"lan", "Lan", "0123456789\x00"},
		"không phải UTF-8":   {"lan", "Lan", "0123456789\xff"},
	}
	for name, in := range tests {
		if err := createManager(t.Context(), pool, newHasher(1, time.Minute), in[0], in[1], in[2]); err == nil {
			t.Errorf("%s: cần lỗi", name)
		}
	}
	if n := queryInt(t, pool, "SELECT count(*) FROM users"); n != 0 {
		t.Errorf("có %d người dùng", n)
	}
}

func TestAuditTakesActorAndRequestFromContext(t *testing.T) {
	t.Parallel()
	pool := dbtest.New(t)
	id := addUser(t, pool, "lan")
	ctx := WithSession(t.Context(), Session{Principal: Principal{StaffID: id}})
	ctx = audit.WithRequestID(ctx, "yc-1")

	err := db.InTx(ctx, pool, func(tx pgx.Tx) error {
		return audit.Record(ctx, tx, audit.Entry{
			Action: "staff.update", EntityType: "staff", EntityID: id,
			Before: map[string]any{"active": true}, After: map[string]any{"active": false}, Reason: "nghỉ việc",
		})
	})
	if err != nil {
		t.Fatal(err)
	}
	if n := queryInt(t, pool, `SELECT count(*) FROM audit_logs WHERE actor_id = $1 AND request_id = 'yc-1'
		AND before = '{"active": true}' AND after = '{"active": false}' AND reason = 'nghỉ việc'`, id); n != 1 {
		t.Error("nhật ký thiếu thông tin")
	}
}
