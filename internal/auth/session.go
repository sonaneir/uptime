package auth

import "crypto/rand"

// NewSession returns a random value for the cookie of a signed-in browser.
func NewSession() string {
	return rand.Text()
}

// HashSession returns the value that is stored instead of the session.
// It depends on the password hash, so a new password ends all sessions.
func HashSession(session, passwordHash string) []byte {
	return HashToken(session + "\n" + passwordHash)
}
