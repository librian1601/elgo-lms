// Package googleoidc is a small OAuth 2 / OpenID Connect client for signing in
// with Google: the authorization code flow with PKCE, and the verification of
// the ID token against Google's published keys.
//
// It keeps no session state and never logs or returns a code, a client secret
// or a token.
package googleoidc

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
)

const (
	scope = "openid email profile"
	// requestTimeout bounds each request to Google, waiting for one included.
	requestTimeout = 10 * time.Second
	// maxResponseBytes is far above what Google answers with.
	maxResponseBytes = 1 << 20
	// randomBytes is the size of a state, a nonce and a code verifier.
	randomBytes = 32
)

var (
	// ErrUnavailable reports that Google did not answer, or not usefully.
	ErrUnavailable = errors.New("googleoidc: google is unavailable")
	// ErrRejected reports that Google refused the code or the client.
	ErrRejected = errors.New("googleoidc: google rejected the exchange")
	// ErrInvalidToken reports an ID token that does not prove who signed in.
	ErrInvalidToken = errors.New("googleoidc: invalid id token")
	// ErrEmailUnverified reports a valid ID token whose email address Google has
	// not verified.
	ErrEmailUnverified = errors.New("googleoidc: email address is not verified")
)

// oauthErrorPattern matches the error codes of RFC 6749, which are safe to log.
var oauthErrorPattern = regexp.MustCompile(`^[a-z_]{1,64}$`)

// Endpoints are the addresses of the provider. Tests replace them with a local
// server.
type Endpoints struct {
	AuthURL  string
	TokenURL string
	JWKSURL  string
}

// GoogleEndpoints returns the addresses in Google's discovery document,
// https://accounts.google.com/.well-known/openid-configuration.
func GoogleEndpoints() Endpoints {
	return Endpoints{
		AuthURL:  "https://accounts.google.com/o/oauth2/v2/auth",
		TokenURL: "https://oauth2.googleapis.com/token", // #nosec G101 -- an address, not a credential
		JWKSURL:  "https://www.googleapis.com/oauth2/v3/certs",
	}
}

// Options configures a Client. The zero value talks to Google.
type Options struct {
	// Endpoints that are empty are Google's.
	Endpoints Endpoints
	// Now is time.Now when nil.
	Now func() time.Time
}

// Client talks to Google. It is safe for concurrent use.
type Client struct {
	endpoints Endpoints
	http      *http.Client
	now       func() time.Time
	keys      *keySet
}

// New creates a Client. It connects to nothing yet.
func New(opts Options) *Client {
	endpoints, defaults := opts.Endpoints, GoogleEndpoints()
	if endpoints.AuthURL == "" {
		endpoints.AuthURL = defaults.AuthURL
	}
	if endpoints.TokenURL == "" {
		endpoints.TokenURL = defaults.TokenURL
	}
	if endpoints.JWKSURL == "" {
		endpoints.JWKSURL = defaults.JWKSURL
	}
	now := opts.Now
	if now == nil {
		now = time.Now
	}
	c := &Client{
		endpoints: endpoints,
		http: &http.Client{
			Timeout: requestTimeout,
			// Neither endpoint redirects, and the client secret must not follow.
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
		now: now,
	}
	c.keys = newKeySet(c.fetchKeys, now)
	return c
}

// NewSecret returns 32 random bytes in URL-safe base64, for a state, a nonce or
// a code verifier.
func NewSecret() (string, error) {
	buf := make([]byte, randomBytes)
	if _, err := rand.Read(buf); err != nil {
		return "", fmt.Errorf("googleoidc.NewSecret: %w", err)
	}
	return base64.RawURLEncoding.EncodeToString(buf), nil
}

// Challenge is the S256 code challenge of a PKCE code verifier.
func Challenge(verifier string) string {
	sum := sha256.Sum256([]byte(verifier))
	return base64.RawURLEncoding.EncodeToString(sum[:])
}

// AuthRequest is what AuthURL asks Google for.
type AuthRequest struct {
	ClientID     string
	RedirectURI  string
	State        string
	Nonce        string
	CodeVerifier string
}

// AuthURL returns the page at Google where the user signs in. It holds the
// challenge of the code verifier, not the verifier.
func (c *Client) AuthURL(request AuthRequest) string {
	query := url.Values{
		"client_id":             {request.ClientID},
		"redirect_uri":          {request.RedirectURI},
		"response_type":         {"code"},
		"scope":                 {scope},
		"state":                 {request.State},
		"nonce":                 {request.Nonce},
		"code_challenge":        {Challenge(request.CodeVerifier)},
		"code_challenge_method": {"S256"},
		"prompt":                {"select_account"},
	}
	return c.endpoints.AuthURL + "?" + query.Encode()
}

// Exchange is what Identify needs to redeem an authorization code.
type Exchange struct {
	ClientID     string
	ClientSecret string
	// RedirectURI and CodeVerifier must be those of the AuthRequest.
	RedirectURI  string
	CodeVerifier string
	Code         string
	// Nonce must be in the ID token, which ties it to the AuthRequest.
	Nonce string
}

// Identify redeems the code and returns who signed in, once the ID token is
// verified.
func (c *Client) Identify(ctx context.Context, exchange Exchange) (Identity, error) {
	rawToken, err := c.redeem(ctx, exchange)
	if err != nil {
		return Identity{}, fmt.Errorf("googleoidc.Identify: %w", err)
	}
	identity, err := c.verify(ctx, rawToken, exchange.ClientID, exchange.Nonce)
	if err != nil {
		return Identity{}, fmt.Errorf("googleoidc.Identify: %w", err)
	}
	return identity, nil
}

// redeem exchanges the code for an ID token. The access token that comes with it
// is not used.
func (c *Client) redeem(ctx context.Context, exchange Exchange) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, requestTimeout)
	defer cancel()
	form := url.Values{
		"grant_type":    {"authorization_code"},
		"code":          {exchange.Code},
		"code_verifier": {exchange.CodeVerifier},
		"client_id":     {exchange.ClientID},
		"client_secret": {exchange.ClientSecret},
		"redirect_uri":  {exchange.RedirectURI},
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, c.endpoints.TokenURL, strings.NewReader(form.Encode()))
	if err != nil {
		return "", fmt.Errorf("token request: %w", err)
	}
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	status, body, err := c.do(request)
	if err != nil {
		return "", fmt.Errorf("token request: %w", err)
	}
	if status != http.StatusOK {
		if status >= http.StatusBadRequest && status < http.StatusInternalServerError && status != http.StatusTooManyRequests {
			return "", fmt.Errorf("token request: status %d, %s: %w", status, oauthError(body), ErrRejected)
		}
		return "", fmt.Errorf("token request: status %d: %w", status, ErrUnavailable)
	}
	var answer struct {
		IDToken string `json:"id_token"`
	}
	if err = json.Unmarshal(body, &answer); err != nil {
		return "", fmt.Errorf("token response: not the JSON expected: %w", ErrUnavailable)
	}
	if answer.IDToken == "" {
		return "", fmt.Errorf("token response: no id token: %w", ErrInvalidToken)
	}
	return answer.IDToken, nil
}

// do sends a request and reads its answer, whatever the status. Its errors name
// neither the form nor the answer.
func (c *Client) do(request *http.Request) (status int, body []byte, err error) {
	request.Header.Set("Accept", "application/json")
	response, err := c.http.Do(request)
	if err != nil {
		return 0, nil, fmt.Errorf("%w: %w", ErrUnavailable, err)
	}
	body, err = io.ReadAll(io.LimitReader(response.Body, maxResponseBytes))
	if closeErr := response.Body.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return 0, nil, fmt.Errorf("%w: read answer: %w", ErrUnavailable, err)
	}
	return response.StatusCode, body, nil
}

// oauthError is the error code of a refusal, such as invalid_client or
// redirect_uri_mismatch: it tells an administrator what to correct.
func oauthError(body []byte) string {
	var answer struct {
		Error string `json:"error"`
	}
	if err := json.Unmarshal(body, &answer); err != nil || !oauthErrorPattern.MatchString(answer.Error) {
		return "no error code"
	}
	return answer.Error
}
