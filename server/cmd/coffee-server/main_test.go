package main

import (
	"bytes"
	"context"
	"io"
	"log/slog"
	"net"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/lehieu2003/coffee-pos/server/internal/platform/db"
	"github.com/lehieu2003/coffee-pos/server/internal/platform/dbtest"
)

type result struct {
	code        int
	out, errOut string
}

func command(t *testing.T, env map[string]string, stdin string, args ...string) result {
	t.Helper()
	var out, errOut bytes.Buffer
	code := run(t.Context(), args, streams{strings.NewReader(stdin), &out, &errOut}, func(k string) string { return env[k] })
	return result{code, out.String(), errOut.String()}
}

// CI dựa vào mã thoát 2 và "Cách dùng:" để biết bản cũ chưa có một lệnh.
func TestUsage(t *testing.T) {
	t.Parallel()
	for _, args := range [][]string{
		nil,
		{"la"},
		{"serve", "thua"},
		{"migrate", "thua"},
		{"create-manager"},
		{"create-manager", "--username", "lan"},
		{"create-manager", "--username", "lan", "--display-name", "Lan", "thua"},
		{"create-manager", "--username", "lan", "--display-name", "Lan", "--password", "bi-mat-123"},
	} {
		got := command(t, nil, "", args...)
		if got.code != 2 || !strings.HasPrefix(got.errOut, "Cách dùng:") {
			t.Errorf("%v: mã thoát %d, %q", args, got.code, got.errOut)
		}
	}
}

func TestCreateManagerCommand(t *testing.T) {
	t.Parallel()
	url := dbtest.NewEmpty(t)
	env := map[string]string{"DATABASE_URL": url}
	args := []string{"create-manager", "--username", "quanly", "--display-name", "Chị Lan"}
	if got := command(t, env, "", "migrate"); got.code != 0 {
		t.Fatal(got)
	}

	for _, stdin := range []string{"", "\n", "ngan\n", "mat-khau-dong-1\nmat-khau-dong-2\n"} {
		if got := command(t, env, stdin, args...); got.code != 1 {
			t.Errorf("stdin %q: %+v", stdin, got)
		}
	}

	const password = " mat-khau-1 " //nolint:gosec // mật khẩu giả cho test
	if got := command(t, env, password+"\r\n", args...); got.code != 0 || strings.Contains(got.out+got.errOut, password) {
		t.Fatalf("%+v", got)
	}
	pool, err := db.Open(t.Context(), url)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	hash := func() (h string) {
		if err := pool.QueryRow(t.Context(), "SELECT password_hash FROM users").Scan(&h); err != nil {
			t.Fatal(err)
		}
		return h
	}
	before := hash()
	if got := command(t, env, "mat-khau-khac\n", args...); got.code != 1 || !strings.Contains(got.errOut, "đã có") {
		t.Errorf("chạy lại: %+v", got)
	}
	if hash() != before {
		t.Error("chạy lại làm đổi mật khẩu")
	}
}

func TestServeStopsGracefully(t *testing.T) {
	t.Parallel()
	url := dbtest.NewEmpty(t)
	if err := db.Migrate(t.Context(), url); err != nil {
		t.Fatal(err)
	}
	listener, err := (&net.ListenConfig{}).Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	address := listener.Addr().String()
	_ = listener.Close()

	ctx, stop := context.WithCancel(t.Context())
	defer stop()
	env := map[string]string{"DATABASE_URL": url, "LISTEN_ADDR": address}
	done := make(chan int, 1)
	go func() {
		done <- run(ctx, []string{"serve"}, streams{strings.NewReader(""), io.Discard, io.Discard}, func(k string) string { return env[k] })
	}()

	ready := func() bool {
		req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, "http://"+address+"/readyz", nil)
		if err != nil {
			t.Fatal(err)
		}
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			return false
		}
		_ = res.Body.Close()
		return res.StatusCode == http.StatusOK
	}
	for deadline := time.Now().Add(20 * time.Second); !ready(); time.Sleep(20 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("server không sẵn sàng")
		}
	}

	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, "http://"+address+"/v1/meta", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("X-Thu", strings.Repeat("a", 32<<10))
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = res.Body.Close()
	if res.StatusCode != http.StatusRequestHeaderFieldsTooLarge {
		t.Errorf("header 32 KB: trạng thái %d, cần 431", res.StatusCode)
	}

	stream := openStream(t, url, address)

	// Yêu cầu đang gửi dở lúc server nhận tín hiệu dừng vẫn được trả lời.
	conn, err := (&net.Dialer{}).DialContext(t.Context(), "tcp", address)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close() }()
	body := `{"username":"khong-co","password":"sai"}`
	_, err = io.WriteString(conn, "POST /v1/auth/login HTTP/1.1\r\nHost: x\r\nContent-Type: application/json\r\nContent-Length: 40\r\n\r\n"+body[:10])
	if err != nil {
		t.Fatal(err)
	}
	time.Sleep(200 * time.Millisecond)
	stopped := time.Now()
	stop()
	time.Sleep(200 * time.Millisecond)
	if _, err := io.WriteString(conn, body[10:]); err != nil {
		t.Fatal(err)
	}
	answer, err := io.ReadAll(conn)
	if err != nil || !strings.HasPrefix(string(answer), "HTTP/1.1 401") {
		t.Errorf("phản hồi = %q, %v", answer, err)
	}
	// Luồng sự kiện đang mở không giữ server lại, và đóng gọn chứ không bị cắt ngang.
	if _, err := io.ReadAll(stream); err != nil {
		t.Errorf("luồng sự kiện: %v", err)
	}
	select {
	case code := <-done:
		if code != 0 {
			t.Errorf("mã thoát %d", code)
		}
		if took := time.Since(stopped); took > 5*time.Second {
			t.Errorf("server dừng sau %v", took)
		}
	case <-time.After(20 * time.Second):
		t.Fatal("server không dừng")
	}
}

// openStream mở luồng sự kiện bằng một phiên tạo thẳng trong database.
func openStream(t *testing.T, url, address string) io.Reader {
	t.Helper()
	pool, err := db.Open(t.Context(), url)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	_, err = pool.Exec(t.Context(), `WITH u AS (INSERT INTO users (username, display_name, password_hash) VALUES ('lan', 'Lan', 'x') RETURNING id)
		INSERT INTO sessions (user_id, token_hash, expires_at) SELECT id, sha256('phien-thu'), now() + interval '1 hour' FROM u`)
	if err != nil {
		t.Fatal(err)
	}
	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, "http://"+address+"/v1/events", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer phien-thu")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = res.Body.Close() })
	if res.StatusCode != http.StatusOK {
		t.Fatalf("mở luồng: %d", res.StatusCode)
	}
	return res.Body
}

func TestCleanupRemovesOldIdempotencyKeys(t *testing.T) {
	t.Parallel()
	pool := dbtest.New(t)
	_, err := pool.Exec(t.Context(), `WITH u AS (INSERT INTO users (username, display_name, password_hash) VALUES ('lan', 'Lan', 'x') RETURNING id)
		INSERT INTO idempotency_keys (actor_id, key, operation, request_hash, response, created_at)
		SELECT id, gen_random_uuid(), 'createOrder', sha256(''), '{}', now() - interval '8 days' FROM u`)
	if err != nil {
		t.Fatal(err)
	}
	ctx, stop := context.WithCancel(t.Context())
	defer stop()
	go cleanup(ctx, pool, slog.New(slog.DiscardHandler))
	for deadline := time.Now().Add(10 * time.Second); ; time.Sleep(20 * time.Millisecond) {
		var n int
		if err := pool.QueryRow(t.Context(), "SELECT count(*) FROM idempotency_keys").Scan(&n); err != nil {
			t.Fatal(err)
		}
		if n == 0 {
			return
		}
		if time.Now().After(deadline) {
			t.Fatal("khóa cũ không bị xóa")
		}
	}
}
