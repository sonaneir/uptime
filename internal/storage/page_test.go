package storage

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/sonaneir/uptime/internal/monitor"
)

func TestListChecksPages(t *testing.T) {
	store := newStore(t)
	id := createMonitor(t, store, "site")
	other := createMonitor(t, store, "other")

	save := func(monitorID int64, minute int) monitor.CheckResult {
		r := monitor.CheckResult{
			MonitorID: monitorID,
			CheckedAt: startedAt.Add(time.Duration(minute) * time.Minute),
			Duration:  150 * time.Millisecond,
			Reason:    "timeout",
		}
		require.NoError(t, store.SaveCheck(t.Context(), r))

		return r
	}

	var want []monitor.CheckResult
	for minute := range 5 {
		want = append([]monitor.CheckResult{save(id, minute)}, want...)
		save(other, minute)
	}

	var got []monitor.CheckResult
	page := Page{Limit: 2}

	// The limit stops the test when a broken query returns the same page again and again.
	for range len(want) + 1 {
		checks, err := store.ListChecks(t.Context(), id, page)
		require.NoError(t, err)

		if len(checks) == 0 {
			break
		}

		for _, c := range checks {
			got = append(got, c.CheckResult)
		}
		page.Before = checks[len(checks)-1].ID

		// A check that is saved between two requests must not shift the next page.
		save(id, 10)
	}

	assert.Equal(t, want, got, "every check must be returned exactly once")
}

func TestListIncidents(t *testing.T) {
	store := newStore(t)
	site := createMonitor(t, store, "site")
	other := createMonitor(t, store, "other")
	resolvedAt := startedAt.Add(time.Minute)

	require.NoError(t, store.OpenIncident(t.Context(), site, startedAt, "first"))
	require.NoError(t, store.ResolveIncident(t.Context(), site, resolvedAt))
	require.NoError(t, store.OpenIncident(t.Context(), site, resolvedAt, "second"))
	require.NoError(t, store.OpenIncident(t.Context(), other, startedAt, "third"))

	open, resolved := true, false
	tests := []struct {
		name   string
		filter IncidentFilter
		page   Page
		want   []string
	}{
		{"all", IncidentFilter{}, Page{Limit: 10}, []string{"third", "second", "first"}},
		{"one monitor", IncidentFilter{MonitorID: site}, Page{Limit: 10}, []string{"second", "first"}},
		{"open", IncidentFilter{Open: &open}, Page{Limit: 10}, []string{"third", "second"}},
		{"resolved", IncidentFilter{Open: &resolved}, Page{Limit: 10}, []string{"first"}},
		{"open of one monitor", IncidentFilter{MonitorID: site, Open: &open}, Page{Limit: 10}, []string{"second"}},
		{"first page", IncidentFilter{}, Page{Limit: 2}, []string{"third", "second"}},
		{"second page", IncidentFilter{}, Page{Limit: 2, Before: 2}, []string{"first"}},
		{"unknown monitor", IncidentFilter{MonitorID: 99}, Page{Limit: 10}, nil},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			incidents, err := store.ListIncidents(t.Context(), tt.filter, tt.page)
			require.NoError(t, err)

			var got []string
			for _, i := range incidents {
				got = append(got, i.Reason)
			}
			assert.Equal(t, tt.want, got)
		})
	}
}
