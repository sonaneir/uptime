package tracing

import (
	"context"
	"time"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/trace"

	"github.com/sonaneir/uptime/internal/checker"
	"github.com/sonaneir/uptime/internal/incident"
	"github.com/sonaneir/uptime/internal/monitor"
)

type tracedChecker struct {
	*Tracing
	next checker.Checker
}

// Checker starts a new trace for every check of next.
func (t *Tracing) Checker(next checker.Checker) checker.Checker {
	return tracedChecker{Tracing: t, next: next}
}

func (c tracedChecker) Check(ctx context.Context, m monitor.Monitor) monitor.CheckResult {
	// The target is left out: its URL can hold a login.
	ctx, span := c.tracer.Start(ctx, "check", trace.WithNewRoot(), trace.WithAttributes(
		attribute.Int64("monitor.id", m.ID),
		attribute.String("monitor.name", m.Name),
		attribute.String("monitor.type", string(m.Type)),
	))
	defer span.End()

	r := c.next.Check(ctx, m)
	if !r.Success {
		span.SetStatus(codes.Error, r.Reason)
	}

	carrier := propagation.MapCarrier{}
	propagation.TraceContext{}.Inject(ctx, carrier)
	r.TraceParent = carrier[traceParent]

	return r
}

type tracedStore struct {
	incident.Store
	*Tracing
}

// Store records how long the requests of a result to the database take.
func (t *Tracing) Store(next incident.Store) incident.Store {
	return tracedStore{Store: next, Tracing: t}
}

func (s tracedStore) SaveCheck(ctx context.Context, r monitor.CheckResult) error {
	ctx, span := s.tracer.Start(ctx, "save check")
	err := s.Store.SaveCheck(ctx, r)
	end(span, err)

	return err
}

func (s tracedStore) MaintenanceEnd(ctx context.Context, monitorID int64, from, to time.Time) (time.Time, error) {
	ctx, span := s.tracer.Start(ctx, "find maintenance")
	windowEnd, err := s.Store.MaintenanceEnd(ctx, monitorID, from, to)
	end(span, err)

	return windowEnd, err
}

func (s tracedStore) OpenIncident(ctx context.Context, monitorID int64, startedAt time.Time, reason string) error {
	ctx, span := s.tracer.Start(ctx, "open incident")
	err := s.Store.OpenIncident(ctx, monitorID, startedAt, reason)
	end(span, err)

	return err
}

func (s tracedStore) ResolveIncident(ctx context.Context, monitorID int64, resolvedAt time.Time) error {
	ctx, span := s.tracer.Start(ctx, "resolve incident")
	err := s.Store.ResolveIncident(ctx, monitorID, resolvedAt)
	end(span, err)

	return err
}
