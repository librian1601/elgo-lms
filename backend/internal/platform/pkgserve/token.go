// Package pkgserve delivers the files of interactive content packages (IMS
// Content Package, SCORM, H5P) from a path of their own, for a sandboxed frame
// that shares neither the origin nor the session of the application.
package pkgserve

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
)

const (
	// TokenTTL is how long a launch token opens its package.
	TokenTTL = 2 * time.Hour

	minSecretLen = 32
	// tokenPurpose separates this use of the secret from any other.
	tokenPurpose = "elgo-lms/package/launch/v1" // #nosec G101 -- a label, not a credential
	maxKindLen   = 32
	// maxContextLen keeps the address of a page well below what servers accept.
	maxContextLen = 512
	idsLen        = 3 * 16
	expiryLen     = 8
)

// Errors of Signer.Verify.
var (
	ErrInvalidToken = errors.New("invalid launch token")
	ErrExpiredToken = errors.New("expired launch token")
)

// Claims say what a launch token opens: one revision of one package, for one
// user, for a limited time.
type Claims struct {
	// Kind is the activity kind, which selects the Source of the files.
	Kind       string
	ActivityID uuid.UUID
	RevisionID uuid.UUID
	UserID     uuid.UUID
	ExpiresAt  time.Time
	// Context is whatever else the Source wants to know about the launch. It is
	// signed but not secret: the token is part of the address of every page.
	Context string
}

// Signer issues and checks launch tokens.
type Signer struct {
	key []byte
}

// NewSigner derives the signing key from secret.
func NewSigner(secret string) (*Signer, error) {
	if len(secret) < minSecretLen {
		return nil, fmt.Errorf("pkgserve: signing secret must be at least %d characters: %w", minSecretLen, apperr.ErrValidation)
	}
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(tokenPurpose))
	return &Signer{key: mac.Sum(nil)}, nil
}

func (s *Signer) sum(payload []byte) []byte {
	mac := hmac.New(sha256.New, s.key)
	mac.Write(payload)
	return mac.Sum(nil)
}

// Sign returns the token of claims, a single URL path segment.
func (s *Signer) Sign(claims Claims) (string, error) {
	if claims.Kind == "" || len(claims.Kind) > maxKindLen {
		return "", fmt.Errorf("pkgserve.Sign: kind %q: %w", claims.Kind, apperr.ErrValidation)
	}
	if len(claims.Context) > maxContextLen {
		return "", fmt.Errorf("pkgserve.Sign: context of %d bytes: %w", len(claims.Context), apperr.ErrValidation)
	}
	payload := append([]byte{byte(len(claims.Kind))}, claims.Kind...) // #nosec G115 -- at most maxKindLen
	payload = append(payload, claims.ActivityID[:]...)
	payload = append(payload, claims.RevisionID[:]...)
	payload = append(payload, claims.UserID[:]...)
	payload = binary.BigEndian.AppendUint64(payload, uint64(claims.ExpiresAt.Unix())) // #nosec G115 -- read back the same way
	payload = append(payload, claims.Context...)
	return base64.RawURLEncoding.EncodeToString(append(payload, s.sum(payload)...)), nil
}

// Verify returns the claims of a token that Sign issued and that has not
// expired at now.
func (s *Signer) Verify(token string, now time.Time) (Claims, error) {
	raw, err := base64.RawURLEncoding.Strict().DecodeString(token)
	if err != nil || len(raw) < 1+idsLen+expiryLen+sha256.Size {
		return Claims{}, ErrInvalidToken
	}
	payload, signature := raw[:len(raw)-sha256.Size], raw[len(raw)-sha256.Size:]
	// Nothing in the payload is looked at before the signature is known good.
	if !hmac.Equal(signature, s.sum(payload)) {
		return Claims{}, ErrInvalidToken
	}
	kindLen := int(payload[0])
	if len(payload) < 1+kindLen+idsLen+expiryLen {
		return Claims{}, ErrInvalidToken
	}
	ids := payload[1+kindLen:]
	claims := Claims{
		Kind:       string(payload[1 : 1+kindLen]),
		ActivityID: uuid.UUID(ids[0:16]),
		RevisionID: uuid.UUID(ids[16:32]),
		UserID:     uuid.UUID(ids[32:48]),
		ExpiresAt:  time.Unix(int64(binary.BigEndian.Uint64(ids[idsLen:])), 0).UTC(), // #nosec G115 -- signed by Sign
		Context:    string(ids[idsLen+expiryLen:]),
	}
	if !now.Before(claims.ExpiresAt) {
		return Claims{}, ErrExpiredToken
	}
	return claims, nil
}
