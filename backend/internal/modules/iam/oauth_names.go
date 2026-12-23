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

// googleNames returns the first and last name of a new account, neither of them
// ever empty: from the two names Google knows, else from the full name, else from
// the email address. Someone with a single name has it as both.
func googleNames(who googleoidc.Identity) (first, last string) {
	first, last = cleanName(who.GivenName), cleanName(who.FamilyName)
	if first != "" && last != "" {
		return first, last
	}
	full := cleanName(who.Name)
	if full == "" {
		full = strings.TrimSpace(first + " " + last)
	}
	if full == "" {
		local, _, _ := strings.Cut(who.Email, "@")
		full = cleanName(strings.NewReplacer(".", " ", "_", " ", "-", " ", "+", " ").Replace(local))
	}
	if full == "" {
		full = usernameBase(who.Email)
	}
	if first, last = SplitFullName(full); last == "" {
		last = first
	}
	return first, last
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

// freeUsername returns a username for an email address that no account has. Of
// two that pick the same one at once, the unique index stops the second.
func freeUsername(ctx context.Context, q Querier, email string) (string, error) {
	base := usernameBase(email)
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
