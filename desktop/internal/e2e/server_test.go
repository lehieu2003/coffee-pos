//go:build e2e

package e2e

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"net"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

// Thời hạn của một lệnh Docker. Lần đầu phải tải image và build server.
const (
	startTimeout   = 5 * time.Minute
	commandTimeout = time.Minute
)

// stack là một bộ server riêng của test, dựng từ server/Dockerfile và các file trong deploy/ như make local-up.
type stack struct {
	project, image, url string
	env                 []string
	// ctx bị hủy khi test bị ngắt, để không lệnh nào còn tạo thêm container trong lúc dọn.
	ctx context.Context
	// earlier là log của các container đã bị xóa.
	earlier string
}

// newStack bật server trên một cổng trống. Khi test xong, hoặc bị dừng bằng Ctrl+C, mọi container, volume, mạng và image
// của nó bị xóa; test lỗi thì log của server được in ra trước.
func newStack(t *testing.T) *stack {
	t.Helper()
	deploy, err := filepath.Abs("../../../deploy")
	if err != nil {
		t.Fatal(err)
	}
	name := fmt.Sprintf("coffee-pos-e2e-%d-%d", os.Getpid(), rand.Uint32()) //nolint:gosec // Chỉ để tên không trùng.
	ctx, cancel := context.WithCancel(context.Background())
	s := &stack{ctx: ctx, project: name, image: "coffee-pos-server:" + name}
	s.env = append(os.Environ(), "COMPOSE_PROJECT_NAME="+name, "SERVER_IMAGE="+s.image, "SITE_ADDRESS=:80",
		"POSTGRES_PASSWORD=e2e", "VERSION=e2e", "MIN_DESKTOP_VERSION=", "LOG_LEVEL=",
		"COMPOSE_FILE="+filepath.Join(deploy, "compose.yaml")+string(os.PathListSeparator)+filepath.Join(deploy, "compose.local.yaml"),
		"COMPOSE_PATH_SEPARATOR="+string(os.PathListSeparator), "COMPOSE_PROFILES=")

	interrupted := make(chan os.Signal, 1)
	signal.Notify(interrupted, os.Interrupt, syscall.SIGTERM)
	go func() {
		if _, ok := <-interrupted; ok {
			fmt.Fprintln(os.Stderr, "Bị dừng, đang dọn", s.project)
			cancel()
			fmt.Fprint(os.Stderr, s.remove())
			os.Exit(130)
		}
	}()
	t.Cleanup(func() {
		if t.Failed() {
			t.Logf("log của server:\n%s", s.logs())
		}
		if problem := s.remove(); problem != "" {
			t.Errorf("chưa dọn hết: %s", problem)
		}
		cancel()
		signal.Stop(interrupted)
		close(interrupted)
	})

	if out, err := s.docker(startTimeout, "", "compose", "build", "--quiet"); err != nil {
		t.Fatalf("build image: %v\n%s", err, out)
	}
	// Có thể có chương trình khác lấy cổng ngay sau khi freePort thử, nên phải thử cổng khác.
	for try := 1; ; try++ {
		port := freePort(t)
		s.url = "http://127.0.0.1:" + port
		s.env = append(s.env, "LOCAL_PORT="+port)
		out, err := s.docker(startTimeout, "", "compose", "up", "-d", "--wait")
		if err == nil {
			return s
		}
		if try == 3 || !strings.Contains(out, "port") {
			t.Fatalf("bật server: %v\n%s", err, out)
		}
	}
}

// freePort trả về một cổng trống dưới dải cổng mà hệ điều hành tự cấp, để không ai được cấp cổng đó trong lúc server tắt.
func freePort(t *testing.T) string {
	t.Helper()
	for range 100 {
		port := strconv.Itoa(20000 + rand.IntN(10000)) //nolint:gosec // Chỉ để chọn cổng.
		if l, err := net.Listen("tcp", "127.0.0.1:"+port); err == nil {
			_ = l.Close()
			return port
		}
	}
	t.Fatal("không tìm được cổng trống")
	return ""
}

// docker chạy một lệnh docker với stdin và trả về mọi thứ nó in ra.
func (s *stack) docker(timeout time.Duration, stdin string, args ...string) (string, error) {
	var out bytes.Buffer
	err := s.run(timeout, stdin, &out, &out, args...)
	return out.String(), err
}

func (s *stack) run(timeout time.Duration, stdin string, stdout, stderr *bytes.Buffer, args ...string) error {
	ctx, cancel := context.WithTimeout(s.ctx, timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, "docker", args...) //nolint:gosec // Tham số do test đặt.
	cmd.Env, cmd.Stdin, cmd.Stdout, cmd.Stderr = s.env, strings.NewReader(stdin), stdout, stderr
	cmd.WaitDelay = 5 * time.Second
	if err := cmd.Run(); err != nil {
		return cmp.Or(ctx.Err(), err)
	}
	return nil
}

func (s *stack) must(t *testing.T, timeout time.Duration, stdin string, args ...string) string {
	t.Helper()
	out, err := s.docker(timeout, stdin, args...)
	if err != nil {
		t.Fatalf("docker %s: %v\n%s", strings.Join(args, " "), err, out)
	}
	return out
}

// down xóa mọi container và mạng, chỉ giữ volume, như make local-down.
func (s *stack) down(t *testing.T) {
	t.Helper()
	s.earlier = s.logs()
	s.must(t, commandTimeout, "", "compose", "down")
}

func (s *stack) up(t *testing.T) {
	t.Helper()
	s.must(t, commandTimeout, "", "compose", "up", "-d", "--wait")
}

func (s *stack) logs() string {
	out, err := s.docker(commandTimeout, "", "compose", "logs", "--no-color", "--timestamps", "server", "migrate", "caddy")
	if err != nil {
		out += err.Error()
	}
	return s.earlier + out
}

// remove xóa mọi thứ của stack và trả về lỗi, nếu có.
func (s *stack) remove() string {
	clean := *s
	clean.ctx = context.WithoutCancel(s.ctx)
	var problems strings.Builder
	if out, err := clean.docker(commandTimeout, "", "compose", "down", "--volumes", "--remove-orphans"); err != nil {
		fmt.Fprintf(&problems, "%v\n%s", err, out)
	}
	if out, err := clean.docker(commandTimeout, "", "image", "rm", s.image); err != nil && !strings.Contains(out, "No such image") {
		fmt.Fprintf(&problems, "%v\n%s", err, out)
	}
	return problems.String()
}

// createManager tạo quản lý bằng lệnh trong docs/runbooks/deploy.md.
func (s *stack) createManager(t *testing.T, username, name, password string) {
	t.Helper()
	s.must(t, commandTimeout, password+"\n", "compose", "exec", "-T", "server",
		"/coffee-server", "create-manager", "--username", username, "--display-name", name)
}

// query chạy câu SQL trả về một giá trị JSON và đọc nó vào out.
func (s *stack) query(t *testing.T, sql string, out any) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	if err := s.run(commandTimeout, "", &stdout, &stderr, "compose", "exec", "-T", "postgres",
		"psql", "-U", "coffee", "-X", "-A", "-t", "-v", "ON_ERROR_STOP=1", "-c", sql); err != nil {
		t.Fatalf("%s: %v\n%s", sql, err, stderr.String())
	}
	if err := json.Unmarshal(stdout.Bytes(), out); err != nil {
		t.Fatalf("%s: %v\n%s", sql, err, stdout.String())
	}
}
