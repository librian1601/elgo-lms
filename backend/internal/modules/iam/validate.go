package iam

import (
	"fmt"
	"net/mail"
	"regexp"
	"strings"
	"time"
	_ "time/tzdata" // time zones are checked against the embedded database, not the host's
	"unicode"
	"unicode/utf8"

	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
	htmlpolicy "github.com/librian1601/elgo-lms/backend/internal/platform/sanitize"
)

const (
	minPasswordLen = 8
	maxPasswordLen = 128
	maxEmailLen    = 254

	maxNameLen              = 100
	maxCityLen              = 120
	maxShortTextLen         = 255
	maxPhoneLen             = 40
	maxAvatarDescriptionLen = 255
	// maxDescriptionBytes bounds the sanitized HTML of a description.
	maxDescriptionBytes = 32 << 10
	maxInterests        = 50
	maxInterestLen      = 50
)

var (
	// Usernames cannot contain '@', so a login is never ambiguous with an email.
	usernamePattern = regexp.MustCompile(`^[a-z0-9._-]{3,64}$`)
	// localeCodePattern matches strict lowercase BCP-47 UI locale codes.
	localeCodePattern = regexp.MustCompile(`^[a-z]{2,3}(-[a-z0-9]{2,4})?$`)
	// emptyHTML matches what an editor sends for an empty description.
	emptyHTML = regexp.MustCompile(`^(?:\s|<p>(?:\s|<br\s*/?>)*</p>)*$`)
)

const errAuthMethod = "must be manual, email, oauth2, oidc, ldap, cas or nologin; other methods are not configured"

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

// fieldErrors collects the problems of a whole form, so that a client can show
// them all at once.
type fieldErrors map[string]string

func (f fieldErrors) add(field, reason string) {
	if _, seen := f[field]; !seen {
		f[field] = reason
	}
}

func (f fieldErrors) err() error {
	if len(f) == 0 {
		return nil
	}
	return &apperr.ValidationError{Fields: f}
}

// line trims s and checks that it is one line of at most maxLen characters.
func (f fieldErrors) line(field, s string, maxLen int) string {
	s = strings.TrimSpace(s)
	if !utf8.ValidString(s) || strings.ContainsFunc(s, unicode.IsControl) || utf8.RuneCountInString(s) > maxLen {
		f.add(field, fmt.Sprintf("must be one line of at most %d characters", maxLen))
	}
	return s
}

// name is a required line of at most maxNameLen characters, unless optional.
func (f fieldErrors) name(field, s string, optional bool) string {
	s = f.line(field, s, maxNameLen)
	if s == "" && !optional {
		f.add(field, "is required")
	}
	return s
}

func (f fieldErrors) email(email string) string {
	normalized, err := normalizeEmail(email)
	if err != nil {
		f.add("email", "must be a valid email address")
	}
	return normalized
}

func (f fieldErrors) authMethod(method string) string {
	switch method {
	case "":
		return AuthManual
	case AuthManual, AuthNoLogin, AuthEmail, AuthOAuth2, AuthOIDC, AuthLDAP, AuthCAS:
		return method
	default:
		f.add("auth_method", errAuthMethod)
		return method
	}
}

func (f fieldErrors) emailVisibility(visibility string) string {
	switch visibility {
	case "":
		return EmailVisibleToCourseParticipants
	case EmailVisibleToCourseParticipants, EmailHidden, EmailVisibleToEveryone:
		return visibility
	default:
		f.add("email_visibility", "must be course_participants, hidden or everyone")
		return visibility
	}
}

func (f fieldErrors) password(field, password string) {
	if err := validatePassword(password); err != nil {
		f.add(field, "must be 8-128 characters")
	}
}

// profile checks every field of p and returns it normalized. The description
// is sanitized here, so that only the allowed HTML is ever stored.
func (f fieldErrors) profile(p UserProfile) UserProfile {
	p.City = f.line("city", p.City, maxCityLen)
	p.Country = strings.ToUpper(strings.TrimSpace(p.Country))
	if p.Country != "" && !validCountry(p.Country) {
		f.add("country", "must be an ISO 3166-1 alpha-2 country code")
	}
	p.Timezone = strings.TrimSpace(p.Timezone)
	if !validTimezone(p.Timezone) {
		f.add("timezone", "must be an IANA time zone such as Asia/Jakarta, or UTC")
	}
	p.PreferredLanguage = strings.TrimSpace(p.PreferredLanguage)
	if !localeCodePattern.MatchString(p.PreferredLanguage) {
		f.add("preferred_language", "must be a valid locale code")
	}
	p.Description = normalizeDescription(p.Description)
	if len(p.Description) > maxDescriptionBytes {
		f.add("description", "is too long")
	}
	p.FirstNamePhonetic = f.line("first_name_phonetic", p.FirstNamePhonetic, maxNameLen)
	p.LastNamePhonetic = f.line("last_name_phonetic", p.LastNamePhonetic, maxNameLen)
	p.MiddleName = f.line("middle_name", p.MiddleName, maxNameLen)
	p.AlternateName = f.line("alternate_name", p.AlternateName, maxNameLen)
	p.IDNumber = f.line("id_number", p.IDNumber, maxShortTextLen)
	p.Institution = f.line("institution", p.Institution, maxShortTextLen)
	p.Department = f.line("department", p.Department, maxShortTextLen)
	p.Phone = f.line("phone", p.Phone, maxPhoneLen)
	p.MobilePhone = f.line("mobile_phone", p.MobilePhone, maxPhoneLen)
	p.Address = f.line("address", p.Address, maxShortTextLen)
	return p
}

// interests trims the tags, drops empty ones and repeats in any case, and keeps
// the order the user gave.
func (f fieldErrors) interests(tags []string) []string {
	out := make([]string, 0, len(tags))
	seen := map[string]bool{}
	for _, tag := range tags {
		tag = strings.Join(strings.Fields(tag), " ")
		if tag == "" {
			continue
		}
		if !utf8.ValidString(tag) || strings.ContainsFunc(tag, unicode.IsControl) ||
			utf8.RuneCountInString(tag) > maxInterestLen {
			f.add("interests", fmt.Sprintf("each interest must be one line of at most %d characters", maxInterestLen))
			continue
		}
		if key := strings.ToLower(tag); !seen[key] {
			seen[key] = true
			out = append(out, tag)
		}
	}
	if len(out) > maxInterests {
		f.add("interests", fmt.Sprintf("must list at most %d interests", maxInterests))
	}
	return out
}

// normalizeDescription keeps only the allowed HTML, and stores an empty
// editor as nothing.
func normalizeDescription(raw string) string {
	clean := strings.TrimSpace(htmlpolicy.HTML(raw))
	if emptyHTML.MatchString(clean) {
		return ""
	}
	return clean
}

// validTimezone accepts IANA zone names and UTC, never the host's Local.
func validTimezone(name string) bool {
	if name == "" || name == "Local" || len(name) > 64 {
		return false
	}
	_, err := time.LoadLocation(name)
	return err == nil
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

func validatePassword(password string) error {
	if n := utf8.RuneCountInString(password); n < minPasswordLen || n > maxPasswordLen {
		return apperr.Invalid("password", "must be 8-128 characters")
	}
	return nil
}

// SplitFullName splits a name given in one field: the first word is the
// first name and the rest the last name, which a one-word name leaves empty.
// Migration 00011 split the existing names the same way.
func SplitFullName(name string) (first, last string) {
	words := strings.Fields(name)
	if len(words) == 0 {
		return "", ""
	}
	return words[0], strings.Join(words[1:], " ")
}
