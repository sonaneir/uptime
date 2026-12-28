package auth

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestNewToken(t *testing.T) {
	first, second := NewToken(), NewToken()

	assert.NotEqual(t, first, second)
	assert.Regexp(t, `^uptime_[A-Z2-7]{26,}$`, first)
}

func TestHashToken(t *testing.T) {
	assert.Equal(t, HashToken("a"), HashToken("a"))
	assert.NotEqual(t, HashToken("a"), HashToken("b"))
	assert.NotContains(t, string(HashToken("secret")), "secret")
}
