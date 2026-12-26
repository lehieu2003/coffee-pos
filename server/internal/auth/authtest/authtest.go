// Package authtest giúp test của các package khác dùng auth mà không phụ thuộc tốc độ máy.
package authtest

import (
	"time"

	"github.com/lehieu2003/coffee-pos/server/internal/auth"
)

// NewHasher tạo bộ băm nhẹ và chờ lâu, riêng cho một test. Bộ băm chung của tiến trình chỉ chờ 5 giây, nên các
// test chạy song song trên máy chậm sẽ làm nhau nhận 503.
func NewHasher() *auth.Hasher {
	return auth.NewHasher(auth.HashParams{Memory: 64, Time: 1, Threads: 1}, 4, time.Minute)
}
