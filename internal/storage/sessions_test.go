package storage

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSessions(t *testing.T) {
	store := newStore(t)
	ctx := t.Context()
	current, expired := []byte("current"), []byte("expired")

	active := func(hash []byte) bool {
		t.Helper()
		ok, err := store.SessionActive(ctx, hash)
		require.NoError(t, err)
		return ok
	}

	require.NoError(t, store.CreateSession(ctx, expired, time.Now().Add(-time.Second)))
	assert.False(t, active(expired), "expired session")

	require.NoError(t, store.CreateSession(ctx, current, time.Now().Add(time.Hour)))
	assert.True(t, active(current), "new session")

	var count int
	require.NoError(t, store.pool.QueryRow(ctx, `SELECT count(*) FROM sessions`).Scan(&count))
	assert.Equal(t, 1, count, "the expired session must be deleted")

	require.NoError(t, store.DeleteSession(ctx, current))
	assert.False(t, active(current), "deleted session")
	assert.NoError(t, store.DeleteSession(ctx, current))
}
