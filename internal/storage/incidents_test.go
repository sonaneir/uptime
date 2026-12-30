package storage

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/sonaneir/uptime/internal/monitor"
)

var startedAt = time.Date(2026, 12, 26, 12, 0, 0, 0, time.UTC)

func createMonitor(t *testing.T, store *Store, name string) int64 {
	t.Helper()

	id, err := store.CreateMonitor(t.Context(), monitor.Monitor{
		Name:              name,
		Type:              monitor.TypeHTTP,
		Target:            "https://example.com",
		Interval:          time.Minute,
		Timeout:           time.Second,
		FailureThreshold:  3,
		RecoveryThreshold: 2,
		Enabled:           true,
	})
	require.NoError(t, err)

	return id
}

func pending(t *testing.T, store *Store, channel monitor.Channel) []monitor.Notification {
	t.Helper()

	notifications, err := store.PendingNotifications(t.Context(), channel, 10)
	require.NoError(t, err)

	return notifications
}

func TestRecentChecks(t *testing.T) {
	store := newStore(t)
	id := createMonitor(t, store, "site")
	other := createMonitor(t, store, "other")

	check := func(monitorID int64, minute int, reason string) monitor.CheckResult {
		r := monitor.CheckResult{
			MonitorID: monitorID,
			CheckedAt: startedAt.Add(time.Duration(minute) * time.Minute),
			Duration:  150 * time.Millisecond,
			Success:   reason == "",
			Reason:    reason,
		}
		require.NoError(t, store.SaveCheck(t.Context(), r))

		return r
	}

	// Saved out of order: the result must be sorted by time, not by ID.
	newest := check(id, 3, "timeout")
	check(id, 1, "")
	middle := check(id, 2, "")
	check(other, 4, "")

	got, err := store.RecentChecks(t.Context(), id, 2)
	require.NoError(t, err)
	assert.Equal(t, []monitor.CheckResult{newest, middle}, got)
}

func TestIncidentLifecycle(t *testing.T) {
	store := newStore(t)
	id := createMonitor(t, store, "site")
	resolvedAt := startedAt.Add(5 * time.Minute)

	require.ErrorIs(t, store.ResolveIncident(t.Context(), id, resolvedAt), ErrNoOpenIncident)
	require.NoError(t, store.OpenIncident(t.Context(), id, startedAt, "timeout"))

	open, err := store.HasOpenIncident(t.Context(), id)
	require.NoError(t, err)
	assert.True(t, open)

	// A rejected incident must not leave a notification behind.
	require.ErrorIs(t, store.OpenIncident(t.Context(), id, resolvedAt, "again"), ErrIncidentOpen)
	queue := pending(t, store, monitor.ChannelTelegram)
	require.Len(t, queue, 1)
	opened := queue[0]
	assert.Equal(t, monitor.Notification{
		ID: opened.ID, Event: monitor.EventOpened, MonitorName: "site", Target: "https://example.com",
		Reason: "timeout", StartedAt: startedAt,
	}, opened)

	require.NoError(t, store.ResolveIncident(t.Context(), id, resolvedAt))
	open, err = store.HasOpenIncident(t.Context(), id)
	require.NoError(t, err)
	assert.False(t, open)

	// While the first message waits for a retry, the recovery message waits too.
	require.NoError(t, store.RetryNotification(t.Context(), opened.ID, time.Hour))
	assert.Empty(t, pending(t, store, monitor.ChannelTelegram))

	require.NoError(t, store.RetryNotification(t.Context(), opened.ID, 0))
	queue = pending(t, store, monitor.ChannelTelegram)
	require.Len(t, queue, 1)
	assert.Equal(t, opened.ID, queue[0].ID)
	assert.Equal(t, 2, queue[0].Attempts)

	require.NoError(t, store.MarkNotificationSent(t.Context(), opened.ID))
	queue = pending(t, store, monitor.ChannelTelegram)
	require.Len(t, queue, 1)
	assert.Equal(t, monitor.EventResolved, queue[0].Event)
	assert.Equal(t, &resolvedAt, queue[0].ResolvedAt)

	require.NoError(t, store.MarkNotificationSent(t.Context(), queue[0].ID))
	assert.Empty(t, pending(t, store, monitor.ChannelTelegram))

	require.NoError(t, store.OpenIncident(t.Context(), id, resolvedAt, "down again"))
}

func TestChannelsAreIndependent(t *testing.T) {
	store := newStore(t)
	id := createMonitor(t, store, "site")

	require.NoError(t, store.OpenIncident(t.Context(), id, startedAt, "timeout"))
	require.NoError(t, store.ResolveIncident(t.Context(), id, startedAt.Add(time.Minute)))

	telegram := pending(t, store, monitor.ChannelTelegram)
	slack := pending(t, store, monitor.ChannelSlack)
	require.Len(t, telegram, 1)
	require.Len(t, slack, 1)

	// Slack is down, Telegram gets both messages.
	require.NoError(t, store.RetryNotification(t.Context(), slack[0].ID, time.Hour))
	require.NoError(t, store.MarkNotificationSent(t.Context(), telegram[0].ID))

	telegram = pending(t, store, monitor.ChannelTelegram)
	require.Len(t, telegram, 1)
	assert.Equal(t, monitor.EventResolved, telegram[0].Event)
	assert.Zero(t, telegram[0].Attempts)
	assert.Empty(t, pending(t, store, monitor.ChannelSlack))

	counts, err := store.CountPendingNotifications(t.Context())
	require.NoError(t, err)
	assert.Equal(t, map[monitor.Channel]int{monitor.ChannelTelegram: 1, monitor.ChannelSlack: 2}, counts)
}

func TestIncidentRollback(t *testing.T) {
	store := newStore(t)
	id := createMonitor(t, store, "site")

	// Break the second step of the transaction.
	_, err := store.pool.Exec(t.Context(), "ALTER TABLE notifications RENAME TO broken")
	require.NoError(t, err)
	require.Error(t, store.OpenIncident(t.Context(), id, startedAt, "timeout"))

	open, err := store.HasOpenIncident(t.Context(), id)
	require.NoError(t, err)
	assert.False(t, open, "the incident must be rolled back together with its notification")
}
