// Package db mở kết nối PostgreSQL, chạy migration và transaction.
package db

import (
	"context"
	"embed"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
	"github.com/pressly/goose/v3/lock"
)

//go:embed migrations/*.sql
var migrations embed.FS

// Lỗi gốc của pgx có thể chứa một phần mật khẩu, nên không được bọc lại.
var errInvalidURL = errors.New("DATABASE_URL không hợp lệ")

// Open mở pool và kiểm tra kết nối. Giờ đọc từ database là UTC.
func Open(ctx context.Context, url string) (*pgxpool.Pool, error) {
	cfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		return nil, errInvalidURL
	}
	cfg.AfterConnect = func(_ context.Context, conn *pgx.Conn) error {
		conn.TypeMap().RegisterType(&pgtype.Type{
			Name:  "timestamptz",
			OID:   pgtype.TimestamptzOID,
			Codec: &pgtype.TimestamptzCodec{ScanLocation: time.UTC},
		})
		return nil
	}

	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, fmt.Errorf("mở database: %w", err)
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("kết nối database: %w", err)
	}
	return pool, nil
}

// Migrate đưa database lên schema mới nhất. Nhiều tiến trình gọi cùng lúc thì chạy lần lượt.
func Migrate(ctx context.Context, url string) error {
	// Đọc như Open, để tham số của pool trong URL không bị gửi đến PostgreSQL.
	cfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		return errInvalidURL
	}
	conn := stdlib.OpenDB(*cfg.ConnConfig)
	defer func() { _ = conn.Close() }()

	files, err := fs.Sub(migrations, "migrations")
	if err != nil {
		return err
	}
	// Thử lấy khóa mỗi giây, tối đa 5 phút.
	locker, err := lock.NewPostgresSessionLocker(lock.WithLockTimeout(1, 300))
	if err != nil {
		return err
	}
	provider, err := goose.NewProvider(goose.DialectPostgres, conn, files, goose.WithSessionLocker(locker))
	if err != nil {
		return fmt.Errorf("đọc migration: %w", err)
	}
	if _, err := provider.Up(ctx); err != nil {
		return fmt.Errorf("chạy migration: %w", err)
	}
	return nil
}

// IsUnavailable cho biết err là do không kết nối được đến PostgreSQL hoặc nó đang không nhận việc,
// chứ không phải do câu SQL. Thử lại sau có thể được.
func IsUnavailable(err error) bool {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		switch pgErr.Code {
		case "57P01", "57P02", "57P03", "53300": // đang tắt, bị sập, đang khởi động, hết chỗ kết nối
			return true
		}
		return strings.HasPrefix(pgErr.Code, "08") // lỗi kết nối
	}
	var (
		connectErr *pgconn.ConnectError
		netErr     net.Error
	)
	return errors.As(err, &connectErr) || errors.As(err, &netErr) ||
		errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF)
}

// IsLockFailure cho biết PostgreSQL đã hủy câu lệnh vì deadlock (40P01) hoặc quá lock_timeout (55P03). Transaction đã
// bị hủy và gửi lại sau có thể được.
func IsLockFailure(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && (pgErr.Code == "40P01" || pgErr.Code == "55P03")
}

// ErrCommitUnclear nghĩa là lệnh commit đã gửi nhưng không biết PostgreSQL đã ghi hay chưa. Người gọi không được coi là chưa ghi:
// API trả 500 internal, để app đọc lại hoặc gửi lại bằng cùng Idempotency-Key.
var ErrCommitUnclear = errors.New("không rõ transaction đã ghi hay chưa")

// commitError là ErrCommitUnclear kèm nguyên nhân để ghi log. Nó cố ý không có Unwrap, vì nguyên nhân thường là mất kết nối
// hoặc hết giờ, thứ mà ở chỗ khác nghĩa là chắc chắn chưa ghi.
type commitError struct{ cause error }

func (e *commitError) Error() string        { return fmt.Sprintf("commit: %v: %v", ErrCommitUnclear, e.cause) }
func (e *commitError) Is(target error) bool { return target == ErrCommitUnclear }

// commitUnclear cho biết sau lỗi err của lệnh commit thì transaction có thể đã được ghi.
func commitUnclear(err error) bool {
	if errors.Is(err, pgx.ErrTxCommitRollback) || pgconn.SafeToRetry(err) {
		// PostgreSQL báo đã rollback, hoặc lệnh chưa được gửi đi.
		return false
	}
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) {
		return true
	}
	// ERROR nghĩa là transaction đã bị hủy, như khi vi phạm ràng buộc hoãn. Lớp 08 và 57 là mất kết nối hoặc server bị dừng,
	// 40003 là không rõ kết quả, còn FATAL và PANIC thì kết nối đã đứt.
	return pgErr.SeverityUnlocalized != "ERROR" || pgErr.Code == "40003" ||
		strings.HasPrefix(pgErr.Code, "08") || strings.HasPrefix(pgErr.Code, "57")
}

// InTx chạy fn trong một transaction: fn trả nil thì commit, trả lỗi hoặc panic thì rollback. Lỗi lúc commit mà không rõ đã
// ghi hay chưa thì errors.Is(err, ErrCommitUnclear); mọi lỗi khác là chắc chắn chưa ghi.
func InTx(ctx context.Context, pool *pgxpool.Pool, fn func(pgx.Tx) error) error {
	committing := false
	err := pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		err := fn(tx)
		committing = err == nil
		return err
	})
	if err != nil && committing && commitUnclear(err) {
		return &commitError{err}
	}
	return err
}
