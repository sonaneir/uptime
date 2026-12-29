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

func TestMaintenanceEnd(t *testing.T) {
	store := newStore(t)
	site := createMonitor(t, store, "site")
	other := createMonitor(t, store, "other")

	at := func(hour int) time.Time { return startedAt.Add(time.Duration(hour) * time.Hour) }
	for _, w := range []monitor.MaintenanceWindow{
		{MonitorID: &site, StartsAt: at(2), EndsAt: at(4)},
		{MonitorID: &site, StartsAt: at(3), EndsAt: at(5)},
		{StartsAt: at(10), EndsAt: at(11)},
	} {
		_, err := store.CreateMaintenanceWindow(t.Context(), w)
		require.NoError(t, err)
	}

	tests := []struct {
		name      string
		monitorID int64
		from, to  int
		want      time.Time
	}{
		{"before the windows", site, 0, 1, time.Time{}},
		{"the start is inside", site, 0, 2, at(4)},
		{"the latest of two windows", site, 3, 3, at(5)},
		{"the end is outside", site, 5, 5, time.Time{}},
		{"ended in between", site, 1, 7, at(5)},
		{"window of another monitor", other, 3, 3, time.Time{}},
		{"window of all monitors", other, 10, 10, at(11)},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := store.MaintenanceEnd(t.Context(), tt.monitorID, at(tt.from), at(tt.to))
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestEndMaintenanceWindow(t *testing.T) {
	store := newStore(t)
	now := time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC)

	id, err := store.CreateMaintenanceWindow(t.Context(), monitor.MaintenanceWindow{
		StartsAt: now.Add(-time.Hour), EndsAt: now.Add(time.Hour),
	})
	require.NoError(t, err)

	require.ErrorIs(t, store.EndMaintenanceWindow(t.Context(), id, now.Add(-2*time.Hour)), ErrWindowNotFound, "it has not started")
	require.NoError(t, store.EndMaintenanceWindow(t.Context(), id, now))
	require.ErrorIs(t, store.EndMaintenanceWindow(t.Context(), id, now), ErrWindowNotFound, "it is already over")

	windows, err := store.ListMaintenanceWindows(t.Context())
	require.NoError(t, err)
	require.Len(t, windows, 1)
	assert.Equal(t, now, windows[0].EndsAt)
}
