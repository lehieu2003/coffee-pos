// Package money đổi số tiền VND giữa số nguyên và chữ người dùng đọc, nhập.
package money

import (
	"errors"
	"regexp"
	"strconv"
	"strings"
)

// Max là giá lớn nhất mà hợp đồng API nhận.
const Max = 100_000_000

var (
	errFormat = errors.New("Nhập số tiền, như 35.000")         //nolint:staticcheck // Câu hiện cho người dùng.
	errRange  = errors.New("Giá phải từ 0 đến " + Format(Max)) //nolint:staticcheck // Câu hiện cho người dùng.

	// plain không nhận 000: đó là giá gõ dở, không phải 0đ.
	plain = regexp.MustCompile(`^(?:0|0*[1-9][0-9]*)$`)
	// grouped chỉ nhận nhóm đủ ba chữ số và một loại dấu, để 35.5 không bị hiểu thành 355 hay 35.
	grouped = regexp.MustCompile(`^[1-9][0-9]{0,2}(?:(?:\.[0-9]{3})+|(?:,[0-9]{3})+|(?: [0-9]{3})+)$`)
	// unit là đơn vị tiền đứng cuối.
	unit = regexp.MustCompile(`(?i)\s*(?:đ|₫|vnd|vnđ)$`)
	// thousands là cách viết tắt 35k. Có dấu phân nhóm thì không nhận, vì 3.5k và 35.000k không rõ là bao nhiêu.
	thousands = regexp.MustCompile(`^([1-9][0-9]*) ?[kK]$`)
	// spaces là các dấu cách không ngắt mà bàn phím và bảng tính hay chèn vào số.
	spaces = strings.NewReplacer("\u00a0", " ", "\u202f", " ", "\u2009", " ")
)

// Format trả về số tiền dạng 35.000đ.
func Format(n int64) string {
	digits, sign := strconv.FormatInt(n, 10), ""
	if n < 0 {
		digits, sign = digits[1:], "-"
	}
	for i := len(digits) - 3; i > 0; i -= 3 {
		digits = digits[:i] + "." + digits[i:]
	}
	return sign + digits + "đ"
}

// Parse đọc giá người dùng nhập, như 35000, 35.000, 35,000, 35 000, 35k, 35.000đ hoặc 35.000 VND. Cách viết không rõ
// là bao nhiêu, như 35.5 hay 35.000,00, là lỗi. Lỗi là câu tiếng Việt hiện được ngay dưới ô.
func Parse(text string) (int64, error) {
	text = strings.TrimSpace(spaces.Replace(text))
	text = unit.ReplaceAllString(text, "")
	text = thousands.ReplaceAllString(text, "${1}000")
	if !plain.MatchString(text) && !grouped.MatchString(text) {
		return 0, errFormat
	}
	n, err := strconv.ParseInt(strings.NewReplacer(".", "", ",", "", " ", "").Replace(text), 10, 64)
	if err != nil || n > Max {
		return 0, errRange
	}
	return n, nil
}
