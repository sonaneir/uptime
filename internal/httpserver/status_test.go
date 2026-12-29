package httpserver

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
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
		Name: "Site", Type: monitor.TypeHTTP, Target: "https://secret-target.example.com",
		Interval: time.Minute, Timeout: time.Second, FailureThreshold: 1, RecoveryThreshold: 1, Enabled: true,
	})
	require.NoError(t, err)

	now := time.Now()
	require.NoError(t, store.SaveCheck(t.Context(), monitor.CheckResult{MonitorID: id, CheckedAt: now, Reason: "secret-reason"}))
	require.NoError(t, store.OpenIncident(t.Context(), id, now, "secret-reason"))

	handler := NewHandler(store, nil)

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

	assert.NotContains(t, api.Body.String(), "secret")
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

		failed := get(t, handler, "/api/v1/status")
		assert.Equal(t, http.StatusInternalServerError, failed.Code)
		assert.NotContains(t, failed.Body.String(), "secret")

		// An error is not remembered.
		store.err, store.reads = nil, 0
		for range 3 {
			assert.JSONEq(t, `{"monitors":[]}`, get(t, handler, "/api/v1/status").Body.String())
		}
		assert.Equal(t, 1, store.reads)

		time.Sleep(statusTTL)
		get(t, handler, "/api/v1/status")
		assert.Equal(t, 2, store.reads)
	})
}
