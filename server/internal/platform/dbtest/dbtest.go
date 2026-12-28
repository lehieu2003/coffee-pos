// Package dbtest cấp database PostgreSQL thật cho test. Cần Docker.
package dbtest

import (
	"context"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/modules/postgres"

	"github.com/lehieu2003/coffee-pos/server/internal/platform/db"
)

const (
	image    = "postgres:18"
	template = "coffee_template"
)

// server là container dùng chung cho mọi test của một package.
// testcontainers tự xóa container khi tiến trình test kết thúc, kể cả khi bị dừng giữa chừng.
type server struct {
	url string
	mu  sync.Mutex
	n   int
}

var start = sync.OnceValues(func() (*server, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()

	if err := useDockerContext(ctx); err != nil {
		return nil, err
	}
	container, err := postgres.Run(
		ctx, image,
		postgres.WithUsername("test"),
		postgres.WithPassword("test"),
		postgres.WithDatabase("postgres"),
		// Dữ liệu test nằm trong RAM: nhanh hơn và không để lại volume.
		testcontainers.WithTmpfs(map[string]string{"/var/lib/postgresql": "rw"}),
		testcontainers.WithCmdArgs("-c", "fsync=off", "-c", "max_connections=500"),
		postgres.BasicWaitStrategies(),
	)
	if err != nil {
		return nil, fmt.Errorf("chạy %s, Docker đã bật chưa: %w", image, err)
	}
	adminURL, err := container.ConnectionString(ctx, "sslmode=disable")
	if err != nil {
		return nil, err
	}

	s := &server{url: adminURL}
	if err := s.exec(ctx, "CREATE DATABASE "+template); err != nil {
		return nil, err
	}
	templateURL, err := s.databaseURL(template)
	if err != nil {
		return nil, err
	}
	if err := db.Migrate(ctx, templateURL); err != nil {
		return nil, err
	}
	return s, nil
})

// useDockerContext trỏ testcontainers đến Docker mà lệnh docker đang dùng. Tự nó chỉ dò các socket
// mặc định, nên không thấy OrbStack, Colima hay Docker từ xa.
func useDockerContext(ctx context.Context) error {
	if os.Getenv("DOCKER_HOST") != "" {
		return nil
	}
	host, err := exec.CommandContext(ctx, "docker", "context", "inspect", "--format", "{{.Endpoints.docker.Host}}").Output()
	if err != nil {
		// Không có lệnh docker thì để testcontainers tự dò.
		return nil
	}
	return os.Setenv("DOCKER_HOST", strings.TrimSpace(string(host)))
}

// New trả về pool đến một database riêng đã migrate. Gọi được từ các test chạy song song.
func New(t *testing.T) *pgxpool.Pool {
	t.Helper()
	pool, err := db.Open(t.Context(), create(t, template))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	return pool
}

// NewEmpty trả về địa chỉ của một database riêng chưa có bảng nào.
func NewEmpty(t *testing.T) string {
	t.Helper()
	return create(t, "template0")
}

func create(t *testing.T, from string) string {
	t.Helper()
	s, err := start()
	if err != nil {
		t.Fatal(err)
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	s.n++
	name := fmt.Sprintf("test_%d", s.n)
	if err := s.exec(t.Context(), fmt.Sprintf("CREATE DATABASE %s TEMPLATE %s", name, from)); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		if err := s.exec(ctx, "DROP DATABASE "+name+" WITH (FORCE)"); err != nil {
			t.Error(err)
		}
	})
	address, err := s.databaseURL(name)
	if err != nil {
		t.Fatal(err)
	}
	return address
}

func (s *server) exec(ctx context.Context, sql string) error {
	conn, err := pgx.Connect(ctx, s.url)
	if err != nil {
		return err
	}
	defer func() { _ = conn.Close(ctx) }()
	_, err = conn.Exec(ctx, sql)
	return err
}

func (s *server) databaseURL(name string) (string, error) {
	u, err := url.Parse(s.url)
	if err != nil {
		return "", err
	}
	u.Path = "/" + name
	return u.String(), nil
}
