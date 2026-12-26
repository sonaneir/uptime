package worker

import (
	"context"
	"fmt"
	"log/slog"
	"runtime/debug"
	"sync"
	"time"

	"github.com/sonaneir/uptime/internal/checker"
	"github.com/sonaneir/uptime/internal/monitor"
)

// Pool runs checks with a fixed number of workers.
type Pool struct {
	size     int
	checkers map[monitor.Type]checker.Checker
}

// New returns a pool that picks a checker by the monitor type.
func New(size int, checkers map[monitor.Type]checker.Checker) *Pool {
	return &Pool{size: size, checkers: checkers}
}

// Run checks monitors until jobs is closed, then waits for running checks and closes results.
func (p *Pool) Run(ctx context.Context, jobs <-chan monitor.Monitor, results chan<- monitor.CheckResult) {
	var wg sync.WaitGroup

	for range p.size {
		wg.Go(func() {
			for m := range jobs {
				results <- p.check(ctx, m)
			}
		})
	}

	wg.Wait()
	close(results)
}

// check runs one check. A panic becomes a failed result, so the worker keeps going.
func (p *Pool) check(ctx context.Context, m monitor.Monitor) (result monitor.CheckResult) {
	start := time.Now()

	defer func() {
		if r := recover(); r != nil {
			slog.Error("check panicked", "monitor", m.Name, "panic", r, "stack", string(debug.Stack()))
			result = monitor.CheckResult{MonitorID: m.ID, CheckedAt: start, Reason: "internal error"}
		}
	}()

	c, ok := p.checkers[m.Type]
	if !ok {
		return monitor.CheckResult{MonitorID: m.ID, CheckedAt: start, Reason: fmt.Sprintf("no checker for type %q", m.Type)}
	}

	return c.Check(ctx, m)
}
