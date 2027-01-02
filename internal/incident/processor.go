package incident

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"time"

	"github.com/sonaneir/uptime/internal/monitor"
	"github.com/sonaneir/uptime/internal/storage"
)

// Store is the part of the database that the processor needs.
type Store interface {
	SaveCheck(ctx context.Context, r monitor.CheckResult) error
	RecentChecks(ctx context.Context, monitorID int64, limit int) ([]monitor.CheckResult, error)
	HasOpenIncident(ctx context.Context, monitorID int64) (bool, error)
	OpenIncident(ctx context.Context, monitorID int64, startedAt time.Time, reason string) error
	ResolveIncident(ctx context.Context, monitorID int64, resolvedAt time.Time) error
	MaintenanceEnd(ctx context.Context, monitorID int64, from, to time.Time) (time.Time, error)
}

// Processor saves check results and turns them into incidents.
// Only the goroutine of Run touches the counters, so there are no locks.
type Processor struct {
	// Trace surrounds the handling of every result: the function it returns is called at the end. Set it before Run.
	Trace func(ctx context.Context, r monitor.CheckResult) (context.Context, func(error))

	store   Store
	states  map[int64]*state
	updates chan update
}

// update asks the goroutine that owns the counters to replace the list of monitors.
type update struct {
	monitors []monitor.Monitor
	done     chan error
}

// New returns a processor whose counters are restored from the stored checks.
func New(ctx context.Context, store Store, monitors []monitor.Monitor) (*Processor, error) {
	p := &Processor{
		Trace: func(ctx context.Context, _ monitor.CheckResult) (context.Context, func(error)) {
			return ctx, func(error) {}
		},
		store:   store,
		updates: make(chan update),
	}
	if err := p.replace(ctx, monitors); err != nil {
		return nil, err
	}

	return p, nil
}

// Update replaces the list of monitors while Run is working and returns when the new list is in use.
// Monitors that stay in the list keep their counters.
func (p *Processor) Update(ctx context.Context, monitors []monitor.Monitor) error {
	u := update{monitors: monitors, done: make(chan error, 1)}

	select {
	case <-ctx.Done():
		return ctx.Err()
	case p.updates <- u:
	}

	select {
	case <-ctx.Done():
		return ctx.Err()
	case err := <-u.done:
		return err
	}
}

// replace changes nothing when it returns an error.
func (p *Processor) replace(ctx context.Context, monitors []monitor.Monitor) error {
	states := make(map[int64]*state, len(monitors))

	for _, m := range monitors {
		if old, ok := p.states[m.ID]; ok {
			s := *old
			s.monitor = m
			states[m.ID] = &s

			continue
		}

		s, err := restore(ctx, p.store, m)
		if err != nil {
			return fmt.Errorf("restore monitor %q: %w", m.Name, err)
		}
		states[m.ID] = s
	}
	p.states = states

	return nil
}

// restore replays the latest checks, so a restart does not reset the counters.
func restore(ctx context.Context, store Store, m monitor.Monitor) (*state, error) {
	down, err := store.HasOpenIncident(ctx, m.ID)
	if err != nil {
		return nil, err
	}

	s := &state{monitor: m, down: down}

	checks, err := store.RecentChecks(ctx, m.ID, s.threshold())
	if err != nil {
		return nil, err
	}

	// Checks come newest first, but they happened in the opposite order.
	for _, r := range slices.Backward(checks) {
		s.add(r)
	}

	return s, nil
}

// Run handles results until the channel is closed.
func (p *Processor) Run(ctx context.Context, results <-chan monitor.CheckResult) {
	for {
		select {
		case u := <-p.updates:
			u.done <- p.replace(ctx, u.monitors)
		case r, ok := <-results:
			if !ok {
				return
			}

			// A database error must not stop monitoring: the next result tries again.
			resultCtx, end := p.Trace(ctx, r)
			err := p.handle(resultCtx, r)
			end(err)

			if err != nil {
				slog.ErrorContext(ctx, "handle check result", "monitor_id", r.MonitorID, "error", err)
			}
		}
	}
}

func (p *Processor) handle(ctx context.Context, r monitor.CheckResult) error {
	s, ok := p.states[r.MonitorID]
	if !ok {
		// The monitor was removed while its check was running.
		return nil
	}

	// Even when the check is not saved, it still counts.
	saveErr := p.store.SaveCheck(ctx, r)

	if !s.add(r) {
		return saveErr
	}

	if s.down {
		return errors.Join(saveErr, p.resolve(ctx, s))
	}

	return errors.Join(saveErr, p.open(ctx, s, r))
}

// open starts an incident at the first failure in the streak. Failures inside a maintenance window are expected,
// so it waits for the end of the window, and the incident starts there.
func (p *Processor) open(ctx context.Context, s *state, r monitor.CheckResult) error {
	windowEnd, err := p.store.MaintenanceEnd(ctx, s.monitor.ID, s.since, r.CheckedAt)
	if err != nil {
		return err
	}

	if windowEnd.After(r.CheckedAt) {
		return nil
	}

	startedAt := s.since
	if windowEnd.After(startedAt) {
		startedAt = windowEnd
	}

	err = p.store.OpenIncident(ctx, s.monitor.ID, startedAt, r.Reason)
	if err != nil && !errors.Is(err, storage.ErrIncidentOpen) {
		return err
	}

	s.set(true)
	slog.WarnContext(ctx, "monitor is down", "monitor", s.monitor.Name, "reason", r.Reason)

	return nil
}

// resolve ends the incident at the first success in the streak.
func (p *Processor) resolve(ctx context.Context, s *state) error {
	err := p.store.ResolveIncident(ctx, s.monitor.ID, s.since)
	if err != nil && !errors.Is(err, storage.ErrNoOpenIncident) {
		return err
	}

	s.set(false)
	slog.InfoContext(ctx, "monitor is up", "monitor", s.monitor.Name)

	return nil
}
