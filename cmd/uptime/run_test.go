package main

import (
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/sonaneir/uptime/internal/auth"
	"github.com/sonaneir/uptime/internal/config"
	"github.com/sonaneir/uptime/internal/monitor"
	"github.com/sonaneir/uptime/internal/notify"
	"github.com/sonaneir/uptime/internal/storage"
	"github.com/sonaneir/uptime/internal/testdb"
)

const waitTimeout = 20 * time.Second

// freeAddr returns an address that nobody listens on.
func freeAddr(t *testing.T) string {
	t.Helper()

	listener, err := (&net.ListenConfig{}).Listen(t.Context(), "tcp", "127.0.0.1:0")
	require.NoError(t, err)
	require.NoError(t, listener.Close())

	return listener.Addr().String()
}

// newConfig starts PostgreSQL and picks a free port for the API.
func newConfig(t *testing.T) config.Config {
	t.Helper()

	return config.Config{DatabaseURL: testdb.New(t), HTTPAddr: freeAddr(t), Workers: 2}
}

// openStore migrates the database, so a test can fill it before the service starts.
func openStore(t *testing.T, cfg config.Config) *storage.Store {
	t.Helper()

	require.NoError(t, storage.Migrate(t.Context(), cfg.DatabaseURL))

	store, err := storage.New(t.Context(), cfg.DatabaseURL)
	require.NoError(t, err)
	t.Cleanup(store.Close)

	return store
}

func createMonitor(t *testing.T, store *storage.Store, target string, interval, timeout time.Duration) int64 {
	t.Helper()

	id, err := store.CreateMonitor(t.Context(), monitor.Monitor{
		Name: "Site", Type: monitor.TypeHTTP, Target: target, Interval: interval, Timeout: timeout,
		FailureThreshold: 2, RecoveryThreshold: 2, Enabled: true,
	})
	require.NoError(t, err)

	return id
}

type chanSender chan string

func (c chanSender) Send(_ context.Context, alert notify.Alert) error {
	c <- alert.Title()
	return nil
}

// brokenSender never delivers anything and does not even answer.
type brokenSender struct{}

func (brokenSender) Send(ctx context.Context, _ notify.Alert) error {
	<-ctx.Done()
	return ctx.Err()
}

func receive[T any](t *testing.T, ch <-chan T, what string) T {
	t.Helper()

	select {
	case v := <-ch:
		return v
	case <-time.After(waitTimeout):
		require.FailNow(t, "timed out", "waiting for %s", what)
		panic("unreachable")
	}
}

func TestRunAlertsAboutOutage(t *testing.T) {
	t.Parallel()

	var up atomic.Bool
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		if !up.Load() {
			w.WriteHeader(http.StatusServiceUnavailable)
		}
	}))
	defer target.Close()

	cfg := newConfig(t)
	createMonitor(t, openStore(t, cfg), target.URL, 300*time.Millisecond, 250*time.Millisecond)
	alerts := make(chanSender, 10)
	done := make(chan error, 1)

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	go func() {
		done <- run(ctx, cfg, map[monitor.Channel]notify.Sender{
			monitor.ChannelTelegram: alerts,
			monitor.ChannelSlack:    brokenSender{},
		})
	}()

	assert.Contains(t, receive(t, alerts, "the first alert"), "Site is down")
	up.Store(true)
	assert.Contains(t, receive(t, alerts, "the second alert"), "Site is up again")

	cancel()
	require.NoError(t, receive(t, done, "the shutdown"))
	assert.Empty(t, alerts, "one outage must produce two alerts")
}

func TestRunFinishesChecksOnShutdown(t *testing.T) {
	t.Parallel()

	started, release := make(chan struct{}, 1), make(chan struct{})
	target := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		started <- struct{}{}
		<-release
	}))
	defer target.Close()

	// Closing the target waits for open requests, so they are released first even when the test fails.
	releaseTarget := sync.OnceFunc(func() { close(release) })
	defer releaseTarget()

	cfg := newConfig(t)
	store := openStore(t, cfg)
	id := createMonitor(t, store, target.URL, time.Hour, 10*time.Second)
	done := make(chan error, 1)

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	go func() { done <- run(ctx, cfg, nil) }()

	receive(t, started, "the check")
	cancel()

	select {
	case err := <-done:
		require.Fail(t, "the service stopped before the check finished", "error: %v", err)
	case <-time.After(200 * time.Millisecond):
	}
	releaseTarget()
	require.NoError(t, receive(t, done, "the shutdown"))

	checks, err := store.RecentChecks(t.Context(), id, 10)
	require.NoError(t, err)
	require.Len(t, checks, 1)
	assert.True(t, checks[0].Success, checks[0].Reason)
}

func TestRunAppliesChanges(t *testing.T) {
	t.Parallel()

	var hits atomic.Int64
	target := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { hits.Add(1) }))
	defer target.Close()

	cfg := newConfig(t)
	token := auth.NewToken()
	require.NoError(t, openStore(t, cfg).CreateToken(t.Context(), "test", auth.HashToken(token)))

	done := make(chan error, 1)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	go func() { done <- run(ctx, cfg, nil) }()

	send := func(method, path, body string) int {
		req, err := http.NewRequestWithContext(t.Context(), method, "http://"+cfg.HTTPAddr+path, strings.NewReader(body))
		require.NoError(t, err)
		req.Header.Set("Authorization", "Bearer "+token)

		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			return 0
		}
		require.NoError(t, resp.Body.Close())

		return resp.StatusCode
	}
	require.Eventually(t, func() bool { return send(http.MethodGet, "/health", "") == http.StatusOK }, waitTimeout, 20*time.Millisecond)

	body := fmt.Sprintf(`{"name":"Site","type":"http","target":%q,"interval":"100ms","timeout":"90ms"}`, target.URL)
	require.Equal(t, http.StatusCreated, send(http.MethodPost, "/api/v1/monitors", body))
	require.Eventually(t, func() bool { return hits.Load() >= 2 }, waitTimeout, 20*time.Millisecond, "a new monitor must be checked")

	require.Equal(t, http.StatusNoContent, send(http.MethodDelete, "/api/v1/monitors/1", ""))
	time.Sleep(300 * time.Millisecond) // a check that is already running may finish
	before := hits.Load()
	time.Sleep(500 * time.Millisecond)
	assert.Equal(t, before, hits.Load(), "a deleted monitor must not be checked")

	cancel()
	require.NoError(t, receive(t, done, "the shutdown"))
}

func TestRunServesMetricsOnPrivatePort(t *testing.T) {
	t.Parallel()

	cfg := newConfig(t)
	cfg.MetricsAddr = freeAddr(t)
	done := make(chan error, 1)

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	go func() { done <- run(ctx, cfg, nil) }()

	get := func(addr, path string) int {
		req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, "http://"+addr+path, nil)
		require.NoError(t, err)

		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			return 0
		}
		require.NoError(t, resp.Body.Close())

		return resp.StatusCode
	}
	require.Eventually(t, func() bool { return get(cfg.HTTPAddr, "/health") == http.StatusOK }, waitTimeout, 20*time.Millisecond)

	for _, path := range []string{"/metrics", "/debug/pprof/"} {
		assert.Equal(t, http.StatusOK, get(cfg.MetricsAddr, path), path)
		assert.Equal(t, http.StatusNotFound, get(cfg.HTTPAddr, path), "%s must not be public", path)
	}

	cancel()
	require.NoError(t, receive(t, done, "the shutdown"))
}

func TestRunSendsLastTraces(t *testing.T) {
	t.Parallel()

	checked := make(chan struct{}, 1)
	target := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { checked <- struct{}{} }))
	defer target.Close()

	traces := make(chan string, 10)
	collector := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		assert.NoError(t, err)
		traces <- r.URL.Path + string(body)
	}))
	defer collector.Close()

	cfg := newConfig(t)
	cfg.TracesURL, cfg.TracesShare = collector.URL, 1
	createMonitor(t, openStore(t, cfg), target.URL, time.Hour, 10*time.Second)
	done := make(chan error, 1)

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	go func() { done <- run(ctx, cfg, nil) }()

	// Traces are sent every few seconds, so at this moment the only one is still in memory.
	receive(t, checked, "the check")
	cancel()
	require.NoError(t, receive(t, done, "the shutdown"))

	sent := receive(t, traces, "the traces")
	for _, want := range []string{"/v1/traces", "check", "handle result", "save check"} {
		assert.Contains(t, sent, want)
	}
}
