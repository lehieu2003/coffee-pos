package httpapi

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"net/netip"
	"regexp"
	"runtime/debug"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/lehieu2003/coffee-pos/server/internal/audit"
)

const (
	maxBodySize    = 1 << 20
	requestTimeout = 15 * time.Second
	maxLoggedPath  = 200
	receiptPrefix  = "/r/"
)

type clientIPKey struct{}

// clientIP trả về địa chỉ của app, đã chuẩn hóa.
func clientIP(ctx context.Context) netip.Addr {
	ip, ok := ctx.Value(clientIPKey{}).(netip.Addr)
	if !ok {
		return netip.IPv6Unspecified()
	}
	return ip
}

// withRequestInfo gắn mã yêu cầu và địa chỉ của app vào context.
func withRequestInfo(trusted []netip.Prefix, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id := uuid.NewString()
		w.Header().Set("X-Request-ID", id)
		// Phản hồi có token và dữ liệu nhân viên.
		w.Header().Set("Cache-Control", "no-store")
		ctx := audit.WithRequestID(r.Context(), id)
		ctx = context.WithValue(ctx, clientIPKey{}, findClientIP(r, trusted))
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// findClientIP chỉ đọc X-Forwarded-For khi kết nối đến từ proxy tin cậy. Mỗi proxy thêm địa chỉ nó thấy vào
// cuối, nên đọc từ phải sang và dừng ở địa chỉ đầu tiên không phải proxy; phần bên trái có thể do app tự ghi.
func findClientIP(r *http.Request, trusted []netip.Prefix) netip.Addr {
	remote, err := netip.ParseAddrPort(r.RemoteAddr)
	if err != nil {
		return netip.IPv6Unspecified()
	}
	ip := normalizeIP(remote.Addr())
	isTrusted := func(ip netip.Addr) bool {
		return slices.ContainsFunc(trusted, func(p netip.Prefix) bool { return p.Contains(ip) })
	}
	hops := strings.Split(strings.Join(r.Header.Values("X-Forwarded-For"), ","), ",")
	for _, hop := range slices.Backward(hops) {
		if !isTrusted(ip) {
			break
		}
		next, err := netip.ParseAddr(strings.TrimSpace(hop))
		if err != nil {
			break
		}
		ip = normalizeIP(next)
	}
	return ip
}

// normalizeIP để một máy chỉ có một dạng địa chỉ. PostgreSQL cũng không lưu được zone.
func normalizeIP(ip netip.Addr) netip.Addr {
	return ip.Unmap().WithZone("")
}

// responseRecorder nhớ trạng thái đã trả.
type responseRecorder struct {
	http.ResponseWriter
	status int
}

func (w *responseRecorder) WriteHeader(status int) {
	if w.status == 0 {
		w.status = status
	}
	w.ResponseWriter.WriteHeader(status)
}

func (w *responseRecorder) Write(data []byte) (int, error) {
	if w.status == 0 {
		w.status = http.StatusOK
	}
	return w.ResponseWriter.Write(data)
}

// Unwrap để http.ResponseController dùng được.
func (w *responseRecorder) Unwrap() http.ResponseWriter { return w.ResponseWriter }

// logRequests không ghi query, header và body, vì chúng có thể chứa bí mật.
func logRequests(logger *slog.Logger, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rec := &responseRecorder{ResponseWriter: w}
		defer func() {
			level := slog.LevelInfo
			if r.URL.Path == "/healthz" || r.URL.Path == "/readyz" {
				level = slog.LevelDebug
			}
			ctx := r.Context()
			logger.Log(ctx, level, "yêu cầu",
				"request_id", audit.RequestIDFrom(ctx), "method", r.Method, "path", loggedPath(r.URL.Path),
				"status", rec.status, "duration_ms", time.Since(start).Milliseconds(), "ip", clientIP(ctx).String())
		}()
		next.ServeHTTP(rec, r)
	})
}

// tokenLike là chuỗi đủ dài để chứa một mã hóa đơn 22 ký tự.
var tokenLike = regexp.MustCompile(`[A-Za-z0-9_-]{22,}`)

// loggedPath bỏ mã hóa đơn, vì ai có mã đều xem được hóa đơn. Bỏ mọi thứ sau /r/ ở bất kỳ đâu, và mọi chuỗi có thể chứa mã
// ở chỗ khác, để đường dẫn viết sai, như //r/, /R/ hay /r%252F, cũng không làm lộ mã. Chỉ giữ UUID, vì ID của mục không
// phải bí mật. Phải bỏ trước khi cắt ngắn, nếu không một phần của mã có thể còn lại.
func loggedPath(path string) string {
	path = tokenLike.ReplaceAllStringFunc(path, func(s string) string {
		if len(s) == 36 && uuid.Validate(s) == nil {
			return s
		}
		return "…"
	})
	for i := range path {
		if rest := path[i:]; len(rest) > len(receiptPrefix) && strings.EqualFold(rest[:len(receiptPrefix)], receiptPrefix) {
			return shorten(path[:i]) + receiptPrefix + "…"
		}
	}
	return shorten(path)
}

// shorten cắt đường dẫn quá dài, không cắt giữa một ký tự.
func shorten(path string) string {
	if len(path) <= maxLoggedPath {
		return path
	}
	end := maxLoggedPath
	for end > 0 && !utf8.RuneStart(path[end]) {
		end--
	}
	return path[:end] + "…"
}

// recoverPanics phải nằm ngay trong logRequests.
func recoverPanics(logger *slog.Logger, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			value := recover()
			if value == nil {
				return
			}
			if value == http.ErrAbortHandler {
				panic(value)
			}
			logger.ErrorContext(r.Context(), "panic", "request_id", audit.RequestIDFrom(r.Context()),
				"error", fmt.Sprint(value), "stack", string(debug.Stack()))
			if rec, ok := w.(*responseRecorder); ok && rec.status != 0 {
				// Đã trả một phần, nên ngắt kết nối để app không coi là phản hồi đủ.
				panic(http.ErrAbortHandler)
			}
			errorWriter{logger}.write(w, r, errInternal)
		}()
		next.ServeHTTP(w, r)
	})
}

type connectionKey struct{}

// limitRequest giới hạn độ lớn của body và thời gian xử lý. Handler nào trả lời lâu hơn, như luồng sự kiện, thì dùng
// withoutRequestTimeout sau khi đã xác thực xong.
func limitRequest(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.Body = http.MaxBytesReader(w, r.Body, maxBodySize)
		ctx, cancel := context.WithTimeout(context.WithValue(r.Context(), connectionKey{}, r.Context()), requestTimeout)
		defer cancel()
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// withoutRequestTimeout trả về ctx không còn hạn của limitRequest, nhưng vẫn bị hủy khi app ngắt kết nối.
func withoutRequestTimeout(ctx context.Context) (context.Context, context.CancelFunc) {
	connection, ok := ctx.Value(connectionKey{}).(context.Context)
	if !ok {
		return context.WithCancel(ctx)
	}
	ctx, cancel := context.WithCancel(context.WithoutCancel(ctx))
	stop := context.AfterFunc(connection, cancel)
	return ctx, func() {
		stop()
		cancel()
	}
}
