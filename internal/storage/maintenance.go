package storage

import (
	"context"
	"errors"
	"fmt"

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

func scanWindow(row pgx.CollectableRow) (monitor.MaintenanceWindow, error) {
	var w monitor.MaintenanceWindow

	if err := row.Scan(&w.ID, &w.MonitorID, &w.StartsAt, &w.EndsAt, &w.Reason); err != nil {
		return monitor.MaintenanceWindow{}, err
	}
	w.StartsAt = w.StartsAt.UTC()
	w.EndsAt = w.EndsAt.UTC()

	return w, nil
}
