package storage

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/sonaneir/uptime/internal/monitor"
)

func TestResponsePeriods(t *testing.T) {
	store := newStore(t)
	id, other := createMonitor(t, store, "site"), createMonitor(t, store, "other")
	from := time.Date(2026, 12, 30, 10, 0, 0, 0, time.UTC)

	for _, c := range []struct {
		monitorID int64
		after     time.Duration
		duration  time.Duration
		success   bool
	}{
		{id, -time.Second, time.Second, true}, // too old
		{id, 0, 100 * time.Millisecond, true},
		{id, 29 * time.Minute, 200 * time.Millisecond, true},
		{id, 29 * time.Minute, 10 * time.Second, false}, // a failure does not change the average
		{other, time.Minute, time.Second, true},
		{id, time.Hour, 10 * time.Second, false},
		{id, 2 * time.Hour, time.Second, true}, // too new
	} {
		require.NoError(t, store.SaveCheck(t.Context(), monitor.CheckResult{
			MonitorID: c.monitorID, CheckedAt: from.Add(c.after), Duration: c.duration, Success: c.success,
		}))
	}

	got, err := store.ResponsePeriods(t.Context(), id, from, from.Add(2*time.Hour), 30*time.Minute)
	require.NoError(t, err)
	assert.Equal(t, []monitor.ResponsePeriod{
		{Start: from, Checks: 3, Failed: 1, Average: 150 * time.Millisecond},
		{Start: from.Add(time.Hour), Checks: 1, Failed: 1},
	}, got)
}
