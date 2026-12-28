// Package auth creates and hashes the secrets that give access to the API.
package auth

import (
	"crypto/rand"
	"crypto/sha256"
)

// tokenPrefix lets people and secret scanners recognize a leaked token.
const tokenPrefix = "uptime_"

// NewToken returns a random API token.
func NewToken() string {
	return tokenPrefix + rand.Text()
}

// HashToken returns the value that is stored instead of the token.
// A fast hash is enough, because a random token cannot be guessed, unlike a password.
func HashToken(token string) []byte {
	sum := sha256.Sum256([]byte(token))
	return sum[:]
}
