// Package pgwork viết các cổng của package work bằng PostgreSQL. repository của mỗi module nhúng Runner hoặc OnceRunner.
package pgwork

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/lehieu2003/coffee-pos/server/internal/audit"
	"github.com/lehieu2003/coffee-pos/server/internal/platform/db"
	"github.com/lehieu2003/coffee-pos/server/internal/platform/events"
	"github.com/lehieu2003/coffee-pos/server/internal/platform/idempotency"
	"github.com/lehieu2003/coffee-pos/server/internal/work"
)

// Tx là transaction đang chạy. repository nhúng nó rồi thêm các việc mà business của module cần.
type Tx struct{ pgx.Tx }

var _ work.Tx = Tx{}

// Record ghi nhật ký trong transaction này.
func (t Tx) Record(ctx context.Context, e work.Entry) error { return audit.Record(ctx, t.Tx, e) }

// Notify báo topic vừa đổi khi transaction này commit.
func (t Tx) Notify(ctx context.Context, topic string) error { return events.Notify(ctx, t.Tx, topic) }

// Runner là work.Runner. T là cổng Tx của module.
type Runner[T work.Tx] struct {
	pool *pgxpool.Pool
	bind func(Tx) T
}

// NewRunner tạo Runner dùng pool. bind gắn repository của module vào transaction đang chạy.
func NewRunner[T work.Tx](pool *pgxpool.Pool, bind func(Tx) T) Runner[T] {
	return Runner[T]{pool, bind}
}

// InTx chạy fn trong một transaction. Lỗi giữ nguyên ý nghĩa của db.InTx, kể cả db.ErrCommitUnclear.
func (r Runner[T]) InTx(ctx context.Context, fn func(T) error) error {
	return db.InTx(ctx, r.pool, func(tx pgx.Tx) error { return fn(r.bind(Tx{tx})) })
}

// OnceRunner là work.OnceRunner. T là cổng Tx của module, R là kết quả của việc ghi.
type OnceRunner[T work.Tx, R any] struct {
	pool *pgxpool.Pool
	bind func(Tx) T
}

// NewOnceRunner tạo OnceRunner như NewRunner.
func NewOnceRunner[T work.Tx, R any](pool *pgxpool.Pool, bind func(Tx) T) OnceRunner[T, R] {
	return OnceRunner[T, R]{pool, bind}
}

// Once chạy fn theo quy tắc của idempotency.Do.
func (r OnceRunner[T, R]) Once(
	ctx context.Context, key uuid.UUID, operation string, request any, fn func(T) (R, error),
) (R, error) {
	return idempotency.Do(ctx, r.pool, key, operation, request, func(tx pgx.Tx) (R, error) { return fn(r.bind(Tx{tx})) })
}
