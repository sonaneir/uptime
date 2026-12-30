package storage

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/sonaneir/uptime/internal/monitor"
)

// queueNotifications adds one row per channel. It runs inside the transaction that changes the incident.
func (s *Store) queueNotifications(ctx context.Context, tx pgx.Tx, incidentID int64, event monitor.Event) error {
	const query = `
		INSERT INTO notifications (incident_id, event, channel, next_attempt_at)
		VALUES ($1, $2, $3, now())`

	for _, channel := range s.channels {
		if _, err := tx.Exec(ctx, query, incidentID, event, channel); err != nil {
			return fmt.Errorf("queue notification for %s: %w", channel, err)
		}
	}

	return nil
}

// PendingNotifications returns up to limit notifications that are due for delivery to the channel.
// A message about recovery waits until the message about the failure is sent.
func (s *Store) PendingNotifications(
	ctx context.Context, channel monitor.Channel, limit int,
) ([]monitor.Notification, error) {
	const query = `
		SELECT n.id, n.event, m.name, m.target, i.reason, i.started_at, i.resolved_at, n.attempts
		FROM notifications n
		JOIN incidents i ON i.id = n.incident_id
		JOIN monitors m ON m.id = i.monitor_id
		WHERE n.channel = $1
			AND n.sent_at IS NULL
			AND n.next_attempt_at <= now()
			AND NOT EXISTS (
				SELECT 1 FROM notifications earlier
				WHERE earlier.incident_id = n.incident_id
					AND earlier.channel = n.channel
					AND earlier.id < n.id
					AND earlier.sent_at IS NULL
			)
		ORDER BY n.id
		LIMIT $2`

	rows, err := s.pool.Query(ctx, query, channel, limit)
	if err != nil {
		return nil, fmt.Errorf("pending notifications: %w", err)
	}

	notifications, err := pgx.CollectRows(rows, scanNotification)
	if err != nil {
		return nil, fmt.Errorf("pending notifications: %w", err)
	}

	return notifications, nil
}

// CountPendingNotifications returns how many notifications wait for delivery to every channel in use.
func (s *Store) CountPendingNotifications(ctx context.Context) (map[monitor.Channel]int, error) {
	const query = `SELECT count(*) FROM notifications WHERE channel = $1 AND sent_at IS NULL`

	counts := make(map[monitor.Channel]int, len(s.channels))
	for _, channel := range s.channels {
		var n int
		if err := s.pool.QueryRow(ctx, query, channel).Scan(&n); err != nil {
			return nil, fmt.Errorf("count pending notifications: %w", err)
		}
		counts[channel] = n
	}

	return counts, nil
}

// MarkNotificationSent removes a delivered notification from the queue.
func (s *Store) MarkNotificationSent(ctx context.Context, id int64) error {
	const query = `UPDATE notifications SET sent_at = now() WHERE id = $1`

	if _, err := s.pool.Exec(ctx, query, id); err != nil {
		return fmt.Errorf("mark notification %d as sent: %w", id, err)
	}

	return nil
}

// RetryNotification counts a failed delivery and postpones the next attempt.
func (s *Store) RetryNotification(ctx context.Context, id int64, delay time.Duration) error {
	const query = `
		UPDATE notifications
		SET attempts = attempts + 1, next_attempt_at = now() + $2::interval
		WHERE id = $1`

	if _, err := s.pool.Exec(ctx, query, id, delay); err != nil {
		return fmt.Errorf("postpone notification %d: %w", id, err)
	}

	return nil
}

func scanNotification(row pgx.CollectableRow) (monitor.Notification, error) {
	var n monitor.Notification

	if err := row.Scan(&n.ID, &n.Event, &n.MonitorName, &n.Target, &n.Reason, &n.StartedAt, &n.ResolvedAt, &n.Attempts); err != nil {
		return monitor.Notification{}, err
	}

	n.StartedAt = n.StartedAt.UTC()
	if n.ResolvedAt != nil {
		resolvedAt := n.ResolvedAt.UTC()
		n.ResolvedAt = &resolvedAt
	}

	return n, nil
}
