package main

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/modules/postgres"

	"github.com/sonaneir/uptime/internal/config"
	"github.com/sonaneir/uptime/internal/storage"
)

const waitTimeout = 20 * time.Second

// newConfig starts PostgreSQL and writes a monitors file with one fast HTTP monitor.
func newConfig(t *testing.T, target, interval, timeout string) config.Config {
	t.Helper()

	container, err := postgres.Run(t.Context(), "postgres:18-alpine", postgres.BasicWaitStrategies())
	testcontainers.CleanupContainer(t, container)
	require.NoError(t, err)

	dsn, err := container.ConnectionString(t.Context(), "sslmode=disable")
	require.NoError(t, err)

	file := filepath.Join(t.TempDir(), "monitors.yaml")
	content := fmt.Sprintf("monitors:\n  - {name: Site, type: http, target: %q, interval: %s, timeout: %s, failure_threshold: 2}\n",
		target, interval, timeout)
	require.NoError(t, os.WriteFile(file, []byte(content), 0o600))

	return config.Config{DatabaseURL: dsn, MonitorsFile: file, HTTPAddr: "127.0.0.1:0", Workers: 2}
}

type chanSender chan string

func (c chanSender) Send(_ context.Context, text string) error {
	c <- text
	return nil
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

	cfg := newConfig(t, target.URL, "300ms", "250ms")
	alerts := make(chanSender, 10)
	done := make(chan error, 1)

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	go func() { done <- run(ctx, cfg, alerts) }()

	assert.Contains(t, receive(t, alerts, "the first alert"), "DOWN: Site")
	up.Store(true)
	assert.Contains(t, receive(t, alerts, "the second alert"), "UP: Site")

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

	cfg := newConfig(t, target.URL, "1h", "10s")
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

	store, err := storage.New(t.Context(), cfg.DatabaseURL)
	require.NoError(t, err)
	defer store.Close()

	monitors, err := store.ListMonitors(t.Context())
	require.NoError(t, err)
	require.Len(t, monitors, 1)

	checks, err := store.RecentChecks(t.Context(), monitors[0].ID, 10)
	require.NoError(t, err)
	require.Len(t, checks, 1)
	assert.True(t, checks[0].Success, checks[0].Reason)
}

func TestRunInvalidMonitorsFile(t *testing.T) {
	err := run(t.Context(), config.Config{MonitorsFile: filepath.Join(t.TempDir(), "missing.yaml")}, nil)
	assert.ErrorIs(t, err, os.ErrNotExist)
}
