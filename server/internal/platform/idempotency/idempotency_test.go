package idempotency

import (
	"context"
	"errors"
	"net/http"
	"reflect"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/lehieu2003/coffee-pos/server/internal/apierr"
	"github.com/lehieu2003/coffee-pos/server/internal/auth"
	"github.com/lehieu2003/coffee-pos/server/internal/platform/dbtest"
)

type result struct {
	ID   int64      `json:"id"`
	Name string     `json:"name"`
	At   time.Time  `json:"at"`
	Note *string    `json:"note,omitempty"`
	List []int64    `json:"list"`
	By   *uuid.UUID `json:"by"`
}

// newPool trả về database có bảng làm việc riêng của test.
func newPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	pool := dbtest.New(t)
	if _, err := pool.Exec(t.Context(), "CREATE TABLE work (id bigint GENERATED ALWAYS AS IDENTITY, name text)"); err != nil {
		t.Fatal(err)
	}
	return pool
}

func staff(t *testing.T, pool *pgxpool.Pool, username string) context.Context {
	t.Helper()
	var id uuid.UUID
	err := pool.QueryRow(t.Context(),
		"INSERT INTO users (username, display_name, password_hash) VALUES ($1, $1, 'x') RETURNING id", username).Scan(&id)
	if err != nil {
		t.Fatal(err)
	}
	return auth.WithSession(t.Context(), auth.Session{Principal: auth.Principal{StaffID: id}})
}

// insert là việc ghi mẫu: mỗi lần chạy thêm một dòng.
func insert(ctx context.Context, name string) func(pgx.Tx) (result, error) {
	return func(tx pgx.Tx) (result, error) {
		r := result{Name: name, At: time.Now(), List: []int64{1 << 53, 9007199254740993}}
		err := tx.QueryRow(ctx, "INSERT INTO work (name) VALUES ($1) RETURNING id", name).Scan(&r.ID)
		return r, err
	}
}

func count(t *testing.T, pool *pgxpool.Pool, table string) int {
	t.Helper()
	var n int
	if err := pool.QueryRow(t.Context(), "SELECT count(*) FROM "+pgx.Identifier{table}.Sanitize()).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func wantConflict(t *testing.T, what string, err error) {
	t.Helper()
	var e apierr.Error
	if !errors.As(err, &e) || e.Code != apierr.CodeIdempotencyConflict || e.Status != http.StatusConflict {
		t.Errorf("%s: lỗi = %v, cần idempotency_conflict", what, err)
	}
}

func TestSecondCallReturnsFirstResult(t *testing.T) {
	t.Parallel()
	pool := newPool(t)
	ctx, key := staff(t, pool, "lan"), uuid.New()
	first, err := Do(ctx, pool, key, "createThing", "a", insert(ctx, "a"))
	if err != nil {
		t.Fatal(err)
	}
	second, err := Do(ctx, pool, key, "createThing", "a", func(pgx.Tx) (result, error) {
		t.Error("việc đã xong bị làm lại")
		return result{}, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if first.ID == 0 || !reflect.DeepEqual(first, second) {
		t.Errorf("lần đầu %+v, lần sau %+v", first, second)
	}
	if n := count(t, pool, "work"); n != 1 {
		t.Errorf("có %d dòng, cần 1", n)
	}
}

func TestDifferentRequestConflicts(t *testing.T) {
	t.Parallel()
	pool := newPool(t)
	ctx, key := staff(t, pool, "lan"), uuid.New()
	if _, err := Do(ctx, pool, key, "createThing", "a", insert(ctx, "a")); err != nil {
		t.Fatal(err)
	}
	_, err := Do(ctx, pool, key, "createThing", "b", insert(ctx, "b"))
	wantConflict(t, "khác nội dung", err)
	_, err = Do(ctx, pool, key, "updateThing", "a", insert(ctx, "a"))
	wantConflict(t, "khác operation", err)
	if n := count(t, pool, "work"); n != 1 {
		t.Errorf("có %d dòng, cần 1", n)
	}
}

func TestFailureDoesNotUseKey(t *testing.T) {
	t.Parallel()
	pool := newPool(t)
	ctx, key := staff(t, pool, "lan"), uuid.New()
	failed := errors.New("bị từ chối")
	_, err := Do(ctx, pool, key, "createThing", "a", func(tx pgx.Tx) (result, error) {
		r, err := insert(ctx, "a")(tx)
		return r, errors.Join(err, failed)
	})
	if !errors.Is(err, failed) || count(t, pool, "work") != 0 || count(t, pool, "idempotency_keys") != 0 {
		t.Fatalf("lỗi = %v; việc dở phải bị bỏ", err)
	}
	if _, err := Do(ctx, pool, key, "createThing", "b", insert(ctx, "b")); err != nil {
		t.Errorf("khóa của lần bị từ chối phải dùng lại được: %v", err)
	}
}

func TestKeyBelongsToStaff(t *testing.T) {
	t.Parallel()
	pool := newPool(t)
	lan, minh, key := staff(t, pool, "lan"), staff(t, pool, "minh"), uuid.New()
	first, err := Do(lan, pool, key, "createThing", "a", insert(lan, "a"))
	if err != nil {
		t.Fatal(err)
	}
	second, err := Do(minh, pool, key, "createThing", "b", insert(minh, "b"))
	if err != nil || second.ID == first.ID || second.Name != "b" {
		t.Errorf("người khác nhận %+v, %v", second, err)
	}
	if _, err := Do(t.Context(), pool, key, "createThing", "a", insert(lan, "a")); !errors.Is(err, auth.ErrUnauthenticated) {
		t.Errorf("chưa đăng nhập: %v", err)
	}
}

// Yêu cầu sau phải chờ yêu cầu đầu: nhận kết quả của nó nếu xong, tự làm nếu nó bị từ chối.
func TestConcurrentCallsWait(t *testing.T) {
	t.Parallel()
	for name, failFirst := range map[string]bool{"yêu cầu đầu xong": false, "yêu cầu đầu bị từ chối": true} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			pool := newPool(t)
			ctx, key := staff(t, pool, "lan"), uuid.New()
			started, finish := make(chan struct{}), make(chan struct{})
			failed := errors.New("bị từ chối")
			var wg sync.WaitGroup
			wg.Go(func() {
				_, err := Do(ctx, pool, key, "createThing", "a", func(tx pgx.Tx) (result, error) {
					close(started)
					<-finish
					if failFirst {
						return result{}, failed
					}
					return insert(ctx, "a")(tx)
				})
				if failFirst != errors.Is(err, failed) || !failFirst && err != nil {
					t.Errorf("yêu cầu đầu: %v", err)
				}
			})
			select {
			case <-started:
			case <-time.After(10 * time.Second):
				t.Fatal("việc không được chạy")
			}
			results := make(chan result, 3)
			for range cap(results) {
				wg.Go(func() {
					r, err := Do(ctx, pool, key, "createThing", "a", insert(ctx, "a"))
					if err != nil {
						t.Error(err)
					}
					results <- r
				})
			}
			select {
			case r := <-results:
				t.Errorf("không chờ yêu cầu đầu: %+v", r)
			case <-time.After(200 * time.Millisecond):
			}
			close(finish)
			wg.Wait()
			close(results)
			for r := range results {
				if r.Name != "a" || r.ID != 1 {
					t.Errorf("kết quả = %+v", r)
				}
			}
			if n := count(t, pool, "work"); n != 1 {
				t.Errorf("có %d dòng, cần 1", n)
			}
		})
	}
}

func TestCleanupKeepsSevenDays(t *testing.T) {
	t.Parallel()
	pool := newPool(t)
	ctx, old, recent := staff(t, pool, "lan"), uuid.New(), uuid.New()
	for key, age := range map[uuid.UUID]string{old: "7 days 1 minute", recent: "6 days 23 hours 59 minutes"} {
		if _, err := Do(ctx, pool, key, "createThing", "a", insert(ctx, "a")); err != nil {
			t.Fatal(err)
		}
		if _, err := pool.Exec(ctx, "UPDATE idempotency_keys SET created_at = now() - $2::interval WHERE key = $1", key, age); err != nil {
			t.Fatal(err)
		}
	}
	if err := Cleanup(ctx, pool); err != nil {
		t.Fatal(err)
	}
	var left uuid.UUID
	if err := pool.QueryRow(ctx, "SELECT key FROM idempotency_keys").Scan(&left); err != nil || left != recent || count(t, pool, "idempotency_keys") != 1 {
		t.Errorf("còn khóa %v, %v; cần %v", left, err, recent)
	}
}
