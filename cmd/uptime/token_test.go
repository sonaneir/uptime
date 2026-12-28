package main

import (
	"bytes"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/sonaneir/uptime/internal/auth"
	"github.com/sonaneir/uptime/internal/config"
	"github.com/sonaneir/uptime/internal/storage"
)

func TestTokenCommand(t *testing.T) {
	cfg := newConfig(t, "http://example.com", "1m", "10s")
	var out bytes.Buffer

	// An empty database is enough: the command applies the migrations itself.
	require.NoError(t, tokenCommand(t.Context(), cfg, []string{"create", "laptop"}, &out))
	token, _, _ := strings.Cut(out.String(), "\n")

	store, err := storage.New(t.Context(), cfg.DatabaseURL)
	require.NoError(t, err)
	defer store.Close()

	active, err := store.TokenActive(t.Context(), auth.HashToken(token))
	require.NoError(t, err)
	assert.True(t, active, "the printed token must work")

	require.NoError(t, tokenCommand(t.Context(), cfg, []string{"revoke", "laptop"}, &out))
	active, err = store.TokenActive(t.Context(), auth.HashToken(token))
	require.NoError(t, err)
	assert.False(t, active, "the revoked token must not work")
}

func TestTokenCommandUsage(t *testing.T) {
	for _, args := range [][]string{nil, {"create"}, {"create", ""}, {"create", "a", "b"}} {
		assert.ErrorIs(t, tokenCommand(t.Context(), config.Config{}, args, nil), errTokenUsage, "args %q", args)
	}
}
