// Package domain defines the account rules shared by interactive and HTTP callers.
package domain

import (
	"errors"
	"regexp"
	"strings"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"
)

var (
	ErrLoginName   = errors.New("invalid_login_name")
	ErrReserved    = errors.New("reserved_login_name")
	ErrDisplayName = errors.New("invalid_display_name")
	ErrLength      = errors.New("invalid_password_length")
	ErrLetter      = errors.New("password_requires_letter")
	ErrDigit       = errors.New("password_requires_digit")
	ErrMismatch    = errors.New("password_mismatch")
	ErrInitialized = errors.New("installation_already_initialized")
	ErrInstall     = errors.New("administrator_initialization_failed")
	loginPattern   = regexp.MustCompile(`^[a-zA-Z0-9._-]{3,64}$`)
	forbiddenName  = regexp.MustCompile(`\p{Cc}`)
)

// NewLoginName applies the reserved-name check only on creation, not on sign-in.
func NewLoginName(raw string) (string, error) {
	name := strings.TrimSpace(raw)
	if !loginPattern.MatchString(name) {
		return "", ErrLoginName
	}
	name = strings.ToLower(name)
	switch name {
	case "admin", "system", "root":
		return "", ErrReserved
	}
	return name, nil
}

func DisplayName(raw string) (string, error) {
	name := strings.TrimSpace(raw)
	if name == "" || !utf8.ValidString(name) || utf8.RuneCountInString(name) > 32 || forbiddenName.MatchString(name) {
		return "", ErrDisplayName
	}
	return name, nil
}

// FormalPassword is for setting a password only. Initial and reset credentials
// have their own expiry and redemption rules. Spaces are significant.
func FormalPassword(password, confirm string) (string, error) {
	if !utf8.ValidString(password) {
		return "", ErrLength
	}
	value := norm.NFC.String(password)
	if n := utf8.RuneCountInString(value); n < 8 || n > 128 {
		return "", ErrLength
	}
	var letter, digit bool
	for _, ch := range value {
		letter = letter || ch >= 'A' && ch <= 'Z' || ch >= 'a' && ch <= 'z'
		digit = digit || ch >= '0' && ch <= '9'
	}
	if !letter {
		return "", ErrLetter
	}
	if !digit {
		return "", ErrDigit
	}
	if !utf8.ValidString(confirm) || norm.NFC.String(confirm) != value {
		return "", ErrMismatch
	}
	return value, nil
}
