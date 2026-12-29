package notify

import (
	"context"
	"errors"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/sonaneir/uptime/internal/monitor"
)

// fakeQueue holds one notification.
type fakeQueue struct {
	attempts int
	next     time.Time
	sent     bool
}

func (q *fakeQueue) PendingNotifications(context.Context, monitor.Channel, int) ([]monitor.Notification, error) {
	if q.sent || time.Now().Before(q.next) {
		return nil, nil
	}

	return []monitor.Notification{{ID: 1, Event: monitor.EventOpened, Attempts: q.attempts}}, nil
}

func (q *fakeQueue) MarkNotificationSent(ctx context.Context, _ int64) error {
	if ctx.Err() == nil {
		q.sent = true
	}

	return ctx.Err()
}

func (q *fakeQueue) RetryNotification(_ context.Context, _ int64, delay time.Duration) error {
	q.attempts++
	q.next = time.Now().Add(delay)

	return nil
}

type senderFunc func() error

func (f senderFunc) Send(context.Context, string) error { return f() }

func TestNotifierRetries(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		start := time.Now()
		var sentAt []time.Duration
		queue := &fakeQueue{}
		notifier := New(queue, monitor.ChannelTelegram, senderFunc(func() error {
			sentAt = append(sentAt, time.Since(start))
			if len(sentAt) < 4 {
				return errors.New("telegram is down")
			}

			return nil
		}))

		ctx, cancel := context.WithTimeout(t.Context(), time.Hour)
		defer cancel()
		notifier.Run(ctx)

		// The pause doubles, and a delivered message is not sent again.
		assert.Equal(t, []time.Duration{0, 10 * time.Second, 30 * time.Second, 70 * time.Second}, sentAt)
		assert.True(t, queue.sent)
	})
}

func TestNotifierSavesDeliveryDuringShutdown(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	queue := &fakeQueue{}

	New(queue, monitor.ChannelTelegram, senderFunc(func() error {
		cancel()
		return nil
	})).Run(ctx)

	assert.True(t, queue.sent)
}

func TestRetryDelayLimit(t *testing.T) {
	assert.Equal(t, maxDelay, retryDelay(1000))
}

func TestMessage(t *testing.T) {
	started := time.Date(2026, 12, 27, 14, 0, 5, 0, time.FixedZone("Kyiv", 2*60*60))
	resolved := started.Add(5*time.Minute + 300*time.Millisecond)
	n := monitor.Notification{Event: monitor.EventOpened, MonitorName: "Site", Reason: "timeout", StartedAt: started}

	assert.Equal(t, "🔴 DOWN: Site\nReason: timeout\nSince: 2026-12-27 12:00:05 UTC", message(n))

	n.Event, n.ResolvedAt = monitor.EventResolved, &resolved
	assert.Equal(t, "🟢 UP: Site\nDown for: 5m0s\nFrom: 2026-12-27 12:00:05 UTC\n"+
		"To: 2026-12-27 12:05:05 UTC\nReason: timeout", message(n))
}
