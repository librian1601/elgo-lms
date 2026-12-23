package googleoidc

import (
	"context"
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
	// keysMaxAge bounds how long a key Google has withdrawn is still accepted.
	// Google rotates its keys every few days.
	keysMaxAge = time.Hour
	// minKeyBits refuses keys too short to be Google's.
	minKeyBits = 2048
	// maxExponent is the largest public exponent crypto/rsa accepts.
	maxExponent = 1<<31 - 1
)

type keyMap map[string]*rsa.PublicKey

// keySet caches the public keys of the provider. It fetches them again when a
// token names a key it does not know, and when they are older than keysMaxAge.
type keySet struct {
	fetch func(context.Context) (keyMap, error)
	now   func() time.Time
	// fetching holds one fetch at a time: a class that signs in at once waits
	// for a single answer.
	fetching chan struct{}

	mu        sync.RWMutex
	keys      keyMap
	fetchedAt time.Time
}

func newKeySet(fetch func(context.Context) (keyMap, error), now func() time.Time) *keySet {
	return &keySet{fetch: fetch, now: now, fetching: make(chan struct{}, 1)}
}

// get returns the key named kid, or ErrInvalidToken if the provider has none.
func (s *keySet) get(ctx context.Context, kid string) (*rsa.PublicKey, error) {
	if key, known := s.cached(kid); known {
		return key, nil
	}
	ctx, cancel := context.WithTimeout(ctx, requestTimeout)
	defer cancel()
	select {
	case s.fetching <- struct{}{}:
		defer func() { <-s.fetching }()
	case <-ctx.Done():
		return nil, fmt.Errorf("wait for keys: %w: %w", ErrUnavailable, ctx.Err())
	}
	// Whoever held the slot may just have fetched it.
	if key, known := s.cached(kid); known {
		return key, nil
	}
	keys, err := s.fetch(ctx)
	if err != nil {
		return nil, err
	}
	s.mu.Lock()
	s.keys, s.fetchedAt = keys, s.now()
	s.mu.Unlock()
	if key, known := keys[kid]; known {
		return key, nil
	}
	return nil, fmt.Errorf("unknown key: %w", ErrInvalidToken)
}

func (s *keySet) cached(kid string) (*rsa.PublicKey, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.now().Sub(s.fetchedAt) >= keysMaxAge {
		return nil, false
	}
	key, known := s.keys[kid]
	return key, known
}

// fetchKeys downloads the JSON Web Key Set of the provider.
func (c *Client) fetchKeys(ctx context.Context) (keyMap, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, c.endpoints.JWKSURL, http.NoBody)
	if err != nil {
		return nil, fmt.Errorf("fetch keys: %w", err)
	}
	status, body, err := c.do(request)
	if err != nil {
		return nil, fmt.Errorf("fetch keys: %w", err)
	}
	if status != http.StatusOK {
		return nil, fmt.Errorf("fetch keys: status %d: %w", status, ErrUnavailable)
	}
	keys, err := parseKeys(body)
	if err != nil {
		return nil, fmt.Errorf("fetch keys: %w: %w", ErrUnavailable, err)
	}
	return keys, nil
}

// parseKeys reads the RSA signing keys of a JSON Web Key Set, and skips every
// other key.
func parseKeys(body []byte) (keyMap, error) {
	var set struct {
		Keys []struct {
			Kty string `json:"kty"`
			Use string `json:"use"`
			Alg string `json:"alg"`
			Kid string `json:"kid"`
			N   string `json:"n"`
			E   string `json:"e"`
		} `json:"keys"`
	}
	if err := json.Unmarshal(body, &set); err != nil {
		return nil, fmt.Errorf("not a key set: %w", err)
	}
	keys := keyMap{}
	for _, jwk := range set.Keys {
		if jwk.Kty != "RSA" || jwk.Kid == "" || (jwk.Use != "" && jwk.Use != "sig") ||
			(jwk.Alg != "" && jwk.Alg != signingMethod.Alg()) {
			continue
		}
		key, err := parseRSA(jwk.N, jwk.E)
		if err != nil {
			return nil, fmt.Errorf("key %q: %w", jwk.Kid, err)
		}
		keys[jwk.Kid] = key
	}
	if len(keys) == 0 {
		return nil, fmt.Errorf("no %s keys", signingMethod.Alg())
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
