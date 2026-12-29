package storage

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/sonaneir/uptime/internal/monitor"
)

// selectStates returns the state of every enabled monitor at the time $1.
const selectStates = `
	SELECT m.id, m.name,
		CASE
			WHEN w.ends_at IS NOT NULL THEN 'maintenance'
			WHEN i.started_at IS NOT NULL THEN 'down'
			WHEN EXISTS (SELECT 1 FROM checks c WHERE c.monitor_id = m.id) THEN 'up'
			ELSE 'unknown'
		END AS state,
		i.started_at, w.ends_at
	FROM monitors m
	LEFT JOIN incidents i ON i.monitor_id = m.id AND i.resolved_at IS NULL
	LEFT JOIN LATERAL (
		SELECT max(ends_at) AS ends_at
		FROM maintenance_windows
		WHERE (monitor_id = m.id OR monitor_id IS NULL) AND starts_at <= $1 AND ends_at > $1
	) w ON TRUE
	WHERE m.enabled
	ORDER BY m.id`

// Statuses returns the state of every enabled monitor at the time now and its last days, today included.
func (s *Store) Statuses(ctx context.Context, now time.Time, days int) ([]monitor.Status, error) {
	rows, err := s.pool.Query(ctx, selectStates, now)
	if err != nil {
		return nil, fmt.Errorf("monitor states: %w", err)
	}

	today := now.UTC().Truncate(24 * time.Hour)
	first := today.AddDate(0, 0, 1-days)

	statuses := []monitor.Status{}
	index := make(map[int64]int)

	var id int64
	var name string
	var state monitor.State
	var since, until *time.Time
	_, err = pgx.ForEachRow(rows, []any{&id, &name, &state, &since, &until}, func() error {
		status := monitor.Status{ID: id, Name: name, State: state, Days: make([]monitor.Day, days)}
		switch {
		case state == monitor.StateDown && since != nil:
			status.Since = since.UTC()
		case state == monitor.StateMaintenance && until != nil:
			status.Until = until.UTC()
		}

		for i := range status.Days {
			status.Days[i].Date = first.AddDate(0, 0, i)
		}

		index[id] = len(statuses)
		statuses = append(statuses, status)

		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("monitor states: %w", err)
	}

	if err := s.countChecks(ctx, first, now, func(monitorID int64, day monitor.Day) {
		// A monitor could be created or disabled between the two queries.
		if i, ok := index[monitorID]; ok {
			statuses[i].Days[int(day.Date.Sub(first)/(24*time.Hour))] = day
		}
	}); err != nil {
		return nil, err
	}

	return statuses, nil
}

// MonitorStates returns the current state of every enabled monitor by its ID. Unlike Statuses it does not count checks.
func (s *Store) MonitorStates(ctx context.Context, now time.Time) (map[int64]monitor.State, error) {
	rows, err := s.pool.Query(ctx, `SELECT id, state FROM (`+selectStates+`) s`, now)
	if err != nil {
		return nil, fmt.Errorf("monitor states: %w", err)
	}

	states := make(map[int64]monitor.State)

	var id int64
	var state monitor.State
	if _, err := pgx.ForEachRow(rows, []any{&id, &state}, func() error {
		states[id] = state
		return nil
	}); err != nil {
		return nil, fmt.Errorf("monitor states: %w", err)
	}

	return states, nil
}

// countChecks calls add for every monitor and UTC day that has checks outside maintenance.
func (s *Store) countChecks(ctx context.Context, from, to time.Time, add func(int64, monitor.Day)) error {
	const query = `
		SELECT c.monitor_id, date_trunc('day', c.checked_at, 'UTC'), count(*), count(*) FILTER (WHERE c.success)
		FROM checks c
		WHERE c.checked_at >= $1 AND c.checked_at <= $2
			AND NOT EXISTS (
				SELECT 1 FROM maintenance_windows w
				WHERE (w.monitor_id = c.monitor_id OR w.monitor_id IS NULL)
					AND w.starts_at <= c.checked_at AND w.ends_at > c.checked_at
			)
		GROUP BY 1, 2`

	rows, err := s.pool.Query(ctx, query, from, to)
	if err != nil {
		return fmt.Errorf("count checks: %w", err)
	}

	var id int64
	var day monitor.Day
	if _, err := pgx.ForEachRow(rows, []any{&id, &day.Date, &day.Checks, &day.Successful}, func() error {
		day.Date = day.Date.UTC()
		add(id, day)

		return nil
	}); err != nil {
		return fmt.Errorf("count checks: %w", err)
	}

	return nil
}
