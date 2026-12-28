package bridge

import (
	"crypto/tls"
	"crypto/x509"
	"net"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"
)

// cable là đường mạng giữa app và máy chủ giả. cut làm các kết nối đang có chết im lặng: không byte nào qua nữa mà cũng
// không ai báo đứt. Kết nối mở sau đó vẫn chạy.
type cable struct {
	net.Listener
	target string
	mu     sync.Mutex
	dead   chan struct{}
}

func newCable(t *testing.T, target string) *cable {
	t.Helper()
	l, err := (&net.ListenConfig{}).Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	c := &cable{Listener: l, target: target, dead: make(chan struct{})}
	done := make(chan struct{})
	t.Cleanup(func() {
		_ = l.Close()
		close(done)
	})
	go func() {
		for {
			app, err := l.Accept()
			if err != nil {
				return
			}
			server, err := (&net.Dialer{}).DialContext(t.Context(), "tcp", target)
			if err != nil {
				_ = app.Close()
				return
			}
			c.mu.Lock()
			dead := c.dead
			c.mu.Unlock()
			go carry(server, app, dead, done)
			go carry(app, server, dead, done)
		}
	}()
	return c
}

func carry(to, from net.Conn, dead, done <-chan struct{}) {
	defer func() {
		select {
		case <-dead: // Chết im lặng thì không đóng đầu nào.
			<-done
		default:
		}
		_ = to.Close()
		_ = from.Close()
	}()
	buffer := make([]byte, 32<<10)
	for {
		n, err := from.Read(buffer)
		select {
		case <-dead:
			return
		default:
		}
		if err != nil {
			return
		}
		if _, err := to.Write(buffer[:n]); err != nil {
			return
		}
	}
}

func (c *cable) cut() {
	c.mu.Lock()
	defer c.mu.Unlock()
	close(c.dead)
	c.dead = make(chan struct{})
}

// newSecureServer là máy chủ giả chạy HTTPS và HTTP/2 như bản thật, ở đầu kia của một cable.
func newSecureServer(t *testing.T) (*server, *cable) {
	t.Helper()
	s := &server{valid: map[string]string{}, perms: `"menu.read"`, min: "0.0.1"}
	s.Server = httptest.NewUnstartedServer(http.HandlerFunc(s.serve))
	s.EnableHTTP2 = true
	s.StartTLS()
	t.Cleanup(s.Close)
	c := newCable(t, s.Listener.Addr().String())
	s.URL = "https://" + c.Addr().String()
	return s, c
}

// speed là số lần nhịp hỏi thăm kết nối nhanh hơn bản thật.
const speed = 50

// trust cho b tin chứng chỉ của s, và hỏi thăm kết nối nhanh hơn. Nhịp lấy từ chính cấu hình thật, nên bỏ nó đi thì test hỏng.
func trust(t *testing.T, b *Bridge, s *server) {
	t.Helper()
	transport, ok := b.http.Transport.(*http.Transport)
	if !ok {
		t.Fatal("bridge không có transport riêng")
	}
	roots := x509.NewCertPool()
	roots.AddCert(s.Certificate())
	transport.TLSClientConfig = &tls.Config{RootCAs: roots, MinVersion: tls.VersionTLS12}
	if transport.HTTP2 != nil {
		transport.HTTP2.SendPingTimeout /= speed
		transport.HTTP2.PingTimeout /= speed
	}
}

// Mất mạng im lặng thì luồng và API đều phải bỏ kết nối HTTP/2 cũ, không gửi mãi vào đó.
func TestDeadHTTP2ConnectionIsReplaced(t *testing.T) {
	s, c := newSecureServer(t)
	opened := s.streams(t)
	b, changes := following(t, s.URL, func(b *Bridge) { trust(t, b, s) })
	visit := login(t, b, "lan").Visit
	receive(t, opened, "luồng")
	wantChange(t, changes, visit, everything...)
	if got, _ := s.requests("/v1/events"); got[0].ProtoMajor != 2 {
		t.Fatalf("luồng chạy trên %s", got[0].Proto)
	}
	c.cut()
	receive(t, opened, "luồng mới sau khi kết nối chết")
	wantChange(t, changes, visit, everything...)
	s.set(func() { s.handle = nil })
	if w := send(t, b, "GET", "/v1/menu", ""); w.Code != http.StatusOK {
		t.Errorf("API sau khi nối lại: %d %s", w.Code, w.Body)
	}
}

// Ping im lặng quá lâu hay quá thưa thì không giữ được cam kết nối lại trong khoảng 30 giây.
func TestDeadConnectionIsNoticedInTime(t *testing.T) {
	b := newBridge(t, "https://pos.example", &secrets{})
	transport, ok := b.http.Transport.(*http.Transport)
	if !ok || transport.HTTP2 == nil {
		t.Fatal("bridge không hỏi thăm kết nối HTTP/2")
	}
	if h := transport.HTTP2; h.SendPingTimeout <= 0 || h.PingTimeout <= 0 || h.SendPingTimeout+h.PingTimeout > 25*time.Second {
		t.Errorf("hỏi sau %v, chờ %v", h.SendPingTimeout, h.PingTimeout)
	}
}

// Bản HTTP/2 của TestLostAnswerNotResent: mất kết nối sau khi server đã nhận thì việc ghi không được tự gửi lại.
func TestLostAnswerNotResentOverHTTP2(t *testing.T) {
	for name, lose := range map[string]func(*server, *cable, http.ResponseWriter){
		"chết im lặng": func(_ *server, c *cable, _ http.ResponseWriter) { c.cut() },
		"đứt hẳn":      func(s *server, _ *cable, _ http.ResponseWriter) { s.CloseClientConnections() },
		"hủy yêu cầu":  func(*server, *cable, http.ResponseWriter) { panic(http.ErrAbortHandler) },
	} {
		for _, body := range []string{`{"a":1}`, ""} {
			t.Run(name+" "+body, func(t *testing.T) {
				s, c := newSecureServer(t)
				b := newBridge(t, s.URL, &secrets{})
				trust(t, b, s)
				login(t, b, "lan")
				if w := send(t, b, "GET", "/v1/menu", ""); w.Code != http.StatusOK {
					t.Fatal(w.Code)
				}
				s.set(func() {
					s.handle = func(w http.ResponseWriter, r *http.Request) {
						lose(s, c, w)
						<-r.Context().Done()
					}
				})
				if w := send(t, b, "POST", "/v1/orders", body, "Idempotency-Key", "k-1"); code(t, w) != CodeOffline {
					t.Errorf("trang nhận %s", w.Body)
				}
				time.Sleep(200 * time.Millisecond)
				got, _ := s.requests("/v1/orders")
				if len(got) != 1 || got[0].ProtoMajor != 2 {
					t.Errorf("việc ghi được gửi %d lần", len(got))
				}
			})
		}
	}
}
