package events

import (
	"context"
	"log/slog"
	"slices"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	checkEvery     = 10 * time.Second
	connectTimeout = 5 * time.Second
	minRetry       = 500 * time.Millisecond
	maxRetry       = 10 * time.Second
)

// Hub giữ một kết nối LISTEN cho cả tiến trình và chia lời báo cho các luồng đang mở.
type Hub struct {
	config *pgx.ConnConfig
	logger *slog.Logger
	// checkEvery là khoảng im lặng trước khi hỏi xem kết nối LISTEN còn sống không.
	checkEvery time.Duration

	mu      sync.Mutex
	streams map[uuid.UUID][]*Stream // theo nhân viên, cũ nhất đứng trước
	closed  bool
}

// NewHub tạo Hub nghe database của pool. Nó dùng kết nối riêng, không lấy chỗ của pool.
func NewHub(pool *pgxpool.Pool, logger *slog.Logger) *Hub {
	return &Hub{config: pool.Config().ConnConfig, logger: logger, checkEvery: checkEvery, streams: map[uuid.UUID][]*Stream{}}
}

// Run nghe database đến khi ctx bị hủy, rồi đóng mọi luồng. Mất kết nối thì tự nối lại. Gọi một lần.
func (h *Hub) Run(ctx context.Context) {
	defer h.close()
	retry := minRetry
	for {
		listened, err := h.listen(ctx)
		if ctx.Err() != nil {
			return
		}
		if listened {
			retry = minRetry
		}
		h.logger.WarnContext(ctx, "mất kết nối nghe thay đổi, sẽ nối lại", "retry_ms", retry.Milliseconds(), "error", err)
		select {
		case <-ctx.Done():
			return
		case <-time.After(retry):
		}
		retry = min(2*retry, maxRetry)
	}
}

// listen nghe trên một kết nối đến khi nó hỏng. listened là đã nghe được.
func (h *Hub) listen(ctx context.Context) (listened bool, err error) {
	connecting, cancel := context.WithTimeout(ctx, connectTimeout)
	defer cancel()
	conn, err := pgx.ConnectConfig(connecting, h.config.Copy())
	if err != nil {
		return false, err
	}
	defer func() {
		closing, cancel := context.WithTimeout(context.WithoutCancel(ctx), time.Second)
		defer cancel()
		_ = conn.Close(closing)
	}()
	if _, err := conn.Exec(connecting, "LISTEN "+channel); err != nil {
		return false, err
	}
	// Có thể đã lỡ lời báo trong lúc chưa nghe.
	h.announce(topics...)
	for {
		waiting, cancel := context.WithTimeout(ctx, h.checkEvery)
		n, err := conn.WaitForNotification(waiting)
		quiet := waiting.Err() != nil && ctx.Err() == nil
		cancel()
		switch {
		case err == nil:
			// Bản server mới hơn có thể báo topic mà bản này chưa biết.
			if slices.Contains(topics, n.Payload) {
				h.announce(n.Payload)
			}
		case quiet && !conn.IsClosed():
			// Kết nối đứt mà không ai báo, như khi mất mạng, thì chỉ hỏi mới biết.
			checking, cancel := context.WithTimeout(ctx, connectTimeout)
			err := conn.Ping(checking)
			cancel()
			if err != nil {
				return true, err
			}
		default:
			return true, err
		}
	}
}
