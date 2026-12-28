package storage

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/sonaneir/uptime/internal/monitor"
)

// Monitor errors that callers can tell apart with errors.Is.
var (
	ErrDuplicateName   = errors.New("monitor name already exists")
	ErrMonitorNotFound = errors.New("monitor not found")
)

// uniqueViolation is the PostgreSQL error code for a broken UNIQUE constraint.
const uniqueViolation = "23505"

const selectMonitors = `SELECT id, name, type, target, check_interval, timeout,
	failure_threshold, recovery_threshold, settings, enabled FROM monitors`

// settings holds the options that only some monitor types have.
type settings struct {
	ExpectedStatus int `json:"expected_status,omitempty"`
	CertExpiryDays int `json:"cert_expiry_days,omitempty"`
}

// querier is the part of a connection pool and of a transaction that the queries below need.
type querier interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// CreateMonitor saves a new monitor and returns its ID.
func (s *Store) CreateMonitor(ctx context.Context, m monitor.Monitor) (int64, error) {
	return insertMonitor(ctx, s.pool, m)
}

// UpdateMonitor replaces all settings of the monitor with this ID.
func (s *Store) UpdateMonitor(ctx context.Context, m monitor.Monitor) error {
	return updateMonitor(ctx, s.pool, m)
}

// ListMonitors returns enabled monitors in the order they were created.
func (s *Store) ListMonitors(ctx context.Context) ([]monitor.Monitor, error) {
	return listMonitors(ctx, s.pool, selectMonitors+` WHERE enabled ORDER BY id`)
}

// ListAllMonitors returns all monitors, including disabled ones, ordered by name.
func (s *Store) ListAllMonitors(ctx context.Context) ([]monitor.Monitor, error) {
	return listMonitors(ctx, s.pool, selectMonitors+` ORDER BY name`)
}

// GetMonitor returns the monitor with this ID.
func (s *Store) GetMonitor(ctx context.Context, id int64) (monitor.Monitor, error) {
	rows, err := s.pool.Query(ctx, selectMonitors+` WHERE id = $1`, id)
	if err != nil {
		return monitor.Monitor{}, fmt.Errorf("get monitor %d: %w", id, err)
	}

	m, err := pgx.CollectExactlyOneRow(rows, scanMonitor)
	if errors.Is(err, pgx.ErrNoRows) {
		return monitor.Monitor{}, fmt.Errorf("get monitor %d: %w", id, ErrMonitorNotFound)
	}

	if err != nil {
		return monitor.Monitor{}, fmt.Errorf("get monitor %d: %w", id, err)
	}

	return m, nil
}

// DeleteMonitor deletes the monitor by the ID.
func (s *Store) DeleteMonitor(ctx context.Context, id int64) error {
	const query = `DELETE FROM monitors WHERE id = $1`

	tag, err := s.pool.Exec(ctx, query, id)
	if err != nil {
		return fmt.Errorf("delete monitor %d: %w", id, err)
	}

	if tag.RowsAffected() == 0 {
		return fmt.Errorf("delete monitor %d: %w", id, ErrMonitorNotFound)
	}

	return nil
}

func insertMonitor(ctx context.Context, q querier, m monitor.Monitor) (int64, error) {
	const query = `
		INSERT INTO monitors (name, type, target, check_interval, timeout,
			failure_threshold, recovery_threshold, settings, enabled)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
		RETURNING id`

	var id int64
	if err := q.QueryRow(ctx, query, monitorArgs(m)...).Scan(&id); err != nil {
		return 0, fmt.Errorf("create monitor %q: %w", m.Name, nameError(err))
	}

	return id, nil
}

func updateMonitor(ctx context.Context, q querier, m monitor.Monitor) error {
	const query = `
		UPDATE monitors SET name = $1, type = $2, target = $3, check_interval = $4, timeout = $5,
			failure_threshold = $6, recovery_threshold = $7, settings = $8, enabled = $9
		WHERE id = $10`

	tag, err := q.Exec(ctx, query, append(monitorArgs(m), m.ID)...)
	if err != nil {
		return fmt.Errorf("update monitor %d: %w", m.ID, nameError(err))
	}

	if tag.RowsAffected() == 0 {
		return fmt.Errorf("update monitor %d: %w", m.ID, ErrMonitorNotFound)
	}

	return nil
}

func listMonitors(ctx context.Context, q querier, query string) ([]monitor.Monitor, error) {
	rows, err := q.Query(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("list monitors: %w", err)
	}

	monitors, err := pgx.CollectRows(rows, scanMonitor)
	if err != nil {
		return nil, fmt.Errorf("list monitors: %w", err)
	}

	return monitors, nil
}

// monitorArgs returns the values for $1 to $9 in the queries above.
func monitorArgs(m monitor.Monitor) []any {
	return []any{
		m.Name, m.Type, m.Target, m.Interval, m.Timeout, m.FailureThreshold, m.RecoveryThreshold,
		settings{ExpectedStatus: m.ExpectedStatus, CertExpiryDays: m.CertExpiryDays}, m.Enabled,
	}
}

// nameError replaces the database error about a repeated name with ErrDuplicateName.
func nameError(err error) error {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == uniqueViolation {
		return ErrDuplicateName
	}

	return err
}

func scanMonitor(row pgx.CollectableRow) (monitor.Monitor, error) {
	var m monitor.Monitor
	var opts settings

	if err := row.Scan(&m.ID, &m.Name, &m.Type, &m.Target, &m.Interval, &m.Timeout,
		&m.FailureThreshold, &m.RecoveryThreshold, &opts, &m.Enabled); err != nil {
		return monitor.Monitor{}, err
	}
	m.ExpectedStatus = opts.ExpectedStatus
	m.CertExpiryDays = opts.CertExpiryDays

	return m, nil
}
