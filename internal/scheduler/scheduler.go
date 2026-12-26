package scheduler

import (
	"container/heap"
	"context"
	"time"

	"github.com/sonaneir/uptime/internal/monitor"
)

// Scheduler sends each monitor to the jobs channel when its check is due.
type Scheduler struct {
	queue queue
	jobs  chan<- monitor.Monitor
}

// New returns a scheduler that checks every monitor right after the start.
func New(monitors []monitor.Monitor, jobs chan<- monitor.Monitor) *Scheduler {
	now := time.Now()

	q := make(queue, 0, len(monitors))
	for _, m := range monitors {
		q = append(q, item{monitor: m, next: now})
	}
	heap.Init(&q)

	return &Scheduler{queue: q, jobs: jobs}
}

// Run sends due monitors until ctx is cancelled.
func (s *Scheduler) Run(ctx context.Context) {
	if len(s.queue) == 0 {
		return
	}

	for {
		first := &s.queue[0]

		select {
		case <-ctx.Done():
			return
		case <-time.After(time.Until(first.next)):
		}

		select {
		case <-ctx.Done():
			return
		case s.jobs <- first.monitor:
		}

		first.next = time.Now().Add(first.monitor.Interval)
		heap.Fix(&s.queue, 0)
	}
}
