package storage

import (
	"context"
	"database/sql"
	"embed"
	"fmt"
	"io/fs"

	"github.com/jackc/pgx/v5/pgxpool"
	_ "github.com/jackc/pgx/v5/stdlib" // registers the "pgx" driver for goose
	"github.com/pressly/goose/v3"

	"github.com/sonaneir/uptime/internal/monitor"
)

//go:embed migrations/*.sql
var migrations embed.FS

// Store reads and writes data in PostgreSQL.
type Store struct {
	pool     *pgxpool.Pool
	channels []monitor.Channel
}

// New connects to the database. Call Close when the store is no longer needed.
// Alerts about incidents are queued for the given channels.
func New(ctx context.Context, dsn string, channels ...monitor.Channel) (*Store, error) {
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		return nil, fmt.Errorf("create connection pool: %w", err)
	}

	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("connect to database: %w", err)
	}

	return &Store{pool: pool, channels: channels}, nil
}

// Close closes all connections.
func (s *Store) Close() {
	s.pool.Close()
}

// Migrate applies the migrations that the database does not have yet.
func Migrate(ctx context.Context, dsn string) error {
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		return fmt.Errorf("open database: %w", err)
	}
	defer func() { _ = db.Close() }()

	files, err := fs.Sub(migrations, "migrations")
	if err != nil {
		return fmt.Errorf("read migrations: %w", err)
	}

	provider, err := goose.NewProvider(goose.DialectPostgres, db, files)
	if err != nil {
		return fmt.Errorf("load migrations: %w", err)
	}

	if _, err := provider.Up(ctx); err != nil {
		return fmt.Errorf("apply migrations: %w", err)
	}

	return nil
}
