package googleoidc

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/golang-jwt/jwt/v5"
)

// signingMethod is the only one Google signs ID tokens with. Pinning it rejects
// "none" and algorithm substitution.
var signingMethod = jwt.SigningMethodRS256

// Google issues ID tokens under either name.
const (
	issuerURL  = "https://accounts.google.com"
	issuerHost = "accounts.google.com"
)

// Identity is who signed in, from a verified ID token. Its email address is
// verified by Google.
type Identity struct {
	// Subject identifies the Google account for good; its email may change.
	Subject    string
	Email      string
	GivenName  string
	FamilyName string
	Name       string
}

type idClaims struct {
	jwt.RegisteredClaims
	Nonce string `json:"nonce"`
	Email string `json:"email"`
	// EmailVerified is raw, so that only the JSON value true counts.
	EmailVerified json.RawMessage `json:"email_verified"`
	GivenName     string          `json:"given_name"`
	FamilyName    string          `json:"family_name"`
	Name          string          `json:"name"`
}

// verify checks the signature and the claims of an ID token meant for clientID
// that answers the request with this nonce.
func (c *Client) verify(ctx context.Context, raw, clientID, nonce string) (Identity, error) {
	if clientID == "" || nonce == "" {
		return Identity{}, fmt.Errorf("nothing to compare the token with: %w", ErrInvalidToken)
	}
	var claims idClaims
	_, err := jwt.ParseWithClaims(raw, &claims,
		func(token *jwt.Token) (any, error) {
			kid, ok := token.Header["kid"].(string)
			if !ok || kid == "" {
				return nil, errors.New("no key id")
			}
			return c.keys.get(ctx, kid)
		},
		jwt.WithValidMethods([]string{signingMethod.Alg()}),
		jwt.WithAudience(clientID),
		jwt.WithExpirationRequired(),
		jwt.WithTimeFunc(c.now),
	)
	if errors.Is(err, ErrUnavailable) {
		return Identity{}, err
	}
	if err != nil {
		return Identity{}, fmt.Errorf("%w: %w", ErrInvalidToken, err)
	}
	switch {
	case claims.Issuer != issuerURL && claims.Issuer != issuerHost:
		return Identity{}, fmt.Errorf("%w: unexpected issuer", ErrInvalidToken)
	case len(claims.Audience) != 1:
		return Identity{}, fmt.Errorf("%w: more than one audience", ErrInvalidToken)
	case subtle.ConstantTimeCompare([]byte(claims.Nonce), []byte(nonce)) != 1:
		return Identity{}, fmt.Errorf("%w: unexpected nonce", ErrInvalidToken)
	case claims.Subject == "":
		return Identity{}, fmt.Errorf("%w: no subject", ErrInvalidToken)
	case claims.Email == "" || string(claims.EmailVerified) != "true":
		return Identity{}, ErrEmailUnverified
	}
	return Identity{
		Subject: claims.Subject, Email: claims.Email,
		GivenName: claims.GivenName, FamilyName: claims.FamilyName, Name: claims.Name,
	}, nil
}
