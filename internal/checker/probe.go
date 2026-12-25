package checker

import (
	"context"
	"fmt"
	"time"

	"github.com/sonaneir/uptime/internal/monitor"
)

// runProbe calls probe with the monitor timeout and turns its answer into a result.
// The probe returns the reason of a failure, or an empty string on success.
func runProbe(ctx context.Context, m monitor.Monitor, probe func(context.Context) string) monitor.CheckResult {
	ctx, cancel := context.WithTimeout(ctx, m.Timeout)
	defer cancel()

	start := time.Now()
	reason := probe(ctx)

	return monitor.CheckResult{
		MonitorID: m.ID,
		CheckedAt: start,
		Duration:  time.Since(start),
		Success:   reason == "",
		Reason:    reason,
	}
}

// failureReason describes err, or the timeout if the deadline of ctx has passed.
// It looks at the clock because the net package reports timeouts with several error types.
func failureReason(ctx context.Context, m monitor.Monitor, action string, err error) string {
	if deadline, ok := ctx.Deadline(); ok && !time.Now().Before(deadline) {
		return fmt.Sprintf("no response within %s", m.Timeout)
	}

	return fmt.Sprintf("%s failed: %v", action, err)
}
