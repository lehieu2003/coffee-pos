package auth

import (
	"context"
	"errors"
	"net/http"
	"net/netip"
	"sync"
	"time"

	"github.com/lehieu2003/coffee-pos/server/internal/apierr"
)

const (
	loginsPerIP   = 2
	loginIPWait   = time.Second
	maxTrackedIPs = 10_000
)

// hashLimit chừa một nửa CPU cho các yêu cầu khác, vì mỗi lần băm dùng 2 luồng. Tối đa 4 để giới hạn RAM.
func hashLimit(procs int) int {
	return min(max(procs/2, 1), 4)
}

// limitIP trả về địa chỉ dùng để đếm và giới hạn. Một thuê bao IPv6 thường có cả một mạng /64, nên mọi địa chỉ
// trong đó được tính là một.
func limitIP(ip netip.Addr) netip.Addr {
	ip = ip.Unmap().WithZone("")
	if !ip.Is6() {
		return ip
	}
	return netip.PrefixFrom(ip, 64).Masked().Addr()
}

func tooManyAttempts(message string) error {
	return apierr.Error{Status: http.StatusTooManyRequests, Code: apierr.CodeTooManyAttempts, Message: message}
}

// ipLimiter giới hạn số lần đăng nhập đang được xử lý của mỗi IP.
type ipLimiter struct {
	keyedLimiter[netip.Addr]
	wait time.Duration
}

func newIPLimiter(perIP, maxIPs int, wait time.Duration) *ipLimiter {
	return &ipLimiter{keyedLimiter: newKeyedLimiter[netip.Addr](perIP, maxIPs), wait: wait}
}

// acquire giữ một chỗ của ip, chờ không quá l.wait. Phải gọi hàm trả về để nhả chỗ.
func (l *ipLimiter) acquire(ctx context.Context, ip netip.Addr) (release func(), err error) {
	waiting, cancel := context.WithTimeout(ctx, l.wait)
	defer cancel()
	release, err = l.keyedLimiter.acquire(waiting, limitIP(ip))
	switch {
	case err == nil:
		return release, nil
	case errors.Is(err, errTooManyKeys):
		return nil, errBusy
	case ctx.Err() != nil:
		return nil, ctx.Err()
	default:
		return nil, tooManyAttempts("Có quá nhiều yêu cầu đăng nhập cùng lúc, vui lòng thử lại sau ít giây")
	}
}

// keyedLimiter cho mỗi khóa một số chỗ. Nó chỉ nhớ những khóa đang có người giữ hoặc chờ, nên tự dọn.
type keyedLimiter[K comparable] struct {
	perKey  int
	maxKeys int // 0 là không giới hạn

	mu      sync.Mutex
	entries map[K]*limiterEntry
}

type limiterEntry struct {
	slots chan struct{}
	users int // số người đang giữ hoặc chờ
}

var errTooManyKeys = errors.New("quá nhiều khóa cùng lúc")

func newKeyedLimiter[K comparable](perKey, maxKeys int) keyedLimiter[K] {
	return keyedLimiter[K]{perKey: perKey, maxKeys: maxKeys, entries: map[K]*limiterEntry{}}
}

// acquire giữ một chỗ của key, chờ theo ctx. Còn chỗ thì luôn được nhận, kể cả khi ctx vừa hết hạn. Phải gọi hàm trả về để nhả chỗ.
func (l *keyedLimiter[K]) acquire(ctx context.Context, key K) (release func(), err error) {
	l.mu.Lock()
	entry := l.entries[key]
	if entry == nil {
		if l.maxKeys > 0 && len(l.entries) >= l.maxKeys {
			l.mu.Unlock()
			return nil, errTooManyKeys
		}
		entry = &limiterEntry{slots: make(chan struct{}, l.perKey)}
		l.entries[key] = entry
	}
	entry.users++
	l.mu.Unlock()

	leave := func() {
		l.mu.Lock()
		defer l.mu.Unlock()
		entry.users--
		if entry.users == 0 {
			delete(l.entries, key)
		}
	}
	free := func() {
		<-entry.slots
		leave()
	}
	// Thử trước, vì khi vừa còn chỗ vừa hết hạn thì select chọn ngẫu nhiên.
	select {
	case entry.slots <- struct{}{}:
		return free, nil
	default:
	}
	select {
	case entry.slots <- struct{}{}:
		return free, nil
	case <-ctx.Done():
		leave()
		return nil, ctx.Err()
	}
}
