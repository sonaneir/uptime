package checker

import (
	"context"

	"github.com/sonaneir/uptime/internal/monitor"
)

// Checker runs one check. A target that is down is a normal result, not an error.
type Checker interface {
	Check(ctx context.Context, m monitor.Monitor) monitor.CheckResult
}
