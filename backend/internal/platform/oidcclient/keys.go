package oidcclient

import (
	"context"
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rsa"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"math/big"
	"net/http"
	"sync"
	"time"
)

const (
	keysMaxAge  = time.Hour
	minKeyBits  = 2048
	maxExponent = 1<<31 - 1
)

type keyMap map[string]crypto.PublicKey

type keySet struct {
	fetch    func(context.Context) (keyMap, error)
	now      func() time.Time
	fetching chan struct{}

	mu        sync.RWMutex
	keys      keyMap
	fetchedAt time.Time
}

func newKeySet(fetch func(context.Context) (keyMap, error), now func() time.Time) *keySet {
	return &keySet{fetch: fetch, now: now, fetching: make(chan struct{}, 1)}
}

func (c *Client) keySetFor(jwksURI string) *keySet {
	c.keysMu.Lock()
	defer c.keysMu.Unlock()
	ks, ok := c.keySets[jwksURI]
	if !ok {
		uri := jwksURI
		ks = newKeySet(func(ctx context.Context) (keyMap, error) {
			return c.fetchKeys(ctx, uri)
		}, c.now)
		c.keySets[uri] = ks
	}
	return ks
}

func (s *keySet) get(ctx context.Context, kid string) (crypto.PublicKey, error) {
	if key, known := s.cached(kid); known {
		return key, nil
	}
	reqCtx, cancel := context.WithTimeout(ctx, requestTimeout)
	defer cancel()
	select {
	case s.fetching <- struct{}{}:
		defer func() { <-s.fetching }()
	case <-reqCtx.Done():
		return nil, fmt.Errorf("wait for keys: %w: %w", ErrUnavailable, reqCtx.Err())
	}
	if key, known := s.cached(kid); known {
		return key, nil
	}
	keys, err := s.fetch(reqCtx)
	if err != nil {
		return nil, err
	}
	s.mu.Lock()
	s.keys, s.fetchedAt = keys, s.now()
	s.mu.Unlock()
	if key, known := lookupKey(keys, kid); known {
		return key, nil
	}
	return nil, fmt.Errorf("unknown key: %w", ErrInvalidToken)
}

func (s *keySet) cached(kid string) (crypto.PublicKey, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.now().Sub(s.fetchedAt) >= keysMaxAge {
		return nil, false
	}
	return lookupKey(s.keys, kid)
}

func lookupKey(keys keyMap, kid string) (crypto.PublicKey, bool) {
	if kid != "" {
		key, ok := keys[kid]
		return key, ok
	}
	// Some OIDC IdPs omit kid when publishing a single signing key.
	if len(keys) == 1 {
		for _, key := range keys {
			return key, true
		}
	}
	return nil, false
}

func (c *Client) fetchKeys(ctx context.Context, jwksURI string) (keyMap, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, jwksURI, http.NoBody)
	if err != nil {
		return nil, fmt.Errorf("fetch jwks: %w", err)
	}
	status, body, err := c.do(req)
	if err != nil {
		return nil, fmt.Errorf("fetch jwks: %w", err)
	}
	if status != http.StatusOK {
		return nil, fmt.Errorf("fetch jwks: status %d: %w", status, ErrUnavailable)
	}
	keys, err := parseKeys(body)
	if err != nil {
		return nil, fmt.Errorf("fetch jwks: %w: %w", ErrUnavailable, err)
	}
	return keys, nil
}

func parseKeys(body []byte) (keyMap, error) {
	var set struct {
		Keys []struct {
			Kty string `json:"kty"`
			Use string `json:"use"`
			Alg string `json:"alg"`
			Kid string `json:"kid"`
			N   string `json:"n"`
			E   string `json:"e"`
			Crv string `json:"crv"`
			X   string `json:"x"`
			Y   string `json:"y"`
		} `json:"keys"`
	}
	if err := json.Unmarshal(body, &set); err != nil {
		return nil, fmt.Errorf("not a jwks: %w", err)
	}
	keys := keyMap{}
	for idx, jwk := range set.Keys {
		if jwk.Use != "" && jwk.Use != "sig" {
			continue
		}
		kid := jwk.Kid
		if kid == "" {
			kid = fmt.Sprintf("_unnamed_%d", idx)
		}
		switch jwk.Kty {
		case "RSA":
			if jwk.Alg != "" && jwk.Alg != "RS256" && jwk.Alg != "RS384" && jwk.Alg != "RS512" {
				continue
			}
			key, err := parseRSA(jwk.N, jwk.E)
			if err != nil {
				return nil, fmt.Errorf("rsa key %q: %w", kid, err)
			}
			keys[kid] = key
		case "EC":
			if jwk.Crv != "P-256" || (jwk.Alg != "" && jwk.Alg != "ES256") {
				continue
			}
			key, err := parseECP256(jwk.X, jwk.Y)
			if err != nil {
				return nil, fmt.Errorf("ec key %q: %w", kid, err)
			}
			keys[kid] = key
		}
	}
	if len(keys) == 0 {
		return nil, fmt.Errorf("no supported RSA/EC signing keys")
	}
	return keys, nil
}

func parseRSA(modulus, exponent string) (*rsa.PublicKey, error) {
	n, err := base64.RawURLEncoding.DecodeString(modulus)
	if err != nil {
		return nil, fmt.Errorf("modulus: %w", err)
	}
	e, err := base64.RawURLEncoding.DecodeString(exponent)
	if err != nil {
		return nil, fmt.Errorf("exponent: %w", err)
	}
	key := &rsa.PublicKey{N: new(big.Int).SetBytes(n)}
	if key.N.BitLen() < minKeyBits {
		return nil, fmt.Errorf("only %d bits", key.N.BitLen())
	}
	value := new(big.Int).SetBytes(e)
	if !value.IsInt64() || value.Int64() < 3 || value.Int64() > maxExponent || value.Bit(0) == 0 {
		return nil, fmt.Errorf("exponent out of range")
	}
	key.E = int(value.Int64())
	return key, nil
}

func parseECP256(xEnc, yEnc string) (*ecdsa.PublicKey, error) {
	xb, err := base64.RawURLEncoding.DecodeString(xEnc)
	if err != nil {
		return nil, fmt.Errorf("x: %w", err)
	}
	yb, err := base64.RawURLEncoding.DecodeString(yEnc)
	if err != nil {
		return nil, fmt.Errorf("y: %w", err)
	}
	if len(xb) != 32 || len(yb) != 32 {
		return nil, fmt.Errorf("unexpected coordinate length")
	}
	// ParseUncompressedPublicKey (Go 1.25+) validates curve membership safely.
	uncompressed := make([]byte, 1+len(xb)+len(yb))
	uncompressed[0] = 0x04
	copy(uncompressed[1:], xb)
	copy(uncompressed[1+len(xb):], yb)
	key, err := ecdsa.ParseUncompressedPublicKey(elliptic.P256(), uncompressed)
	if err != nil {
		return nil, fmt.Errorf("point not on P-256: %w", err)
	}
	return key, nil
}
