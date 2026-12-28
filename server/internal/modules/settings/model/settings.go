// Package model là thông tin quán: tên, địa chỉ, chân hóa đơn và địa chỉ công khai của trang hóa đơn.
package model

import "github.com/google/uuid"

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

// Input là nội dung khi sửa. Độ dài, ký tự và khoảng trắng hai đầu đã được httpapi kiểm tra; PublicURL được business kiểm tra.
type Input struct {
	ShopName      string
	Address       string
	Phone         string
	ReceiptFooter string
	PublicURL     string
}
