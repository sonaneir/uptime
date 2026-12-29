package storage

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/sonaneir/uptime/internal/monitor"
)

func TestStatuses(t *testing.T) {
	store := newStore(t)
	now := time.Date(2026, 12, 29, 10, 0, 0, 0, time.UTC)

	up := createMonitor(t, store, "up")
	down := createMonitor(t, store, "down")
	planned := createMonitor(t, store, "planned")
	fresh := createMonitor(t, store, "new")

	check := func(id int64, at time.Time, success bool) {
		require.NoError(t, store.SaveCheck(t.Context(), monitor.CheckResult{MonitorID: id, CheckedAt: at, Success: success}))
	}

	check(up, time.Date(2026, 12, 26, 23, 59, 59, 0, time.UTC), true) // too old
	check(up, time.Date(2026, 12, 27, 0, 0, 0, 0, time.UTC), true)
	check(up, time.Date(2026, 12, 27, 23, 59, 59, 0, time.UTC), false)
	check(up, now, true)

	check(down, now, false)
	require.NoError(t, store.OpenIncident(t.Context(), down, now, "timeout"))

	// The failure inside the window is not counted, the one before it is.
	check(planned, now.Add(-2*time.Hour), false)
	check(planned, now.Add(-time.Hour), false)
	_, err := store.CreateMaintenanceWindow(t.Context(), monitor.MaintenanceWindow{
		MonitorID: &planned, StartsAt: now.Add(-time.Hour), EndsAt: now.Add(time.Hour),
	})
	require.NoError(t, err)

	states, err := store.MonitorStates(t.Context(), now)
	require.NoError(t, err)
	assert.Equal(t, map[int64]monitor.State{
		up: monitor.StateUp, down: monitor.StateDown, planned: monitor.StateMaintenance, fresh: monitor.StateUnknown,
	}, states)

	statuses, err := store.Statuses(t.Context(), now, 3)
	require.NoError(t, err)

	days := func(counts ...[2]int) []monitor.Day {
		var days []monitor.Day
		for i, c := range counts {
			days = append(days, monitor.Day{
				Date: time.Date(2026, 12, 27+i, 0, 0, 0, 0, time.UTC), Checks: c[0], Successful: c[1],
			})
		}
		return days
	}
	assert.Equal(t, []monitor.Status{
		{ID: up, Name: "up", State: monitor.StateUp, Days: days([2]int{2, 1}, [2]int{}, [2]int{1, 1})},
		{ID: down, Name: "down", State: monitor.StateDown, Since: now, Days: days([2]int{}, [2]int{}, [2]int{1, 0})},
		{ID: planned, Name: "planned", State: monitor.StateMaintenance, Until: now.Add(time.Hour), Days: days([2]int{}, [2]int{}, [2]int{1, 0})},
		{ID: fresh, Name: "new", State: monitor.StateUnknown, Days: days([2]int{}, [2]int{}, [2]int{})},
	}, statuses)

	// After the window the monitor is back to normal.
	statuses, err = store.Statuses(t.Context(), now.Add(time.Hour), 3)
	require.NoError(t, err)
	assert.Equal(t, monitor.StateUp, statuses[2].State)

	// A window without a monitor covers all of them, and a disabled monitor is hidden.
	_, err = store.CreateMaintenanceWindow(t.Context(), monitor.MaintenanceWindow{StartsAt: now, EndsAt: now.Add(time.Minute)})
	require.NoError(t, err)
	_, err = store.pool.Exec(t.Context(), "UPDATE monitors SET enabled = FALSE WHERE id = $1", up)
	require.NoError(t, err)

	statuses, err = store.Statuses(t.Context(), now, 3)
	require.NoError(t, err)
	require.Len(t, statuses, 3)
	for _, s := range statuses {
		assert.Equal(t, monitor.StateMaintenance, s.State, s.Name)
	}
}
