package checker

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/sonaneir/uptime/internal/monitor"
)

func HTTPCheckerStatus(t *testing.T) {
	tests := []struct {
		name        string
		status      int
		expected    int
		wantSuccess bool
	}{
		{
			name:        "default status",
			status:      http.StatusOK,
			expected:    0,
			wantSuccess: true,
		},
		{
			name:        "service unavailable status",
			status:      http.StatusServiceUnavailable,
			expected:    0,
			wantSuccess: false,
		},
		{
			name:        "no content status",
			status:      http.StatusNoContent,
			expected:    204,
			wantSuccess: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(tt.status)
			}))
			defer server.Close()

			m := monitor.Monitor{
				Target:         server.URL,
				Timeout:        time.Second,
				ExpectedStatus: tt.expected,
			}

			result := NewHTTPChecker().Check(t.Context(), m)

			if result.Success != tt.wantSuccess {
				t.Errorf("Success = %t, want %t, reason: %q", result.Success, tt.wantSuccess, result.Reason)
			}
		})
	}
}

func HTTPCheckerTimeout(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		<-r.Context().Done()
	}))
	defer server.Close()

	m := monitor.Monitor{
		Target:  server.URL,
		Timeout: 50 * time.Millisecond,
	}

	result := NewHTTPChecker().Check(t.Context(), m)

	if result.Success {
		t.Errorf("Success = %t, want %t", result.Success, false)
	}

	if result.Reason != "no response within 50ms" {
		t.Errorf("Reason = %s, want %s", result.Reason, "no response within 50ms")
	}
}
