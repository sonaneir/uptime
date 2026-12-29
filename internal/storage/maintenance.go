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

// ErrWindowNotFound means that there is no window with this ID.
var ErrWindowNotFound = errors.New("maintenance window not found")

// foreignKeyViolation is the PostgreSQL error code for a reference to a missing row.
const foreignKeyViolation = "23503"

// CreateMaintenanceWindow saves a new window and returns its ID.
func (s *Store) CreateMaintenanceWindow(ctx context.Context, w monitor.MaintenanceWindow) (int64, error) {
	const query = `
		INSERT INTO maintenance_windows (monitor_id, starts_at, ends_at, reason)
		VALUES ($1, $2, $3, $4)
		RETURNING id`

	var id int64
	err := s.pool.QueryRow(ctx, query, w.MonitorID, w.StartsAt, w.EndsAt, w.Reason).Scan(&id)

	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == foreignKeyViolation {
		return 0, fmt.Errorf("create maintenance window: %w", ErrMonitorNotFound)
	}

	if err != nil {
		return 0, fmt.Errorf("create maintenance window: %w", err)
	}

	return id, nil
}

// DeleteMaintenanceWindow deletes the window with this ID.
func (s *Store) DeleteMaintenanceWindow(ctx context.Context, id int64) error {
	const query = `DELETE FROM maintenance_windows WHERE id = $1`

	tag, err := s.pool.Exec(ctx, query, id)
	if err != nil {
		return fmt.Errorf("delete maintenance window: %w", err)
	}

	if tag.RowsAffected() == 0 {
		return fmt.Errorf("delete maintenance window: %w", ErrWindowNotFound)
	}

	return nil
}

// EndMaintenanceWindow ends a window that is open at the time now. Unlike a deleted one, it still counts for the past.
func (s *Store) EndMaintenanceWindow(ctx context.Context, id int64, now time.Time) error {
	const query = `UPDATE maintenance_windows SET ends_at = $2 WHERE id = $1 AND starts_at < $2 AND ends_at > $2`

	tag, err := s.pool.Exec(ctx, query, id, now)
	if err != nil {
		return fmt.Errorf("end maintenance window: %w", err)
	}

	if tag.RowsAffected() == 0 {
		return fmt.Errorf("end maintenance window: %w", ErrWindowNotFound)
	}

	return nil
}

// ListMaintenanceWindows returns all windows, the ones that start last come first.
func (s *Store) ListMaintenanceWindows(ctx context.Context) ([]monitor.MaintenanceWindow, error) {
	const query = `
		SELECT id, monitor_id, starts_at, ends_at, reason
		FROM maintenance_windows
		ORDER BY starts_at DESC, id DESC`

	rows, err := s.pool.Query(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("list maintenance windows: %w", err)
	}

	windows, err := pgx.CollectRows(rows, scanWindow)
	if err != nil {
		return nil, fmt.Errorf("list maintenance windows: %w", err)
	}

	return windows, nil
}

// MaintenanceEnd returns the latest end of the windows that the monitor had between from and to.
// It is after to when a window is still open at that time, and zero when there were no windows.
func (s *Store) MaintenanceEnd(ctx context.Context, monitorID int64, from, to time.Time) (time.Time, error) {
	const query = `
		SELECT max(ends_at)
		FROM maintenance_windows
		WHERE (monitor_id = $1 OR monitor_id IS NULL) AND starts_at <= $3 AND ends_at > $2`

	var end *time.Time
	if err := s.pool.QueryRow(ctx, query, monitorID, from, to).Scan(&end); err != nil {
		return time.Time{}, fmt.Errorf("find maintenance window of monitor %d: %w", monitorID, err)
	}

	if end == nil {
		return time.Time{}, nil
	}

	return end.UTC(), nil
}

func scanWindow(row pgx.CollectableRow) (monitor.MaintenanceWindow, error) {
	var w monitor.MaintenanceWindow

	if err := row.Scan(&w.ID, &w.MonitorID, &w.StartsAt, &w.EndsAt, &w.Reason); err != nil {
		return monitor.MaintenanceWindow{}, err
	}
	w.StartsAt = w.StartsAt.UTC()
	w.EndsAt = w.EndsAt.UTC()

	return w, nil
}
