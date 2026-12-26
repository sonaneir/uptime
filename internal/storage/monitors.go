package storage

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/sonaneir/uptime/internal/monitor"
)

// ErrDuplicateName means that a monitor with this name already exists.
var ErrDuplicateName = errors.New("monitor name already exists")

// uniqueViolation is the PostgreSQL error code for a broken UNIQUE constraint.
const uniqueViolation = "23505"

// settings holds the options that only some monitor types have.
type settings struct {
	ExpectedStatus int `json:"expected_status,omitempty"`
	CertExpiryDays int `json:"cert_expiry_days,omitempty"`
}

// CreateMonitor saves a new monitor and returns its ID.
func (s *Store) CreateMonitor(ctx context.Context, m monitor.Monitor) (int64, error) {
	const query = `
	  INSERT INTO monitors (name, type, target, check_interval, timeout,
	    failure_threshold, recovery_threshold, settings)
	  VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
	  RETURNING id`

	var id int64
	err := s.pool.QueryRow(ctx, query,
		m.Name, m.Type, m.Target, m.Interval, m.Timeout,
		m.FailureThreshold, m.RecoveryThreshold,
		settings{ExpectedStatus: m.ExpectedStatus, CertExpiryDays: m.CertExpiryDays},
	).Scan(&id)

	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == uniqueViolation {
		return 0, fmt.Errorf("monitor %q: %w", m.Name, ErrDuplicateName)
	}

	if err != nil {
		return 0, fmt.Errorf("create monitor %q: %w", m.Name, err)
	}

	return id, nil
}

// ListMonitors returns enabled monitors in the order they were created.
func (s *Store) ListMonitors(ctx context.Context) ([]monitor.Monitor, error) {
	const query = `SELECT id, name, type, target, check_interval, timeout,
	    failure_threshold, recovery_threshold, settings FROM monitors WHERE enabled ORDER BY id`

	rows, err := s.pool.Query(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("list monitors: %w", err)
	}

	monitors, err := pgx.CollectRows(rows, scanMonitor)
	if err != nil {
		return nil, fmt.Errorf("list monitors: %w", err)
	}

	return monitors, nil
}

func scanMonitor(row pgx.CollectableRow) (monitor.Monitor, error) {
	var m monitor.Monitor
	var opts settings

	if err := row.Scan(&m.ID, &m.Name, &m.Type, &m.Target, &m.Interval, &m.Timeout,
		&m.FailureThreshold, &m.RecoveryThreshold, &opts); err != nil {
		return monitor.Monitor{}, err
	}
	m.ExpectedStatus = opts.ExpectedStatus
	m.CertExpiryDays = opts.CertExpiryDays

	return m, nil
}
