package httpapi_test

import (
	"bufio"
	"context"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/lehieu2003/coffee-pos/server/internal/auth/authtest"
	"github.com/lehieu2003/coffee-pos/server/internal/platform/config"
	"github.com/lehieu2003/coffee-pos/server/internal/platform/events"
	"github.com/lehieu2003/coffee-pos/server/internal/transport/httpapi"
)

// run chạy hub đến khi ctx bị hủy hoặc test xong, và trả một luồng của nó sau khi đã nghe được database.
func (s server) run(ctx context.Context, t *testing.T, hub *events.Hub) *events.Stream {
	t.Helper()
	stream, err := hub.Subscribe(uuid.New(), uuid.New())
	if err != nil {
		t.Fatal(err)
	}
	ctx, stop := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() {
		defer close(done)
		hub.Run(ctx)
	}()
	t.Cleanup(func() {
		stop()
		<-done
	})
	select {
	case <-stream.Ready():
		stream.Take()
	case <-time.After(10 * time.Second):
		t.Fatal("Hub không nghe được database")
	}
	return stream
}

// live là s chạy trên cổng thật, với giới hạn thời gian ngắn hơn nhiều so với tuổi của luồng.
func (s server) live(t *testing.T) string {
	t.Helper()
	return s.liveUntil(t.Context(), t).URL
}

// liveUntil như live, và hub dừng khi ctx bị hủy, như lúc server tắt.
func (s server) liveUntil(ctx context.Context, t *testing.T) *httptest.Server {
	t.Helper()
	hub := events.NewHub(s.pool, slog.New(slog.DiscardHandler))
	handler := httpapi.NewWithHub(s.pool, config.Config{MinDesktopVersion: "1.2.3"},
		slog.New(slog.NewJSONHandler(s.logs, nil)), authtest.NewHasher(), hub)
	h := httptest.NewUnstartedServer(handler)
	h.Config.ReadTimeout, h.Config.WriteTimeout = time.Second, time.Second
	h.Start()
	t.Cleanup(h.Close)
	s.run(ctx, t, hub) // Dừng trước h.Close, vốn chờ mọi luồng đóng.
	return h
}

// open mở luồng sự kiện. lines đóng khi luồng đóng.
func open(t *testing.T, url, token string) (lines <-chan string) {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, url+"/v1/events", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer "+token)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = res.Body.Close() })
	if got := res.Header.Get("Content-Type"); res.StatusCode != http.StatusOK || got != "text/event-stream" || res.Header.Get("Cache-Control") != "no-store" {
		t.Fatalf("mở luồng: %d, %v", res.StatusCode, res.Header)
	}
	out := make(chan string, 100)
	go func() {
		defer close(out)
		for scanner := bufio.NewScanner(res.Body); scanner.Scan(); {
			out <- scanner.Text()
		}
	}()
	return out
}

// nextEvent trả sự kiện kế tiếp, bỏ qua chú thích giữ kết nối; "" khi luồng đóng.
func nextEvent(t *testing.T, lines <-chan string, within time.Duration) string {
	t.Helper()
	var event []string
	for deadline := time.After(within); ; {
		select {
		case line, ok := <-lines:
			switch {
			case !ok:
				return ""
			case line == "" && len(event) > 0:
				return strings.Join(event, "\n")
			case line != "" && !strings.HasPrefix(line, ":"):
				event = append(event, line)
			}
		case <-deadline:
			t.Fatalf("chờ %v không có gì", within)
		}
	}
}

// Luồng sống lâu hơn mọi giới hạn dành cho một yêu cầu thường: 15 giây của limitRequest và hai giới hạn của http.Server.
func TestEventStreamOutlivesRequestLimits(t *testing.T) {
	t.Parallel()
	s := newServer(t)
	manager := s.session(t, s.addUser(t, "quanly", "manager"))
	url := s.live(t)
	lines := open(t, url, manager)
	const want = "event: changed\ndata: {\"topic\":\"menu\"}"
	for i, wait := range []time.Duration{0, 2 * time.Second, 15 * time.Second} {
		time.Sleep(wait)
		s.call(t, manager, "POST", "/v1/categories", object{"name": uuid.NewString(), "position": i, "active": true}).want(t, http.StatusCreated)
		if got := nextEvent(t, lines, 5*time.Second); got != want {
			t.Fatalf("sau %v: sự kiện = %q", wait, got)
		}
	}
}

func TestEventStreamClosesWithSession(t *testing.T) {
	t.Parallel()
	s := newServer(t)
	url := s.live(t)
	for name, revoke := range map[string]func(id uuid.UUID, token string){
		"đăng xuất": func(_ uuid.UUID, token string) {
			s.call(t, token, "POST", "/v1/auth/logout", nil).want(t, http.StatusNoContent)
		},
		"khóa tài khoản": func(id uuid.UUID, _ string) { s.exec(t, "UPDATE users SET active = false WHERE id = $1", id) },
		"hết hạn": func(id uuid.UUID, _ string) {
			s.exec(t, "UPDATE sessions SET created_at = now() - interval '2 hours', expires_at = now() - interval '1 second' WHERE user_id = $1", id)
		},
		"mất vai trò": func(id uuid.UUID, _ string) { s.exec(t, "DELETE FROM user_roles WHERE user_id = $1", id) },
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			id := s.addUser(t, "u"+uuid.NewString()[:8], "cashier")
			token := s.session(t, id)
			lines := open(t, url, token)
			stays := open(t, url, s.session(t, s.addUser(t, "u"+uuid.NewString()[:8], "cashier")))
			revoke(id, token)
			if got := nextEvent(t, lines, 15*time.Second); got != "" {
				t.Errorf("nhận %q thay vì luồng đóng", got)
			}
			select {
			case line, ok := <-stays:
				if !ok {
					t.Errorf("luồng của người khác cũng đóng, %q", line)
				}
			default:
			}
		})
	}
}

// openWithoutBody mở luồng bằng một yêu cầu khai có thân mà không gửi. net/http đọc thân trước khi trả lời, nên việc đó phải
// có hạn. Kênh trả về đóng khi server ngắt kết nối.
func openWithoutBody(t *testing.T, url, token string) <-chan struct{} {
	t.Helper()
	conn, err := (&net.Dialer{}).DialContext(t.Context(), "tcp", strings.TrimPrefix(url, "http://"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	if _, err := io.WriteString(conn, "GET /v1/events HTTP/1.1\r\nHost: pos\r\nAuthorization: Bearer "+token+"\r\nContent-Length: 1\r\n\r\n"); err != nil {
		t.Fatal(err)
	}
	closed := make(chan struct{})
	go func() {
		defer close(closed)
		_, _ = io.Copy(io.Discard, conn)
	}()
	return closed
}

func TestEventStreamWithMissingBodyClosesWithSession(t *testing.T) {
	t.Parallel()
	s := newServer(t)
	url := s.live(t)
	id := s.addUser(t, "thungan", "cashier")
	closed := openWithoutBody(t, url, s.session(t, id))
	time.Sleep(2 * time.Second) // Quá ReadTimeout.
	s.exec(t, "DELETE FROM sessions WHERE user_id = $1", id)
	select {
	case <-closed:
	case <-time.After(20 * time.Second):
		t.Fatal("luồng còn sống sau khi phiên bị thu hồi")
	}
}

func TestEventStreamWithMissingBodyDoesNotDelayShutdown(t *testing.T) {
	t.Parallel()
	s := newServer(t)
	ctx, stop := context.WithCancel(t.Context())
	defer stop()
	h := s.liveUntil(ctx, t)
	token := s.session(t, s.addUser(t, "thungan", "cashier"))
	openWithoutBody(t, h.URL, token)
	time.Sleep(2 * time.Second)
	stop()
	stopping, cancel := context.WithTimeout(t.Context(), 8*time.Second)
	defer cancel()
	if err := h.Config.Shutdown(stopping); err != nil {
		t.Errorf("server không dừng được: %v", err)
		h.CloseClientConnections()
	}
}

func TestEventStreamNeedsSession(t *testing.T) {
	t.Parallel()
	s := newServer(t)
	s.call(t, "", "GET", "/v1/events", nil).wantError(t, http.StatusUnauthorized, "unauthenticated", "")
	s.call(t, "sai", "GET", "/v1/events", nil).wantError(t, http.StatusUnauthorized, "unauthenticated", "")
}

// stuck là kết nối của một app không đọc: ghi được một lần, rồi mọi lần sau treo đến hạn ghi.
type stuck struct {
	*httptest.ResponseRecorder
	writes   int
	deadline time.Time
}

func (*stuck) SetReadDeadline(time.Time) error      { return nil }
func (w *stuck) SetWriteDeadline(d time.Time) error { w.deadline = d; return nil }

func (w *stuck) Write(p []byte) (int, error) {
	if w.writes++; w.writes == 1 {
		return w.ResponseRecorder.Write(p)
	}
	if w.deadline.IsZero() {
		w.deadline = time.Now().Add(time.Hour)
	}
	time.Sleep(time.Until(w.deadline))
	return 0, os.ErrDeadlineExceeded
}

func TestEventStreamDropsClientThatStopsReading(t *testing.T) {
	t.Parallel()
	s := newServer(t)
	manager := s.session(t, s.addUser(t, "quanly", "manager"))
	hub := events.NewHub(s.pool, slog.New(slog.DiscardHandler))
	handler := httpapi.NewWithHub(s.pool, config.Config{}, slog.New(slog.NewJSONHandler(io.Discard, nil)), authtest.NewHasher(), hub)
	done := make(chan struct{})
	go func() {
		defer close(done)
		r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/v1/events", nil)
		r.Header.Set("Authorization", "Bearer "+manager)
		handler.ServeHTTP(&stuck{ResponseRecorder: httptest.NewRecorder()}, r)
	}()
	s.run(t.Context(), t, hub)
	s.call(t, manager, "POST", "/v1/categories", object{"name": "Trà", "position": 0, "active": true}).want(t, http.StatusCreated)
	select {
	case <-done:
	case <-time.After(20 * time.Second):
		t.Fatal("luồng của app không đọc vẫn còn")
	}
}
