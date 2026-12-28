package storage

import (
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/sonaneir/uptime/internal/monitor"
)

func TestMaintenanceWindows(t *testing.T) {
	store := newStore(t)
	id := createMonitor(t, store, "site")

	create := func(monitorID *int64, hour int, reason string) monitor.MaintenanceWindow {
		start := startedAt.Add(time.Duration(hour) * time.Hour)
		w := monitor.MaintenanceWindow{MonitorID: monitorID, StartsAt: start, EndsAt: start.Add(time.Hour), Reason: reason}

		var err error
		w.ID, err = store.CreateMaintenanceWindow(t.Context(), w)
		require.NoError(t, err)

		return w
	}
	list := func() []monitor.MaintenanceWindow {
		windows, err := store.ListMaintenanceWindows(t.Context())
		require.NoError(t, err)

		return windows
	}

	late := create(&id, 5, "update")
	early := create(nil, 1, "")
	sameStart := create(nil, 5, "")
	assert.Equal(t, []monitor.MaintenanceWindow{sameStart, late, early}, list())

	require.NoError(t, store.DeleteMaintenanceWindow(t.Context(), early.ID))
	require.ErrorIs(t, store.DeleteMaintenanceWindow(t.Context(), early.ID), ErrWindowNotFound)

	// A window of a deleted monitor must not become a window of all monitors.
	require.NoError(t, store.DeleteMonitor(t.Context(), id))
	assert.Equal(t, []monitor.MaintenanceWindow{sameStart}, list())
}

func TestCreateMaintenanceWindowRejected(t *testing.T) {
	store := newStore(t)
	unknown := int64(99)

	_, err := store.CreateMaintenanceWindow(t.Context(), monitor.MaintenanceWindow{
		MonitorID: &unknown, StartsAt: startedAt, EndsAt: startedAt.Add(time.Hour),
	})
	require.ErrorIs(t, err, ErrMonitorNotFound)

	for _, end := range []time.Time{startedAt, startedAt.Add(-time.Hour)} {
		_, err := store.CreateMaintenanceWindow(t.Context(), monitor.MaintenanceWindow{StartsAt: startedAt, EndsAt: end})

		var pgErr *pgconn.PgError
		require.ErrorAs(t, err, &pgErr)
		assert.Equal(t, "maintenance_windows_check", pgErr.ConstraintName, "the database must reject the end %s", end)
	}
}
