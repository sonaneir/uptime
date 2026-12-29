package httpserver

import (
	"net/http"
	"strconv"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/sonaneir/uptime/internal/monitor"
)

func TestAdminIncidents(t *testing.T) {
	b, store := newAdmin(t, nil)
	const path = adminPath + "/incidents"
	assert.Equal(t, loginPath, b.send(http.MethodGet, path, nil).Header().Get("Location"), "without a session")

	b.signIn()
	assert.Contains(t, b.send(http.MethodGet, path, nil).Body.String(), "There are no incidents.")

	id, err := store.CreateMonitor(t.Context(), monitor.Monitor{
		Name: "Shop", Type: monitor.TypeDNS, Target: "example.com", Interval: time.Minute, Timeout: time.Second,
		FailureThreshold: 1, RecoveryThreshold: 1, Enabled: true,
	})
	require.NoError(t, err)
	start := time.Now().Add(-time.Hour)
	for i := range incidentsPerPage {
		require.NoError(t, store.OpenIncident(t.Context(), id, start, "resolved "+strconv.Itoa(i)))
		require.NoError(t, store.ResolveIncident(t.Context(), id, start.Add(5*time.Minute)))
	}
	require.NoError(t, store.OpenIncident(t.Context(), id, start, "<b>timeout</b>"))

	page := b.send(http.MethodGet, path, nil).Body.String()
	assert.Contains(t, page, `<span class="state">Open</span>`)
	assert.Contains(t, page, "&lt;b&gt;timeout")
	assert.Contains(t, page, "Shop")
	assert.Contains(t, page, "5 min")
	assert.Contains(t, page, "resolved 1 ")
	assert.NotContains(t, page, "resolved 0 ", "it is on the next page")
	assert.Contains(t, page, path+"?before=2")

	page = b.send(http.MethodGet, path+"?before=2", nil).Body.String()
	assert.Contains(t, page, "resolved 0 ")
	assert.NotContains(t, page, "?before=", "the last page")

	assert.Equal(t, http.StatusBadRequest, b.send(http.MethodGet, path+"?before=x", nil).Code)
}

func TestIncidentsPageDuration(t *testing.T) {
	now := time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC)
	resolved := now.Add(-3 * time.Hour)

	page := newIncidentsPage([]monitor.Incident{
		{ID: 2, MonitorID: 1, Reason: "timeout", StartedAt: now.Add(-90 * time.Second)},
		{ID: 1, MonitorID: 1, Reason: "status 500", StartedAt: now.Add(-5 * time.Hour), ResolvedAt: &resolved},
	}, map[int64]string{1: "Shop"}, now)

	assert.Equal(t, incidentsPage{Incidents: []adminIncident{
		{Level: "down", State: "Open", Monitor: "Shop", Reason: "timeout", Started: "30 Dec 2026, 11:58 UTC", Lasted: "1 min"},
		{Level: "off", State: "Resolved", Monitor: "Shop", Reason: "status 500", Started: "30 Dec 2026, 07:00 UTC", Lasted: "2 h 0 min"},
	}}, page)
}
