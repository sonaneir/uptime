package tracing

import (
	"context"
	"fmt"
	"log/slog"
	"strings"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracehttp"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/sdk/resource"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/trace"

	"github.com/sonaneir/uptime/internal/monitor"
)

// traceParent is the key of the trace ID in the W3C format, the same as in the HTTP header.
const traceParent = "traceparent"

// Tracing makes a trace of every check: the check itself, saving it and the decision about the incident.
type Tracing struct {
	provider *sdktrace.TracerProvider
	tracer   trace.Tracer
}

// New sends traces to an OpenTelemetry collector, for example http://localhost:4318.
// The share from 0 to 1 is the part of the checks that is recorded.
func New(ctx context.Context, url string, share float64) (*Tracing, error) {
	exporter, err := otlptracehttp.New(ctx, otlptracehttp.WithEndpointURL(strings.TrimSuffix(url, "/")+"/v1/traces"))
	if err != nil {
		return nil, fmt.Errorf("start tracing: %w", err)
	}

	// Traces are sent in the background, so an error has no caller to return to.
	otel.SetErrorHandler(otel.ErrorHandlerFunc(func(err error) { slog.Warn("tracing", "error", err) }))

	return newTracing(sdktrace.NewBatchSpanProcessor(exporter), share), nil
}

func newTracing(processor sdktrace.SpanProcessor, share float64) *Tracing {
	provider := sdktrace.NewTracerProvider(
		sdktrace.WithSpanProcessor(processor),
		// The first part of a trace decides whether it is recorded, and the others follow.
		sdktrace.WithSampler(sdktrace.ParentBased(sdktrace.TraceIDRatioBased(share))),
		sdktrace.WithResource(resource.NewSchemaless(attribute.String("service.name", "uptime"))),
	)

	return &Tracing{provider: provider, tracer: provider.Tracer("github.com/sonaneir/uptime")}
}

// Shutdown sends the traces that are still in memory.
func (t *Tracing) Shutdown(ctx context.Context) error {
	return t.provider.Shutdown(ctx)
}

// Result continues the trace of the check while its result is handled. The function it returns ends this part.
func (t *Tracing) Result(ctx context.Context, r monitor.CheckResult) (context.Context, func(error)) {
	// A context does not go through a channel, so the result carries the ID of the trace.
	ctx = propagation.TraceContext{}.Extract(ctx, propagation.MapCarrier{traceParent: r.TraceParent})
	ctx, span := t.tracer.Start(ctx, "handle result")

	return ctx, func(err error) { end(span, err) }
}

func end(span trace.Span, err error) {
	if err != nil {
		span.SetStatus(codes.Error, err.Error())
	}
	span.End()
}
