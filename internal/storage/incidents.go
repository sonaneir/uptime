package storage

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/sonaneir/uptime/internal/monitor"
)

// Incident errors that callers can tell apart with errors.Is.
var (
	ErrIncidentOpen   = errors.New("monitor already has an open incident")
	ErrNoOpenIncident = errors.New("monitor has no open incident")
)

// OpenIncident starts an incident and queues a notification about it.
// Both are saved in one transaction, so an alert is never lost.
func (s *Store) OpenIncident(ctx context.Context, monitorID int64, startedAt time.Time, reason string) error {
	const query = `
		INSERT INTO incidents (monitor_id, started_at, reason)
		VALUES ($1, $2, $3)
		RETURNING id`

	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var id int64
		err := tx.QueryRow(ctx, query, monitorID, startedAt, reason).Scan(&id)

		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == uniqueViolation {
			return ErrIncidentOpen
		}

		if err != nil {
			return err
		}

		return queueNotification(ctx, tx, id, monitor.EventOpened)
	})
	if err != nil {
		return fmt.Errorf("open incident of monitor %d: %w", monitorID, err)
	}

	return nil
}

// ResolveIncident ends the open incident and queues a notification about it.
func (s *Store) ResolveIncident(ctx context.Context, monitorID int64, resolvedAt time.Time) error {
	const query = `
		UPDATE incidents
		SET resolved_at = $2
		WHERE monitor_id = $1 AND resolved_at IS NULL
		RETURNING id`

	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var id int64
		err := tx.QueryRow(ctx, query, monitorID, resolvedAt).Scan(&id)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNoOpenIncident
		}

		if err != nil {
			return err
		}

		return queueNotification(ctx, tx, id, monitor.EventResolved)
	})
	if err != nil {
		return fmt.Errorf("resolve incident of monitor %d: %w", monitorID, err)
	}

	return nil
}

// HasOpenIncident reports whether the monitor is down right now.
func (s *Store) HasOpenIncident(ctx context.Context, monitorID int64) (bool, error) {
	const query = `SELECT EXISTS (SELECT 1 FROM incidents WHERE monitor_id = $1 AND resolved_at IS NULL)`

	var open bool
	if err := s.pool.QueryRow(ctx, query, monitorID).Scan(&open); err != nil {
		return false, fmt.Errorf("find open incident of monitor %d: %w", monitorID, err)
	}

	return open, nil
}
