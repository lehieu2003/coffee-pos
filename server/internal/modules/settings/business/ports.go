package business

import (
	"context"

	"github.com/lehieu2003/coffee-pos/server/internal/modules/settings/model"
	"github.com/lehieu2003/coffee-pos/server/internal/work"
)

// Store là nơi lưu thông tin quán.
type Store interface {
	work.Runner[Tx]
	// Get đọc thông tin quán, không khóa.
	Get(ctx context.Context) (model.Settings, error)
}

// Tx là những việc Update làm trong transaction.
type Tx interface {
	work.Tx
	// Lock đọc thông tin quán và khóa nó đến hết transaction, nên hai lần sửa chạy lần lượt và lần sau thấy bản của lần trước.
	Lock(ctx context.Context) (model.Settings, error)
	// Save ghi đè thông tin quán. Phải gọi Lock trước.
	Save(ctx context.Context, s model.Settings) error
}
