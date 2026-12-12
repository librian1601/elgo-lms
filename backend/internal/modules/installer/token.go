// Package installer is the web installer of Setup Mode: it checks the setup
// token, tests the connections an operator chooses, migrates the database,
// creates the first administrator and the institution settings, writes
// elgo.yaml and hands the running server over to the application.
package installer

import (
	"crypto/sha256"
	"crypto/subtle"
	"errors"
	"fmt"
	"io"
	"strings"
	"unicode/utf8"
)

// TokenHeader carries the setup token.
const TokenHeader = "X-Setup-Token" // #nosec G101 -- a header name, not a credential

const (
	// tokenAlphabet is Crockford's base32: 32 symbols without I, L, O and U,
	// which are easily misread. 256 is a multiple of 32, so masking a random
	// byte picks every symbol with the same chance.
	tokenAlphabet = "0123456789ABCDEFGHJKMNPQRSTVWXYZ"
	tokenGroups   = 3
	tokenGroupLen = 4
	// minTokenLen applies to ELGO_SETUP_TOKEN; a generated token carries 60
	// random bits.
	minTokenLen = 12
)

// GenerateToken returns a token such as ELGO-7K3D-Q9XA-M2PF from random.
func GenerateToken(random io.Reader) (string, error) {
	raw := make([]byte, tokenGroups*tokenGroupLen)
	if _, err := io.ReadFull(random, raw); err != nil {
		return "", fmt.Errorf("installer.GenerateToken: %w", err)
	}
	var b strings.Builder
	b.WriteString("ELGO")
	for i, v := range raw {
		if i%tokenGroupLen == 0 {
			b.WriteByte('-')
		}
		b.WriteByte(tokenAlphabet[v&31])
	}
	return b.String(), nil
}

// Token verifies setup tokens. It keeps only a digest of the expected value.
type Token struct {
	digest [sha256.Size]byte
}

// NewToken accepts a generated token or the value of ELGO_SETUP_TOKEN.
func NewToken(value string) (Token, error) {
	normalized := normalizeToken(value)
	if utf8.RuneCountInString(normalized) < minTokenLen {
		return Token{}, errors.New("installer: the setup token must have at least 12 characters")
	}
	return Token{digest: sha256.Sum256([]byte(normalized))}, nil
}

// Verify compares candidate with the token in constant time, ignoring case and
// surrounding spaces. Comparing digests also hides the length of the token.
func (t Token) Verify(candidate string) bool {
	if t.digest == [sha256.Size]byte{} {
		return false
	}
	got := sha256.Sum256([]byte(normalizeToken(candidate)))
	return subtle.ConstantTimeCompare(got[:], t.digest[:]) == 1
}

func normalizeToken(s string) string {
	return strings.ToUpper(strings.TrimSpace(s))
}
