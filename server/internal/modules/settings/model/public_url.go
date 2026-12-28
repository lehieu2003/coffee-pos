package model

import (
	"regexp"
	"strconv"
	"strings"
)

// PublicURLMessage nói cách nhập đúng PublicURL.
const PublicURLMessage = "Phải là tên miền có dạng https://hoadon.example.com, không có dấu / ở cuối và không có đường dẫn"

// Tên miền có ít nhất hai phần và phần cuối bắt đầu bằng chữ, nên không nhận localhost và địa chỉ IPv4, kể cả dạng rút gọn
// như 127.1 mà trình duyệt vẫn hiểu.
var publicURL = regexp.MustCompile(
	`^https://((?:[A-Za-z0-9](?:[A-Za-z0-9-]{0,61}[A-Za-z0-9])?\.)+[A-Za-z](?:[A-Za-z0-9-]{0,61}[A-Za-z0-9])?)(?::([0-9]{1,5}))?$`)

// ValidPublicURL cho biết khách mở được url từ Internet. Rỗng là chưa có địa chỉ công khai.
func ValidPublicURL(url string) bool {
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
