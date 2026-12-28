// Package business là các use case đọc và sửa thông tin quán.
package business

import (
	"context"

	"github.com/lehieu2003/coffee-pos/server/internal/apierr"
	"github.com/lehieu2003/coffee-pos/server/internal/modules/settings/model"
	"github.com/lehieu2003/coffee-pos/server/internal/work"
)

// Service đọc và sửa thông tin quán. Quyền do httpapi kiểm tra.
type Service struct {
	store Store
}

// NewService tạo Service dùng store.
func NewService(store Store) *Service { return &Service{store} }

// Get trả về thông tin quán.
func (s *Service) Get(ctx context.Context) (model.Settings, error) { return s.store.Get(ctx) }

// Update thay toàn bộ thông tin quán nếu version vẫn là bản mới nhất.
func (s *Service) Update(ctx context.Context, version int64, in model.Input) (model.Settings, error) {
	if !model.ValidPublicURL(in.PublicURL) {
		return model.Settings{}, apierr.Error{Code: apierr.CodeInvalidRequest, Message: model.PublicURLMessage, Field: "public_url"}
	}
	var after model.Settings
	err := s.store.InTx(ctx, func(tx Tx) error {
		before, err := tx.Lock(ctx)
		if err != nil {
			return err
		}
		if before.Version != version {
			return apierr.Error{
				Code: apierr.CodeVersionConflict, Message: "Thông tin quán vừa được người khác sửa, hãy tải lại rồi sửa tiếp",
			}
		}
		after = model.Settings{
			ID: before.ID, ShopName: in.ShopName, Address: in.Address, Phone: in.Phone,
			ReceiptFooter: in.ReceiptFooter, PublicURL: in.PublicURL, Version: version + 1,
		}
		if err := tx.Save(ctx, after); err != nil {
			return err
		}
		err = tx.Record(ctx, work.Entry{
			Action: "settings.update", EntityType: "settings", EntityID: before.ID, Before: before, After: after,
		})
		if err != nil {
			return err
		}
		return tx.Notify(ctx, work.TopicSettings)
	})
	if err != nil {
		return model.Settings{}, err
	}
	return after, nil
}
