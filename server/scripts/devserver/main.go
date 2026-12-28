// Command devserver runs a persistent local console without applying release migrations.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"github.com/q4speed/1panel-dsh/server/backend/src/app"
	"github.com/q4speed/1panel-dsh/server/backend/src/platform/config"
	"github.com/q4speed/1panel-dsh/server/backend/src/platform/database"
	"github.com/q4speed/1panel-dsh/server/scripts/dbdev"
)

func main() {
	restart := flag.Bool("restart", false, "restart the existing development console on macOS")
	flag.Parse()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx, *restart); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(ctx context.Context, restart bool) error {
	cfg, err := config.Load(os.Getenv)
	if err != nil {
		return err
	}
	if !cfg.Development || cfg.DatabaseURL == "" {
		return errors.New("需要 development 模式及已配置的 PostgreSQL 测试库")
	}
	pool, err := database.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()
	if err := dbdev.Prepare(ctx, pool.ORM); err != nil {
		return err
	}
	if restart {
		if err := stopPrevious(ctx, cfg.Listen); err != nil {
			return err
		}
	}
	fmt.Println("使用已配置的 PostgreSQL 测试库，数据持久化保存，不写入升级记录。")
	return app.ServeDevelopment(ctx, cfg, pool, slog.Default())
}
