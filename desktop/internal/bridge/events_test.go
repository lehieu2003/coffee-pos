package bridge

import (
	"context"
	"io"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"
)

// connection là một luồng mà bridge đã mở đến máy chủ giả.
type connection struct {
	token string
	send  chan string
	// gone đóng khi bridge ngắt luồng.
	gone <-chan struct{}
}

func (c connection) changed(topics ...string) {
	for _, topic := range topics {
		c.send <- "event: changed\ndata: {\"topic\":\"" + topic + "\"}\n\n"
	}
}

// streams cho máy chủ giả nhận GET /v1/events. Đóng send thì luồng đóng.
func (s *server) streams(t *testing.T) <-chan connection {
	t.Helper()
	opened := make(chan connection, 16)
	s.set(func() {
		s.handle = func(w http.ResponseWriter, r *http.Request) {
			c := connection{strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer "), make(chan string, 100), r.Context().Done()}
			w.Header().Set("Content-Type", "text/event-stream")
			_, _ = io.WriteString(w, ":\n\n")
			_ = http.NewResponseController(w).Flush()
			opened <- c
			for {
				select {
				case <-r.Context().Done():
					return
				case text, ok := <-c.send:
					if !ok {
						return
					}
					_, _ = io.WriteString(w, text)
					_ = http.NewResponseController(w).Flush()
				}
			}
		}
	})
	return opened
}

// following là bridge đang chạy với nhịp nhanh cho test, và các lời báo nó gửi cho trang. prepare chạy trước khi nó nối.
func following(t *testing.T, url string, prepare ...func(*Bridge)) (*Bridge, <-chan Change) {
	t.Helper()
	changes := make(chan Change, 100)
	b, err := New(Options{
		DefaultURL: url, Dir: t.TempDir(), Secrets: &secrets{}, Version: "0.1.0",
		OnChange: func(c Change) { changes <- c },
	})
	if err != nil {
		t.Fatal(err)
	}
	b.pace = pace{first: 10 * time.Millisecond, longest: 50 * time.Millisecond, steady: time.Hour, quiet: 5 * time.Second, gap: 20 * time.Millisecond}
	for _, fn := range prepare {
		fn(b)
	}
	ctx, stop := context.WithCancel(t.Context())
	b.Start(ctx)
	t.Cleanup(func() {
		stop()
		b.wait.Wait()
	})
	return b, changes
}

func receive[T any](t *testing.T, from <-chan T, what string) T {
	t.Helper()
	select {
	case v := <-from:
		return v
	case <-time.After(5 * time.Second):
		t.Fatalf("không thấy %s", what)
		panic("")
	}
}

func silent[T any](t *testing.T, from <-chan T, what string) {
	t.Helper()
	select {
	case v := <-from:
		t.Errorf("%s: %+v", what, v)
	case <-time.After(200 * time.Millisecond):
	}
}

func wantChange(t *testing.T, changes <-chan Change, visit int, topics ...string) {
	t.Helper()
	if got := receive(t, changes, strings.Join(topics, ", ")); got.Visit != visit || !slices.Equal(got.Topics, topics) {
		t.Fatalf("trang nhận %+v, cần lượt %d và %v", got, visit, topics)
	}
}

var everything = []string{"menu", "orders", "settings", "shifts"}

func TestEventsReachPage(t *testing.T) {
	s := newServer(t)
	opened := s.streams(t)
	b, changes := following(t, s.URL)
	silent(t, opened, "nối khi chưa đăng nhập")
	visit := login(t, b, "lan").Visit
	c := receive(t, opened, "luồng")
	if c.token != "token-lan-1" {
		t.Errorf("token của luồng = %q", c.token)
	}
	// Có thể đã lỡ thay đổi trong lúc chưa nối.
	wantChange(t, changes, visit, everything...)
	c.changed("orders")
	wantChange(t, changes, visit, "orders")
	c.send <- ": chú thích\n\nevent: khac\ndata: {\"topic\":\"menu\"}\n\nevent: changed\ndata: {\"topic\":\"token-lan-1\"}\n\nevent: changed\ndata: hỏng\n\n"
	c.send <- "event: changed\r\ndata:{\"topic\":\"menu\"}\r\n\r\n"
	wantChange(t, changes, visit, "menu")
	silent(t, changes, "lời báo thừa")
}

func TestBurstIsMerged(t *testing.T) {
	s := newServer(t)
	opened := s.streams(t)
	b, changes := following(t, s.URL)
	b.pace.gap = 300 * time.Millisecond
	visit := login(t, b, "lan").Visit
	c := receive(t, opened, "luồng")
	wantChange(t, changes, visit, everything...)
	start := time.Now()
	for range 20 {
		c.changed("orders", "menu")
	}
	wantChange(t, changes, visit, "menu", "orders")
	if took := time.Since(start); took < 200*time.Millisecond {
		t.Errorf("báo lại sau %v, cần cách lần trước 300ms", took)
	}
	silent(t, changes, "lời báo thừa")
}

func TestReconnectAnnouncesEverything(t *testing.T) {
	s := newServer(t)
	opened := s.streams(t)
	b, changes := following(t, s.URL)
	visit := login(t, b, "lan").Visit
	for range 3 {
		c := receive(t, opened, "luồng")
		wantChange(t, changes, visit, everything...)
		close(c.send)
	}
}

func TestSilentStreamIsReplaced(t *testing.T) {
	s := newServer(t)
	opened := s.streams(t)
	b, _ := following(t, s.URL)
	b.pace.quiet = 100 * time.Millisecond
	login(t, b, "lan")
	c := receive(t, opened, "luồng")
	receive(t, c.gone, "việc bỏ luồng im lặng")
	receive(t, opened, "luồng mới")
}

func TestLogoutStopsStream(t *testing.T) {
	s := newServer(t)
	opened := s.streams(t)
	b, changes := following(t, s.URL)
	b.pace.gap = 300 * time.Millisecond
	visit := login(t, b, "lan").Visit
	c := receive(t, opened, "luồng")
	wantChange(t, changes, visit, everything...)
	c.changed("orders") // Còn chờ đủ nhịp thì đã đăng xuất.
	time.Sleep(50 * time.Millisecond)
	b.Session.Logout()
	receive(t, c.gone, "việc ngắt luồng")
	silent(t, opened, "nối lại sau khi đăng xuất")
	visit = login(t, b, "hoa").Visit
	if c := receive(t, opened, "luồng của người mới"); c.token != "token-hoa-2" {
		t.Errorf("token của luồng = %q", c.token)
	}
	wantChange(t, changes, visit, everything...)
	silent(t, changes, "lời báo của phiên cũ")
}

func TestSetServerMovesStream(t *testing.T) {
	first, second := newServer(t), newServer(t)
	oldStreams, newStreams := first.streams(t), second.streams(t)
	b, _ := following(t, first.URL)
	login(t, b, "lan")
	c := receive(t, oldStreams, "luồng")
	if r := b.Session.SetServer(second.URL); r.Error != nil {
		t.Fatal(r.Error)
	}
	receive(t, c.gone, "việc ngắt luồng")
	login(t, b, "lan")
	receive(t, newStreams, "luồng đến máy chủ mới")
	silent(t, oldStreams, "nối lại máy chủ cũ")
}

// Hết phiên thì hỏi đăng nhập lại, và không gõ cửa server bằng token đã chết.
func TestExpiredSessionStopsStream(t *testing.T) {
	s := newServer(t)
	opened := s.streams(t)
	b, changes := following(t, s.URL)
	visit := login(t, b, "lan").Visit
	c := receive(t, opened, "luồng")
	wantChange(t, changes, visit, everything...)
	s.expireAll()
	close(c.send)
	for end := time.Now().Add(5 * time.Second); !b.Session.State().NeedsLogin; time.Sleep(5 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal("không hỏi đăng nhập lại")
		}
	}
	time.Sleep(200 * time.Millisecond)
	if got, _ := s.requests("/v1/events"); len(got) != 2 {
		t.Errorf("nối %d lần, cần 2", len(got))
	}
	if again := login(t, b, "lan").Visit; again != visit {
		t.Fatalf("lượt = %d", again)
	}
	receive(t, opened, "luồng sau khi đăng nhập lại")
	wantChange(t, changes, visit, everything...)
}

// Proxy hay trang chào của Wi-Fi trả lời thay server thì chưa phải là đã nối.
func TestStreamFailuresKeepRetrying(t *testing.T) {
	for name, handle := range map[string]http.HandlerFunc{
		"không phải SSE": func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, `{"ok":true}`) },
		"503":            func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(503) },
		"401 của proxy":  func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(401) },
		"chuyển hướng":   func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, "/v1/menu", http.StatusFound) },
	} {
		t.Run(name, func(t *testing.T) {
			s := newServer(t)
			s.set(func() { s.handle = handle })
			b, changes := following(t, s.URL)
			login(t, b, "lan")
			silent(t, changes, "báo khi chưa nối được")
			if got, _ := s.requests("/v1/events"); len(got) < 2 {
				t.Errorf("mới thử %d lần", len(got))
			}
			if got, _ := s.requests("/v1/menu"); len(got) != 0 {
				t.Error("đi theo chuyển hướng")
			}
			if b.Session.State().NeedsLogin {
				t.Error("bắt đăng nhập lại dù server không nói hết phiên")
			}
		})
	}
}

func TestRetryDelay(t *testing.T) {
	seen := map[time.Duration]bool{}
	for failures, most := range []time.Duration{1, 2, 4, 8, 16, 30, 30, 30} {
		most *= time.Second
		for range 50 {
			d := defaultPace.delay(failures)
			if d < most/2 || d > most {
				t.Fatalf("lần %d chờ %v, cần từ %v đến %v", failures, d, most/2, most)
			}
			seen[d] = true
		}
	}
	if d := defaultPace.delay(1000); d > 30*time.Second || d < 15*time.Second {
		t.Errorf("lần 1000 chờ %v", d)
	}
	if len(seen) < 100 {
		t.Error("thời gian chờ không ngẫu nhiên")
	}
}

// Trang không mở được luồng: scheme pos chỉ trả lời khi phản hồi kết thúc, mà luồng thì không kết thúc.
func TestAPIRefusesEvents(t *testing.T) {
	s := newServer(t)
	b := newBridge(t, s.URL, &secrets{})
	login(t, b, "lan")
	w := send(t, b, "GET", "/v1/events", "")
	if w.Code != http.StatusNotFound || code(t, w) != "not_found" {
		t.Errorf("trang nhận %d %s", w.Code, w.Body)
	}
	if got, _ := s.requests("/v1/events"); len(got) != 0 {
		t.Error("yêu cầu đến được server")
	}
}
