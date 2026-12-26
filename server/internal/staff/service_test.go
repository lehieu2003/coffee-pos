package staff

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/lehieu2003/coffee-pos/server/internal/apierr"
	"github.com/lehieu2003/coffee-pos/server/internal/auth"
	"github.com/lehieu2003/coffee-pos/server/internal/dbtest"
)

const newPassword = "mật-khẩu-mới" //nolint:gosec // mật khẩu giả cho test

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

func addUser(t *testing.T, pool *pgxpool.Pool, username string, roles ...string) uuid.UUID {
	t.Helper()
	var id uuid.UUID
	err := pool.QueryRow(t.Context(),
		"INSERT INTO users (username, display_name, password_hash) VALUES ($1, $1, 'x') RETURNING id", username).Scan(&id)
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

// as trả về ctx của yêu cầu do nhân viên id gửi và đã qua bước xác thực.
func as(t *testing.T, id uuid.UUID) context.Context {
	t.Helper()
	return auth.WithSession(t.Context(), auth.Session{Principal: auth.Principal{StaffID: id}})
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

// inOrder ép các việc chen nhau: tất cả cùng bắt đầu và dừng ở khóa chung, rồi được chạy tiếp lần lượt.
// PostgreSQL trao khóa theo thứ tự chờ, nên kết quả không phụ thuộc may rủi.
func inOrder(t *testing.T, pool *pgxpool.Pool, calls ...func() error) []error {
	t.Helper()
	tx, err := pool.Begin(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(context.WithoutCancel(t.Context())) }()
	if _, err := tx.Exec(t.Context(), "SELECT pg_advisory_xact_lock(hashtextextended($1, 0))", lockKey); err != nil {
		t.Fatal(err)
	}
	results := make([]chan error, len(calls))
	for i, call := range calls {
		results[i] = make(chan error, 1)
		go func() { results[i] <- call() }()
		waitBlocked(t, pool, i+1)
	}
	if err := tx.Commit(t.Context()); err != nil {
		t.Fatal(err)
	}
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
			s := NewService(pool)
			a, b := addUser(t, pool, "an", "manager"), addUser(t, pool, "binh", "manager")
			firstTarget, secondTarget := b, a
			if tt.selfRemoval {
				firstTarget, secondTarget = a, b
			}
			ctxA, ctxB := as(t, a), as(t, b)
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
			s := NewService(pool)
			boss, removed := addUser(t, pool, "boss", "manager"), addUser(t, pool, "removed", "manager")
			addUser(t, pool, "khac", "manager")
			lan := addUser(t, pool, "lan", "cashier")
			bossCtx, ctx := as(t, boss), as(t, removed)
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

func TestChangesNeedCaller(t *testing.T) {
	t.Parallel()
	pool := newPool(t)
	id := addUser(t, pool, "lan", "manager")
	_, err := NewService(pool).Update(t.Context(), id, Changes{DisplayName: new("Lan")})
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
			s := NewService(pool)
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

			ctx, done := as(t, boss), make(chan error, 1)
			go func() { done <- change(ctx, s, lan) }()
			waitBlocked(t, pool, 1)
			if err := login.Commit(t.Context()); err != nil {
				t.Fatal(err)
			}
			if err := <-done; err != nil {
				t.Fatal(err)
			}
			if n := queryInt(t, pool, "SELECT count(*) FROM sessions"); n != 0 {
				t.Errorf("còn %d phiên", n)
			}
		})
	}
}

func TestConcurrentCreateSameUsername(t *testing.T) {
	t.Parallel()
	pool := newPool(t)
	s := NewService(pool)
	ctx := as(t, addUser(t, pool, "boss", "manager"))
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
	s := NewService(pool)
	ctx, lan := as(t, addUser(t, pool, "boss", "manager")), addUser(t, pool, "lan", "cashier")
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
