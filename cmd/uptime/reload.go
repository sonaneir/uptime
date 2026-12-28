package main

import (
	"context"
	"log/slog"
	"time"

	"github.com/sonaneir/uptime/internal/incident"
	"github.com/sonaneir/uptime/internal/scheduler"
	"github.com/sonaneir/uptime/internal/storage"
)

// reloadRetryDelay is the pause after a failed reload.
const reloadRetryDelay = 5 * time.Second

// reloader brings the monitors from the database to the running parts of the service.
type reloader struct {
	store     *storage.Store
	processor *incident.Processor
	scheduler *scheduler.Scheduler
	changed   chan struct{} // holds one signal, because one reload picks up all changes
}

// notify asks for a reload and does not wait for it.
func (r *reloader) notify() {
	select {
	case r.changed <- struct{}{}:
	default: // a reload is already waiting
	}
}

// run reloads the monitors after every signal until ctx is cancelled.
func (r *reloader) run(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case <-r.changed:
		}

		err := r.reload(ctx)
		if err == nil || ctx.Err() != nil {
			continue
		}
		slog.ErrorContext(ctx, "reload monitors", "error", err)

		select {
		case <-ctx.Done():
		case <-time.After(reloadRetryDelay):
			r.notify()
		}
	}
}

func (r *reloader) reload(ctx context.Context) error {
	monitors, err := r.store.ListMonitors(ctx)
	if err != nil {
		return err
	}

	// The processor goes first: it ignores results of monitors that it does not know.
	if err := r.processor.Update(ctx, monitors); err != nil {
		return err
	}

	if err := r.scheduler.Update(ctx, monitors); err != nil {
		return err
	}
	slog.InfoContext(ctx, "monitors reloaded", "monitors", len(monitors))

	return nil
}
