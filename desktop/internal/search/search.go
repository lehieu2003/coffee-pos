// Package search so chữ khi tìm trong danh sách: bỏ dấu, hoa thường và thứ tự từ.
package search

import (
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

// Fold đưa chữ về dạng để so khi tìm và xếp thứ tự: không dấu, chữ thường.
func Fold(text string) string {
	return strings.Map(func(r rune) rune {
		switch {
		case unicode.Is(unicode.Mn, r):
			return -1
		case r == 'đ' || r == 'Đ':
			return 'd'
		}
		return unicode.ToLower(r)
	}, norm.NFD.String(text))
}

// Matches cho biết text có đủ mọi từ của query không, bỏ qua dấu và thứ tự từ. Query trống thì luôn khớp.
func Matches(text, query string) bool {
	text = Fold(text)
	for word := range strings.FieldsSeq(Fold(query)) {
		if !strings.Contains(text, word) {
			return false
		}
	}
	return true
}
