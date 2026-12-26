package auth

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"net/http"
	"runtime"
	"strings"
	"time"

	"golang.org/x/crypto/argon2"
	"golang.org/x/text/unicode/norm"

	"github.com/lehieu2003/coffee-pos/server/internal/apierr"
)

const (
	saltLength = 16
	keyLength  = 32
)

// params là tham số Argon2id. memory tính bằng KiB.
type params struct {
	memory, time uint32
	threads      uint8
}

var defaultParams = params{memory: 64 * 1024, time: 3, threads: 2}

// passwords dùng chung cho cả tiến trình.
var passwords = newHasher(hashLimit(runtime.GOMAXPROCS(0)), 5*time.Second)

var errBusy error = apierr.Error{
	Status: http.StatusServiceUnavailable, Code: apierr.CodeUnavailable,
	Message: "Máy chủ đang bận, vui lòng thử lại sau ít giây",
}

// NormalizePassword đưa mật khẩu về Unicode NFC, vì bộ gõ và hệ điều hành khác nhau gửi cùng một chữ có dấu ở
// các dạng khác nhau. Các hàm băm và kiểm tra đã tự gọi; nơi khác chỉ cần gọi trước khi tính độ dài.
func NormalizePassword(password string) string {
	return norm.NFC.String(password)
}

// dummyHash không khớp mật khẩu nào. Dùng khi tên đăng nhập không tồn tại, để vẫn tốn công băm như thật.
var dummyHash = func() string {
	random := make([]byte, saltLength+keyLength)
	_, _ = rand.Read(random) // không bao giờ lỗi
	return defaultParams.encode(random[:saltLength], random[saltLength:])
}()

// HashPassword băm mật khẩu bằng Argon2id. Khi quá nhiều lần băm đang chạy, nó chờ theo ctx nhưng không quá
// 5 giây, rồi trả apierr.Error 503. Gọi trước khi mở transaction, để không giữ kết nối trong lúc chờ.
func HashPassword(ctx context.Context, password string) (string, error) {
	return passwords.hash(ctx, password)
}

// hasher giới hạn số lần băm đồng thời, vì mỗi lần tốn 64 MiB.
type hasher struct {
	slots chan struct{}
	wait  time.Duration
}

func newHasher(limit int, wait time.Duration) *hasher {
	return &hasher{slots: make(chan struct{}, limit), wait: wait}
}

// acquire giữ một chỗ. Phải gọi hàm trả về để nhả chỗ.
func (h *hasher) acquire(ctx context.Context) (release func(), err error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	timer := time.NewTimer(h.wait)
	defer timer.Stop()
	select {
	case h.slots <- struct{}{}:
		return func() { <-h.slots }, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-timer.C:
		return nil, errBusy
	}
}

func (h *hasher) hash(ctx context.Context, password string) (string, error) {
	release, err := h.acquire(ctx)
	if err != nil {
		return "", err
	}
	defer release()
	return defaultParams.hash(NormalizePassword(password))
}

func (h *hasher) verify(ctx context.Context, encoded, password string) (bool, error) {
	release, err := h.acquire(ctx)
	if err != nil {
		return false, err
	}
	defer release()
	return verify(encoded, NormalizePassword(password))
}

func (p params) hash(password string) (string, error) {
	salt := make([]byte, saltLength)
	if _, err := rand.Read(salt); err != nil {
		return "", err
	}
	return p.encode(salt, argon2.IDKey([]byte(password), salt, p.time, p.memory, p.threads, keyLength)), nil
}

// encode ghi theo dạng PHC. Tham số nằm trong chuỗi, nên đổi tham số không làm hỏng mật khẩu cũ.
func (p params) encode(salt, key []byte) string {
	return fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s", argon2.Version, p.memory, p.time, p.threads,
		base64.RawStdEncoding.EncodeToString(salt), base64.RawStdEncoding.EncodeToString(key))
}

var errBadHash = errors.New("mã băm mật khẩu trong database không hợp lệ")

func verify(encoded, password string) (bool, error) {
	parts := strings.Split(encoded, "$")
	if len(parts) != 6 || parts[0] != "" || parts[1] != "argon2id" || parts[2] != fmt.Sprintf("v=%d", argon2.Version) {
		return false, errBadHash
	}
	var p params
	if _, err := fmt.Sscanf(parts[3], "m=%d,t=%d,p=%d", &p.memory, &p.time, &p.threads); err != nil {
		return false, errBadHash
	}
	salt, saltErr := base64.RawStdEncoding.DecodeString(parts[4])
	key, keyErr := base64.RawStdEncoding.DecodeString(parts[5])
	if saltErr != nil || keyErr != nil || p.memory == 0 || p.time == 0 || p.threads == 0 || len(key) != keyLength {
		return false, errBadHash
	}
	got := argon2.IDKey([]byte(password), salt, p.time, p.memory, p.threads, keyLength)
	return subtle.ConstantTimeCompare(got, key) == 1, nil
}
