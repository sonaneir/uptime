package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"net"
	"net/http"
	"slices"
	"sync"
	"time"

	"github.com/sonaneir/uptime/internal/auth"
	"github.com/sonaneir/uptime/internal/checker"
	"github.com/sonaneir/uptime/internal/config"
	"github.com/sonaneir/uptime/internal/httpserver"
	"github.com/sonaneir/uptime/internal/incident"
	"github.com/sonaneir/uptime/internal/metrics"
	"github.com/sonaneir/uptime/internal/monitor"
	"github.com/sonaneir/uptime/internal/notify"
	"github.com/sonaneir/uptime/internal/scheduler"
	"github.com/sonaneir/uptime/internal/storage"
	"github.com/sonaneir/uptime/internal/tracing"
	"github.com/sonaneir/uptime/internal/worker"
)

const (
	// shutdownTimeout is how long running checks may take after the stop signal.
	shutdownTimeout   = 15 * time.Second
	readHeaderTimeout = 5 * time.Second
	// tracesTimeout fits into the time that Docker Compose gives the service after shutdownTimeout.
	tracesTimeout = 3 * time.Second
)

// run starts all parts of the service and blocks until ctx is cancelled and they have stopped.
// Every channel in senders gets all alerts. Alerts are off when there are none.
func run(ctx context.Context, cfg config.Config, senders map[monitor.Channel]notify.Sender) error {
	if err := storage.Migrate(ctx, cfg.DatabaseURL); err != nil {
		return err
	}

	channels := slices.Sorted(maps.Keys(senders))

	store, err := storage.New(ctx, cfg.DatabaseURL, channels...)
	if err != nil {
		return err
	}
	defer store.Close()

	monitors, err := store.ListMonitors(ctx)
	if err != nil {
		return err
	}

	stats := metrics.New(cfg.Workers)
	stats.WatchQueue(store.CountPendingNotifications)

	incidents, all := stats.Store(store), checkers(stats)

	var traces *tracing.Tracing
	if cfg.TracesURL != "" {
		traces, err = tracing.New(ctx, cfg.TracesURL, cfg.TracesShare)
		if err != nil {
			return err
		}
		defer stopTracing(ctx, traces)

		incidents = traces.Store(incidents)
		for kind, c := range all {
			all[kind] = traces.Checker(c)
		}
	}

	processor, err := incident.New(ctx, incidents, monitors)
	if err != nil {
		return err
	}
	if traces != nil {
		processor.Trace = traces.Result
	}

	listener, err := (&net.ListenConfig{}).Listen(ctx, "tcp", cfg.HTTPAddr)
	if err != nil {
		return fmt.Errorf("start HTTP server: %w", err)
	}

	if cfg.MetricsAddr != "" {
		stop, err := serveMetrics(ctx, cfg.MetricsAddr, stats.Handler())
		if err != nil {
			return errors.Join(err, listener.Close())
		}
		defer stop()
	}

	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	// The stop signal must not interrupt running checks, so workers and the processor get
	// their own context. It is cancelled only when the shutdown takes too long.
	workCtx, cancelWork := context.WithCancel(context.WithoutCancel(ctx))
	defer cancelWork()

	jobs := make(chan monitor.Monitor)
	results := make(chan monitor.CheckResult)

	sched := scheduler.New(monitors, jobs)
	sched.OnStart = stats.ScheduleDelay
	reload := &reloader{store: store, processor: processor, scheduler: sched, changed: make(chan struct{}, 1)}

	// Each part stops when the previous one closes its channel.
	var wg sync.WaitGroup
	wg.Go(func() {
		defer close(jobs)
		sched.Run(ctx)
	})
	wg.Go(func() { worker.New(cfg.Workers, all).Run(workCtx, jobs, results) })
	wg.Go(func() { processor.Run(workCtx, results) })
	wg.Go(func() { reload.run(ctx) })

	if len(senders) == 0 {
		slog.Warn("alerts are off: no channel is configured")
	}
	// Channels work side by side, so a broken one does not delay the others.
	for channel, sender := range senders {
		wg.Go(func() { notify.New(store, channel, stats.Sender(channel, sender)).Run(ctx) })
	}

	handler := httpserver.NewHandler(store, adminAccess(cfg), reload.notify)
	server := &http.Server{Handler: handler, ReadHeaderTimeout: readHeaderTimeout}
	serverErr := make(chan error, 1)
	go func() { serverErr <- server.Serve(listener) }()

	slog.Info("service started", "monitors", len(monitors), "workers", cfg.Workers, "channels", channels, "addr", listener.Addr().String())

	select {
	case <-ctx.Done():
	case err = <-serverErr:
		err = fmt.Errorf("HTTP server: %w", err)
		cancel()
	}

	slog.Info("service is stopping")

	timer := time.AfterFunc(shutdownTimeout, cancelWork)
	defer timer.Stop()

	// workCtx limits the wait for open HTTP requests too.
	err = errors.Join(err, server.Shutdown(workCtx))
	wg.Wait()

	slog.Info("service stopped")

	return err
}

// stopTracing sends the last traces. Losing them is not a failure of the service.
func stopTracing(ctx context.Context, traces *tracing.Tracing) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), tracesTimeout)
	defer cancel()

	if err := traces.Shutdown(ctx); err != nil {
		slog.WarnContext(ctx, "send the last traces", "error", err)
	}
}

// serveMetrics starts the private server. The monitoring goes on even if it fails later.
func serveMetrics(ctx context.Context, addr string, handler http.Handler) (stop func(), err error) {
	listener, err := (&net.ListenConfig{}).Listen(ctx, "tcp", addr)
	if err != nil {
		return nil, fmt.Errorf("start metrics server: %w", err)
	}

	server := &http.Server{Handler: handler, ReadHeaderTimeout: readHeaderTimeout}
	go func() {
		if err := server.Serve(listener); !errors.Is(err, http.ErrServerClosed) {
			slog.ErrorContext(ctx, "metrics server", "error", err)
		}
	}()

	// A profile that is being taken is not worth waiting for.
	return func() { _ = server.Close() }, nil
}

// adminAccess returns the ways to sign in that have settings.
func adminAccess(cfg config.Config) httpserver.Admin {
	admin := httpserver.Admin{PasswordHash: cfg.AdminPasswordHash}
	if cfg.GitHubClientID != "" {
		admin.GitHub = auth.NewGitHub(cfg.GitHubClientID, cfg.GitHubClientSecret)
		admin.GitHubUserID = cfg.GitHubUserID
	}

	return admin
}

func checkers(stats *metrics.Metrics) map[monitor.Type]checker.Checker {
	all := map[monitor.Type]checker.Checker{
		monitor.TypeHTTP: checker.NewHTTPChecker(),
		monitor.TypeTCP:  checker.NewTCPChecker(),
		monitor.TypeDNS:  checker.NewDNSChecker(),
		monitor.TypeTLS:  checker.NewTLSChecker(),
	}
	for kind, c := range all {
		all[kind] = stats.Checker(kind, c)
	}

	return all
}
