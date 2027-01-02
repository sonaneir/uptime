package metrics

import (
	"context"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/collectors"

	"github.com/sonaneir/uptime/internal/checker"
	"github.com/sonaneir/uptime/internal/incident"
	"github.com/sonaneir/uptime/internal/monitor"
	"github.com/sonaneir/uptime/internal/notify"
)

// Metrics counts what the service does. Its methods wrap parts of the service, so the parts do not know about it.
// Labels never hold a name or an address of a monitor: every new value costs memory in Prometheus.
type Metrics struct {
	registry *prometheus.Registry

	checks       *prometheus.CounterVec
	checkSeconds *prometheus.HistogramVec
	running      prometheus.Gauge
	saveSeconds  prometheus.Histogram
	saveErrors   prometheus.Counter
	delay        prometheus.Histogram
	alerts       *prometheus.CounterVec
}

// New returns the metrics of a service with this number of workers, together with those of the Go runtime.
func New(workers int) *Metrics {
	m := &Metrics{
		registry: prometheus.NewRegistry(),
		checks: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "uptime_checks_total", Help: "Finished checks by type and result.",
		}, []string{"type", "result"}),
		checkSeconds: prometheus.NewHistogramVec(prometheus.HistogramOpts{
			Name: "uptime_check_duration_seconds", Help: "How long checks take.",
			Buckets: []float64{0.05, 0.1, 0.25, 0.5, 1, 2.5, 5, 10, 30},
		}, []string{"type"}),
		running: prometheus.NewGauge(prometheus.GaugeOpts{
			Name: "uptime_checks_running", Help: "Checks that run right now.",
		}),
		saveSeconds: prometheus.NewHistogram(prometheus.HistogramOpts{
			Name: "uptime_check_save_duration_seconds", Help: "How long saving a check to the database takes.",
			Buckets: []float64{0.001, 0.0025, 0.005, 0.01, 0.025, 0.05, 0.1, 0.25, 0.5, 1, 5},
		}),
		saveErrors: prometheus.NewCounter(prometheus.CounterOpts{
			Name: "uptime_check_save_errors_total", Help: "Checks that were not saved to the database.",
		}),
		delay: prometheus.NewHistogram(prometheus.HistogramOpts{
			Name: "uptime_schedule_delay_seconds", Help: "How much later than planned checks start.",
			Buckets: []float64{0.01, 0.05, 0.1, 0.5, 1, 5, 10, 30, 60},
		}),
		alerts: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "uptime_alerts_total", Help: "Attempts to send an alert by channel and result.",
		}, []string{"channel", "result"}),
	}

	size := prometheus.NewGauge(prometheus.GaugeOpts{
		Name: "uptime_workers", Help: "Checks that can run at the same time.",
	})
	size.Set(float64(workers))

	m.registry.MustRegister(
		collectors.NewGoCollector(), collectors.NewProcessCollector(collectors.ProcessCollectorOpts{}),
		m.checks, m.checkSeconds, m.running, size, m.saveSeconds, m.saveErrors, m.alerts, m.delay,
	)

	return m
}

// ScheduleDelay saves how much later than planned a check started.
func (m *Metrics) ScheduleDelay(delay time.Duration) {
	m.delay.Observe(delay.Seconds())
}

// result returns the value of the label with this name.
func result(ok bool) string {
	if ok {
		return "success"
	}

	return "failure"
}

type checkerFunc func(ctx context.Context, m monitor.Monitor) monitor.CheckResult

func (f checkerFunc) Check(ctx context.Context, m monitor.Monitor) monitor.CheckResult {
	return f(ctx, m)
}

// Checker counts the checks of next.
func (m *Metrics) Checker(kind monitor.Type, next checker.Checker) checker.Checker {
	return checkerFunc(func(ctx context.Context, target monitor.Monitor) monitor.CheckResult {
		m.running.Inc()
		defer m.running.Dec()

		r := next.Check(ctx, target)
		m.checks.WithLabelValues(string(kind), result(r.Success)).Inc()
		m.checkSeconds.WithLabelValues(string(kind)).Observe(r.Duration.Seconds())

		return r
	})
}

type senderFunc func(ctx context.Context, alert notify.Alert) error

func (f senderFunc) Send(ctx context.Context, alert notify.Alert) error { return f(ctx, alert) }

// Sender counts the alerts that next sends to the channel.
func (m *Metrics) Sender(channel monitor.Channel, next notify.Sender) notify.Sender {
	// With both values from the start, the first failure is visible as a change from zero.
	sent := m.alerts.WithLabelValues(string(channel), result(true))
	failed := m.alerts.WithLabelValues(string(channel), result(false))

	return senderFunc(func(ctx context.Context, alert notify.Alert) error {
		err := next.Send(ctx, alert)
		switch {
		case err == nil:
			sent.Inc()
		case ctx.Err() == nil: // an attempt that the shutdown interrupted is not a failure
			failed.Inc()
		}

		return err
	})
}

type store struct {
	incident.Store
	metrics *Metrics
}

// Store measures how next saves checks.
func (m *Metrics) Store(next incident.Store) incident.Store {
	return store{Store: next, metrics: m}
}

func (s store) SaveCheck(ctx context.Context, r monitor.CheckResult) error {
	start := time.Now()
	err := s.Store.SaveCheck(ctx, r)
	s.metrics.saveSeconds.Observe(time.Since(start).Seconds())
	if err != nil {
		s.metrics.saveErrors.Inc()
	}

	return err
}
