package auth

import (
	"context"
	"fmt"
	"net/netip"
	"runtime"
	"testing"
	"time"

	"golang.org/x/text/unicode/norm"

	"github.com/lehieu2003/coffee-pos/server/internal/apierr"
	"github.com/lehieu2003/coffee-pos/server/internal/platform/dbtest"
)

// eventually chờ đến khi điều kiện đúng.
func eventually(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for deadline := time.Now().Add(20 * time.Second); !ok(); time.Sleep(5 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatalf("chờ mãi không thấy: %s", what)
		}
	}
}

func TestHashLimitFollowsCPU(t *testing.T) {
	t.Parallel()
	for procs, want := range map[int]int{1: 1, 2: 1, 3: 1, 4: 2, 6: 3, 8: 4, 64: 4} {
		if got := hashLimit(procs); got != want {
			t.Errorf("hashLimit(%d) = %d, cần %d", procs, got, want)
		}
	}
	if got, want := cap(passwords.slots), hashLimit(runtime.GOMAXPROCS(0)); got != want {
		t.Errorf("server cho %d lần băm cùng lúc, cần %d", got, want)
	}
	if passwords.wait != 5*time.Second {
		t.Errorf("chờ băm %v, cần 5 giây", passwords.wait)
	}
	if DefaultHasher() != passwords {
		t.Error("server phải dùng chung giới hạn băm của cả tiến trình")
	}
}

func TestLoginsInProgressLimitedPerIP(t *testing.T) {
	t.Parallel()
	tests := map[string]struct{ first, second, third, other string }{
		"IPv4": {"192.0.2.1", "::ffff:192.0.2.1", "192.0.2.1", "192.0.2.2"},
		"IPv6": {"2001:db8::1", "2001:db8::2", "2001:db8:0:0:ffff::3", "2001:db8:0:1::1"},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			pool := dbtest.New(t)
			s := newService(pool)
			s.ips.wait = 0 // hết chỗ là bị chặn ngay, không phụ thuộc đồng hồ
			// Giữ chỗ băm duy nhất, để các yêu cầu đang chạy không xong được.
			s.hasher = newHasher(1, time.Minute)
			release, err := s.hasher.acquire(t.Context())
			if err != nil {
				t.Fatal(err)
			}
			done := make(chan error)
			login := func(username, ip string) {
				_, err := s.Login(t.Context(), username, wrong, netip.MustParseAddr(ip))
				done <- err
			}
			attempts := func(n int) func() bool {
				return func() bool { return queryInt(t, pool, "SELECT count(*) FROM login_attempts") == n }
			}

			go login("a", tt.first)
			go login("b", tt.second)
			eventually(t, "hai yêu cầu đang chạy", attempts(2))
			short, cancel := context.WithTimeout(t.Context(), 10*time.Second)
			defer cancel()
			_, err = s.Login(short, "c", wrong, netip.MustParseAddr(tt.third))
			wantCode(t, err, apierr.CodeTooManyAttempts)
			if !attempts(2)() {
				t.Error("yêu cầu bị chặn vẫn truy cập database")
			}
			go login("d", tt.other)
			eventually(t, "IP khác vẫn được xử lý", attempts(3))

			release()
			for range 3 {
				wantCode(t, <-done, apierr.CodeInvalidCredentials)
			}
			if _, err := s.Login(t.Context(), "c", wrong, netip.MustParseAddr(tt.third)); code(err) != apierr.CodeInvalidCredentials {
				t.Errorf("hết yêu cầu đang chạy mà vẫn bị chặn: %v", err)
			}
		})
	}
}

func TestDefaultIPLimits(t *testing.T) {
	t.Parallel()
	l := newService(nil).ips
	if l.perKey != 2 || l.wait != time.Second || l.maxKeys <= 0 {
		t.Errorf("giới hạn mặc định sai: %d yêu cầu, chờ %v, %d IP", l.perKey, l.wait, l.maxKeys)
	}
}

func TestIPLimiterForgetsIdleIPs(t *testing.T) {
	t.Parallel()
	l := newIPLimiter(1, 2, 10*time.Millisecond)
	addr := func(last byte) netip.Addr { return netip.AddrFrom4([4]byte{192, 0, 2, last}) }

	first, err := l.acquire(t.Context(), addr(1))
	if err != nil {
		t.Fatal(err)
	}
	second, err := l.acquire(t.Context(), addr(2))
	if err != nil {
		t.Fatal(err)
	}
	_, err = l.acquire(t.Context(), addr(1))
	wantCode(t, err, apierr.CodeTooManyAttempts)
	_, err = l.acquire(t.Context(), addr(3))
	wantCode(t, err, apierr.CodeUnavailable)
	canceled, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := l.acquire(canceled, addr(1)); err == nil {
		t.Error("phải dừng theo context")
	}

	first()
	third, err := l.acquire(t.Context(), addr(3))
	if err != nil {
		t.Fatalf("có chỗ trống mà vẫn lỗi: %v", err)
	}
	second()
	third()
	if n := len(l.entries); n != 0 {
		t.Errorf("còn nhớ %d IP khi không có yêu cầu nào", n)
	}
}

// Hết hạn đúng lúc còn chỗ trống thì vẫn được nhận. Lặp lại vì select chọn ngẫu nhiên khi cả hai cùng sẵn sàng.
func TestFreeSlotWinsOverExpiredWait(t *testing.T) {
	t.Parallel()
	expired, cancel := context.WithCancel(t.Context())
	cancel()
	keys := newKeyedLimiter[string](1, 0)
	ips := newIPLimiter(1, 1, 0)
	hashes := newHasher(1, 0)
	for name, acquire := range map[string]func() (func(), error){
		"keyedLimiter": func() (func(), error) { return keys.acquire(expired, "a") },
		"ipLimiter":    func() (func(), error) { return ips.acquire(t.Context(), ip) },
		"hasher":       func() (func(), error) { return hashes.acquire(t.Context()) },
	} {
		refused := 0
		for range 200 {
			release, err := acquire()
			if err != nil {
				refused++
				continue
			}
			release()
		}
		if refused != 0 {
			t.Errorf("%s: từ chối %d/200 lần dù còn chỗ", name, refused)
		}
	}
}

func TestFailuresLimitedPerIP(t *testing.T) {
	t.Parallel()
	for name, tt := range map[string]struct{ stored, same, other string }{
		"IPv4": {"192.0.2.1", "192.0.2.1", "192.0.2.2"},
		"IPv6": {"2001:db8::", "2001:db8::abcd", "2001:db8:0:1::"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			pool := dbtest.New(t)
			addUser(t, pool, "lan")
			s := newService(pool)
			same := netip.MustParseAddr(tt.same)
			insert := func(n int, age string) {
				exec(t, pool, `INSERT INTO login_attempts (kind, username, ip, cleared, created_at)
					SELECT 'login', 'u' || i, $1, i % 2 = 0, now() - $3::text::interval FROM generate_series(1, $2::int) i`,
					netip.MustParseAddr(tt.stored), n, age)
			}

			insert(200, "16 minutes")
			insert(99, "1 minute")
			if _, err := s.Login(t.Context(), "lan", password, same); err != nil {
				t.Fatalf("99 lần sai chưa đến giới hạn: %v", err)
			}
			_, err := s.Login(t.Context(), "khong-co", wrong, same)
			wantCode(t, err, apierr.CodeInvalidCredentials)
			_, err = s.Login(t.Context(), "lan", password, same)
			wantCode(t, err, apierr.CodeTooManyAttempts)
			if _, err := s.Login(t.Context(), "lan", password, netip.MustParseAddr(tt.other)); err != nil {
				t.Errorf("IP khác bị chặn: %v", err)
			}
		})
	}
}

func TestConcurrentFailuresLimitedPerIP(t *testing.T) {
	t.Parallel()
	pool := dbtest.New(t)
	exec(t, pool, `INSERT INTO login_attempts (kind, username, ip)
		SELECT 'login', 'cu' || i, $1 FROM generate_series(1, 97) i`, ip)
	services := []*Service{newService(pool), newService(pool)}
	for _, s := range services {
		s.ips.perKey, s.ips.wait = 10, time.Minute
	}
	counts := together(12, func(i int) error {
		_, err := services[i%2].Login(t.Context(), fmt.Sprintf("u%d", i), wrong, ip)
		return err
	})
	if counts[apierr.CodeInvalidCredentials] != 3 || counts[apierr.CodeTooManyAttempts] != 9 {
		t.Errorf("kết quả = %v, cần đúng 3 lần được thử", counts)
	}
}

func TestSuccessClearsEarlierFailures(t *testing.T) {
	t.Parallel()
	pool := dbtest.New(t)
	addUser(t, pool, "lan")
	s := newService(pool)
	other := netip.MustParseAddr("192.0.2.2")
	fail := func(username string, from netip.Addr, times int) {
		t.Helper()
		for range times {
			_, err := s.Login(t.Context(), username, wrong, from)
			wantCode(t, err, apierr.CodeInvalidCredentials)
		}
	}
	blocked := func(username string, from netip.Addr) {
		t.Helper()
		_, err := s.Login(t.Context(), username, wrong, from)
		wantCode(t, err, apierr.CodeTooManyAttempts)
	}

	fail("lan", ip, 4)
	fail("lan", other, 4)
	fail("minh", ip, 4)
	if _, err := s.Login(t.Context(), "LAN", password, ip); err != nil {
		t.Fatal(err)
	}
	if n := queryInt(t, pool, "SELECT count(*) FROM login_attempts WHERE ip = $1", ip); n != 8 {
		t.Errorf("tổng số lần sai của IP còn %d, cần giữ đủ 8", n)
	}

	fail("lan", ip, 5)
	blocked("lan", ip)
	fail("lan", other, 1)
	blocked("lan", other)
	fail("minh", ip, 1)
	blocked("minh", ip)
}

// Tài khoản bị khóa hoặc đặt lại mật khẩu sau khi đã đọc mật khẩu cũ: thao tác đang chạy phải bị từ chối.
func TestAccountChangedDuringOperation(t *testing.T) {
	t.Parallel()
	changes := map[string]string{
		"khóa":             "UPDATE users SET active = false WHERE id = $1",
		"đặt lại mật khẩu": "UPDATE users SET password_hash = 'mã băm mới' WHERE id = $1",
	}
	operations := map[string]func(context.Context, *Service) error{
		"Login": func(ctx context.Context, s *Service) error {
			_, err := s.Login(ctx, "lan", password, ip)
			return err
		},
		"ChangePassword": func(ctx context.Context, s *Service) error {
			return s.ChangePassword(ctx, password, "mật-khẩu-mới", ip)
		},
	}
	for change, sql := range changes {
		for operation, run := range operations {
			t.Run(operation+" khi "+change, func(t *testing.T) {
				t.Parallel()
				pool := dbtest.New(t)
				id := addUser(t, pool, "lan")
				s := newService(pool)
				login, err := s.Login(t.Context(), "lan", password, ip)
				if err != nil {
					t.Fatal(err)
				}
				session, err := s.Authenticate(t.Context(), login.Token)
				if err != nil {
					t.Fatal(err)
				}

				tx, err := pool.Begin(t.Context())
				if err != nil {
					t.Fatal(err)
				}
				defer func() { _ = tx.Rollback(context.Background()) }()
				if _, err := tx.Exec(t.Context(), sql, id); err != nil {
					t.Fatal(err)
				}
				if err := RevokeSessions(t.Context(), tx, id); err != nil {
					t.Fatal(err)
				}
				done := make(chan error, 1)
				go func() { done <- run(WithSession(t.Context(), session), s) }()
				eventually(t, "thao tác chờ khóa của dòng users", func() bool {
					return queryInt(t, pool, `SELECT count(*) FROM pg_stat_activity
						WHERE datname = current_database() AND wait_event_type = 'Lock'`) == 1
				})
				if err := tx.Commit(t.Context()); err != nil {
					t.Fatal(err)
				}

				wantCode(t, <-done, apierr.CodeInvalidCredentials)
				if n := queryInt(t, pool, "SELECT count(*) FROM sessions"); n != 0 {
					t.Errorf("còn %d phiên, cần 0", n)
				}
				want := 1
				if change == "khóa" {
					want = 0
				}
				if n := queryInt(t, pool, "SELECT count(*) FROM users WHERE password_hash = 'mã băm mới'"); n != want {
					t.Error("mật khẩu người quản lý vừa đặt bị ghi đè")
				}
				if n := queryInt(t, pool, "SELECT count(*) FROM audit_logs"); n != 0 {
					t.Error("thao tác bị từ chối vẫn có nhật ký")
				}
			})
		}
	}
}

// Bộ gõ và hệ điều hành khác nhau gửi chữ có dấu ở dạng NFC hoặc NFD.
func TestPasswordUnicodeForms(t *testing.T) {
	t.Parallel()
	nfc, nfd := norm.NFC.String(password), norm.NFD.String(password)
	if nfc == nfd {
		t.Fatal("mật khẩu thử phải có dấu")
	}
	pool := dbtest.New(t)
	if err := createManager(t.Context(), pool, newHasher(1, time.Minute), "nfd", "Lan", nfd); err != nil {
		t.Fatal(err)
	}
	if err := createManager(t.Context(), pool, newHasher(1, time.Minute), "nfc", "Lan", nfc); err != nil {
		t.Fatal(err)
	}
	s := newService(pool)
	for _, username := range []string{"nfd", "nfc"} {
		for _, input := range []string{nfc, nfd} {
			if _, err := s.Login(t.Context(), username, input, ip); err != nil {
				t.Errorf("%s: %v", username, err)
			}
		}
	}

	// 5 chữ, nhưng dạng NFD có 10 ký tự.
	if err := createManager(t.Context(), pool, newHasher(1, time.Minute), "ngan", "Lan", norm.NFD.String("ééééé")); err == nil {
		t.Error("độ dài phải tính sau khi chuẩn hóa")
	}
}
