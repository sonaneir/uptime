package httpserver

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/sonaneir/uptime/internal/monitor"
)

func TestHistoryAPI(t *testing.T) {
	send, store := newAPIWithStore(t, func() {})

	for _, name := range []string{"site", "quiet"} {
		rec := send(http.MethodPost, "/api/v1/monitors", `{"name":"`+name+`","type":"dns","target":"example.com"}`)
		require.Equal(t, http.StatusCreated, rec.Code)
	}

	start := time.Date(2026, 12, 29, 12, 0, 0, 0, time.UTC)
	for i, reason := range []string{"", "timeout", ""} {
		require.NoError(t, store.SaveCheck(t.Context(), monitor.CheckResult{
			MonitorID: 1,
			CheckedAt: start.Add(time.Duration(i) * time.Minute),
			Duration:  150 * time.Millisecond,
			Success:   reason == "",
			Reason:    reason,
		}))
	}

	require.NoError(t, store.OpenIncident(t.Context(), 1, start, "timeout"))
	require.NoError(t, store.ResolveIncident(t.Context(), 1, start.Add(time.Minute)))
	require.NoError(t, store.OpenIncident(t.Context(), 2, start, "refused"))

	const (
		check1   = `{"id":1,"checked_at":"2026-12-29T12:00:00Z","duration_ms":150,"success":true}`
		check2   = `{"id":2,"checked_at":"2026-12-29T12:01:00Z","duration_ms":150,"success":false,"reason":"timeout"}`
		check3   = `{"id":3,"checked_at":"2026-12-29T12:02:00Z","duration_ms":150,"success":true}`
		resolved = `{"id":1,"monitor_id":1,"reason":"timeout","started_at":"2026-12-29T12:00:00Z","resolved_at":"2026-12-29T12:01:00Z"}`
		open     = `{"id":2,"monitor_id":2,"reason":"refused","started_at":"2026-12-29T12:00:00Z"}`

		checks    = "/api/v1/monitors/1/checks"
		incidents = "/api/v1/incidents"
	)

	tests := []struct {
		name, path string
		status     int
		want       string
	}{
		{"checks", checks, 200, `{"checks":[` + check3 + `,` + check2 + `,` + check1 + `]}`},
		{"first page of checks", checks + "?limit=2", 200, `{"checks":[` + check3 + `,` + check2 + `]}`},
		{"second page of checks", checks + "?limit=2&before=2", 200, `{"checks":[` + check1 + `]}`},
		{"no checks yet", "/api/v1/monitors/2/checks", 200, `{"checks":[]}`},
		{"checks of an unknown monitor", "/api/v1/monitors/99/checks", 404, `{"error":"monitor not found"}`},
		{"checks with a bad ID", "/api/v1/monitors/abc/checks", 400, `{"error":"id must be a positive integer"}`},
		{"limit is too large", checks + "?limit=501", 400, `{"error":"limit must be an integer from 1 to 500"}`},
		{"limit is zero", checks + "?limit=0", 400, `{"error":"limit must be an integer from 1 to 500"}`},
		{"bad before", checks + "?before=x", 400, `{"error":"before must be an integer from 1 to 9223372036854775807"}`},

		{"incidents", incidents, 200, `{"incidents":[` + open + `,` + resolved + `]}`},
		{"incidents of a monitor", incidents + "?monitor_id=1", 200, `{"incidents":[` + resolved + `]}`},
		{"open incidents", incidents + "?open=true", 200, `{"incidents":[` + open + `]}`},
		{"resolved incidents", incidents + "?open=false", 200, `{"incidents":[` + resolved + `]}`},
		{"second page of incidents", incidents + "?limit=1&before=2", 200, `{"incidents":[` + resolved + `]}`},
		{"no incidents", incidents + "?monitor_id=1&open=true", 200, `{"incidents":[]}`},
		{"bad open", incidents + "?open=yes", 400, `{"error":"open must be true or false"}`},
		{"bad monitor", incidents + "?monitor_id=-1", 400, `{"error":"monitor_id must be an integer from 1 to 9223372036854775807"}`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := send(http.MethodGet, tt.path, "")
			assert.Equal(t, tt.status, rec.Code)
			assert.JSONEq(t, tt.want, rec.Body.String())
		})
	}
}

func TestHistoryAPIRequiresToken(t *testing.T) {
	for _, path := range []string{"/api/v1/monitors/1/checks", "/api/v1/incidents"} {
		rec := httptest.NewRecorder()
		NewHandler(nil, Admin{}, nil).ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, path, nil))
		assert.Equal(t, http.StatusUnauthorized, rec.Code, path)
	}
}
