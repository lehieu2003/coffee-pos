// Lệnh coffee-server là server của Coffee POS.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/term"

	"github.com/lehieu2003/coffee-pos/server/internal/auth"
	settingsbiz "github.com/lehieu2003/coffee-pos/server/internal/modules/settings/business"
	settingsrepo "github.com/lehieu2003/coffee-pos/server/internal/modules/settings/repository"
	"github.com/lehieu2003/coffee-pos/server/internal/platform/config"
	"github.com/lehieu2003/coffee-pos/server/internal/platform/db"
	"github.com/lehieu2003/coffee-pos/server/internal/platform/events"
	"github.com/lehieu2003/coffee-pos/server/internal/platform/idempotency"
	"github.com/lehieu2003/coffee-pos/server/internal/platform/version"
	"github.com/lehieu2003/coffee-pos/server/internal/transport/httpapi"
)

// CI dựa vào "Cách dùng:" và mã thoát 2 để biết một bản cũ chưa có lệnh nào đó.
const usage = `Cách dùng: coffee-server <lệnh>

  serve     chạy API
  migrate   đưa database lên schema mới nhất
  create-manager --username <tên đăng nhập> --display-name <tên hiển thị>
            tạo tài khoản quản lý, đọc mật khẩu từ stdin
  version   in phiên bản`

const (
	// Phải dài hơn thời gian xử lý tối đa của một yêu cầu trong httpapi.
	shutdownTimeout = 25 * time.Second
	cleanupInterval = 10 * time.Minute
)

type streams struct {
	in       io.Reader
	out, err io.Writer
}

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	// Tín hiệu thứ hai dừng ngay, không chờ.
	context.AfterFunc(ctx, stop)
	os.Exit(run(ctx, os.Args[1:], streams{os.Stdin, os.Stdout, os.Stderr}, os.Getenv))
}

// run trả về mã thoát.
func run(ctx context.Context, args []string, std streams, getenv func(string) string) int {
	command := ""
	if len(args) > 0 {
		command, args = args[0], args[1:]
	}
	var action func() error
	switch command {
	case "serve":
		action = func() error { return serve(ctx, std.out, getenv) }
	case "migrate":
		action = func() error { return migrate(ctx, getenv) }
	case "version":
		action = func() error {
			_, err := fmt.Fprintln(std.out, version.Version)
			return err
		}
	case "create-manager":
		flags := flag.NewFlagSet(command, flag.ContinueOnError)
		flags.SetOutput(io.Discard)
		username := flags.String("username", "", "")
		displayName := flags.String("display-name", "", "")
		if err := flags.Parse(args); err == nil && *username != "" && *displayName != "" {
			args = flags.Args()
			action = func() error { return createManager(ctx, std, getenv, *username, *displayName) }
		}
	}
	if action == nil || len(args) != 0 {
		_, _ = fmt.Fprintln(std.err, usage)
		return 2
	}
	if err := action(); err != nil {
		_, _ = fmt.Fprintln(std.err, "Lỗi:", err)
		return 1
	}
	return 0
}

func migrate(ctx context.Context, getenv func(string) string) error {
	cfg, err := config.Load(getenv)
	if err != nil {
		return err
	}
	return db.Migrate(ctx, cfg.DatabaseURL)
}

// serve chạy đến khi ctx bị hủy, rồi chờ các yêu cầu đang xử lý xong.
func serve(ctx context.Context, out io.Writer, getenv func(string) string) error {
	cfg, err := config.Load(getenv)
	if err != nil {
		return err
	}
	logger := slog.New(slog.NewJSONHandler(out, &slog.HandlerOptions{Level: cfg.LogLevel}))
	pool, err := db.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()

	listener, err := (&net.ListenConfig{}).Listen(ctx, "tcp", cfg.ListenAddr)
	if err != nil {
		return err
	}
	hub := events.NewHub(pool, logger)
	services := httpapi.Services{Settings: settingsbiz.NewService(settingsrepo.New(pool))}
	server := &http.Server{
		Handler:           httpapi.New(pool, cfg, logger, hub, services),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      35 * time.Second,
		IdleTimeout:       2 * time.Minute,
		MaxHeaderBytes:    16 << 10,
		ErrorLog:          slog.NewLogLogger(logger.Handler(), slog.LevelWarn),
	}
	go cleanup(ctx, pool, logger)
	// Dừng cùng lúc với ctx, nên Shutdown không phải chờ các luồng sự kiện.
	go hub.Run(ctx)
	failed := make(chan error, 1)
	go func() { failed <- server.Serve(listener) }()
	logger.Info("server đã chạy", "address", listener.Addr().String(), "version", version.Version, "transfer_mode", cfg.TransferMode)

	select {
	case err := <-failed:
		return err
	case <-ctx.Done():
	}
	logger.Info("server đang dừng")
	stopping, cancel := context.WithTimeout(context.WithoutCancel(ctx), shutdownTimeout)
	defer cancel()
	if err := server.Shutdown(stopping); err != nil {
		_ = server.Close()
		return fmt.Errorf("dừng server: %w", err)
	}
	return nil
}

// cleanup dọn phiên hết hạn, các lần đăng nhập sai và khóa chống trùng cũ, ngay lúc chạy rồi theo chu kỳ.
func cleanup(ctx context.Context, pool *pgxpool.Pool, logger *slog.Logger) {
	ticker := time.NewTicker(cleanupInterval)
	defer ticker.Stop()
	for {
		if err := auth.Cleanup(ctx, pool); err != nil && ctx.Err() == nil {
			logger.Error("dọn phiên hết hạn", "error", err)
		}
		if err := idempotency.Cleanup(ctx, pool); err != nil && ctx.Err() == nil {
			logger.Error("dọn khóa chống trùng", "error", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func createManager(ctx context.Context, std streams, getenv func(string) string, username, displayName string) error {
	cfg, err := config.Load(getenv)
	if err != nil {
		return err
	}
	password, err := readPassword(std)
	if err != nil {
		return err
	}
	pool, err := db.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()
	if err := auth.CreateManager(ctx, pool, username, displayName, password); err != nil {
		return err
	}
	_, err = fmt.Fprintln(std.out, "Đã tạo quản lý", strings.TrimSpace(username))
	return err
}

// readPassword đọc một dòng. Gõ tay thì hỏi và không hiện chữ; khoảng trắng hai đầu được giữ nguyên.
func readPassword(std streams) (string, error) {
	if file, ok := std.in.(*os.File); ok && term.IsTerminal(int(file.Fd())) {
		_, _ = fmt.Fprint(std.err, "Mật khẩu: ")
		password, err := term.ReadPassword(int(file.Fd()))
		_, _ = fmt.Fprintln(std.err)
		return string(password), err
	}
	// Đọc dư so với giới hạn 128 ký tự, để mật khẩu quá dài bị báo lỗi chứ không bị cắt.
	data, err := io.ReadAll(io.LimitReader(std.in, 4096))
	if err != nil {
		return "", fmt.Errorf("đọc mật khẩu: %w", err)
	}
	password := strings.TrimSuffix(strings.TrimSuffix(string(data), "\n"), "\r")
	if strings.ContainsAny(password, "\r\n") {
		return "", errors.New("mật khẩu chỉ được có một dòng")
	}
	return password, nil
}
