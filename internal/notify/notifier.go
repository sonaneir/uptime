package notify

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/sonaneir/uptime/internal/monitor"
)

const (
	pollInterval = 5 * time.Second
	batchSize    = 20
	minDelay     = 10 * time.Second
	maxDelay     = 10 * time.Minute
)

// Store is the notification queue.
type Store interface {
	PendingNotifications(ctx context.Context, channel monitor.Channel, limit int) ([]monitor.Notification, error)
	MarkNotificationSent(ctx context.Context, id int64) error
	RetryNotification(ctx context.Context, id int64, delay time.Duration) error
}

// Sender delivers a text message to the owner.
type Sender interface {
	Send(ctx context.Context, text string) error
}

// Notifier sends the queued notifications of one channel and retries failed ones.
type Notifier struct {
	store   Store
	channel monitor.Channel
	sender  Sender
}

// New returns a notifier that takes messages of the channel from store and delivers them with sender.
func New(store Store, channel monitor.Channel, sender Sender) *Notifier {
	return &Notifier{store: store, channel: channel, sender: sender}
}

// Run checks the queue until ctx is cancelled.
func (n *Notifier) Run(ctx context.Context) {
	ticker := time.NewTicker(pollInterval)
	defer ticker.Stop()

	for {
		if err := n.sendPending(ctx); err != nil && ctx.Err() == nil {
			slog.ErrorContext(ctx, "send notifications", "channel", n.channel, "error", err)
		}

		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func (n *Notifier) sendPending(ctx context.Context) error {
	pending, err := n.store.PendingNotifications(ctx, n.channel, batchSize)
	if err != nil {
		return err
	}

	for _, p := range pending {
		if err := n.deliver(ctx, p); err != nil {
			return fmt.Errorf("notification %d: %w", p.ID, err)
		}
	}

	return nil
}

// deliver sends one notification and saves the outcome.
func (n *Notifier) deliver(ctx context.Context, p monitor.Notification) error {
	sendErr := n.sender.Send(ctx, message(p))
	if sendErr == nil {
		// Save the outcome even during shutdown, or the message is sent again after a restart.
		return n.store.MarkNotificationSent(context.WithoutCancel(ctx), p.ID)
	}

	if ctx.Err() != nil {
		return ctx.Err()
	}

	delay := retryDelay(p.Attempts)
	slog.WarnContext(ctx, "notification is not delivered",
		"channel", n.channel, "notification_id", p.ID, "retry_in", delay, "error", sendErr)

	return n.store.RetryNotification(ctx, p.ID, delay)
}

// retryDelay doubles the pause after every failed attempt, up to maxDelay.
func retryDelay(attempts int) time.Duration {
	delay := minDelay
	for range attempts {
		delay *= 2
		if delay >= maxDelay {
			return maxDelay
		}
	}

	return delay
}
