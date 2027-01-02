package tracing

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel/codes"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"

	"github.com/sonaneir/uptime/internal/incident"
	"github.com/sonaneir/uptime/internal/monitor"
)

type failingChecker struct{}

func (failingChecker) Check(_ context.Context, m monitor.Monitor) monitor.CheckResult {
	return monitor.CheckResult{MonitorID: m.ID, CheckedAt: time.Now(), Reason: "timeout"}
}

type fakeStore struct{ incident.Store }

func (fakeStore) HasOpenIncident(context.Context, int64) (bool, error) { return false, nil }

func (fakeStore) RecentChecks(context.Context, int64, int) ([]monitor.CheckResult, error) {
	return nil, nil
}

func (fakeStore) SaveCheck(context.Context, monitor.CheckResult) error { return nil }

func (fakeStore) MaintenanceEnd(context.Context, int64, time.Time, time.Time) (time.Time, error) {
	return time.Time{}, nil
}

func (fakeStore) OpenIncident(context.Context, int64, time.Time, string) error { return nil }

// checkOnce sends one failed check through a channel to a processor, as the service does.
func checkOnce(t *testing.T, share float64) []sdktrace.ReadOnlySpan {
	t.Helper()

	recorder := tracetest.NewSpanRecorder()
	tracing := newTracing(recorder, share)
	m := monitor.Monitor{
		ID: 1, Name: "site", Type: monitor.TypeHTTP, Target: "https://user:secret@example.com",
		FailureThreshold: 1, RecoveryThreshold: 1,
	}

	processor, err := incident.New(t.Context(), tracing.Store(fakeStore{}), []monitor.Monitor{m})
	require.NoError(t, err)
	processor.Trace = tracing.Result

	results := make(chan monitor.CheckResult, 1)
	results <- tracing.Checker(failingChecker{}).Check(t.Context(), m)
	close(results)
	processor.Run(t.Context(), results)

	return recorder.Ended()
}

func TestOneTracePerCheck(t *testing.T) {
	spans := checkOnce(t, 1)

	parents := make(map[string]string)
	names := make(map[string]string)
	for _, s := range spans {
		names[s.SpanContext().SpanID().String()] = s.Name()
	}
	for _, s := range spans {
		parents[s.Name()] = names[s.Parent().SpanID().String()]
		assert.Equal(t, spans[0].SpanContext().TraceID(), s.SpanContext().TraceID(), s.Name())

		for _, a := range s.Attributes() {
			assert.NotContains(t, a.Value.String(), "secret")
		}
	}

	assert.Equal(t, map[string]string{
		"check":            "",
		"handle result":    "check",
		"save check":       "handle result",
		"find maintenance": "handle result",
		"open incident":    "handle result",
	}, parents)
	assert.Equal(t, sdktrace.Status{Code: codes.Error, Description: "timeout"}, spans[0].Status())
}

func TestShareOfChecks(t *testing.T) {
	assert.Empty(t, checkOnce(t, 0), "the parts after the channel must follow the decision of the first one")
}
