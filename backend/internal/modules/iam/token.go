package iam

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"

	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
)

const (
	jwtIssuer       = "elgo-lms"
	refreshTokenLen = 32
)

// TokenIssuer signs and verifies HS256 access tokens.
type TokenIssuer struct {
	secret []byte
	ttl    time.Duration
	now    func() time.Time
}

// NewTokenIssuer creates a TokenIssuer.
func NewTokenIssuer(secret string, ttl time.Duration) *TokenIssuer {
	return &TokenIssuer{secret: []byte(secret), ttl: ttl, now: time.Now}
}

// TTL is the lifetime of the issued access tokens.
func (i *TokenIssuer) TTL() time.Duration { return i.ttl }

// Claims identify the user and the session behind an access token.
type Claims struct {
	UserID uuid.UUID
	// SessionID is the refresh token family, so that ending the session also
	// ends its access tokens.
	SessionID uuid.UUID
}

type accessClaims struct {
	jwt.RegisteredClaims
	SessionID string `json:"sid"`
}

// Issue returns a signed access token.
func (i *TokenIssuer) Issue(claims Claims) (string, error) {
	now := i.now().UTC()
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, accessClaims{
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:    jwtIssuer,
			Subject:   claims.UserID.String(),
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(now.Add(i.ttl)),
		},
		SessionID: claims.SessionID.String(),
	})
	signed, err := token.SignedString(i.secret)
	if err != nil {
		return "", fmt.Errorf("iam.TokenIssuer.Issue: %w", err)
	}
	return signed, nil
}

// Verify checks the signature and expiry of an access token; it does not know
// whether the session still exists. Every failure is an apperr.ErrUnauthorized.
func (i *TokenIssuer) Verify(raw string) (Claims, error) {
	var claims accessClaims
	_, err := jwt.ParseWithClaims(raw, &claims,
		func(*jwt.Token) (any, error) { return i.secret, nil },
		// Pinning the method rejects "none" and algorithm substitution.
		jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}),
		jwt.WithIssuer(jwtIssuer),
		jwt.WithExpirationRequired(),
		jwt.WithTimeFunc(i.now),
	)
	if err != nil {
		return Claims{}, fmt.Errorf("iam.TokenIssuer.Verify: %w: %w", apperr.ErrUnauthorized, err)
	}
	userID, err := uuid.Parse(claims.Subject)
	if err != nil {
		return Claims{}, fmt.Errorf("iam.TokenIssuer.Verify: subject: %w", apperr.ErrUnauthorized)
	}
	sessionID, err := uuid.Parse(claims.SessionID)
	if err != nil {
		return Claims{}, fmt.Errorf("iam.TokenIssuer.Verify: session: %w", apperr.ErrUnauthorized)
	}
	return Claims{UserID: userID, SessionID: sessionID}, nil
}

// newRefreshToken returns a random opaque token and the hash to store. Only the
// hash is persisted, so a database leak does not expose usable sessions.
func newRefreshToken() (raw, hash string, err error) {
	buf := make([]byte, refreshTokenLen)
	if _, err := rand.Read(buf); err != nil {
		return "", "", fmt.Errorf("iam.newRefreshToken: %w", err)
	}
	raw = base64.RawURLEncoding.EncodeToString(buf)
	return raw, hashRefreshToken(raw), nil
}

// hashRefreshToken needs no salt or stretching: the input has 256 random bits.
func hashRefreshToken(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}
