// Package settings quản lý thông tin quán: tên, địa chỉ, chân hóa đơn và địa chỉ công khai của trang hóa đơn.
package settings

import (
	"context"
	"net/http"
	"regexp"
	"strconv"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/lehieu2003/coffee-pos/server/internal/apierr"
	"github.com/lehieu2003/coffee-pos/server/internal/audit"
	"github.com/lehieu2003/coffee-pos/server/internal/platform/db"
	"github.com/lehieu2003/coffee-pos/server/internal/platform/events"
)

// Settings là thông tin quán. Thẻ json dùng cho nhật ký.
type Settings struct {
	ID            uuid.UUID `json:"id"`
	ShopName      string    `json:"shop_name"`
	Address       string    `json:"address"`
	Phone         string    `json:"phone"`
	ReceiptFooter string    `json:"receipt_footer"`
	PublicURL     string    `json:"public_url"`
	Version       int64     `json:"version"`
}

// Input là nội dung khi sửa. Độ dài, ký tự và khoảng trắng hai đầu đã được httpapi kiểm tra; PublicURL được kiểm tra ở đây.
type Input struct {
	ShopName      string
	Address       string
	Phone         string
	ReceiptFooter string
	PublicURL     string
}

// PublicURLMessage nói cách nhập đúng PublicURL.
const PublicURLMessage = "Phải là tên miền có dạng https://hoadon.example.com, không có dấu / ở cuối và không có đường dẫn"

// Tên miền có ít nhất hai phần và phần cuối bắt đầu bằng chữ, nên không nhận localhost và địa chỉ IPv4, kể cả dạng rút gọn
// như 127.1 mà trình duyệt vẫn hiểu.
var publicURL = regexp.MustCompile(
	`^https://((?:[A-Za-z0-9](?:[A-Za-z0-9-]{0,61}[A-Za-z0-9])?\.)+[A-Za-z](?:[A-Za-z0-9-]{0,61}[A-Za-z0-9])?)(?::([0-9]{1,5}))?$`)

func validPublicURL(url string) bool {
	if url == "" {
		return true
	}
	parts := publicURL.FindStringSubmatch(url)
	if parts == nil || strings.HasSuffix(strings.ToLower(parts[1]), ".localhost") {
		return false
	}
	port, err := strconv.Atoi(parts[2])
	return parts[2] == "" || err == nil && port >= 1 && port <= 65535
}

// Service đọc và sửa thông tin quán. Quyền do httpapi kiểm tra.
type Service struct {
	pool *pgxpool.Pool
}

// NewService tạo Service dùng pool.
func NewService(pool *pgxpool.Pool) *Service { return &Service{pool} }

// Bảng luôn có đúng một dòng.
const selectSettings = "SELECT id, shop_name, address, phone, receipt_footer, public_url, version FROM settings"

func scan(row pgx.Row) (s Settings, err error) {
	err = row.Scan(&s.ID, &s.ShopName, &s.Address, &s.Phone, &s.ReceiptFooter, &s.PublicURL, &s.Version)
	return s, err
}

// Get trả về thông tin quán.
func (s *Service) Get(ctx context.Context) (Settings, error) {
	return scan(s.pool.QueryRow(ctx, selectSettings))
}

// Update thay toàn bộ thông tin quán nếu version vẫn là bản mới nhất.
func (s *Service) Update(ctx context.Context, version int64, in Input) (Settings, error) {
	if !validPublicURL(in.PublicURL) {
		return Settings{}, apierr.Error{
			Status: http.StatusBadRequest, Code: apierr.CodeInvalidRequest, Message: PublicURLMessage, Field: "public_url",
		}
	}
	var after Settings
	err := db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		before, err := scan(tx.QueryRow(ctx, selectSettings+" FOR NO KEY UPDATE"))
		if err != nil {
			return err
		}
		if before.Version != version {
			return apierr.Error{
				Status: http.StatusConflict, Code: apierr.CodeVersionConflict,
				Message: "Thông tin quán vừa được người khác sửa, hãy tải lại rồi sửa tiếp",
			}
		}
		after = Settings{
			ID: before.ID, ShopName: in.ShopName, Address: in.Address, Phone: in.Phone,
			ReceiptFooter: in.ReceiptFooter, PublicURL: in.PublicURL, Version: version + 1,
		}
		_, err = tx.Exec(ctx, `UPDATE settings SET shop_name = $1, address = $2, phone = $3, receipt_footer = $4,
			public_url = $5, version = $6`,
			after.ShopName, after.Address, after.Phone, after.ReceiptFooter, after.PublicURL, after.Version)
		if err != nil {
			return err
		}
		err = audit.Record(ctx, tx, audit.Entry{
			Action: "settings.update", EntityType: "settings", EntityID: before.ID, Before: before, After: after,
		})
		if err != nil {
			return err
		}
		return events.Notify(ctx, tx, events.Settings)
	})
	if err != nil {
		return Settings{}, err
	}
	return after, nil
}
