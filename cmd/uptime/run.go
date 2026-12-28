package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"sync"
	"time"

	"github.com/sonaneir/uptime/internal/checker"
	"github.com/sonaneir/uptime/internal/config"
	"github.com/sonaneir/uptime/internal/httpserver"
	"github.com/sonaneir/uptime/internal/incident"
	"github.com/sonaneir/uptime/internal/monitor"
	"github.com/sonaneir/uptime/internal/notify"
	"github.com/sonaneir/uptime/internal/scheduler"
	"github.com/sonaneir/uptime/internal/storage"
	"github.com/sonaneir/uptime/internal/worker"
)

const (
	// shutdownTimeout is how long running checks may take after the stop signal.
	shutdownTimeout   = 15 * time.Second
	readHeaderTimeout = 5 * time.Second
)

// run starts all parts of the service and blocks until ctx is cancelled and they have stopped.
// Alerts are off when sender is nil.
func run(ctx context.Context, cfg config.Config, sender notify.Sender) error {
	fileMonitors, err := config.LoadMonitors(cfg.MonitorsFile)
	if err != nil {
		return err
	}

	if err := storage.Migrate(ctx, cfg.DatabaseURL); err != nil {
		return err
	}

	store, err := storage.New(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer store.Close()

	if _, err := store.SyncMonitors(ctx, fileMonitors); err != nil {
		return err
	}

	// Read the monitors back, because only the database knows their IDs.
	monitors, err := store.ListMonitors(ctx)
	if err != nil {
		return err
	}

	processor, err := incident.New(ctx, store, monitors)
	if err != nil {
		return err
	}

	listener, err := (&net.ListenConfig{}).Listen(ctx, "tcp", cfg.HTTPAddr)
	if err != nil {
		return fmt.Errorf("start HTTP server: %w", err)
	}

	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	// The stop signal must not interrupt running checks, so workers and the processor get
	// their own context. It is cancelled only when the shutdown takes too long.
	workCtx, cancelWork := context.WithCancel(context.WithoutCancel(ctx))
	defer cancelWork()

	jobs := make(chan monitor.Monitor)
	results := make(chan monitor.CheckResult)

	// Each part stops when the previous one closes its channel.
	var wg sync.WaitGroup
	wg.Go(func() {
		defer close(jobs)
		scheduler.New(monitors, jobs).Run(ctx)
	})
	wg.Go(func() { worker.New(cfg.Workers, checkers()).Run(workCtx, jobs, results) })
	wg.Go(func() { processor.Run(workCtx, results) })

	if sender == nil {
		slog.Warn("alerts are off: Telegram is not configured")
	} else {
		wg.Go(func() { notify.New(store, sender).Run(ctx) })
	}

	server := &http.Server{Handler: httpserver.NewHandler(store), ReadHeaderTimeout: readHeaderTimeout}
	serverErr := make(chan error, 1)
	go func() { serverErr <- server.Serve(listener) }()

	slog.Info("service started", "monitors", len(monitors), "workers", cfg.Workers, "addr", listener.Addr().String())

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

func checkers() map[monitor.Type]checker.Checker {
	return map[monitor.Type]checker.Checker{
		monitor.TypeHTTP: checker.NewHTTPChecker(),
		monitor.TypeTCP:  checker.NewTCPChecker(),
		monitor.TypeDNS:  checker.NewDNSChecker(),
		monitor.TypeTLS:  checker.NewTLSChecker(),
	}
}
