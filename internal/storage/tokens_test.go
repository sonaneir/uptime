package storage

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestTokens(t *testing.T) {
	store := newStore(t)
	ctx := t.Context()
	oldHash, newHash := []byte("old hash"), []byte("new hash")

	active := func(hash []byte) bool {
		t.Helper()
		ok, err := store.TokenActive(ctx, hash)
		require.NoError(t, err)
		return ok
	}

	assert.False(t, active(oldHash), "unknown token")

	require.NoError(t, store.CreateToken(ctx, "laptop", oldHash))
	assert.True(t, active(oldHash), "new token")
	assert.ErrorIs(t, store.CreateToken(ctx, "laptop", newHash), ErrTokenExists)

	require.NoError(t, store.RevokeToken(ctx, "laptop"))
	assert.False(t, active(oldHash), "revoked token")
	assert.ErrorIs(t, store.RevokeToken(ctx, "laptop"), ErrTokenNotFound)

	require.NoError(t, store.CreateToken(ctx, "laptop", newHash), "the name is free again")
	assert.True(t, active(newHash))
	assert.False(t, active(oldHash))
}
