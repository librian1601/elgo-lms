package oidcclient_test

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"encoding/base64"
	"encoding/json"
	"errors"
	"math/big"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"

	"github.com/librian1601/elgo-lms/backend/internal/platform/googleoidc"
	"github.com/librian1601/elgo-lms/backend/internal/platform/oidcclient"
)

type mockOIDC struct {
	server        *httptest.Server
	rsaKey        *rsa.PrivateKey
	ecKey         *ecdsa.PrivateKey
	kid           string
	useEC         bool
	claimsMutator func(jwt.MapClaims)
	signerKey     any
	signingMethod jwt.SigningMethod
	userInfo      map[string]any
}

func startMockOIDC(t *testing.T) *mockOIDC {
	t.Helper()
	rsaKey, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("rsa key: %v", err)
	}
	ecKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatalf("ec key: %v", err)
	}
	m := &mockOIDC{
		rsaKey: rsaKey, ecKey: ecKey, kid: "key-1",
	}
	writeJSON := func(w http.ResponseWriter, payload any) {
		if encErr := json.NewEncoder(w).Encode(payload); encErr != nil {
			t.Errorf("encode json: %v", encErr)
		}
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/.well-known/openid-configuration", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, map[string]any{
			"issuer":                 m.server.URL,
			"authorization_endpoint": m.server.URL + "/authorize",
			"token_endpoint":         m.server.URL + "/token",
			"jwks_uri":               m.server.URL + "/jwks",
			"userinfo_endpoint":      m.server.URL + "/userinfo",
		})
	})
	mux.HandleFunc("/jwks", func(w http.ResponseWriter, _ *http.Request) {
		rsaJWK := map[string]any{
			"kty": "RSA", "use": "sig", "alg": "RS256", "kid": m.kid,
			"n": base64.RawURLEncoding.EncodeToString(m.rsaKey.N.Bytes()),
			"e": base64.RawURLEncoding.EncodeToString(big.NewInt(int64(m.rsaKey.E)).Bytes()),
		}
		ecBytes, ecErr := m.ecKey.PublicKey.Bytes()
		if ecErr != nil {
			t.Errorf("ec bytes: %v", ecErr)
			return
		}
		ecJWK := map[string]any{
			"kty": "EC", "use": "sig", "alg": "ES256", "crv": "P-256", "kid": "ec-1",
			"x": base64.RawURLEncoding.EncodeToString(ecBytes[1:33]),
			"y": base64.RawURLEncoding.EncodeToString(ecBytes[33:65]),
		}
		writeJSON(w, map[string]any{"keys": []any{rsaJWK, ecJWK}})
	})
	mux.HandleFunc("/token", func(w http.ResponseWriter, r *http.Request) {
		if parseErr := r.ParseForm(); parseErr != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		if r.Form.Get("code") == "bad-code" {
			w.WriteHeader(http.StatusBadRequest)
			writeJSON(w, map[string]string{"error": "invalid_grant"})
			return
		}
		nonce := r.Form.Get("code") // test embeds expected nonce as code for simplicity
		claims := jwt.MapClaims{
			"iss":                m.server.URL,
			"sub":                "oidc-sub-42",
			"aud":                "client-1",
			"exp":                time.Now().Add(time.Hour).Unix(),
			"iat":                time.Now().Unix(),
			"nonce":              nonce,
			"email":              "siti@campus.edu",
			"email_verified":     true,
			"preferred_username": "siti.rahma",
			"given_name":         "Siti",
			"family_name":        "Rahma",
		}
		if m.claimsMutator != nil {
			m.claimsMutator(claims)
		}
		method := m.signingMethod
		key := m.signerKey
		kid := m.kid
		if method == nil {
			if m.useEC {
				method, key, kid = jwt.SigningMethodES256, m.ecKey, "ec-1"
			} else {
				method, key = jwt.SigningMethodRS256, m.rsaKey
			}
		}
		tok := jwt.NewWithClaims(method, claims)
		tok.Header["kid"] = kid
		signed, signErr := tok.SignedString(key)
		if signErr != nil {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		writeJSON(w, map[string]any{
			"id_token":     signed,
			"access_token": "acc-123",
		})
	})
	mux.HandleFunc("/userinfo", func(w http.ResponseWriter, _ *http.Request) {
		if m.userInfo == nil {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		writeJSON(w, m.userInfo)
	})
	m.server = httptest.NewServer(mux)
	t.Cleanup(m.server.Close)
	return m
}

func TestOIDCAuthURLIdentifyAndDiscovery(t *testing.T) {
	t.Parallel()
	mock := startMockOIDC(t)
	client := oidcclient.New(oidcclient.Options{})

	res, err := client.TestDiscovery(t.Context(), mock.server.URL)
	if err != nil || res.Issuer != mock.server.URL || res.KeyCount != 2 {
		t.Fatalf("TestDiscovery = %+v, %v", res, err)
	}

	verifier, err := googleoidc.NewSecret()
	if err != nil {
		t.Fatalf("NewSecret: %v", err)
	}
	authURL, err := client.AuthURL(t.Context(), oidcclient.AuthRequest{
		IssuerURL: mock.server.URL, ClientID: "client-1", RedirectURI: "https://lms.test/cb",
		Scopes: "openid email profile", State: "st-1", Nonce: "nonce-1", CodeVerifier: verifier,
	})
	if err != nil {
		t.Fatalf("AuthURL: %v", err)
	}
	parsed, err := url.Parse(authURL)
	if err != nil || parsed.Query().Get("code_challenge_method") != "S256" || parsed.Query().Get("nonce") != "nonce-1" {
		t.Fatalf("unexpected authURL: %s", authURL)
	}

	// RS256 happy path
	id, err := client.Identify(t.Context(), oidcclient.Exchange{
		IssuerURL: mock.server.URL, ClientID: "client-1", ClientSecret: "sec-1",
		RedirectURI: "https://lms.test/cb", CodeVerifier: verifier, Code: "nonce-1", Nonce: "nonce-1",
	})
	if err != nil {
		t.Fatalf("Identify RS256: %v", err)
	}
	if id.Subject != "oidc-sub-42" || id.Email != "siti@campus.edu" || id.PreferredUsername != "siti.rahma" {
		t.Fatalf("identity = %+v", id)
	}

	// ES256 happy path
	mock.useEC = true
	idEC, err := client.Identify(t.Context(), oidcclient.Exchange{
		IssuerURL: mock.server.URL, ClientID: "client-1", ClientSecret: "sec-1",
		RedirectURI: "https://lms.test/cb", CodeVerifier: verifier, Code: "nonce-2", Nonce: "nonce-2",
	})
	if err != nil || idEC.Subject != "oidc-sub-42" {
		t.Fatalf("Identify ES256 = %+v, %v", idEC, err)
	}
}

func TestOIDCRejections(t *testing.T) {
	t.Parallel()
	rogueRSA, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("rogue key: %v", err)
	}

	cases := []struct {
		name    string
		setup   func(*mockOIDC)
		code    string
		nonce   string
		wantErr error
	}{
		{
			name:    "unverified email",
			setup:   func(m *mockOIDC) { m.claimsMutator = func(c jwt.MapClaims) { c["email_verified"] = false } },
			code:    "n1",
			nonce:   "n1",
			wantErr: oidcclient.ErrEmailUnverified,
		},
		{
			name:    "string true email_verified rejected",
			setup:   func(m *mockOIDC) { m.claimsMutator = func(c jwt.MapClaims) { c["email_verified"] = "true" } },
			code:    "n1",
			nonce:   "n1",
			wantErr: oidcclient.ErrEmailUnverified,
		},
		{
			name:    "wrong nonce",
			setup:   func(_ *mockOIDC) {},
			code:    "other-nonce",
			nonce:   "expected-nonce",
			wantErr: oidcclient.ErrInvalidToken,
		},
		{
			name:    "wrong issuer",
			setup:   func(m *mockOIDC) { m.claimsMutator = func(c jwt.MapClaims) { c["iss"] = "https://evil.example" } },
			code:    "n1",
			nonce:   "n1",
			wantErr: oidcclient.ErrInvalidToken,
		},
		{
			name: "expired token",
			setup: func(m *mockOIDC) {
				m.claimsMutator = func(c jwt.MapClaims) { c["exp"] = time.Now().Add(-time.Minute).Unix() }
			},
			code:    "n1",
			nonce:   "n1",
			wantErr: oidcclient.ErrInvalidToken,
		},
		{
			name: "forged signature",
			setup: func(m *mockOIDC) {
				m.signingMethod = jwt.SigningMethodRS256
				m.signerKey = rogueRSA
			},
			code:    "n1",
			nonce:   "n1",
			wantErr: oidcclient.ErrInvalidToken,
		},
		{
			name: "multi audience without matching azp",
			setup: func(m *mockOIDC) {
				m.claimsMutator = func(c jwt.MapClaims) { c["aud"] = []string{"client-1", "other"} }
			},
			code:    "n1",
			nonce:   "n1",
			wantErr: oidcclient.ErrInvalidToken,
		},
		{
			name:    "provider rejected code",
			setup:   func(_ *mockOIDC) {},
			code:    "bad-code",
			nonce:   "n1",
			wantErr: oidcclient.ErrRejected,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			mock := startMockOIDC(t)
			tc.setup(mock)
			client := oidcclient.New(oidcclient.Options{})
			_, err := client.Identify(t.Context(), oidcclient.Exchange{
				IssuerURL: mock.server.URL, ClientID: "client-1", ClientSecret: "sec-1",
				RedirectURI: "https://lms.test/cb", CodeVerifier: "v", Code: tc.code, Nonce: tc.nonce,
			})
			if !errors.Is(err, tc.wantErr) {
				t.Errorf("err = %v, want %v", err, tc.wantErr)
			}
		})
	}
}

func TestOIDCUserInfoFallback(t *testing.T) {
	t.Parallel()
	mock := startMockOIDC(t)
	mock.claimsMutator = func(c jwt.MapClaims) {
		delete(c, "email")
		delete(c, "email_verified")
		delete(c, "given_name")
	}
	mock.userInfo = map[string]any{
		"sub":            "oidc-sub-42",
		"email":          "fallback@campus.edu",
		"email_verified": true,
		"given_name":     "Budi",
		"family_name":    "Santoso",
	}
	client := oidcclient.New(oidcclient.Options{})
	id, err := client.Identify(t.Context(), oidcclient.Exchange{
		IssuerURL: mock.server.URL, ClientID: "client-1", ClientSecret: "sec-1",
		RedirectURI: "https://lms.test/cb", CodeVerifier: "v", Code: "n-ui", Nonce: "n-ui",
	})
	if err != nil {
		t.Fatalf("Identify with UserInfo fallback: %v", err)
	}
	if id.Email != "fallback@campus.edu" || !strings.EqualFold(id.GivenName, "Budi") {
		t.Fatalf("unexpected identity: %+v", id)
	}
}
