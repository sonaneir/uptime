// Command uptime runs the monitoring service.
package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"github.com/sonaneir/uptime/internal/config"
	"github.com/sonaneir/uptime/internal/monitor"
	"github.com/sonaneir/uptime/internal/notify"
)

func main() {
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, nil)))

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	// After the first signal the next one stops the process at once.
	context.AfterFunc(ctx, stop)

	// Without arguments the program is the service. A command is run by a person, so its errors are plain text.
	if args := os.Args[1:]; len(args) > 0 {
		if err := command(ctx, args); err != nil {
			fmt.Fprintln(os.Stderr, "uptime:", err)
			os.Exit(1)
		}
		return
	}

	if err := start(ctx); err != nil {
		slog.Error("service failed", "error", err)
		os.Exit(1)
	}
}

func command(ctx context.Context, args []string) error {
	switch args[0] {
	case "apply":
		return applyCommand(ctx, args[1:], os.Stdin, os.Stdout)
	case "password":
		password, err := readPassword(os.Stdin, os.Stderr)
		if err != nil {
			return err
		}

		return passwordCommand(password, os.Stdout)
	case "token":
		cfg, err := config.Load()
		if err != nil {
			return err
		}

		return tokenCommand(ctx, cfg, args[1:], os.Stdout)
	default:
		return fmt.Errorf("unknown command %q, use apply, password or token", args[0])
	}
}

func start(ctx context.Context) error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}

	senders, err := newSenders(cfg)
	if err != nil {
		return err
	}

	return run(ctx, cfg, senders)
}

// newSenders returns a sender for every channel that has settings.
func newSenders(cfg config.Config) (map[monitor.Channel]notify.Sender, error) {
	senders := make(map[monitor.Channel]notify.Sender)

	if cfg.TelegramToken != "" {
		senders[monitor.ChannelTelegram] = notify.NewTelegram(cfg.TelegramToken, cfg.TelegramChatID)
	}

	if cfg.SlackWebhookURL != "" {
		senders[monitor.ChannelSlack] = notify.NewSlack(cfg.SlackWebhookURL)
	}

	if cfg.SMTPAddr != "" {
		email, err := notify.NewEmail(notify.EmailConfig{
			Addr:     cfg.SMTPAddr,
			Username: cfg.SMTPUsername,
			Password: cfg.SMTPPassword,
			From:     cfg.EmailFrom,
			To:       cfg.EmailTo,
		})
		if err != nil {
			return nil, fmt.Errorf("email settings: %w", err)
		}
		senders[monitor.ChannelEmail] = email
	}

	return senders, nil
}
