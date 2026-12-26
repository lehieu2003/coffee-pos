// Package db mở kết nối PostgreSQL, chạy migration và transaction.
package db

import (
	"context"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"time"

	"github.com/jackc/pgx/v5"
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

// InTx chạy fn trong một transaction: fn trả nil thì commit, trả lỗi hoặc panic thì rollback.
func InTx(ctx context.Context, pool *pgxpool.Pool, fn func(pgx.Tx) error) error {
	return pgx.BeginFunc(ctx, pool, fn)
}
