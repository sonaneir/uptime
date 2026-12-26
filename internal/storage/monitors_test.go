package storage

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/modules/postgres"

	"github.com/sonaneir/uptime/internal/monitor"
)

// newStore starts an empty PostgreSQL in Docker and applies the migrations.
func newStore(t *testing.T) *Store {
	t.Helper()

	container, err := postgres.Run(t.Context(), "postgres:18-alpine", postgres.BasicWaitStrategies())
	testcontainers.CleanupContainer(t, container)
	require.NoError(t, err)

	dsn, err := container.ConnectionString(t.Context(), "sslmode=disable")
	require.NoError(t, err)
	require.NoError(t, Migrate(t.Context(), dsn))

	store, err := New(t.Context(), dsn)
	require.NoError(t, err)
	t.Cleanup(store.Close)

	return store
}

func TestMonitors(t *testing.T) {
	store := newStore(t)
	want := monitor.Monitor{
		Name:              "test",
		Type:              monitor.TypeHTTP,
		Target:            "test",
		Interval:          60 * time.Second,
		Timeout:           10 * time.Second,
		FailureThreshold:  3,
		RecoveryThreshold: 2,
		ExpectedStatus:    204,
	}

	id, err := store.CreateMonitor(t.Context(), want)
	require.NoError(t, err)
	want.ID = id

	got, err := store.ListMonitors(t.Context())
	require.NoError(t, err)
	assert.Equal(t, []monitor.Monitor{want}, got)

	_, err = store.CreateMonitor(t.Context(), want)
	assert.ErrorIs(t, err, ErrDuplicateName)
}
