package httpserver

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/sonaneir/uptime/internal/monitor"
	"github.com/sonaneir/uptime/internal/storage"
	"github.com/sonaneir/uptime/internal/testdb"
)

// get sends a request without a token.
func get(t *testing.T, handler http.Handler, path string) *httptest.ResponseRecorder {
	t.Helper()

	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, path, nil))

	return rec
}

func TestStatusIsPublicWithoutDetails(t *testing.T) {
	dsn := testdb.New(t)
	require.NoError(t, storage.Migrate(t.Context(), dsn))
	store, err := storage.New(t.Context(), dsn)
	require.NoError(t, err)
	t.Cleanup(store.Close)

	id, err := store.CreateMonitor(t.Context(), monitor.Monitor{
		Name: "<b>Site</b>", Type: monitor.TypeHTTP, Target: "https://secret-target.example.com",
		Interval: time.Minute, Timeout: time.Second, FailureThreshold: 1, RecoveryThreshold: 1, Enabled: true,
	})
	require.NoError(t, err)

	now := time.Now()
	require.NoError(t, store.SaveCheck(t.Context(), monitor.CheckResult{MonitorID: id, CheckedAt: now, Reason: "secret-reason"}))
	require.NoError(t, store.OpenIncident(t.Context(), id, now, "secret-reason"))

	handler := NewHandler(store, Admin{}, nil)

	page := get(t, handler, "/")
	assert.Equal(t, http.StatusOK, page.Code)
	assert.Equal(t, "text/html; charset=utf-8", page.Header().Get("Content-Type"))
	assert.Contains(t, page.Header().Get("Content-Security-Policy"), "default-src 'none'")
	assert.Contains(t, page.Body.String(), "0 of 1 services are up")
	assert.Contains(t, page.Body.String(), "&lt;b&gt;Site&lt;/b&gt;", "the name must be escaped")

	api := get(t, handler, "/api/v1/status")
	assert.Equal(t, http.StatusOK, api.Code)

	var body struct {
		Monitors []struct {
			Name, State string
			Days        []struct {
				Date   string
				Uptime *float64 `json:"uptime_percent"`
			}
		}
	}
	require.NoError(t, json.Unmarshal(api.Body.Bytes(), &body))
	require.Len(t, body.Monitors, 1)
	assert.Equal(t, "down", body.Monitors[0].State)
	days := body.Monitors[0].Days
	require.Len(t, days, 30)
	assert.Nil(t, days[0].Uptime, "a day without checks has no percentage")
	require.NotNil(t, days[29].Uptime)
	assert.Zero(t, *days[29].Uptime)
	assert.Equal(t, now.UTC().Format(time.DateOnly), days[29].Date)

	for _, response := range []string{page.Body.String(), api.Body.String()} {
		assert.NotContains(t, response, "secret")
	}
}

// fakeStatuses counts how often it is read.
type fakeStatuses struct {
	Store
	reads    int
	statuses []monitor.Status
	err      error
}

func (f *fakeStatuses) Statuses(context.Context, time.Time, int) ([]monitor.Status, error) {
	f.reads++
	return f.statuses, f.err
}

func TestStatusIsCached(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		store := &fakeStatuses{err: errors.New("secret database error")}
		handler := NewHandler(store, Admin{}, nil)

		page := get(t, handler, "/")
		assert.Equal(t, http.StatusInternalServerError, page.Code)
		assert.NotContains(t, page.Body.String(), "secret")
		assert.Equal(t, http.StatusInternalServerError, get(t, handler, "/api/v1/status").Code)

		// An error is not remembered.
		store.err, store.reads = nil, 0
		for range 3 {
			assert.Equal(t, http.StatusOK, get(t, handler, "/").Code)
			assert.JSONEq(t, `{"monitors":[]}`, get(t, handler, "/api/v1/status").Body.String())
		}
		assert.Equal(t, 1, store.reads)

		time.Sleep(statusTTL)
		get(t, handler, "/")
		assert.Equal(t, 2, store.reads)
	})
}

func TestStatusPageAssets(t *testing.T) {
	handler := NewHandler(&fakeStatuses{}, Admin{}, nil)

	assets := regexp.MustCompile(`(?:href|src)="([^"]+)"`).FindAllStringSubmatch(get(t, handler, "/").Body.String(), -1)
	require.Len(t, assets, 4)

	for _, asset := range assets {
		require.True(t, strings.HasPrefix(asset[1], "/static/"), "%s must be served by us", asset[1])

		rec := get(t, handler, asset[1])
		assert.Equal(t, http.StatusOK, rec.Code, asset[1])
		assert.NotEmpty(t, rec.Body.String())
		assert.Contains(t, rec.Header().Get("Cache-Control"), "immutable")
	}

	missing := get(t, handler, "/static/nope.css")
	assert.Equal(t, http.StatusNotFound, missing.Code)
	assert.NotContains(t, missing.Header().Get("Cache-Control"), "immutable")
	assert.Equal(t, http.StatusNotFound, get(t, handler, "/static/").Code)
}

func TestStatusPageSummary(t *testing.T) {
	const up, down, planned, unknown = monitor.StateUp, monitor.StateDown, monitor.StateMaintenance, monitor.StateUnknown

	tests := []struct {
		level, text, detail string
		states              []monitor.State
	}{
		{"unknown", "No data yet", "", nil},
		{"unknown", "No data yet", "", []monitor.State{unknown}},
		{"up", "All services are up", "", []monitor.State{up, unknown}},
		{"maintenance", "Planned maintenance", "1 of 2 services are up", []monitor.State{up, planned}},
		{"down", "1 service is down", "1 of 3 services are up", []monitor.State{up, planned, down}},
		{"down", "2 services are down", "0 of 2 services are up", []monitor.State{down, down}},
	}

	for _, tt := range tests {
		var statuses []monitor.Status
		for _, s := range tt.states {
			statuses = append(statuses, monitor.Status{State: s})
		}

		page := newStatusPage(statuses, time.Now())
		assert.Equal(t, []string{tt.level, tt.text, tt.detail}, []string{page.Level, page.Summary, page.Detail}, tt.states)
	}
}

func TestStatusPageOrder(t *testing.T) {
	now := time.Date(2026, 12, 29, 12, 0, 0, 0, time.UTC)
	statuses := []monitor.Status{
		{Name: "site", State: monitor.StateUp, Days: []monitor.Day{{Checks: 200, Successful: 199}}},
		{Name: "new", State: monitor.StateUnknown},
		{Name: "mail", State: monitor.StateMaintenance, Until: now.Add(time.Hour)},
		{Name: "db", State: monitor.StateDown, Since: now.Add(-125 * time.Minute)},
		{Name: "api", State: monitor.StateDown, Since: now},
	}

	var got []string
	for _, c := range newStatusPage(statuses, now).Cards {
		got = append(got, c.Name+": "+c.State+", "+c.Uptime+", "+c.Note)
	}
	assert.Equal(t, []string{
		"db: Down, No data, down for 2 h 5 min",
		"api: Down, No data, down for 0 s",
		"mail: Maintenance, No data, until 13:00 UTC",
		"site: Up, 99.5%, uptime in 30 days",
		"new: No data, No data, waiting for the first check",
	}, got)
	assert.Equal(t, "site", statuses[0].Name, "the shared statuses must keep their order")
}

func TestUntilText(t *testing.T) {
	now := time.Date(2026, 12, 29, 12, 0, 0, 0, time.UTC)

	assert.Equal(t, "23:59 UTC", untilText(now.Add(11*time.Hour+59*time.Minute), now))
	assert.Equal(t, "30 Dec, 00:00 UTC", untilText(now.Add(12*time.Hour), now))
}

func TestDayLevel(t *testing.T) {
	for successful, want := range map[int]string{1000: "good", 995: "good", 994: "partial", 950: "partial", 949: "bad", 0: "bad"} {
		assert.Equal(t, want, dayLevel(monitor.Day{Checks: 1000, Successful: successful}), successful)
	}
	assert.Equal(t, "none", dayLevel(monitor.Day{}))
}
