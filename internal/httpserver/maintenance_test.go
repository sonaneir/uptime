package httpserver

import (
	"net/http"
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
