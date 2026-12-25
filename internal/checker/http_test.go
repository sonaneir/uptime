package checker

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/sonaneir/uptime/internal/monitor"
)

func TestHTTPCheckerStatus(t *testing.T) {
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
			expected:    http.StatusNoContent,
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

func TestHTTPCheckerTimeout(t *testing.T) {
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
		t.Error("Success = true, want false")
	}

	if want := "no response within 50ms"; result.Reason != want {
		t.Errorf("Reason = %q, want %q", result.Reason, want)
	}
}
