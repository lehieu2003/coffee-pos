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

// HashParams là tham số Argon2id. Memory tính bằng KiB.
type HashParams struct {
	Memory, Time uint32
	Threads      uint8
}

// passwords dùng chung cho cả tiến trình. Hết 5 giây chưa có chỗ thì báo quá tải.
var passwords = NewHasher(HashParams{Memory: 64 * 1024, Time: 3, Threads: 2}, hashLimit(runtime.GOMAXPROCS(0)), 5*time.Second)

var errBusy error = apierr.Error{
	Status: http.StatusServiceUnavailable, Code: apierr.CodeUnavailable,
	Message: "Máy chủ đang bận, vui lòng thử lại sau ít giây",
}

// NormalizePassword đưa mật khẩu về Unicode NFC, vì bộ gõ và hệ điều hành khác nhau gửi cùng một chữ có dấu ở
// các dạng khác nhau. Các hàm băm và kiểm tra đã tự gọi; nơi khác chỉ cần gọi trước khi tính độ dài.
func NormalizePassword(password string) string {
	return norm.NFC.String(password)
}

// Hasher băm mật khẩu và giới hạn số lần băm đồng thời, vì mỗi lần khi chạy thật tốn 64 MiB.
type Hasher struct {
	params HashParams
	slots  chan struct{}
	wait   time.Duration
	// dummy không khớp mật khẩu nào. Dùng khi tên đăng nhập không tồn tại, để vẫn tốn công băm như thật.
	dummy string
}

// DefaultHasher trả về bộ băm dùng chung của cả tiến trình.
func DefaultHasher() *Hasher { return passwords }

// NewHasher tạo bộ băm riêng, cho test không phải chờ nhau. Khi chạy thật chỉ dùng DefaultHasher.
func NewHasher(params HashParams, limit int, wait time.Duration) *Hasher {
	random := make([]byte, saltLength+keyLength)
	_, _ = rand.Read(random) // không bao giờ lỗi
	return &Hasher{
		params: params, slots: make(chan struct{}, limit), wait: wait,
		dummy: params.encode(random[:saltLength], random[saltLength:]),
	}
}

// acquire giữ một chỗ. Phải gọi hàm trả về để nhả chỗ.
func (h *Hasher) acquire(ctx context.Context) (release func(), err error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	// Thử trước, vì khi vừa còn chỗ vừa hết hạn thì select chọn ngẫu nhiên.
	select {
	case h.slots <- struct{}{}:
		return h.release, nil
	default:
	}
	timer := time.NewTimer(h.wait)
	defer timer.Stop()
	select {
	case h.slots <- struct{}{}:
		return h.release, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-timer.C:
		return nil, errBusy
	}
}

func (h *Hasher) release() { <-h.slots }

// Hash băm mật khẩu bằng Argon2id. Khi quá nhiều lần băm đang chạy, nó chờ theo ctx nhưng có hạn, rồi trả
// apierr.Error 503. Gọi trước khi mở transaction, để không giữ kết nối trong lúc chờ.
func (h *Hasher) Hash(ctx context.Context, password string) (string, error) {
	release, err := h.acquire(ctx)
	if err != nil {
		return "", err
	}
	defer release()
	return h.params.hash(NormalizePassword(password))
}

func (h *Hasher) verify(ctx context.Context, encoded, password string) (bool, error) {
	release, err := h.acquire(ctx)
	if err != nil {
		return false, err
	}
	defer release()
	return verify(encoded, NormalizePassword(password))
}

func (p HashParams) hash(password string) (string, error) {
	salt := make([]byte, saltLength)
	if _, err := rand.Read(salt); err != nil {
		return "", err
	}
	return p.encode(salt, argon2.IDKey([]byte(password), salt, p.Time, p.Memory, p.Threads, keyLength)), nil
}

// encode ghi theo dạng PHC. Tham số nằm trong chuỗi, nên đổi tham số không làm hỏng mật khẩu cũ.
func (p HashParams) encode(salt, key []byte) string {
	return fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s", argon2.Version, p.Memory, p.Time, p.Threads,
		base64.RawStdEncoding.EncodeToString(salt), base64.RawStdEncoding.EncodeToString(key))
}

var errBadHash = errors.New("mã băm mật khẩu trong database không hợp lệ")

func verify(encoded, password string) (bool, error) {
	parts := strings.Split(encoded, "$")
	if len(parts) != 6 || parts[0] != "" || parts[1] != "argon2id" || parts[2] != fmt.Sprintf("v=%d", argon2.Version) {
		return false, errBadHash
	}
	var p HashParams
	if _, err := fmt.Sscanf(parts[3], "m=%d,t=%d,p=%d", &p.Memory, &p.Time, &p.Threads); err != nil {
		return false, errBadHash
	}
	salt, saltErr := base64.RawStdEncoding.DecodeString(parts[4])
	key, keyErr := base64.RawStdEncoding.DecodeString(parts[5])
	if saltErr != nil || keyErr != nil || p.Memory == 0 || p.Time == 0 || p.Threads == 0 || len(key) != keyLength {
		return false, errBadHash
	}
	got := argon2.IDKey([]byte(password), salt, p.Time, p.Memory, p.Threads, keyLength)
	return subtle.ConstantTimeCompare(got, key) == 1, nil
}
