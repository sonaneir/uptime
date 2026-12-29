package main

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/sonaneir/uptime/internal/auth"
)

func TestPasswordCommand(t *testing.T) {
	// The input is a file here, so it is read without a prompt.
	path := filepath.Join(t.TempDir(), "password")
	require.NoError(t, os.WriteFile(path, []byte("correct horse\n"), 0o600))
	in, err := os.Open(path)
	require.NoError(t, err)
	defer func() { _ = in.Close() }()

	password, err := readPassword(in, nil)
	require.NoError(t, err)

	var out bytes.Buffer
	require.NoError(t, passwordCommand(password, &out))
	assert.NotContains(t, out.String(), "correct horse")

	parts := bytes.Split(out.Bytes(), []byte("'"))
	require.Len(t, parts, 3, "the hash must be in single quotes")
	assert.Equal(t, "UPTIME_ADMIN_PASSWORD_HASH=", string(parts[0]))
	assert.True(t, auth.CheckPassword(string(parts[1]), "correct horse"))

	assert.Error(t, passwordCommand("short", &out))
}
