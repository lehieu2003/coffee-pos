package menu

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// readImage trả về nội dung ảnh, hoặc not_found khi ảnh đã bị đổi hoặc bỏ.
func readImage(ctx context.Context, pool *pgxpool.Pool, id uuid.UUID) ([]byte, error) {
	var content []byte
	err := pool.QueryRow(ctx, "SELECT content FROM product_images WHERE id = $1", id).Scan(&content)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, notFound("ảnh")
	}
	return content, err
}

// replaceImage xóa ảnh cũ của món và thêm content dưới một mã mới. content nil thì chỉ xóa, và mã trả về là nil.
func replaceImage(ctx context.Context, tx pgx.Tx, product uuid.UUID, content []byte) (*uuid.UUID, error) {
	if _, err := tx.Exec(ctx, "DELETE FROM product_images WHERE product_id = $1", product); err != nil || content == nil {
		return nil, err
	}
	var id uuid.UUID
	err := tx.QueryRow(ctx, "INSERT INTO product_images (product_id, content) VALUES ($1, $2) RETURNING id", product, content).Scan(&id)
	return &id, err
}
