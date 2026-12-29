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

	handler := NewHandler(store, nil)

	page := get(t, handler, "/")
	assert.Equal(t, http.StatusOK, page.Code)
	assert.Equal(t, "text/html; charset=utf-8", page.Header().Get("Content-Type"))
	assert.Contains(t, page.Header().Get("Content-Security-Policy"), "default-src 'none'")
	assert.Contains(t, page.Body.String(), "1 of 1 services down")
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
		handler := NewHandler(store, nil)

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
	handler := NewHandler(&fakeStatuses{}, nil)

	assets := regexp.MustCompile(`(?:href|src)="([^"]+)"`).FindAllStringSubmatch(get(t, handler, "/").Body.String(), -1)
	require.Len(t, assets, 3)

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
	status := func(states ...monitor.State) []monitor.Status {
		var statuses []monitor.Status
		for _, s := range states {
			statuses = append(statuses, monitor.Status{Name: "x", State: s})
		}
		return statuses
	}

	tests := []struct {
		want     string
		statuses []monitor.Status
	}{
		{"No data yet", nil},
		{"No data yet", status(monitor.StateUnknown)},
		{"All systems operational", status(monitor.StateUp, monitor.StateUnknown)},
		{"Maintenance in progress", status(monitor.StateUp, monitor.StateMaintenance)},
		{"1 of 3 services down", status(monitor.StateUp, monitor.StateMaintenance, monitor.StateDown)},
	}

	for _, tt := range tests {
		assert.Equal(t, tt.want, newStatusPage(tt.statuses, time.Now()).Summary)
	}
}

func TestDayLevel(t *testing.T) {
	for successful, want := range map[int]string{1000: "good", 995: "good", 994: "partial", 950: "partial", 949: "bad", 0: "bad"} {
		assert.Equal(t, want, dayLevel(monitor.Day{Checks: 1000, Successful: successful}), successful)
	}
	assert.Equal(t, "none", dayLevel(monitor.Day{}))
}
