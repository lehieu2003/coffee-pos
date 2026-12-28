package staff

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"net/netip"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/crypto/argon2"

	"github.com/lehieu2003/coffee-pos/server/internal/apierr"
	"github.com/lehieu2003/coffee-pos/server/internal/auth"
	"github.com/lehieu2003/coffee-pos/server/internal/auth/authtest"
	"github.com/lehieu2003/coffee-pos/server/internal/platform/dbtest"
)

const (
	password    = "đúng-mật-khẩu" //nolint:gosec // mật khẩu giả cho test
	newPassword = "mật-khẩu-mới"  //nolint:gosec // mật khẩu giả cho test
)

// newPool có đủ kết nối cho mọi yêu cầu đang chờ khóa và cho câu kiểm tra của test. Mặc định là số CPU, tối thiểu 4.
func newPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	cfg := dbtest.New(t).Config()
	cfg.MaxConns = 10
	pool, err := pgxpool.NewWithConfig(t.Context(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	return pool
}

// addUser thêm nhân viên có mật khẩu là password. Tham số băm nhỏ để test nhanh.
func addUser(t *testing.T, pool *pgxpool.Pool, username string, roles ...string) uuid.UUID {
	t.Helper()
	salt := []byte("0123456789abcdef")
	hash := fmt.Sprintf("$argon2id$v=19$m=64,t=1,p=1$%s$%s", base64.RawStdEncoding.EncodeToString(salt),
		base64.RawStdEncoding.EncodeToString(argon2.IDKey([]byte(password), salt, 1, 64, 1, 32)))
	var id uuid.UUID
	err := pool.QueryRow(t.Context(),
		"INSERT INTO users (username, display_name, password_hash) VALUES ($1, $1, $2) RETURNING id", username, hash).Scan(&id)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(t.Context(), "INSERT INTO user_roles (user_id, role) SELECT $1, unnest($2::text[])", id, roles); err != nil {
		t.Fatal(err)
	}
	return id
}

func queryInt(t *testing.T, pool *pgxpool.Pool, sql string, args ...any) int {
	t.Helper()
	var n int
	if err := pool.QueryRow(t.Context(), sql, args...).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// newService không giới hạn thời gian chờ khóa, vì các test ép thứ tự có thể giữ khóa lâu trên máy chậm. Nó cũng
// không băm thật: mỗi lần băm tốn nhiều CPU, và các test song song sẽ phải chờ nhau.
func newService(pool *pgxpool.Pool) *Service {
	s := NewService(pool, authtest.NewHasher())
	s.lockTimeout = 0
	s.hash = func(context.Context, string) (string, error) { return "x", nil }
	return s
}

// as tạo một phiên thật và trả về ctx của yêu cầu do nhân viên id gửi, đã qua bước xác thực.
func as(t *testing.T, pool *pgxpool.Pool, id uuid.UUID) context.Context {
	t.Helper()
	session := auth.Session{Principal: auth.Principal{StaffID: id}}
	err := pool.QueryRow(t.Context(), `INSERT INTO sessions (user_id, token_hash, expires_at)
		VALUES ($1, sha256($2::bytea), now() + interval '1 hour') RETURNING id`, id, []byte(rand.Text())).Scan(&session.ID)
	if err != nil {
		t.Fatal(err)
	}
	return auth.WithSession(t.Context(), session)
}

func wantCode(t *testing.T, err error, want string) {
	t.Helper()
	var e apierr.Error
	if errors.As(err, &e); e.Code != want || (want == "" && err != nil) {
		t.Errorf("lỗi = %v, cần mã %q", err, want)
	}
}

// waitBlocked chờ đến khi đúng n kết nối của database này đang bị khóa chặn.
func waitBlocked(t *testing.T, pool *pgxpool.Pool, n int) {
	t.Helper()
	deadline := time.Now().Add(20 * time.Second)
	for time.Now().Before(deadline) {
		if queryInt(t, pool, `SELECT count(*) FROM pg_stat_activity
			WHERE datname = current_database() AND wait_event_type = 'Lock'`) == n {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("không có đủ %d yêu cầu chờ khóa", n)
}

// holdLock giữ khóa chung của mọi thay đổi nhân viên cho đến khi gọi hàm trả về.
func holdLock(t *testing.T, pool *pgxpool.Pool) (release func()) {
	t.Helper()
	tx, err := pool.Begin(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	release = func() { _ = tx.Rollback(context.WithoutCancel(t.Context())) }
	t.Cleanup(release)
	if _, err := tx.Exec(t.Context(), "SELECT pg_advisory_xact_lock(hashtextextended($1, 0))", lockKey); err != nil {
		t.Fatal(err)
	}
	return release
}

// inOrder ép các việc chen nhau: tất cả cùng bắt đầu và dừng ở khóa chung, rồi được chạy tiếp lần lượt.
// PostgreSQL trao khóa theo thứ tự chờ, nên kết quả không phụ thuộc may rủi.
func inOrder(t *testing.T, pool *pgxpool.Pool, calls ...func() error) []error {
	t.Helper()
	release := holdLock(t, pool)
	results := make([]chan error, len(calls))
	for i, call := range calls {
		results[i] = make(chan error, 1)
		go func() { results[i] <- call() }()
		waitBlocked(t, pool, i+1)
	}
	release()
	errs := make([]error, len(calls))
	for i := range results {
		errs[i] = <-results[i]
	}
	return errs
}

func TestConcurrentManagerRemoval(t *testing.T) {
	t.Parallel()
	locked, cashier := Changes{Active: new(false)}, Changes{Roles: []string{"cashier"}}
	tests := map[string]struct {
		first, second Changes
		selfRemoval   bool // mỗi người tự bỏ mình, thay vì bỏ người kia
		want          string
	}{
		"khóa nhau":           {locked, locked, false, apierr.CodeUnauthenticated},
		"bỏ vai trò của nhau": {cashier, cashier, false, apierr.CodeForbidden},
		"cùng tự khóa":        {locked, locked, true, apierr.CodeLastManager},
		"cùng tự bỏ vai trò":  {cashier, cashier, true, apierr.CodeLastManager},
		"khóa và bỏ vai trò":  {locked, cashier, true, apierr.CodeLastManager},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			pool := newPool(t)
			s := newService(pool)
			a, b := addUser(t, pool, "an", "manager"), addUser(t, pool, "binh", "manager")
			firstTarget, secondTarget := b, a
			if tt.selfRemoval {
				firstTarget, secondTarget = a, b
			}
			ctxA, ctxB := as(t, pool, a), as(t, pool, b)
			errs := inOrder(
				t, pool,
				func() error { _, err := s.Update(ctxA, firstTarget, tt.first); return err },
				func() error { _, err := s.Update(ctxB, secondTarget, tt.second); return err },
			)
			wantCode(t, errs[0], "")
			wantCode(t, errs[1], tt.want)
			if n := queryInt(t, pool, `SELECT count(*) FROM users u JOIN user_roles r ON r.user_id = u.id
				WHERE u.active AND r.role = 'manager'`); n != 1 {
				t.Errorf("còn %d quản lý đang hoạt động, cần 1", n)
			}
			if n := queryInt(t, pool, "SELECT count(*) FROM audit_logs"); n != 1 {
				t.Errorf("có %d dòng nhật ký, cần 1", n)
			}
		})
	}
}

// Yêu cầu đã qua bước kiểm tra quyền nhưng chạy sau khi người gọi bị khóa hoặc mất vai trò thì không được có
// tác dụng. Nếu không, quản lý sắp bị khóa vẫn tạo kịp một tài khoản quản lý khác.
func TestRemovedManagerCannotFinishRequest(t *testing.T) {
	t.Parallel()
	removals := map[string]struct {
		change Changes
		want   string
	}{
		"bị khóa":    {Changes{Active: new(false)}, apierr.CodeUnauthenticated},
		"bỏ vai trò": {Changes{Roles: []string{"barista"}}, apierr.CodeForbidden},
	}
	for name, removal := range removals {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			pool := newPool(t)
			s := newService(pool)
			boss, removed := addUser(t, pool, "boss", "manager"), addUser(t, pool, "removed", "manager")
			addUser(t, pool, "khac", "manager")
			lan := addUser(t, pool, "lan", "cashier")
			bossCtx, ctx := as(t, pool, boss), as(t, pool, removed)
			errs := inOrder(
				t, pool,
				func() error { _, err := s.Update(bossCtx, removed, removal.change); return err },
				func() error {
					_, err := s.Create(ctx, NewStaff{Username: "cua-sau", DisplayName: "X", Password: newPassword, Roles: []string{"manager"}})
					return err
				},
				func() error { _, err := s.Update(ctx, lan, Changes{Roles: []string{"manager"}}); return err },
				func() error { return s.ResetPassword(ctx, boss, newPassword) },
			)
			wantCode(t, errs[0], "")
			for _, err := range errs[1:] {
				wantCode(t, err, removal.want)
			}
			if n := queryInt(t, pool, "SELECT count(*) FROM audit_logs"); n != 1 {
				t.Errorf("có %d dòng nhật ký, cần 1", n)
			}
		})
	}
}

// Như trên, nhưng tài khoản vẫn còn quyền, chỉ phiên đã mất. Người lấy được token của quản lý không được dùng một
// yêu cầu đang chờ để tạo tài khoản quản lý cho mình.
func TestRevokedSessionCannotFinishRequest(t *testing.T) {
	t.Parallel()
	ip := netip.MustParseAddr("192.0.2.1")
	type world struct {
		pool       *pgxpool.Pool
		staff      *Service
		auth       *auth.Service
		boss       context.Context // một quản lý khác
		old, other context.Context // hai phiên của cùng một quản lý
	}
	tests := map[string]func(w world) error{
		"quản lý khác đặt lại mật khẩu": func(w world) error {
			p, _ := auth.PrincipalFrom(w.old)
			return w.staff.ResetPassword(w.boss, p.StaffID, newPassword)
		},
		"đăng xuất": func(w world) error { return w.auth.Logout(w.old) },
		"đổi mật khẩu ở phiên khác": func(w world) error {
			return w.auth.ChangePassword(w.other, password, newPassword, ip)
		},
		"hết hạn trong lúc chờ": func(w world) error {
			// Còn hạn khi transaction của yêu cầu bắt đầu, hết hạn khi nó được chạy.
			_, err := w.pool.Exec(w.boss, `UPDATE sessions SET expires_at = clock_timestamp()`)
			return err
		},
	}
	for name, revoke := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			pool := newPool(t)
			w := world{pool: pool, staff: newService(pool), auth: auth.NewService(pool, authtest.NewHasher())}
			w.boss = as(t, pool, addUser(t, pool, "boss", "manager"))
			addUser(t, pool, "lan", "manager")
			for _, ctx := range []*context.Context{&w.old, &w.other} {
				login, err := w.auth.Login(t.Context(), "lan", password, ip)
				if err != nil {
					t.Fatal(err)
				}
				session, err := w.auth.Authenticate(t.Context(), login.Token)
				if err != nil {
					t.Fatal(err)
				}
				*ctx = auth.WithSession(t.Context(), session)
			}
			create := func() error {
				_, err := w.staff.Create(w.old, NewStaff{Username: "cua-sau", DisplayName: "X", Password: newPassword, Roles: []string{"manager"}})
				return err
			}

			if name == "quản lý khác đặt lại mật khẩu" {
				errs := inOrder(t, pool, func() error { return revoke(w) }, create)
				wantCode(t, errs[0], "")
				wantCode(t, errs[1], apierr.CodeUnauthenticated)
			} else {
				// Những việc này không dùng khóa chung, nên chạy xong trong lúc create đang chờ khóa.
				release := holdLock(t, pool)
				done := make(chan error, 1)
				go func() { done <- create() }()
				waitBlocked(t, pool, 1)
				wantCode(t, revoke(w), "")
				release()
				wantCode(t, <-done, apierr.CodeUnauthenticated)
			}
			if n := queryInt(t, pool, "SELECT count(*) FROM users WHERE username = 'cua-sau'"); n != 0 {
				t.Error("phiên đã mất vẫn tạo được quản lý")
			}
		})
	}
}

// Phiên đang bị xóa nhưng chưa commit: yêu cầu phải chờ kết quả, không được dùng bản cũ của phiên.
func TestSessionBeingRevoked(t *testing.T) {
	t.Parallel()
	pool := newPool(t)
	ctx := as(t, pool, addUser(t, pool, "boss", "manager"))
	lan := addUser(t, pool, "lan", "cashier")

	revoke, err := pool.Begin(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = revoke.Rollback(context.WithoutCancel(t.Context())) }()
	if _, err := revoke.Exec(t.Context(), "DELETE FROM sessions"); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() {
		_, err := newService(pool).Update(ctx, lan, Changes{Roles: []string{"manager"}})
		done <- err
	}()
	waitBlocked(t, pool, 1)
	if err := revoke.Commit(t.Context()); err != nil {
		t.Fatal(err)
	}
	wantCode(t, <-done, apierr.CodeUnauthenticated)
}

// Băm mật khẩu có thể phải chờ vài giây, nên lúc đó không được giữ kết nối hay khóa của người khác.
func TestHashingHoldsNoConnection(t *testing.T) {
	t.Parallel()
	pool := newPool(t)
	s := newService(pool)
	ctx, lan := as(t, pool, addUser(t, pool, "boss", "manager")), addUser(t, pool, "lan", "cashier")
	hashes := 0
	hash := authtest.NewHasher().Hash
	s.hash = func(ctx context.Context, password string) (string, error) {
		hashes++
		if n := pool.Stat().AcquiredConns(); n != 0 {
			t.Errorf("đang giữ %d kết nối trong lúc băm", n)
		}
		if n := queryInt(t, pool, `SELECT count(*) FROM pg_locks l
			JOIN pg_database d ON d.oid = l.database WHERE d.datname = current_database() AND l.locktype = 'advisory'`); n != 0 {
			t.Error("đang giữ khóa trong lúc băm")
		}
		return hash(ctx, password)
	}
	_, err := s.Create(ctx, NewStaff{Username: "minh", DisplayName: "Minh", Password: newPassword, Roles: []string{"cashier"}})
	wantCode(t, err, "")
	wantCode(t, s.ResetPassword(ctx, lan, newPassword), "")
	if hashes != 2 {
		t.Errorf("băm %d lần, cần 2", hashes)
	}
}

func TestChangesNeedCaller(t *testing.T) {
	t.Parallel()
	pool := newPool(t)
	id := addUser(t, pool, "lan", "manager")
	_, err := NewService(pool, authtest.NewHasher()).Update(t.Context(), id, Changes{DisplayName: new("Lan")})
	wantCode(t, err, apierr.CodeUnauthenticated)
}

// Lần đăng nhập đã kiểm tra xong mật khẩu cũ và vừa tạo phiên, nhưng chưa commit.
func TestLoginInProgressIsRevoked(t *testing.T) {
	t.Parallel()
	tests := map[string]func(ctx context.Context, s *Service, id uuid.UUID) error{
		"khóa": func(ctx context.Context, s *Service, id uuid.UUID) error {
			_, err := s.Update(ctx, id, Changes{Active: new(false)})
			return err
		},
		"đặt lại mật khẩu": func(ctx context.Context, s *Service, id uuid.UUID) error {
			return s.ResetPassword(ctx, id, newPassword)
		},
	}
	for name, change := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			pool := newPool(t)
			s := newService(pool)
			boss, lan := addUser(t, pool, "boss", "manager"), addUser(t, pool, "lan", "cashier")

			login, err := pool.Begin(t.Context())
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = login.Rollback(context.WithoutCancel(t.Context())) }()
			// Như auth.Service.Login.
			if _, err := login.Exec(t.Context(), "SELECT id FROM users WHERE id = $1 AND active FOR SHARE", lan); err != nil {
				t.Fatal(err)
			}
			if _, err := login.Exec(t.Context(), `INSERT INTO sessions (user_id, token_hash, expires_at)
				VALUES ($1, sha256('x'), now() + interval '1 hour')`, lan); err != nil {
				t.Fatal(err)
			}

			ctx, done := as(t, pool, boss), make(chan error, 1)
			go func() { done <- change(ctx, s, lan) }()
			waitBlocked(t, pool, 1)
			if err := login.Commit(t.Context()); err != nil {
				t.Fatal(err)
			}
			if err := <-done; err != nil {
				t.Fatal(err)
			}
			if n := queryInt(t, pool, "SELECT count(*) FROM sessions WHERE user_id = $1", lan); n != 0 {
				t.Errorf("còn %d phiên", n)
			}
		})
	}
}

func TestConcurrentCreateSameUsername(t *testing.T) {
	t.Parallel()
	pool := newPool(t)
	s := newService(pool)
	ctx := as(t, pool, addUser(t, pool, "boss", "manager"))
	create := func(username string) func() error {
		return func() error {
			_, err := s.Create(ctx, NewStaff{Username: username, DisplayName: "Lan", Password: newPassword, Roles: []string{"cashier"}})
			return err
		}
	}
	errs := inOrder(t, pool, create("lan"), create("LAN"))
	wantCode(t, errs[0], "")
	wantCode(t, errs[1], apierr.CodeDuplicateName)
}

// Hợp đồng không có version cho nhân viên: hai người sửa hai trường khác nhau thì cả hai thay đổi được giữ.
func TestConcurrentUpdatesKeepOtherFields(t *testing.T) {
	t.Parallel()
	pool := newPool(t)
	s := newService(pool)
	ctx, lan := as(t, pool, addUser(t, pool, "boss", "manager")), addUser(t, pool, "lan", "cashier")
	var last Staff
	errs := inOrder(
		t, pool,
		func() error { _, err := s.Update(ctx, lan, Changes{DisplayName: new("Chị Lan")}); return err },
		func() error {
			var err error
			last, err = s.Update(ctx, lan, Changes{Roles: []string{"server", "barista"}})
			return err
		},
	)
	wantCode(t, errs[0], "")
	wantCode(t, errs[1], "")
	if last.DisplayName != "Chị Lan" || !slices.Equal(last.Roles, []string{"barista", "server"}) || !last.Active {
		t.Errorf("nhân viên = %+v", last)
	}
}
