package storage

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/sonaneir/uptime/internal/monitor"
)

// SyncMonitors makes the database match the given list. Monitors are matched by name.
// A monitor that is not in the list is disabled, so its history stays.
func (s *Store) SyncMonitors(ctx context.Context, monitors []monitor.Monitor) error {
	const upsert = `
		INSERT INTO monitors (name, type, target, check_interval, timeout,
			failure_threshold, recovery_threshold, settings)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
		ON CONFLICT (name) DO UPDATE SET
			type = EXCLUDED.type,
			target = EXCLUDED.target,
			check_interval = EXCLUDED.check_interval,
			timeout = EXCLUDED.timeout,
			failure_threshold = EXCLUDED.failure_threshold,
			recovery_threshold = EXCLUDED.recovery_threshold,
			settings = EXCLUDED.settings,
			enabled = TRUE`

	const disableMissing = `UPDATE monitors SET enabled = FALSE WHERE enabled AND name <> ALL ($1)`

	names := make([]string, 0, len(monitors))

	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		for _, m := range monitors {
			_, err := tx.Exec(ctx, upsert,
				m.Name, m.Type, m.Target, m.Interval, m.Timeout,
				m.FailureThreshold, m.RecoveryThreshold,
				settings{ExpectedStatus: m.ExpectedStatus, CertExpiryDays: m.CertExpiryDays},
			)
			if err != nil {
				return fmt.Errorf("save monitor %q: %w", m.Name, err)
			}

			names = append(names, m.Name)
		}

		if _, err := tx.Exec(ctx, disableMissing, names); err != nil {
			return fmt.Errorf("disable missing monitors: %w", err)
		}

		return nil
	})
	if err != nil {
		return fmt.Errorf("sync monitors: %w", err)
	}

	return nil
}
