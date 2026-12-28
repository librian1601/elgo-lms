package iam

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/librian1601/elgo-lms/backend/internal/platform/googleoidc"
)

const (
	minUsernameLen = 3
	// maxUsernameBase leaves room for a suffix within the 64 characters of a
	// username.
	maxUsernameBase = 50
	// numberedUsernames is how many numbers are tried before a random suffix.
	numberedUsernames = 20
)

// externalNames returns the first and last name of a new account from an
// external identity, neither ever empty: from given/family name, else full name,
// else the email local part. Someone with a single name has it as both.
func externalNames(givenName, familyName, fullName, email string) (first, last string) {
	first, last = cleanName(givenName), cleanName(familyName)
	if first != "" && last != "" {
		return first, last
	}
	full := cleanName(fullName)
	if full == "" {
		full = strings.TrimSpace(first + " " + last)
	}
	if full == "" {
		local, _, _ := strings.Cut(email, "@")
		full = cleanName(strings.NewReplacer(".", " ", "_", " ", "-", " ", "+", " ").Replace(local))
	}
	if full == "" {
		full = usernameBase(email)
	}
	if first, last = SplitFullName(full); last == "" {
		last = first
	}
	return first, last
}

// googleNames keeps existing unit tests working directly.
func googleNames(who googleoidc.Identity) (first, last string) {
	return externalNames(who.GivenName, who.FamilyName, who.Name, who.Email)
}

// cleanName makes a name from outside one line of at most maxNameLen characters.
func cleanName(name string) string {
	name = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, strings.ToValidUTF8(name, ""))
	runes := []rune(strings.Join(strings.Fields(name), " "))
	return strings.TrimSpace(string(runes[:min(len(runes), maxNameLen)]))
}

// usernameBase derives a valid username from the part of an email address before
// the @, without a +tag.
func usernameBase(email string) string {
	local := strings.ToLower(email[:max(strings.LastIndexByte(email, '@'), 0)])
	local, _, _ = strings.Cut(local, "+")
	base := strings.Trim(strings.Map(func(r rune) rune {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || strings.ContainsRune("._-", r) {
			return r
		}
		return -1
	}, local), "._-")
	if len(base) < minUsernameLen {
		base = strings.Trim("user-"+base, "-")
	}
	return base[:min(len(base), maxUsernameBase)]
}

func usernameBaseFrom(preferred, email string) string {
	raw := strings.TrimSpace(preferred)
	if raw != "" {
		if idx := strings.IndexByte(raw, '@'); idx > 0 {
			raw = raw[:idx]
		}
		base := cleanUsernameSegment(raw)
		if len(base) >= minUsernameLen {
			return base[:min(len(base), maxUsernameBase)]
		}
	}
	return usernameBase(email)
}

func cleanUsernameSegment(raw string) string {
	return strings.Trim(strings.Map(func(r rune) rune {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || strings.ContainsRune("._-", r) {
			return r
		}
		return -1
	}, strings.ToLower(raw)), "._-")
}

// freeUsername returns a username for an email address (or preferred handle)
// that no account has. Of two that pick the same one at once, the unique index
// stops the second.
func freeUsername(ctx context.Context, q Querier, email string) (string, error) {
	return freeUsernamePreferred(ctx, q, "", email)
}

func freeUsernamePreferred(ctx context.Context, q Querier, preferred, email string) (string, error) {
	base := usernameBaseFrom(preferred, email)
	suffix := make([]byte, 4)
	if _, err := rand.Read(suffix); err != nil {
		return "", fmt.Errorf("iam.freeUsername: %w", err)
	}
	candidates := make([]string, 0, numberedUsernames+1)
	candidates = append(candidates, base)
	for n := 2; n <= numberedUsernames; n++ {
		candidates = append(candidates, base+strconv.Itoa(n))
	}
	candidates = append(candidates, base+"-"+hex.EncodeToString(suffix))
	taken, err := q.ListExistingUsernames(ctx, candidates)
	if err != nil {
		return "", err
	}
	for _, candidate := range candidates {
		if !slices.Contains(taken, candidate) {
			return candidate, nil
		}
	}
	// Only if the random one is taken as well.
	return "", errUsernameTaken
}
