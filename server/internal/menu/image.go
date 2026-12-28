package menu

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/lehieu2003/coffee-pos/server/internal/audit"
)

// ProductImage trả về nội dung JPEG của một ảnh. Nội dung của một mã không bao giờ đổi.
func (s *Service) ProductImage(ctx context.Context, id uuid.UUID) ([]byte, error) {
	return readImage(ctx, s.pool, id)
}

// SetProductImage thêm hoặc đổi ảnh của món nếu version vẫn là bản mới nhất. data là file người dùng chọn; chỉ bản đã đổi
// bằng convertImage được lưu.
func (s *Service) SetProductImage(ctx context.Context, id uuid.UUID, version int64, data []byte) (Product, error) {
	// Đổi ảnh trước khi mở transaction, để không giữ khóa của món trong lúc đó.
	content, err := s.convert(ctx, data)
	if err != nil {
		return Product{}, err
	}
	return s.changeImage(ctx, id, version, content)
}

// RemoveProductImage bỏ ảnh của món nếu version vẫn là bản mới nhất. Món vốn không có ảnh thì không có gì đổi.
func (s *Service) RemoveProductImage(ctx context.Context, id uuid.UUID, version int64) (Product, error) {
	return s.changeImage(ctx, id, version, nil)
}

// changeImage thay ảnh của món bằng content, hoặc bỏ ảnh khi content là nil.
func (s *Service) changeImage(ctx context.Context, id uuid.UUID, version int64, content []byte) (Product, error) {
	var p Product
	err := s.write(ctx, func(tx pgx.Tx) error {
		if err := lock(ctx, tx, lockProduct, "món", id); err != nil {
			return err
		}
		var err error
		if p, err = readOne(ctx, tx, readProducts, true, id, "món"); err != nil {
			return err
		}
		if p.Version != version {
			return versionConflict("Món")
		}
		before := p.ImageID
		if before == nil && content == nil {
			return nil
		}
		if p.ImageID, err = replaceImage(ctx, tx, id, content); err != nil {
			return err
		}
		p.Version++
		if _, err := tx.Exec(ctx, "UPDATE products SET version = $2 WHERE id = $1", id, p.Version); err != nil {
			return err
		}
		return audit.Record(ctx, tx, audit.Entry{
			Action: "product.image", EntityType: "product", EntityID: id,
			Before: map[string]*uuid.UUID{"image_id": before}, After: map[string]*uuid.UUID{"image_id": p.ImageID},
		})
	})
	return p, err
}

// convert chờ đến lượt rồi đổi ảnh.
func (s *Service) convert(ctx context.Context, data []byte) ([]byte, error) {
	select {
	case s.converting <- struct{}{}:
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	defer func() { <-s.converting }()
	return convertImage(ctx, data)
}
