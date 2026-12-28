package storage

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5/pgconn"
)

// Token errors that callers can tell apart with errors.Is.
var (
	ErrTokenExists   = errors.New("an active token with this name already exists")
	ErrTokenNotFound = errors.New("no active token with this name")
)

// CreateToken saves the hash of a new API token.
func (s *Store) CreateToken(ctx context.Context, name string, hash []byte) error {
	const query = `INSERT INTO api_tokens (name, hash) VALUES ($1, $2)`

	_, err := s.pool.Exec(ctx, query, name, hash)

	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == uniqueViolation {
		return fmt.Errorf("create token %q: %w", name, ErrTokenExists)
	}

	if err != nil {
		return fmt.Errorf("create token %q: %w", name, err)
	}

	return nil
}

// TokenActive reports whether a token with this hash exists and is not revoked.
func (s *Store) TokenActive(ctx context.Context, hash []byte) (bool, error) {
	const query = `SELECT EXISTS (SELECT 1 FROM api_tokens WHERE hash = $1 AND revoked_at IS NULL)`

	var active bool
	if err := s.pool.QueryRow(ctx, query, hash).Scan(&active); err != nil {
		return false, fmt.Errorf("find token: %w", err)
	}

	return active, nil
}

// RevokeToken turns off the active token with this name.
func (s *Store) RevokeToken(ctx context.Context, name string) error {
	const query = `UPDATE api_tokens SET revoked_at = now() WHERE name = $1 AND revoked_at IS NULL`

	tag, err := s.pool.Exec(ctx, query, name)
	if err != nil {
		return fmt.Errorf("revoke token %q: %w", name, err)
	}

	if tag.RowsAffected() == 0 {
		return fmt.Errorf("revoke token %q: %w", name, ErrTokenNotFound)
	}

	return nil
}
