package iam

import (
	"errors"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"

	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
)

const testSecret = "test-secret-that-is-at-least-32-chars"

func TestAccessToken(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC)
	issuer := NewTokenIssuer(testSecret, 15*time.Minute)
	issuer.now = func() time.Time { return now }
	userID := uuid.New()
	want := Claims{UserID: userID, SessionID: uuid.New()}

	valid, err := issuer.Issue(want)
	if err != nil {
		t.Fatalf("Issue: %v", err)
	}

	claims := func(mutate func(*accessClaims)) accessClaims {
		c := accessClaims{
			RegisteredClaims: jwt.RegisteredClaims{
				Issuer: jwtIssuer, Subject: userID.String(),
				ExpiresAt: jwt.NewNumericDate(now.Add(time.Minute)),
			},
			SessionID: want.SessionID.String(),
		}
		mutate(&c)
		return c
	}
	sign := func(method jwt.SigningMethod, key any, c accessClaims) string {
		raw, err := jwt.NewWithClaims(method, c).SignedString(key)
		if err != nil {
			t.Fatalf("sign: %v", err)
		}
		return raw
	}
	same := func(*accessClaims) {}
	secret := []byte(testSecret)

	tests := []struct {
		name  string
		token string
		after time.Duration
		ok    bool
	}{
		{name: "valid", token: valid, ok: true},
		{name: "just before expiry", token: valid, after: 15*time.Minute - time.Second, ok: true},
		{name: "expired", token: valid, after: 15*time.Minute + time.Second},
		{name: "empty", token: ""},
		{name: "garbage", token: "a.b.c"},
		{name: "tampered", token: valid[:len(valid)-4] + "AAAA"},
		{name: "other secret", token: sign(jwt.SigningMethodHS256, []byte("another-secret-of-32-characters!!"), claims(same))},
		{name: "other algorithm", token: sign(jwt.SigningMethodHS512, secret, claims(same))},
		{name: "unsigned", token: sign(jwt.SigningMethodNone, jwt.UnsafeAllowNoneSignatureType, claims(same))},
		{name: "no expiry", token: sign(jwt.SigningMethodHS256, secret, claims(func(c *accessClaims) { c.ExpiresAt = nil }))},
		{name: "other issuer", token: sign(jwt.SigningMethodHS256, secret, claims(func(c *accessClaims) { c.Issuer = "x" }))},
		{name: "bad subject", token: sign(jwt.SigningMethodHS256, secret, claims(func(c *accessClaims) { c.Subject = "42" }))},
		{name: "no session", token: sign(jwt.SigningMethodHS256, secret, claims(func(c *accessClaims) { c.SessionID = "" }))},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			verifier := NewTokenIssuer(testSecret, 15*time.Minute)
			verifier.now = func() time.Time { return now.Add(tt.after) }
			got, err := verifier.Verify(tt.token)
			if tt.ok {
				if err != nil || got != want {
					t.Errorf("Verify = %v, %v", got, err)
				}
				return
			}
			if !errors.Is(err, apperr.ErrUnauthorized) || got != (Claims{}) {
				t.Errorf("Verify = %v, %v; want unauthorized", got, err)
			}
		})
	}
}

func TestRefreshToken(t *testing.T) {
	t.Parallel()

	raw, hash, err := newRefreshToken()
	if err != nil {
		t.Fatalf("newRefreshToken: %v", err)
	}
	other, _, err := newRefreshToken()
	if err != nil || other == raw {
		t.Errorf("tokens are not random: %v", err)
	}
	if len(raw) != 43 || hash == raw || hashRefreshToken(raw) != hash {
		t.Errorf("raw = %q, hash = %q", raw, hash)
	}
}
