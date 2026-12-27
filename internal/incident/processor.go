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
}

// Processor saves check results and turns them into incidents.
// It is not safe for concurrent use: one goroutine owns all the counters.
type Processor struct {
	store  Store
	states map[int64]*state
}

// New returns a processor whose counters are restored from the stored checks.
func New(ctx context.Context, store Store, monitors []monitor.Monitor) (*Processor, error) {
	p := &Processor{store: store, states: make(map[int64]*state, len(monitors))}

	for _, m := range monitors {
		s, err := restore(ctx, store, m)
		if err != nil {
			return nil, fmt.Errorf("restore monitor %q: %w", m.Name, err)
		}
		p.states[m.ID] = s
	}

	return p, nil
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
	for r := range results {
		// A database error must not stop monitoring: the next result tries again.
		if err := p.handle(ctx, r); err != nil {
			slog.ErrorContext(ctx, "handle check result", "monitor_id", r.MonitorID, "error", err)
		}
	}
}

func (p *Processor) handle(ctx context.Context, r monitor.CheckResult) error {
	s, ok := p.states[r.MonitorID]
	if !ok {
		return errors.New("unknown monitor")
	}

	// Even when the check is not saved, it still counts.
	saveErr := p.store.SaveCheck(ctx, r)

	if !s.add(r) {
		return saveErr
	}

	if s.down {
		return errors.Join(saveErr, p.resolve(ctx, s))
	}

	return errors.Join(saveErr, p.open(ctx, s, r.Reason))
}

// open starts an incident at the first failure in the streak.
func (p *Processor) open(ctx context.Context, s *state, reason string) error {
	err := p.store.OpenIncident(ctx, s.monitor.ID, s.since, reason)
	if err != nil && !errors.Is(err, storage.ErrIncidentOpen) {
		return err
	}

	s.set(true)
	slog.WarnContext(ctx, "monitor is down", "monitor", s.monitor.Name, "reason", reason)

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
