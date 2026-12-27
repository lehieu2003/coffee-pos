package receipt

import (
	"net/netip"
	"sync"
	"time"
)

// limiter cho mỗi IP một số lượt trong từng khoảng thời gian. Nó nằm trong bộ nhớ, nên khởi động lại server thì đếm lại.
type limiter struct {
	perIP  int
	maxIPs int
	window time.Duration

	mu     sync.Mutex
	start  time.Time
	counts map[netip.Addr]int
}

func newLimiter(perIP, maxIPs int, window time.Duration) *limiter {
	return &limiter{perIP: perIP, maxIPs: maxIPs, window: window, counts: map[netip.Addr]int{}}
}

// allow tính một lượt của ip. Hết lượt thì ok là false và wait là thời gian đến khoảng sau.
func (l *limiter) allow(ip netip.Addr) (wait time.Duration, ok bool) {
	// Một thuê bao IPv6 thường có cả một mạng /64, nên mọi địa chỉ trong đó được tính là một.
	if ip.Is6() && !ip.Is4In6() {
		ip = netip.PrefixFrom(ip, 64).Masked().Addr()
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	now := time.Now()
	// Quá nhiều IP thì đếm lại từ đầu thay vì từ chối, để người gửi từ nhiều IP không khóa được khách thật.
	if _, seen := l.counts[ip]; now.Sub(l.start) >= l.window || !seen && len(l.counts) >= l.maxIPs {
		l.start = now
		clear(l.counts)
	}
	if l.counts[ip] >= l.perIP {
		return l.start.Add(l.window).Sub(now), false
	}
	l.counts[ip]++
	return 0, true
}
