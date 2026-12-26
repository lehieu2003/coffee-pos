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

	plain = regexp.MustCompile(`^[0-9]+$`)
	// grouped chỉ nhận nhóm đủ ba chữ số và một loại dấu, để 35.5 không bị hiểu thành 355 hay 35.
	grouped = regexp.MustCompile(`^[1-9][0-9]{0,2}(?:(?:\.[0-9]{3})+|(?:,[0-9]{3})+)$`)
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

// Parse đọc giá người dùng nhập, như 35000, 35.000, 35,000 hoặc 35.000đ. Lỗi là câu tiếng Việt hiện được ngay dưới ô.
func Parse(text string) (int64, error) {
	text = strings.TrimSpace(text)
	for _, unit := range []string{"đ", "₫"} {
		if rest, ok := strings.CutSuffix(text, unit); ok {
			text = strings.TrimSpace(rest)
			break
		}
	}
	if !plain.MatchString(text) && !grouped.MatchString(text) {
		return 0, errFormat
	}
	n, err := strconv.ParseInt(strings.NewReplacer(".", "", ",", "").Replace(text), 10, 64)
	if err != nil || n > Max {
		return 0, errRange
	}
	return n, nil
}
