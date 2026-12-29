package storage

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/sonaneir/uptime/internal/monitor"
	"github.com/sonaneir/uptime/internal/testdb"
)

// newStore returns a store with an empty migrated database.
func newStore(t *testing.T) *Store {
	t.Helper()

	dsn := testdb.New(t)
	require.NoError(t, Migrate(t.Context(), dsn))

	store, err := New(t.Context(), dsn, monitor.ChannelTelegram, monitor.ChannelSlack)
	require.NoError(t, err)
	t.Cleanup(store.Close)

	return store
}

func TestMonitors(t *testing.T) {
	store := newStore(t)
	want := monitor.Monitor{
		Name:              "test",
		Type:              monitor.TypeHTTP,
		Target:            "test",
		Interval:          60 * time.Second,
		Timeout:           10 * time.Second,
		FailureThreshold:  3,
		RecoveryThreshold: 2,
		ExpectedStatus:    204,
		Enabled:           true,
	}

	id, err := store.CreateMonitor(t.Context(), want)
	require.NoError(t, err)
	want.ID = id

	got, err := store.ListMonitors(t.Context())
	require.NoError(t, err)
	assert.Equal(t, []monitor.Monitor{want}, got)

	_, err = store.CreateMonitor(t.Context(), want)
	require.ErrorIs(t, err, ErrDuplicateName)

	want.Target, want.Enabled = "changed", false
	require.NoError(t, store.UpdateMonitor(t.Context(), want))

	got, err = store.ListMonitors(t.Context())
	require.NoError(t, err)
	assert.Empty(t, got, "a disabled monitor must not be checked")

	got, err = store.ListAllMonitors(t.Context())
	require.NoError(t, err)
	assert.Equal(t, []monitor.Monitor{want}, got)

	other := createMonitor(t, store, "other")
	want.ID = other
	require.ErrorIs(t, store.UpdateMonitor(t.Context(), want), ErrDuplicateName)

	want.ID = other + 100
	want.Name = "free"
	assert.ErrorIs(t, store.UpdateMonitor(t.Context(), want), ErrMonitorNotFound)
}

func TestDeleteMonitorWithHistory(t *testing.T) {
	store := newStore(t)
	id := createMonitor(t, store, "site")

	err := store.SaveCheck(t.Context(), monitor.CheckResult{MonitorID: id, CheckedAt: startedAt, Reason: "timeout"})
	require.NoError(t, err)

	err = store.OpenIncident(t.Context(), id, startedAt, "timeout")
	require.NoError(t, err)

	require.Len(t, pending(t, store, monitor.ChannelTelegram), 1)

	err = store.DeleteMonitor(t.Context(), id)
	require.NoError(t, err)

	checks, err := store.RecentChecks(t.Context(), id, 10)
	require.NoError(t, err)
	require.Empty(t, checks)

	require.Len(t, pending(t, store, monitor.ChannelTelegram), 0)
}
