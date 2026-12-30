package metrics

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/sonaneir/uptime/internal/incident"
	"github.com/sonaneir/uptime/internal/monitor"
	"github.com/sonaneir/uptime/internal/notify"
)

func TestChecker(t *testing.T) {
	m := New(7)
	success := false
	c := m.Checker(monitor.TypeHTTP, checkerFunc(func(context.Context, monitor.Monitor) monitor.CheckResult {
		assert.Contains(t, get(t, m.Handler(), "/metrics"), "uptime_checks_running 1\n")
		return monitor.CheckResult{MonitorID: 5, Success: success, Duration: 300 * time.Millisecond}
	}))

	assert.Equal(t, int64(5), c.Check(t.Context(), monitor.Monitor{Name: "secret"}).MonitorID)
	success = true
	c.Check(t.Context(), monitor.Monitor{Name: "secret"})

	text := get(t, m.Handler(), "/metrics")
	for _, want := range []string{
		`uptime_checks_total{result="failure",type="http"} 1`,
		`uptime_checks_total{result="success",type="http"} 1`,
		`uptime_check_duration_seconds_bucket{type="http",le="0.25"} 0`,
		`uptime_check_duration_seconds_bucket{type="http",le="0.5"} 2`,
		"uptime_checks_running 0",
		"uptime_workers 7",
	} {
		assert.Contains(t, text, want+"\n")
	}
	assert.NotContains(t, text, "secret")
}

func TestSender(t *testing.T) {
	m := New(1)
	var sendErr error
	s := m.Sender(monitor.ChannelSlack, senderFunc(func(context.Context, notify.Alert) error { return sendErr }))
	assert.Contains(t, get(t, m.Handler(), "/metrics"), `uptime_alerts_total{channel="slack",result="failure"} 0`)

	require.NoError(t, s.Send(t.Context(), notify.Alert{}))
	sendErr = errors.New("no answer")
	require.ErrorIs(t, s.Send(t.Context(), notify.Alert{}), sendErr)

	stopped, cancel := context.WithCancel(t.Context())
	cancel()
	require.Error(t, s.Send(stopped, notify.Alert{}))

	text := get(t, m.Handler(), "/metrics")
	assert.Contains(t, text, `uptime_alerts_total{channel="slack",result="success"} 1`)
	assert.Contains(t, text, `uptime_alerts_total{channel="slack",result="failure"} 1`)
}

type brokenStore struct{ incident.Store }

func (brokenStore) SaveCheck(context.Context, monitor.CheckResult) error {
	return errors.New("no database")
}

func TestStore(t *testing.T) {
	m := New(1)
	require.Error(t, m.Store(brokenStore{}).SaveCheck(t.Context(), monitor.CheckResult{}))

	text := get(t, m.Handler(), "/metrics")
	assert.Contains(t, text, "uptime_check_save_errors_total 1\n")
	assert.Contains(t, text, "uptime_check_save_duration_seconds_count 1\n")
}

func TestWatchQueue(t *testing.T) {
	m := New(1)
	var countErr error
	m.WatchQueue(func(context.Context) (map[monitor.Channel]int, error) {
		return map[monitor.Channel]int{monitor.ChannelEmail: 3}, countErr
	})
	assert.Contains(t, get(t, m.Handler(), "/metrics"), `uptime_alerts_waiting{channel="email"} 3`)

	countErr = errors.New("no database")
	text := get(t, m.Handler(), "/metrics")
	assert.NotContains(t, text, "uptime_alerts_waiting{")
	assert.Contains(t, text, "uptime_workers 1")
}
