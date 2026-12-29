package auth

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestPassword(t *testing.T) {
	hash, err := HashPassword("correct horse")
	require.NoError(t, err)

	assert.True(t, IsPasswordHash(hash))
	assert.True(t, CheckPassword(hash, "correct horse"))
	assert.False(t, CheckPassword(hash, "wrong horse"))
	assert.False(t, CheckPassword("", ""), "an empty hash must not match")
}

func TestHashPasswordRejected(t *testing.T) {
	for _, password := range []string{"", "12345678901", strings.Repeat("a", 73)} {
		_, err := HashPassword(password)
		assert.Error(t, err, "%d characters", len(password))
	}
}

func TestIsPasswordHash(t *testing.T) {
	// The last one is what is left of a hash when a shell replaces the parts after $.
	for _, hash := range []string{"", "secret", "$2a$12$short", "a2"} {
		assert.False(t, IsPasswordHash(hash), hash)
	}
}

func TestHashSession(t *testing.T) {
	assert.Equal(t, HashSession("a", "hash"), HashSession("a", "hash"))
	assert.NotEqual(t, HashSession("a", "hash"), HashSession("b", "hash"))
	assert.NotEqual(t, HashSession("a", "hash"), HashSession("a", "new hash"), "a new password ends the session")
}
