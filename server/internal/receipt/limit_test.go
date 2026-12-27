package receipt

import (
	"net/netip"
	"testing"
	"testing/synctest"
	"time"
)

func TestLimiterWindow(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		l := newLimiter(2, 100, time.Minute)
		ip := netip.MustParseAddr("192.0.2.1")
		allow := func(ip netip.Addr, want bool) {
			t.Helper()
			if _, ok := l.allow(ip); ok != want {
				t.Errorf("%s: allow = %v, cần %v", ip, ok, want)
			}
		}
		allow(ip, true)
		allow(ip, true)
		time.Sleep(20 * time.Second)
		if wait, ok := l.allow(ip); ok || wait != 40*time.Second {
			t.Errorf("allow = %v, chờ %v; cần từ chối và chờ 40 giây", ok, wait)
		}
		time.Sleep(40 * time.Second)
		allow(ip, true)
	})
}

// Một thuê bao IPv6 có cả mạng /64, nên đổi địa chỉ trong đó không được thêm lượt.
func TestLimiterGroupsIPv6(t *testing.T) {
	t.Parallel()
	l := newLimiter(1, 100, time.Hour)
	for ip, want := range map[string][2]bool{"2001:db8::": {true, false}, "2001:db8:0:1::": {true, false}} {
		for i, suffix := range []string{"1", "2"} {
			if _, ok := l.allow(netip.MustParseAddr(ip + suffix)); ok != want[i] {
				t.Errorf("%s%s: allow = %v", ip, suffix, ok)
			}
		}
	}
}

func TestLimiterMemoryIsBounded(t *testing.T) {
	t.Parallel()
	l := newLimiter(1, 100, time.Hour)
	ip := netip.MustParseAddr("192.0.2.1")
	for range 1000 {
		if _, ok := l.allow(ip); !ok {
			t.Fatalf("%s bị từ chối ngay lần đầu", ip)
		}
		ip = ip.Next()
	}
	if len(l.counts) > 100 {
		t.Errorf("đang nhớ %d IP, tối đa 100", len(l.counts))
	}
}
