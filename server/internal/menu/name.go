package menu

import (
	"strings"

	"golang.org/x/text/unicode/norm"
)

// NameKey đổi tên sang dạng dùng để so trùng, cho cột name_key: không phân biệt hoa thường, khoảng trắng thừa
// và dạng Unicode, nhưng vẫn phân biệt dấu.
func NameKey(name string) string {
	return strings.ToLower(strings.Join(strings.Fields(norm.NFC.String(name)), " "))
}
