// Package oidctest plays Google for tests, on a loopback port: the token and the
// key endpoint, with ID tokens that are really signed.
package oidctest

import (
	"crypto/rand"
	"crypto/rsa"
	"encoding/base64"
	"encoding/json"
	"math/big"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"

	"github.com/librian1601/elgo-lms/backend/internal/platform/googleoidc"
)

// The client that tests register at this Google.
const (
	ClientID     = "test-client.apps.example.test"
	ClientSecret = "test-client-secret" // #nosec G101 -- a test value

	issuer = "https://accounts.google.com"
)

// User is an account at this Google.
type User struct {
	Subject    string
	Email      string
	GivenName  string
	FamilyName string
	Name       string
}

// Tamper changes the ID token of one sign-in.
type Tamper struct {
	// Claims changes the claims before they are signed.
	Claims func(claims jwt.MapClaims)
	// Forge signs with a key that Google does not publish, under the name of the
	// one it does.
	Forge bool
	// Method replaces RS256; the token is then signed with the public key as an
	// HMAC secret, or not at all.
	Method jwt.SigningMethod
}

type grant struct {
	request url.Values
	user    User
	tamper  Tamper
}

// Google is a running provider.
type Google struct {
	Endpoints googleoidc.Endpoints

	mu       sync.Mutex
	key      *rsa.PrivateKey
	kid      string
	codes    map[string]grant
	issued   int
	fetches  int
	failWith int
}

// Start runs a provider until the test ends.
func Start(t testing.TB) *Google {
	t.Helper()
	g := &Google{codes: map[string]grant{}}
	g.Rotate(t)
	mux := http.NewServeMux()
	mux.HandleFunc("POST /token", g.token)
	mux.HandleFunc("GET /keys", g.keys)
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)
	g.Endpoints = googleoidc.Endpoints{
		AuthURL: server.URL + "/auth", TokenURL: server.URL + "/token", JWKSURL: server.URL + "/keys",
	}
	return g
}

// Rotate replaces the signing key by one with another name.
func (g *Google) Rotate(t testing.TB) {
	t.Helper()
	key := newKey(t)
	g.mu.Lock()
	defer g.mu.Unlock()
	g.issued++
	g.key, g.kid = key, "key-"+strconv.Itoa(g.issued)
}

func newKey(t testing.TB) *rsa.PrivateKey {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("oidctest: generate key: %v", err)
	}
	return key
}

// FailWith makes both endpoints answer with a status; 0 has them work again.
func (g *Google) FailWith(status int) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.failWith = status
}

// KeyFetches counts how often the keys were downloaded.
func (g *Google) KeyFetches() int {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.fetches
}

// SignIn is user agreeing at the page that authURL opens. It returns where Google
// sends the browser: the redirect URI, with a code and the state.
func (g *Google) SignIn(t testing.TB, authURL string, user User, tamper Tamper) *url.URL {
	t.Helper()
	page, err := url.Parse(authURL)
	if err != nil {
		t.Fatalf("oidctest: %v", err)
	}
	request := page.Query()
	page.RawQuery = ""
	if page.String() != g.Endpoints.AuthURL {
		t.Fatalf("oidctest: sent to %s, want %s", page, g.Endpoints.AuthURL)
	}
	for name, want := range map[string]string{
		"client_id": ClientID, "response_type": "code", "scope": "openid email profile",
		"code_challenge_method": "S256", "prompt": "select_account",
	} {
		if got := request.Get(name); got != want {
			t.Errorf("oidctest: %s = %q, want %q", name, got, want)
		}
	}
	for _, name := range []string{"state", "nonce", "code_challenge"} {
		if raw, decodeErr := base64.RawURLEncoding.DecodeString(request.Get(name)); decodeErr != nil || len(raw) != 32 {
			t.Errorf("oidctest: %s = %q, want 32 bytes in base64url", name, request.Get(name))
		}
	}
	if request.Has("code_verifier") || request.Has("client_secret") {
		t.Error("oidctest: a secret is in the address")
	}
	back, err := url.Parse(request.Get("redirect_uri"))
	if err != nil {
		t.Fatalf("oidctest: redirect_uri: %v", err)
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	g.issued++
	code := "code-" + strconv.Itoa(g.issued)
	g.codes[code] = grant{request: request, user: user, tamper: tamper}
	back.RawQuery = url.Values{"state": {request.Get("state")}, "code": {code}, "scope": {"openid"}}.Encode()
	return back
}

// token redeems a code once, for the client it was made for and with the
// verifier of its challenge.
func (g *Google) token(w http.ResponseWriter, r *http.Request) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.failWith != 0 {
		w.WriteHeader(g.failWith)
		return
	}
	if err := r.ParseForm(); err != nil {
		refuse(w, http.StatusBadRequest, "invalid_request")
		return
	}
	form := r.PostForm
	if form.Get("client_id") != ClientID || form.Get("client_secret") != ClientSecret {
		refuse(w, http.StatusUnauthorized, "invalid_client")
		return
	}
	granted, known := g.codes[form.Get("code")]
	delete(g.codes, form.Get("code"))
	if !known || form.Get("grant_type") != "authorization_code" ||
		form.Get("redirect_uri") != granted.request.Get("redirect_uri") ||
		googleoidc.Challenge(form.Get("code_verifier")) != granted.request.Get("code_challenge") {
		refuse(w, http.StatusBadRequest, "invalid_grant")
		return
	}
	signed, err := g.sign(granted)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	answer(w, map[string]any{
		"access_token": "google-access-token", "expires_in": 3599, "token_type": "Bearer", "id_token": signed,
	})
}

func (g *Google) sign(granted grant) (string, error) {
	now := time.Now()
	claims := jwt.MapClaims{
		"iss": issuer, "aud": ClientID, "azp": ClientID, "sub": granted.user.Subject,
		"email": granted.user.Email, "email_verified": true,
		"given_name": granted.user.GivenName, "family_name": granted.user.FamilyName, "name": granted.user.Name,
		"nonce": granted.request.Get("nonce"), "iat": now.Unix(), "exp": now.Add(time.Hour).Unix(),
	}
	if granted.tamper.Claims != nil {
		granted.tamper.Claims(claims)
	}
	method, key := jwt.SigningMethod(jwt.SigningMethodRS256), any(g.key)
	switch {
	case granted.tamper.Method == jwt.SigningMethodNone:
		method, key = granted.tamper.Method, jwt.UnsafeAllowNoneSignatureType
	case granted.tamper.Method != nil:
		method, key = granted.tamper.Method, g.key.N.Bytes()
	case granted.tamper.Forge:
		forged, err := rsa.GenerateKey(rand.Reader, 2048)
		if err != nil {
			return "", err
		}
		key = forged
	}
	token := jwt.NewWithClaims(method, claims)
	token.Header["kid"] = g.kid
	return token.SignedString(key)
}

// keys publishes the current key, among others that are not for signing.
func (g *Google) keys(w http.ResponseWriter, _ *http.Request) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.fetches++
	if g.failWith != 0 {
		w.WriteHeader(g.failWith)
		return
	}
	answer(w, map[string]any{"keys": []map[string]string{
		{"kty": "EC", "kid": "elliptic", "use": "sig", "alg": "ES256"},
		{"kty": "RSA", "kid": "encryption", "use": "enc", "n": "AQAB", "e": "AQAB"},
		{
			"kty": "RSA", "kid": g.kid, "use": "sig", "alg": "RS256",
			"n": base64.RawURLEncoding.EncodeToString(g.key.N.Bytes()),
			"e": base64.RawURLEncoding.EncodeToString(big.NewInt(int64(g.key.E)).Bytes()),
		},
	}})
}

func refuse(w http.ResponseWriter, status int, code string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	answer(w, map[string]string{"error": code, "error_description": "said the test provider"})
}

func answer(w http.ResponseWriter, body any) {
	if err := json.NewEncoder(w).Encode(body); err != nil {
		// The client went away; its test fails by itself.
		return
	}
}
