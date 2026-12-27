package events_test

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/lehieu2003/coffee-pos/server/internal/db"
	"github.com/lehieu2003/coffee-pos/server/internal/dbtest"
	"github.com/lehieu2003/coffee-pos/server/internal/events"
)

const patience = 10 * time.Second

// start chạy một Hub như một tiến trình server, và chờ đến khi nó nghe được database.
func start(t *testing.T, pool *pgxpool.Pool) *events.Hub {
	t.Helper()
	h := events.NewHub(pool, slog.New(slog.DiscardHandler))
	waiting := follow(t, h, uuid.New())
	defer waiting.Close()
	ctx, stop := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() {
		defer close(done)
		h.Run(ctx)
	}()
	t.Cleanup(func() {
		stop()
		<-done
	})
	want(t, waiting, all...)
	return h
}

// all là mọi topic theo thứ tự của Take.
var all = []string{events.Menu, events.Orders, events.Settings, events.Shifts}

func follow(t *testing.T, h *events.Hub, staff uuid.UUID) *events.Stream {
	t.Helper()
	s, err := h.Subscribe(staff)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	return s
}

func want(t *testing.T, s *events.Stream, topics ...string) {
	t.Helper()
	select {
	case <-s.Ready():
	case <-time.After(patience):
		t.Fatalf("không thấy %v", topics)
	}
	if got := s.Take(); !slices.Equal(got, topics) {
		t.Fatalf("nhận %v, cần %v", got, topics)
	}
}

func notify(t *testing.T, pool *pgxpool.Pool, topics ...string) {
	t.Helper()
	err := db.InTx(t.Context(), pool, func(tx pgx.Tx) error {
		for _, topic := range topics {
			if err := events.Notify(t.Context(), tx, topic); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestNotifyArrivesOnlyAfterCommit(t *testing.T) {
	t.Parallel()
	pool := dbtest.New(t)
	s := follow(t, start(t, pool), uuid.New())

	rolledBack := errors.New("bỏ")
	err := db.InTx(t.Context(), pool, func(tx pgx.Tx) error {
		if err := events.Notify(t.Context(), tx, events.Menu); err != nil {
			t.Error(err)
		}
		return rolledBack
	})
	if !errors.Is(err, rolledBack) {
		t.Fatal(err)
	}
	err = db.InTx(t.Context(), pool, func(tx pgx.Tx) error {
		if err := events.Notify(t.Context(), tx, events.Orders); err != nil {
			return err
		}
		select {
		case <-s.Ready():
			t.Errorf("nhận %v trước khi commit", s.Take())
		case <-time.After(300 * time.Millisecond):
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	// Topic của transaction bị bỏ cũng không đến.
	want(t, s, events.Orders)
}

func TestNotifyRejectsUnknownTopic(t *testing.T) {
	t.Parallel()
	pool := dbtest.New(t)
	err := db.InTx(t.Context(), pool, func(tx pgx.Tx) error { return events.Notify(t.Context(), tx, "la") })
	if err == nil {
		t.Error("topic lạ được nhận")
	}
}

// Hai tiến trình server dùng chung database: máy nối vào bên nào cũng thấy.
func TestNotifyReachesOtherProcess(t *testing.T) {
	t.Parallel()
	pool := dbtest.New(t)
	staff := uuid.New()
	first, second := follow(t, start(t, pool), staff), follow(t, start(t, pool), staff)
	notify(t, pool, events.Settings)
	want(t, first, events.Settings)
	want(t, second, events.Settings)
}

// Không ai phải chờ một luồng không đọc, và những gì nó chưa đọc được gộp lại.
func TestSlowStreamDoesNotBlockOthers(t *testing.T) {
	t.Parallel()
	pool := dbtest.New(t)
	h := start(t, pool)
	slow, fast := follow(t, h, uuid.New()), follow(t, h, uuid.New())
	for range 100 {
		notify(t, pool, events.Menu)
		want(t, fast, events.Menu)
		notify(t, pool, events.Orders)
		want(t, fast, events.Orders)
	}
	want(t, slow, events.Menu, events.Orders)
	select {
	case <-slow.Ready():
		t.Errorf("còn %v sau khi đã đọc", slow.Take())
	case <-time.After(200 * time.Millisecond):
	}
}

// Mất kết nối LISTEN thì có thể đã lỡ sự kiện, nên nối lại xong phải báo mọi topic.
func TestListenReconnectAnnouncesEverything(t *testing.T) {
	t.Parallel()
	pool := dbtest.New(t)
	s := follow(t, start(t, pool), uuid.New())
	const listeners = "FROM pg_stat_activity WHERE datname = current_database() AND query LIKE 'LISTEN%'"
	var n int
	if err := pool.QueryRow(t.Context(), "SELECT count(pg_terminate_backend(pid)) "+listeners).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Fatalf("có %d kết nối LISTEN, cần 1", n)
	}
	want(t, s, all...)
	notify(t, pool, events.Orders)
	want(t, s, events.Orders)
}

// Quán vắng khách thì lâu mới có lời báo; việc hỏi thăm trong lúc đó không được làm hỏng hay đổi kết nối.
func TestQuietConnectionStaysUsable(t *testing.T) {
	t.Parallel()
	pool := dbtest.New(t)
	h := events.NewHub(pool, slog.New(slog.DiscardHandler))
	h.SetCheckEvery(20 * time.Millisecond)
	s := follow(t, h, uuid.New())
	ctx, stop := context.WithCancel(t.Context())
	defer stop()
	go h.Run(ctx)
	want(t, s, all...)
	time.Sleep(500 * time.Millisecond)
	notify(t, pool, events.Orders)
	want(t, s, events.Orders)
}

// Mọi luồng dùng chung một kết nối LISTEN và không giữ kết nối nào của pool.
func TestStreamsShareOneConnection(t *testing.T) {
	t.Parallel()
	pool := dbtest.New(t)
	h := start(t, pool)
	for range 50 {
		follow(t, h, uuid.New())
	}
	var n int
	err := pool.QueryRow(t.Context(),
		"SELECT count(*) FROM pg_stat_activity WHERE datname = current_database() AND pid <> pg_backend_pid() AND query LIKE 'LISTEN%'").Scan(&n)
	if err != nil {
		t.Fatal(err)
	}
	if held := pool.Stat().AcquiredConns(); n != 1 || held != 0 {
		t.Errorf("%d kết nối LISTEN, pool đang cho mượn %d", n, held)
	}
}

// Quá giới hạn thì luồng cũ nhất của chính người đó đóng, vì nó thường là luồng chết của máy vừa nối lại.
func TestLimitClosesOldestOfSameStaff(t *testing.T) {
	t.Parallel()
	h := start(t, dbtest.New(t))
	lan := uuid.New()
	other := follow(t, h, uuid.New())
	streams := make([]*events.Stream, 0, events.MaxPerStaff+1)
	for range events.MaxPerStaff + 1 {
		streams = append(streams, follow(t, h, lan))
	}
	closed := func(s *events.Stream) bool {
		select {
		case <-s.Done():
			return true
		default:
			return false
		}
	}
	for i, s := range streams {
		if closed(s) != (i == 0) {
			t.Errorf("luồng %d: đóng = %v", i, closed(s))
		}
	}
	if closed(other) {
		t.Error("luồng của người khác bị đóng")
	}
	// Đóng rồi thì trả lại chỗ.
	streams[1].Close()
	follow(t, h, lan)
	if closed(streams[2]) {
		t.Error("luồng đã đóng vẫn bị tính")
	}
}

func TestStopClosesStreams(t *testing.T) {
	t.Parallel()
	h := events.NewHub(dbtest.New(t), slog.New(slog.DiscardHandler))
	ctx, stop := context.WithCancel(t.Context())
	finished := make(chan struct{})
	s := follow(t, h, uuid.New())
	go func() {
		h.Run(ctx)
		close(finished)
	}()
	want(t, s, all...)
	stop()
	for name, done := range map[string]<-chan struct{}{"luồng": s.Done(), "Run": finished} {
		select {
		case <-done:
		case <-time.After(patience):
			t.Fatalf("%s không dừng", name)
		}
	}
	if _, err := h.Subscribe(uuid.New()); !errors.Is(err, events.ErrClosed) {
		t.Errorf("mở luồng sau khi dừng: %v", err)
	}
}
