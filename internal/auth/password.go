package auth

import (
	"errors"
	"fmt"
	"unicode/utf8"

	"golang.org/x/crypto/bcrypt"
)

const (
	minPasswordLength = 12
	// passwordCost makes one check take a fraction of a second, so guessing is slow.
	passwordCost = 12
)

// HashPassword returns the value that is stored in the settings instead of the password.
func HashPassword(password string) (string, error) {
	if utf8.RuneCountInString(password) < minPasswordLength {
		return "", fmt.Errorf("the password must have at least %d characters", minPasswordLength)
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(password), passwordCost)
	if errors.Is(err, bcrypt.ErrPasswordTooLong) {
		return "", errors.New("the password must not be longer than 72 bytes")
	}

	return string(hash), err
}

// IsPasswordHash reports whether hash can be used with CheckPassword.
func IsPasswordHash(hash string) bool {
	_, err := bcrypt.Cost([]byte(hash))

	return err == nil && len(hash) == 60
}

// CheckPassword reports whether hash was made from this password.
func CheckPassword(hash, password string) bool {
	return bcrypt.CompareHashAndPassword([]byte(hash), []byte(password)) == nil
}
