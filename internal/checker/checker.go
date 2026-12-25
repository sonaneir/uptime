package checker

import (
	"context"

	"github.com/sonaneir/uptime/internal/monitor"
)

type Checker interface {
	Check(ctx context.Context, m monitor.Monitor) monitor.CheckResult
}
