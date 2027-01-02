package scheduler

import (
	"container/heap"
	"context"
	"time"

	"github.com/sonaneir/uptime/internal/monitor"
)

// Scheduler sends each monitor to the jobs channel when its check is due.
type Scheduler struct {
	// OnStart gets the delay between the planned and the real start of a check. Set it before Run.
	OnStart func(delay time.Duration)

	queue   queue
	jobs    chan<- monitor.Monitor
	updates chan []monitor.Monitor
}

// New returns a scheduler that checks every monitor right after the start.
func New(monitors []monitor.Monitor, jobs chan<- monitor.Monitor) *Scheduler {
	s := &Scheduler{jobs: jobs, updates: make(chan []monitor.Monitor)}
	s.replace(monitors)

	return s
}

// Update replaces the list of monitors while Run is working. New and changed monitors are checked at once,
// the others keep their schedule.
func (s *Scheduler) Update(ctx context.Context, monitors []monitor.Monitor) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	case s.updates <- monitors:
		return nil
	}
}

// Run sends due monitors until ctx is cancelled. Only its goroutine touches the queue, so there are no locks.
func (s *Scheduler) Run(ctx context.Context) {
	for {
		// Without monitors due stays nil. A nil channel is never ready, so only an update can come.
		var due <-chan time.Time
		if len(s.queue) > 0 {
			due = time.After(time.Until(s.queue[0].next))
		}

		select {
		case <-ctx.Done():
			return
		case monitors := <-s.updates:
			s.replace(monitors)
			continue
		case <-due:
		}

		first := &s.queue[0]

		// All workers can be busy, and an update must not wait for them.
		select {
		case <-ctx.Done():
			return
		case monitors := <-s.updates:
			s.replace(monitors)
		case s.jobs <- first.monitor:
			if s.OnStart != nil {
				s.OnStart(time.Since(first.next))
			}

			first.next = time.Now().Add(first.monitor.Interval)
			heap.Fix(&s.queue, 0)
		}
	}
}

func (s *Scheduler) replace(monitors []monitor.Monitor) {
	old := make(map[int64]item, len(s.queue))
	for _, it := range s.queue {
		old[it.monitor.ID] = it
	}

	now := time.Now()

	q := make(queue, 0, len(monitors))
	for _, m := range monitors {
		it, ok := old[m.ID]
		if !ok || it.monitor != m {
			it = item{monitor: m, next: now}
		}
		q = append(q, it)
	}
	heap.Init(&q)

	s.queue = q
}
