package metrics

import (
	"context"
	"log/slog"
	"time"

	"github.com/prometheus/client_golang/prometheus"

	"github.com/sonaneir/uptime/internal/monitor"
)

// queueTimeout is shorter than the 10 seconds that Prometheus waits for all metrics.
const queueTimeout = 3 * time.Second

var queueDesc = prometheus.NewDesc("uptime_alerts_waiting", "Alerts in the queue by channel.", []string{"channel"}, nil)

// CountQueue returns the number of alerts that are not sent yet.
type CountQueue func(ctx context.Context) (map[monitor.Channel]int, error)

// WatchQueue adds the length of the queue. It is counted when somebody asks for the metrics.
func (m *Metrics) WatchQueue(count CountQueue) {
	m.registry.MustRegister(count)
}

// Describe implements prometheus.Collector.
func (count CountQueue) Describe(ch chan<- *prometheus.Desc) { ch <- queueDesc }

// Collect implements prometheus.Collector.
func (count CountQueue) Collect(ch chan<- prometheus.Metric) {
	ctx, cancel := context.WithTimeout(context.Background(), queueTimeout)
	defer cancel()

	waiting, err := count(ctx)
	if err != nil {
		// The other metrics are needed most when the database is down, so they are still sent.
		slog.ErrorContext(ctx, "count waiting alerts", "error", err)
		return
	}

	for channel, n := range waiting {
		ch <- prometheus.MustNewConstMetric(queueDesc, prometheus.GaugeValue, float64(n), string(channel))
	}
}
