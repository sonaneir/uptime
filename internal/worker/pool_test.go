package worker

import (
	"context"
	"testing"
	"testing/synctest"
	"time"

	"github.com/sonaneir/uptime/internal/checker"
	"github.com/sonaneir/uptime/internal/monitor"
)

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

		if time.Since(start) != 3*time.Second {
			t.Errorf("time since start = %s, expected time = %s", time.Since(start), 3*time.Second)
		}

		if len(results) != 6 {
			t.Errorf("amount of results = %d, expected results = %d", len(results), 6)
		}
	})
}

func TestPoolFailure(t *testing.T) {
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
				t.Errorf("Reason = %q, expected reason = %q", result.Reason, want)
			}

			if result.Success != (want == "") {
				t.Errorf("Success = %t, expected = %t", result.Success, want == "")
			}
		}
	})
}
