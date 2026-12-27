package dbtest

import (
	"bytes"
	"context"
	"net"
	"sync/atomic"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
)

// LostCommit là cách câu trả lời của lệnh commit bị mất. Cả hai cách đều để PostgreSQL commit xong.
type LostCommit int32

const (
	// CommitDisconnects ngắt kết nối ngay trước khi câu trả lời đến.
	CommitDisconnects LostCommit = iota + 1
	// CommitHangs không bao giờ trả lời, cho đến khi ctx hết hạn.
	CommitHangs
)

// CommitFault làm mất câu trả lời của lần commit kế tiếp.
type CommitFault struct {
	next atomic.Int32
}

// Arm đặt cách mất cho lần commit kế tiếp của pool. Các lần sau đó bình thường.
func (f *CommitFault) Arm(how LostCommit) { f.next.Store(int32(how)) }

// WithCommitFault trả về pool khác đến cùng database, có thể làm mất câu trả lời của commit.
func WithCommitFault(t *testing.T, pool *pgxpool.Pool) (*pgxpool.Pool, *CommitFault) {
	t.Helper()
	fault, cfg := &CommitFault{}, pool.Config()
	dial := cfg.ConnConfig.DialFunc
	cfg.ConnConfig.DialFunc = func(ctx context.Context, network, address string) (net.Conn, error) {
		conn, err := dial(ctx, network, address)
		if err != nil {
			return nil, err
		}
		return &faultyConn{Conn: conn, fault: fault}, nil
	}
	faulty, err := pgxpool.NewWithConfig(t.Context(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(faulty.Close)
	return faulty, fault
}

type faultyConn struct {
	net.Conn
	fault *CommitFault
	lost  atomic.Int32
}

func (c *faultyConn) Write(p []byte) (int, error) {
	// pgx gửi đúng chữ này; câu SQL của server không có chữ commit thường.
	if bytes.Contains(p, []byte("commit\x00")) {
		c.lost.Store(c.fault.next.Swap(0))
	}
	return c.Conn.Write(p)
}

func (c *faultyConn) Read(p []byte) (int, error) {
	for {
		n, err := c.Conn.Read(p)
		how := LostCommit(c.lost.Load())
		if how == 0 || err != nil {
			return n, err
		}
		// Đã có câu trả lời nghĩa là PostgreSQL đã commit xong.
		if how == CommitDisconnects {
			_ = c.Close()
			return 0, net.ErrClosed
		}
	}
}
