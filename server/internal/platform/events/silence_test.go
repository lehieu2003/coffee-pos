package events_test

import (
	"context"
	"log/slog"
	"net"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/lehieu2003/coffee-pos/server/internal/platform/dbtest"
	"github.com/lehieu2003/coffee-pos/server/internal/platform/events"
)

// mutable là kết nối có thể chết im lặng, như khi rút dây mạng: ghi vẫn "được", còn đọc thì không bao giờ có gì.
type mutable struct {
	net.Conn
	muted *atomic.Bool
}

func (c mutable) Read(p []byte) (int, error) {
	for {
		n, err := c.Conn.Read(p)
		if err != nil || !c.muted.Load() {
			return n, err
		}
	}
}

func (c mutable) Write(p []byte) (int, error) {
	if c.muted.Load() {
		return len(p), nil
	}
	return c.Conn.Write(p)
}

// Kết nối LISTEN chết mà không ai báo thì Hub phải tự nhận ra, nối lại và báo mọi topic.
func TestSilentlyDeadListenIsReplaced(t *testing.T) {
	t.Parallel()
	pool := dbtest.New(t)
	config := pool.Config()
	dial := config.ConnConfig.DialFunc
	dialed := make(chan *atomic.Bool, 10)
	config.ConnConfig.DialFunc = func(ctx context.Context, network, address string) (net.Conn, error) {
		conn, err := dial(ctx, network, address)
		if err != nil {
			return nil, err
		}
		muted := &atomic.Bool{}
		dialed <- muted
		return mutable{conn, muted}, nil
	}
	config.MinConns = 0
	watched, err := pgxpool.NewWithConfig(t.Context(), config)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(watched.Close)
	h := events.NewHub(watched, slog.New(slog.DiscardHandler))
	h.SetCheckEvery(100 * time.Millisecond)
	s := follow(t, h, uuid.New())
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
	want(t, s, all...)
	for len(dialed) > 0 { // Pool cũng có thể đã nối; chỉ kết nối đang có mới chết.
		(<-dialed).Store(true)
	}
	notify(t, pool, events.Orders) // Lời báo này bị lỡ.
	want(t, s, all...)
	notify(t, pool, events.Orders)
	want(t, s, events.Orders)
}
