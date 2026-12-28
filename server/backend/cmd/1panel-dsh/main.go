package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"github.com/q4speed/1panel-dsh/server/backend/src/app"
)

var version = "dev"

func main() {
	log := slog.New(slog.NewJSONHandler(os.Stderr, nil))
	cmd := "serve"
	if len(os.Args) > 1 {
		cmd = os.Args[1]
	}
	if (cmd == "init-admin" || cmd == "recover-admin") && len(os.Args) != 2 {
		log.Error("administrator commands accept no arguments")
		os.Exit(1)
	}
	if cmd == "version" {
		fmt.Println(version)
		return
	}
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	if err := app.Run(ctx, cmd, log); err != nil {
		log.Error("command failed", "error", err)
		os.Exit(1)
	}
}
