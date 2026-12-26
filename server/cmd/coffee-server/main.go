// Lệnh coffee-server là server của Coffee POS.
package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"github.com/lehieu2003/coffee-pos/server/internal/config"
	"github.com/lehieu2003/coffee-pos/server/internal/db"
	"github.com/lehieu2003/coffee-pos/server/internal/version"
)

// CI dựa vào "Cách dùng:" và mã thoát 2 để biết một bản cũ chưa có lệnh nào đó.
const usage = `Cách dùng: coffee-server <lệnh>

  migrate   đưa database lên schema mới nhất
  version   in phiên bản`

func main() {
	os.Exit(run(os.Args[1:]))
}

// run trả về mã thoát.
func run(args []string) int {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	command := ""
	if len(args) == 1 {
		command = args[0]
	}
	var err error
	switch command {
	case "migrate":
		err = migrate(ctx)
	case "version":
		fmt.Println(version.Version)
	default:
		fmt.Fprintln(os.Stderr, usage)
		return 2
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "Lỗi:", err)
		return 1
	}
	return 0
}

func migrate(ctx context.Context) error {
	cfg, err := config.Load(os.Getenv)
	if err != nil {
		return err
	}
	return db.Migrate(ctx, cfg.DatabaseURL)
}
