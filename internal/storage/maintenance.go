package storage

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/sonaneir/uptime/internal/monitor"
)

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
