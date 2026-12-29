package certificate

import (
	"crypto/rand"
	"fmt"
	"regexp"
	"strings"
)

const (
	// codeAlphabet leaves out 0, O, 1 and I, which are hard to tell apart in
	// print. It has 32 characters, so a random byte maps to one without bias.
	codeAlphabet     = "23456789ABCDEFGHJKLMNPQRSTUVWXYZ"
	codeRandomLength = 8
	maxCodeAttempts  = 5
	// SampleCode is the code on preview documents. It can never be issued: it
	// has no year.
	SampleCode = "SAMPLE-PREVIEW"
)

var codePattern = regexp.MustCompile(`^[A-Z0-9]{1,16}-[0-9]{4}-[2-9A-HJ-NP-Z]{8}$`)

// newCode returns a random code such as ELGO-2026-7KQ2MX9D.
func newCode(prefix string, year int) (string, error) {
	random := make([]byte, codeRandomLength)
	if _, err := rand.Read(random); err != nil {
		return "", fmt.Errorf("certificate.newCode: %w", err)
	}
	for i, b := range random {
		random[i] = codeAlphabet[int(b)%len(codeAlphabet)]
	}
	return fmt.Sprintf("%s-%04d-%s", prefix, year, random), nil
}

// normalizeCode returns the stored form of a code that a person typed, and
// whether it can be a certificate code at all.
func normalizeCode(raw string) (string, bool) {
	code := strings.ToUpper(strings.TrimSpace(raw))
	return code, codePattern.MatchString(code)
}
