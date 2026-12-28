package storage

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/sonaneir/uptime/internal/monitor"
)

// SaveCheck stores the result of one check.
func (s *Store) SaveCheck(ctx context.Context, r monitor.CheckResult) error {
	const query = `
		INSERT INTO checks (monitor_id, checked_at, duration, success, reason)
		VALUES ($1, $2, $3, $4, $5)`

	_, err := s.pool.Exec(ctx, query, r.MonitorID, r.CheckedAt, r.Duration, r.Success, r.Reason)
	if err != nil {
		return fmt.Errorf("save check of monitor %d: %w", r.MonitorID, err)
	}

	return nil
}

// RecentChecks returns up to limit latest checks of a monitor, newest first.
func (s *Store) RecentChecks(ctx context.Context, monitorID int64, limit int) ([]monitor.CheckResult, error) {
	const query = `
		SELECT monitor_id, checked_at, duration, success, reason
		FROM checks
		WHERE monitor_id = $1
		ORDER BY checked_at DESC
		LIMIT $2`

	rows, err := s.pool.Query(ctx, query, monitorID, limit)
	if err != nil {
		return nil, fmt.Errorf("recent checks of monitor %d: %w", monitorID, err)
	}

	checks, err := pgx.CollectRows(rows, scanCheck)
	if err != nil {
		return nil, fmt.Errorf("recent checks of monitor %d: %w", monitorID, err)
	}

	return checks, nil
}

// ListChecks returns one page of the checks of a monitor, newest first.
func (s *Store) ListChecks(ctx context.Context, monitorID int64, page Page) ([]monitor.Check, error) {
	const query = `
		SELECT id, monitor_id, checked_at, duration, success, reason
		FROM checks
		WHERE monitor_id = $1 AND id < $2
		ORDER BY id DESC
		LIMIT $3`

	rows, err := s.pool.Query(ctx, query, monitorID, page.before(), page.Limit)
	if err != nil {
		return nil, fmt.Errorf("list checks of monitor %d: %w", monitorID, err)
	}

	checks, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (monitor.Check, error) {
		var c monitor.Check
		err := row.Scan(&c.ID, &c.MonitorID, &c.CheckedAt, &c.Duration, &c.Success, &c.Reason)
		c.CheckedAt = c.CheckedAt.UTC()

		return c, err
	})
	if err != nil {
		return nil, fmt.Errorf("list checks of monitor %d: %w", monitorID, err)
	}

	return checks, nil
}

func scanCheck(row pgx.CollectableRow) (monitor.CheckResult, error) {
	var r monitor.CheckResult

	if err := row.Scan(&r.MonitorID, &r.CheckedAt, &r.Duration, &r.Success, &r.Reason); err != nil {
		return monitor.CheckResult{}, err
	}
	r.CheckedAt = r.CheckedAt.UTC()

	return r, nil
}
