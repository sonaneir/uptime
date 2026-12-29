package storage

import (
	"context"
	"fmt"
	"time"
)

// CreateSession saves the hash of a new session and deletes the sessions that have expired.
func (s *Store) CreateSession(ctx context.Context, hash []byte, expiresAt time.Time) error {
	if _, err := s.pool.Exec(ctx, `DELETE FROM sessions WHERE expires_at <= now()`); err != nil {
		return fmt.Errorf("delete expired sessions: %w", err)
	}

	if _, err := s.pool.Exec(ctx, `INSERT INTO sessions (hash, expires_at) VALUES ($1, $2)`, hash, expiresAt); err != nil {
		return fmt.Errorf("create session: %w", err)
	}

	return nil
}

// SessionActive reports whether a session with this hash exists and has not expired.
func (s *Store) SessionActive(ctx context.Context, hash []byte) (bool, error) {
	const query = `SELECT EXISTS (SELECT 1 FROM sessions WHERE hash = $1 AND expires_at > now())`

	var active bool
	if err := s.pool.QueryRow(ctx, query, hash).Scan(&active); err != nil {
		return false, fmt.Errorf("find session: %w", err)
	}

	return active, nil
}

// DeleteSession ends a session. An unknown one is not an error: it has already ended.
func (s *Store) DeleteSession(ctx context.Context, hash []byte) error {
	if _, err := s.pool.Exec(ctx, `DELETE FROM sessions WHERE hash = $1`, hash); err != nil {
		return fmt.Errorf("delete session: %w", err)
	}

	return nil
}
