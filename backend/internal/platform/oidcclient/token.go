package oidcclient

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"slices"

	"github.com/golang-jwt/jwt/v5"
)

// allowedSigningMethods pins asymmetric algorithms and rejects "none" and HMAC
// algorithm substitution attacks.
var allowedSigningMethods = []string{
	jwt.SigningMethodRS256.Alg(),
	jwt.SigningMethodRS384.Alg(),
	jwt.SigningMethodRS512.Alg(),
	jwt.SigningMethodES256.Alg(),
}

// Identity is the verified OIDC subject and profile claims.
type Identity struct {
	Subject           string
	Email             string
	PreferredUsername string
	GivenName         string
	FamilyName        string
	Name              string
}

type idClaims struct {
	jwt.RegisteredClaims
	Nonce             string          `json:"nonce"`
	AuthorizedParty   string          `json:"azp"`
	Email             string          `json:"email"`
	EmailVerified     json.RawMessage `json:"email_verified"`
	PreferredUsername string          `json:"preferred_username"`
	GivenName         string          `json:"given_name"`
	FamilyName        string          `json:"family_name"`
	Name              string          `json:"name"`
}

func (c *Client) verify(ctx context.Context, doc DiscoveryDocument, raw, clientID, nonce string) (Identity, bool, error) {
	if clientID == "" || nonce == "" {
		return Identity{}, false, fmt.Errorf("missing client_id or nonce: %w", ErrInvalidToken)
	}
	ks := c.keySetFor(doc.JWKSURI)
	var claims idClaims
	_, err := jwt.ParseWithClaims(raw, &claims,
		func(token *jwt.Token) (any, error) {
			kid := ""
			if rawKid, ok := token.Header["kid"].(string); ok {
				kid = rawKid
			}
			return ks.get(ctx, kid)
		},
		jwt.WithValidMethods(allowedSigningMethods),
		jwt.WithAudience(clientID),
		jwt.WithExpirationRequired(),
		jwt.WithTimeFunc(c.now),
	)
	if errors.Is(err, ErrUnavailable) {
		return Identity{}, false, err
	}
	if err != nil {
		return Identity{}, false, fmt.Errorf("%w: %w", ErrInvalidToken, err)
	}

	switch {
	case normalizeIssuer(claims.Issuer) != normalizeIssuer(doc.Issuer):
		return Identity{}, false, fmt.Errorf("%w: unexpected issuer", ErrInvalidToken)
	case !slices.Contains(claims.Audience, clientID):
		return Identity{}, false, fmt.Errorf("%w: audience mismatch", ErrInvalidToken)
	// Per OIDC Core 1.0 §3.1.3.7: if multiple audiences exist, azp MUST match clientID.
	case len(claims.Audience) > 1 && claims.AuthorizedParty != clientID:
		return Identity{}, false, fmt.Errorf("%w: azp mismatch for multi-audience token", ErrInvalidToken)
	case subtle.ConstantTimeCompare([]byte(claims.Nonce), []byte(nonce)) != 1:
		return Identity{}, false, fmt.Errorf("%w: unexpected nonce", ErrInvalidToken)
	case claims.Subject == "":
		return Identity{}, false, fmt.Errorf("%w: missing sub", ErrInvalidToken)
	}

	verified := string(claims.EmailVerified) == "true"
	return Identity{
		Subject:           claims.Subject,
		Email:             claims.Email,
		PreferredUsername: claims.PreferredUsername,
		GivenName:         claims.GivenName,
		FamilyName:        claims.FamilyName,
		Name:              claims.Name,
	}, verified, nil
}
