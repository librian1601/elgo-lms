package iam

import (
	"net/mail"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
)

const (
	minPasswordLen = 8
	maxPasswordLen = 128
	maxEmailLen    = 254
	maxFullNameLen = 200
)

// Usernames cannot contain '@', so a login is never ambiguous with an email.
var usernamePattern = regexp.MustCompile(`^[a-z0-9._-]{3,64}$`)

// validText reports whether PostgreSQL can store s.
func validText(s string) bool {
	return s != "" && utf8.ValidString(s) && !strings.ContainsRune(s, 0)
}

// sanitize makes untrusted metadata storable and bounds its length in bytes.
func sanitize(s string, maxLen int) string {
	if len(s) > maxLen {
		s = s[:maxLen]
	}
	return strings.ReplaceAll(strings.ToValidUTF8(s, ""), "\x00", "")
}

func normalizeNewUser(input NewUser) (NewUser, error) {
	var err error
	if input.Email, err = normalizeEmail(input.Email); err != nil {
		return NewUser{}, err
	}
	input.Username = strings.ToLower(strings.TrimSpace(input.Username))
	if !usernamePattern.MatchString(input.Username) {
		return NewUser{}, apperr.Invalid("username", "must be 3-64 letters, digits, dots, underscores or hyphens")
	}
	if input.FullName, err = normalizeFullName(input.FullName); err != nil {
		return NewUser{}, err
	}
	if err := validatePassword(input.Password); err != nil {
		return NewUser{}, err
	}
	return input, nil
}

func normalizeEmail(email string) (string, error) {
	email = strings.TrimSpace(email)
	address, err := mail.ParseAddress(email)
	// ParseAddress also accepts "Name <a@b>", which is not a bare address.
	if err != nil || address.Address != email || len(email) > maxEmailLen || !validText(email) {
		return "", apperr.Invalid("email", "must be a valid email address")
	}
	return email, nil
}

func normalizeFullName(name string) (string, error) {
	name = strings.TrimSpace(name)
	if !validText(name) || utf8.RuneCountInString(name) > maxFullNameLen {
		return "", apperr.Invalid("full_name", "must be 1-200 characters")
	}
	return name, nil
}

func validatePassword(password string) error {
	if n := utf8.RuneCountInString(password); n < minPasswordLen || n > maxPasswordLen {
		return apperr.Invalid("password", "must be 8-128 characters")
	}
	return nil
}
