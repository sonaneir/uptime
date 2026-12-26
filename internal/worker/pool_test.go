package worker

import (
	"context"
	"testing"
	"testing/synctest"
	"time"

	"github.com/sonaneir/uptime/internal/checker"
	"github.com/sonaneir/uptime/internal/monitor"
)

// fakeChecker succeeds after one second, or panics if the monitor is named "panic".
type fakeChecker struct{}

func (fakeChecker) Check(_ context.Context, m monitor.Monitor) monitor.CheckResult {
	if m.Name == "panic" {
		panic("boom")
	}
	time.Sleep(time.Second)

	return monitor.CheckResult{MonitorID: m.ID, Success: true}
}

func TestPoolLimit(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		pool := New(2, map[monitor.Type]checker.Checker{monitor.TypeHTTP: fakeChecker{}})
		jobs := make(chan monitor.Monitor, 6)
		results := make(chan monitor.CheckResult, 6)

		for range 6 {
			jobs <- monitor.Monitor{Type: monitor.TypeHTTP}
		}
		close(jobs)

		start := time.Now()
		pool.Run(t.Context(), jobs, results)

		// 6 checks of one second on 2 workers.
		if got, want := time.Since(start), 3*time.Second; got != want {
			t.Errorf("duration = %s, want %s", got, want)
		}

		if got, want := len(results), 6; got != want {
			t.Errorf("results = %d, want %d", got, want)
		}
	})
}

func TestPoolFailures(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		pool := New(1, map[monitor.Type]checker.Checker{monitor.TypeHTTP: fakeChecker{}})
		jobs := make(chan monitor.Monitor, 3)
		results := make(chan monitor.CheckResult, 3)

		jobs <- monitor.Monitor{Name: "panic", Type: monitor.TypeHTTP}
		jobs <- monitor.Monitor{Type: "ftp"}
		jobs <- monitor.Monitor{Type: monitor.TypeHTTP}
		close(jobs)

		pool.Run(t.Context(), jobs, results)

		for _, want := range []string{"internal error", `no checker for type "ftp"`, ""} {
			result := <-results

			if result.Reason != want {
				t.Errorf("Reason = %q, want %q", result.Reason, want)
			}

			if wantSuccess := want == ""; result.Success != wantSuccess {
				t.Errorf("Success = %t, want %t", result.Success, wantSuccess)
			}
		}
	})
}
