package storage

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/sonaneir/uptime/internal/monitor"
)

// Changes lists the names of the monitors that a sync has changed.
type Changes struct {
	Created, Updated, Disabled []string
}

// SyncMonitors makes the database match the given list. Monitors are matched by name.
// A monitor that is not in the list is disabled, so its history stays.
func (s *Store) SyncMonitors(ctx context.Context, monitors []monitor.Monitor) (Changes, error) {
	var changes Changes

	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		// Other writers wait until the end of the transaction, readers do not.
		if _, err := tx.Exec(ctx, `LOCK TABLE monitors IN SHARE ROW EXCLUSIVE MODE`); err != nil {
			return fmt.Errorf("lock monitors: %w", err)
		}

		saved, err := listMonitors(ctx, tx, selectMonitors+` ORDER BY name`)
		if err != nil {
			return err
		}

		missing := make(map[string]monitor.Monitor, len(saved))
		for _, m := range saved {
			missing[m.Name] = m
		}

		for _, m := range monitors {
			old, exists := missing[m.Name]
			delete(missing, m.Name)
			m.ID = old.ID

			switch {
			case !exists:
				if _, err := insertMonitor(ctx, tx, m); err != nil {
					return err
				}
				changes.Created = append(changes.Created, m.Name)
			case m != old:
				if err := updateMonitor(ctx, tx, m); err != nil {
					return err
				}
				changes.Updated = append(changes.Updated, m.Name)
			}
		}

		for _, m := range saved {
			if _, ok := missing[m.Name]; !ok || !m.Enabled {
				continue
			}

			m.Enabled = false
			if err := updateMonitor(ctx, tx, m); err != nil {
				return err
			}
			changes.Disabled = append(changes.Disabled, m.Name)
		}

		return nil
	})
	if err != nil {
		return Changes{}, fmt.Errorf("sync monitors: %w", err)
	}

	return changes, nil
}
