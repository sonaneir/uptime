package httpserver

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCreateMaintenanceWindow(t *testing.T) {
	send := newAPI(t, func() {})

	rec := send(http.MethodPost, "/api/v1/monitors", `{"name":"site","type":"dns","target":"example.com"}`)
	require.Equal(t, http.StatusCreated, rec.Code)

	tests := []struct {
		name, body string
		status     int
		want       string
	}{
		{
			"one monitor", `{"monitor_id":1,"starts_at":"2026-12-30T02:00:00Z","ends_at":"2026-12-30T03:00:00Z","reason":"update"}`,
			201, `{"id":1,"monitor_id":1,"starts_at":"2026-12-30T02:00:00Z","ends_at":"2026-12-30T03:00:00Z","reason":"update"}`,
		},
		{
			"all monitors", `{"starts_at":"2026-12-30T02:00:00Z","ends_at":"2026-12-30T03:00:00Z"}`,
			201, `{"id":2,"starts_at":"2026-12-30T02:00:00Z","ends_at":"2026-12-30T03:00:00Z"}`,
		},
		{
			"another time zone", `{"starts_at":"2026-12-30T04:00:00+02:00","ends_at":"2026-12-30T05:00:00+02:00"}`,
			201, `{"id":3,"starts_at":"2026-12-30T02:00:00Z","ends_at":"2026-12-30T03:00:00Z"}`,
		},
		{"no start", `{"ends_at":"2026-12-30T03:00:00Z"}`, 400, `{"error":"starts_at must be set"}`},
		{"no end", `{"starts_at":"2026-12-30T02:00:00Z"}`, 400, `{"error":"ends_at must be set"}`},
		{
			"end before start", `{"starts_at":"2026-12-30T02:00:00Z","ends_at":"2026-12-30T01:00:00Z"}`,
			400, `{"error":"ends_at must be later than starts_at"}`,
		},
		{
			"unknown monitor", `{"monitor_id":99,"starts_at":"2026-12-30T02:00:00Z","ends_at":"2026-12-30T03:00:00Z"}`,
			400, `{"error":"monitor not found"}`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := send(http.MethodPost, "/api/v1/maintenance-windows", tt.body)
			assert.Equal(t, tt.status, rec.Code)
			assert.JSONEq(t, tt.want, rec.Body.String())
		})
	}
}

func TestListAndDeleteMaintenanceWindows(t *testing.T) {
	send := newAPI(t, func() {})

	const (
		path  = "/api/v1/maintenance-windows"
		early = `"starts_at":"2026-12-30T02:00:00Z","ends_at":"2026-12-30T03:00:00Z"}`
		late  = `"starts_at":"2026-12-31T02:00:00Z","ends_at":"2026-12-31T03:00:00Z"}`
	)

	// The steps run in order and share one database.
	steps := []struct {
		name, method, path, body string
		status                   int
		want                     string
	}{
		{"empty list", http.MethodGet, path, "", 200, `{"maintenance_windows":[]}`},
		{"create the late one", http.MethodPost, path, `{` + late, 201, `{"id":1,` + late},
		{"create the early one", http.MethodPost, path, `{` + early, 201, `{"id":2,` + early},
		{"list", http.MethodGet, path, "", 200, `{"maintenance_windows":[{"id":1,` + late + `,{"id":2,` + early + `]}`},
		{"delete", http.MethodDelete, path + "/1", "", 204, ""},
		{"delete again", http.MethodDelete, path + "/1", "", 404, `{"error":"maintenance window not found"}`},
		{"delete with a bad ID", http.MethodDelete, path + "/abc", "", 400, `{"error":"id must be a positive integer"}`},
		{"list after deletion", http.MethodGet, path, "", 200, `{"maintenance_windows":[{"id":2,` + early + `]}`},
	}

	for _, s := range steps {
		rec := send(s.method, s.path, s.body)
		require.Equal(t, s.status, rec.Code, "%s: %s", s.name, rec.Body)

		if s.want == "" {
			require.Empty(t, rec.Body.String(), s.name)
			continue
		}
		require.JSONEq(t, s.want, rec.Body.String(), s.name)
	}
}

func TestMaintenanceWindowsRequireToken(t *testing.T) {
	for _, method := range []string{http.MethodGet, http.MethodPost} {
		rec := httptest.NewRecorder()
		req := httptest.NewRequestWithContext(t.Context(), method, "/api/v1/maintenance-windows", nil)
		NewHandler(nil, Admin{}, nil).ServeHTTP(rec, req)
		assert.Equal(t, http.StatusUnauthorized, rec.Code, method)
	}
}
