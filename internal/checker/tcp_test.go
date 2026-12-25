package checker

import (
	"net"
	"strings"
	"testing"
	"time"

	"github.com/sonaneir/uptime/internal/monitor"
)

// listen opens a local port that the test closes at the end.
func listen(t *testing.T) net.Listener {
	t.Helper()

	var config net.ListenConfig
	listener, err := config.Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	t.Cleanup(func() { _ = listener.Close() })

	return listener
}

func TestTCPCheckerOpenPort(t *testing.T) {
	m := monitor.Monitor{ID: 7, Target: listen(t).Addr().String(), Timeout: time.Second}

	result := NewTCPChecker().Check(t.Context(), m)

	if !result.Success {
		t.Errorf("Success = false, want true, reason: %q", result.Reason)
	}
	if result.MonitorID != m.ID {
		t.Errorf("MonitorID = %d, want %d", result.MonitorID, m.ID)
	}
}

func TestTCPCheckerClosedPort(t *testing.T) {
	listener := listen(t)
	_ = listener.Close()
	m := monitor.Monitor{Target: listener.Addr().String(), Timeout: time.Second}

	result := NewTCPChecker().Check(t.Context(), m)

	if result.Success {
		t.Error("Success = true, want false")
	}
	if want := "connection failed: "; !strings.HasPrefix(result.Reason, want) {
		t.Errorf("Reason = %q, want prefix %q", result.Reason, want)
	}
}

func TestTCPCheckerTimeout(t *testing.T) {
	m := monitor.Monitor{Target: listen(t).Addr().String(), Timeout: time.Nanosecond}

	result := NewTCPChecker().Check(t.Context(), m)

	if want := "no response within 1ns"; result.Reason != want {
		t.Errorf("Reason = %q, want %q", result.Reason, want)
	}
}
