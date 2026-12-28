package pgwork_test

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/lehieu2003/coffee-pos/server/internal/auth"
	"github.com/lehieu2003/coffee-pos/server/internal/platform/db"
	"github.com/lehieu2003/coffee-pos/server/internal/platform/dbtest"
	"github.com/lehieu2003/coffee-pos/server/internal/platform/events"
	"github.com/lehieu2003/coffee-pos/server/internal/platform/pgwork"
	"github.com/lehieu2003/coffee-pos/server/internal/work"
)

// shopTx là cổng mẫu, như business của một module khai báo.
type shopTx interface {
	work.Tx
	Rename(ctx context.Context, name string) error
}

type tx struct{ pgwork.Tx }

func (t tx) Rename(ctx context.Context, name string) error {
	_, err := t.Exec(ctx, "UPDATE settings SET shop_name = $1", name)
	return err
}

func bind(t pgwork.Tx) shopTx { return tx{t} }

var (
	_ work.Runner[shopTx]             = pgwork.Runner[shopTx]{}
	_ work.OnceRunner[shopTx, string] = pgwork.OnceRunner[shopTx, string]{}
)

// rename đổi tên quán, ghi nhật ký rồi báo topic.
func rename(ctx context.Context, t shopTx, name, topic string) error {
	return errors.Join(
		t.Rename(ctx, name),
		t.Record(ctx, work.Entry{Action: "test.rename", EntityType: "settings", EntityID: uuid.New(), After: name}),
		t.Notify(ctx, topic),
	)
}

func wantSaved(t *testing.T, what string, pool *pgxpool.Pool, name string, entries int) {
	t.Helper()
	var (
		gotName    string
		gotEntries int
	)
	err := pool.QueryRow(t.Context(), "SELECT shop_name, (SELECT count(*) FROM audit_logs) FROM settings").Scan(&gotName, &gotEntries)
	if err != nil || gotName != name || gotEntries != entries {
		t.Errorf("%s: tên %q và %d dòng nhật ký, %v; cần %q và %d", what, gotName, gotEntries, err, name, entries)
	}
}

// listen trả các topic đã báo từ lần gọi trước, và chờ đến khi có ít nhất một.
func listen(t *testing.T, pool *pgxpool.Pool) func() []string {
	t.Helper()
	hub := events.NewHub(pool, slog.New(slog.DiscardHandler))
	stream, err := hub.Subscribe(uuid.New(), uuid.New())
	if err != nil {
		t.Fatal(err)
	}
	ctx, stop := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() {
		defer close(done)
		hub.Run(ctx)
	}()
	t.Cleanup(func() {
		stop()
		<-done
	})
	take := func() []string {
		t.Helper()
		select {
		case <-stream.Ready():
			return slices.Sorted(slices.Values(stream.Take()))
		case <-time.After(10 * time.Second):
			t.Fatal("không nhận được lời báo")
			return nil
		}
	}
	take() // Hub báo mọi topic khi vừa nghe được.
	return take
}

func TestInTxKeepsEverythingTogether(t *testing.T) {
	t.Parallel()
	pool := dbtest.New(t)
	announced := listen(t, pool)
	runner, refused := pgwork.NewRunner(pool, bind), errors.New("bị từ chối")

	err := runner.InTx(t.Context(), func(s shopTx) error {
		return errors.Join(rename(t.Context(), s, "Bị hủy", work.TopicMenu), refused)
	})
	if !errors.Is(err, refused) {
		t.Errorf("lỗi = %v, cần lỗi của việc ghi", err)
	}
	wantSaved(t, "bị từ chối", pool, "Coffee POS", 0)

	func() {
		defer func() {
			if recover() == nil {
				t.Error("InTx nuốt mất panic")
			}
		}()
		_ = runner.InTx(t.Context(), func(s shopTx) error {
			if err := rename(t.Context(), s, "Bị hỏng", work.TopicOrders); err != nil {
				t.Error(err)
			}
			panic("hỏng giữa chừng")
		})
	}()
	wantSaved(t, "panic", pool, "Coffee POS", 0)
	if n := pool.Stat().AcquiredConns(); n != 0 {
		t.Errorf("panic còn giữ %d kết nối", n)
	}

	err = runner.InTx(t.Context(), func(s shopTx) error { return rename(t.Context(), s, "Quán Mây", work.TopicSettings) })
	if err != nil {
		t.Fatal(err)
	}
	wantSaved(t, "đã ghi", pool, "Quán Mây", 1)
	// PostgreSQL giữ thứ tự commit, nên lời báo của lần bị hủy nếu có thì đã đến trước.
	if got := announced(); !slices.Equal(got, []string{work.TopicSettings}) {
		t.Errorf("đã báo %v, cần chỉ %s", got, work.TopicSettings)
	}
}

func staff(t *testing.T, pool *pgxpool.Pool) context.Context {
	t.Helper()
	var id uuid.UUID
	err := pool.QueryRow(t.Context(),
		"INSERT INTO users (username, display_name, password_hash) VALUES ('lan', 'Lan', 'x') RETURNING id").Scan(&id)
	if err != nil {
		t.Fatal(err)
	}
	return auth.WithSession(t.Context(), auth.Session{Principal: auth.Principal{StaffID: id}})
}

func TestOnceRunsOnce(t *testing.T) {
	t.Parallel()
	pool := dbtest.New(t)
	ctx, key := staff(t, pool), uuid.New()
	runner, refused := pgwork.NewOnceRunner[shopTx, string](pool, bind), errors.New("bị từ chối")
	call := func(name string, result error) (string, error) {
		return runner.Once(ctx, key, "renameShop", "như nhau", func(s shopTx) (string, error) {
			return name, errors.Join(rename(ctx, s, name, work.TopicSettings), result)
		})
	}

	if _, err := call("Bị hủy", refused); !errors.Is(err, refused) {
		t.Errorf("lỗi = %v, cần lỗi của việc ghi", err)
	}
	wantSaved(t, "bị từ chối", pool, "Coffee POS", 0)
	for _, name := range []string{"Lần đầu", "Lần sau"} {
		if got, err := call(name, nil); err != nil || got != "Lần đầu" {
			t.Errorf("%s: kết quả %q, %v; cần kết quả của lần đầu", name, got, err)
		}
	}
	wantSaved(t, "gửi hai lần", pool, "Lần đầu", 1)
}

// Mất câu trả lời của commit thì business phải nhận đúng ErrCommitUnclear, để API không trả 503 "chắc chắn chưa ghi".
func TestUnclearCommitStaysUnclear(t *testing.T) {
	t.Parallel()
	pool := dbtest.New(t)
	ctx := staff(t, pool)
	faulty, fault := dbtest.WithCommitFault(t, pool)
	write := func(s shopTx) error { return rename(ctx, s, "Quán Mây", work.TopicSettings) }
	for name, run := range map[string]func() error{
		"InTx": func() error { return pgwork.NewRunner(faulty, bind).InTx(ctx, write) },
		"Once": func() error {
			_, err := pgwork.NewOnceRunner[shopTx, string](faulty, bind).Once(ctx, uuid.New(), "renameShop", "",
				func(s shopTx) (string, error) { return "", write(s) })
			return err
		},
	} {
		fault.Arm(dbtest.CommitDisconnects)
		if err := run(); !errors.Is(err, db.ErrCommitUnclear) || db.IsUnavailable(err) {
			t.Errorf("%s: lỗi = %v, cần ErrCommitUnclear", name, err)
		}
	}
	wantSaved(t, "PostgreSQL đã ghi", pool, "Quán Mây", 2)
}
