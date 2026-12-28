// Package repository lưu thông tin quán trong PostgreSQL.
package repository

import (
	"context"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/lehieu2003/coffee-pos/server/internal/modules/settings/business"
	"github.com/lehieu2003/coffee-pos/server/internal/modules/settings/model"
	"github.com/lehieu2003/coffee-pos/server/internal/platform/pgwork"
)

// Store là business.Store.
type Store struct {
	pgwork.Runner[business.Tx]
	pool *pgxpool.Pool
}

var _ business.Store = (*Store)(nil)

// New tạo Store dùng pool.
func New(pool *pgxpool.Pool) *Store {
	return &Store{pgwork.NewRunner(pool, func(t pgwork.Tx) business.Tx { return tx{t} }), pool}
}

// Bảng luôn có đúng một dòng.
const selectSettings = "SELECT id, shop_name, address, phone, receipt_footer, public_url, version FROM settings"

func scan(row pgx.Row) (s model.Settings, err error) {
	err = row.Scan(&s.ID, &s.ShopName, &s.Address, &s.Phone, &s.ReceiptFooter, &s.PublicURL, &s.Version)
	return s, err
}

// Get đọc thông tin quán.
func (s *Store) Get(ctx context.Context) (model.Settings, error) {
	return scan(s.pool.QueryRow(ctx, selectSettings))
}

// tx là business.Tx.
type tx struct{ pgwork.Tx }

func (t tx) Lock(ctx context.Context) (model.Settings, error) {
	return scan(t.QueryRow(ctx, selectSettings+" FOR NO KEY UPDATE"))
}

func (t tx) Save(ctx context.Context, s model.Settings) error {
	_, err := t.Exec(ctx, `UPDATE settings SET shop_name = $1, address = $2, phone = $3, receipt_footer = $4,
		public_url = $5, version = $6`, s.ShopName, s.Address, s.Phone, s.ReceiptFooter, s.PublicURL, s.Version)
	return err
}
