// Command uptime runs the monitoring service.
package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"github.com/sonaneir/uptime/internal/config"
	"github.com/sonaneir/uptime/internal/notify"
)

func main() {
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, nil)))

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	// After the first signal the next one stops the process at once.
	context.AfterFunc(ctx, stop)

	if err := start(ctx); err != nil {
		slog.Error("service failed", "error", err)
		os.Exit(1)
	}
}

func start(ctx context.Context) error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}

	var sender notify.Sender
	if cfg.TelegramToken != "" {
		sender = notify.NewTelegram(cfg.TelegramToken, cfg.TelegramChatID)
	}

	return run(ctx, cfg, sender)
}
