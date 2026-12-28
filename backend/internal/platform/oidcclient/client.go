// Package oidcclient implements a generic OpenID Connect 1.0 Authorization Code
// + PKCE (S256) client with Discovery, JWKS caching (RS256/RS384/RS512/ES256),
// strict ID token claim verification, and optional UserInfo fallback.
//
// It keeps no session state and never logs or returns authorization codes,
// client secrets, or tokens.
package oidcclient

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/librian1601/elgo-lms/backend/internal/platform/googleoidc"
)

const (
	requestTimeout   = 10 * time.Second
	discoveryMaxAge  = 15 * time.Minute
	maxResponseBytes = 1 << 20
	defaultScopes    = "openid email profile"
)

var (
	// ErrUnavailable reports that the OIDC provider could not be reached or
	// returned a malformed or 5xx response.
	ErrUnavailable = errors.New("oidcclient: provider unavailable")
	// ErrRejected reports that the OIDC provider rejected the client or code.
	ErrRejected = errors.New("oidcclient: provider rejected exchange")
	// ErrInvalidToken reports an ID token with invalid signature or claims.
	ErrInvalidToken = errors.New("oidcclient: invalid id token")
	// ErrEmailUnverified reports an ID token whose email is missing or not verified.
	ErrEmailUnverified = errors.New("oidcclient: email address is not verified")
	// ErrDiscoveryInvalid reports an invalid OIDC discovery document.
	ErrDiscoveryInvalid = errors.New("oidcclient: invalid discovery document")
)

var oauthErrorPattern = regexp.MustCompile(`^[a-z0-9_]{1,64}$`)

// DiscoveryDocument holds the endpoints published by /.well-known/openid-configuration.
type DiscoveryDocument struct {
	Issuer                string `json:"issuer"`
	AuthorizationEndpoint string `json:"authorization_endpoint"`
	TokenEndpoint         string `json:"token_endpoint"`
	JWKSURI               string `json:"jwks_uri"`
	UserInfoEndpoint      string `json:"userinfo_endpoint"`
}

// DiscoveryTestResult summarizes a live connectivity test against an OIDC issuer.
type DiscoveryTestResult struct {
	Issuer   string
	KeyCount int
}

// Options configures a Client.
type Options struct {
	// Now defaults to time.Now when nil.
	Now func() time.Time
	// HTTPClient is optional; when nil, a hardened client with 10s timeout and
	// redirect suppression is created.
	HTTPClient *http.Client
}

type cachedDiscovery struct {
	doc       DiscoveryDocument
	fetchedAt time.Time
}

// Client talks to arbitrary OpenID Connect 1.0 providers discovered dynamically.
// It is safe for concurrent use.
type Client struct {
	http *http.Client
	now  func() time.Time

	discMu    sync.RWMutex
	discovery map[string]cachedDiscovery

	keysMu  sync.Mutex
	keySets map[string]*keySet
}

// New creates a generic OIDC Client.
func New(opts Options) *Client {
	now := opts.Now
	if now == nil {
		now = time.Now
	}
	httpClient := opts.HTTPClient
	if httpClient == nil {
		httpClient = &http.Client{
			Timeout: requestTimeout,
			// Never follow redirects when sending client secrets or bearer tokens.
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		}
	}
	return &Client{
		http:      httpClient,
		now:       now,
		discovery: map[string]cachedDiscovery{},
		keySets:   map[string]*keySet{},
	}
}

// AuthRequest holds the parameters to start an OIDC authorization flow.
type AuthRequest struct {
	IssuerURL    string
	ClientID     string
	RedirectURI  string
	Scopes       string
	State        string
	Nonce        string
	CodeVerifier string
}

// AuthURL resolves the provider's authorization endpoint via Discovery and
// returns the redirect URL carrying PKCE S256 challenge, state, and nonce.
func (c *Client) AuthURL(ctx context.Context, req AuthRequest) (string, error) {
	doc, err := c.discover(ctx, req.IssuerURL, false)
	if err != nil {
		return "", fmt.Errorf("oidcclient.AuthURL: %w", err)
	}
	scopes := strings.TrimSpace(req.Scopes)
	if scopes == "" {
		scopes = defaultScopes
	}
	query := url.Values{
		"client_id":             {req.ClientID},
		"redirect_uri":          {req.RedirectURI},
		"response_type":         {"code"},
		"scope":                 {scopes},
		"state":                 {req.State},
		"nonce":                 {req.Nonce},
		"code_challenge":        {googleoidc.Challenge(req.CodeVerifier)},
		"code_challenge_method": {"S256"},
	}
	sep := "?"
	if strings.Contains(doc.AuthorizationEndpoint, "?") {
		sep = "&"
	}
	return doc.AuthorizationEndpoint + sep + query.Encode(), nil
}

// Exchange holds the inputs for redeeming an OIDC authorization code.
type Exchange struct {
	IssuerURL    string
	ClientID     string
	ClientSecret string
	RedirectURI  string
	CodeVerifier string
	Code         string
	Nonce        string
}

// Identify exchanges the authorization code, verifies the ID token against the
// provider's JWKS, and returns the verified identity.
func (c *Client) Identify(ctx context.Context, exchange Exchange) (Identity, error) {
	doc, err := c.discover(ctx, exchange.IssuerURL, false)
	if err != nil {
		return Identity{}, fmt.Errorf("oidcclient.Identify: %w", err)
	}
	tokens, err := c.redeem(ctx, doc.TokenEndpoint, exchange)
	if err != nil {
		return Identity{}, fmt.Errorf("oidcclient.Identify: %w", err)
	}
	identity, verifiedInToken, err := c.verify(ctx, doc, tokens.IDToken, exchange.ClientID, exchange.Nonce)
	if err != nil {
		return Identity{}, fmt.Errorf("oidcclient.Identify: %w", err)
	}
	// If email or names were omitted from the ID token (some providers put
	// profile/email claims only on UserInfo), fetch UserInfo when available.
	if (!verifiedInToken || identity.Email == "" || (identity.GivenName == "" && identity.FamilyName == "" && identity.Name == "")) &&
		doc.UserInfoEndpoint != "" && tokens.AccessToken != "" {
		info, infoErr := c.fetchUserInfo(ctx, doc.UserInfoEndpoint, tokens.AccessToken)
		if infoErr == nil && info.Sub == identity.Subject {
			if identity.Email == "" && info.Email != "" {
				identity.Email = info.Email
				verifiedInToken = string(info.EmailVerified) == "true"
			} else if !verifiedInToken && info.Email != "" && strings.EqualFold(info.Email, identity.Email) && string(info.EmailVerified) == "true" {
				verifiedInToken = true
			}
			if identity.PreferredUsername == "" {
				identity.PreferredUsername = info.PreferredUsername
			}
			if identity.GivenName == "" {
				identity.GivenName = info.GivenName
			}
			if identity.FamilyName == "" {
				identity.FamilyName = info.FamilyName
			}
			if identity.Name == "" {
				identity.Name = info.Name
			}
		}
	}
	if identity.Email == "" || !verifiedInToken {
		return Identity{}, fmt.Errorf("oidcclient.Identify: %w", ErrEmailUnverified)
	}
	return identity, nil
}

// TestDiscovery fetches a fresh OIDC discovery document and JWKS from issuerURL
// to verify administrator configuration.
func (c *Client) TestDiscovery(ctx context.Context, issuerURL string) (DiscoveryTestResult, error) {
	doc, err := c.discover(ctx, issuerURL, true)
	if err != nil {
		return DiscoveryTestResult{}, fmt.Errorf("oidcclient.TestDiscovery: %w", err)
	}
	keys, err := c.fetchKeys(ctx, doc.JWKSURI)
	if err != nil {
		return DiscoveryTestResult{}, fmt.Errorf("oidcclient.TestDiscovery: %w", err)
	}
	return DiscoveryTestResult{Issuer: doc.Issuer, KeyCount: len(keys)}, nil
}

func normalizeIssuer(raw string) string {
	return strings.TrimRight(strings.TrimSpace(raw), "/")
}

func (c *Client) discover(ctx context.Context, rawIssuer string, bypassCache bool) (DiscoveryDocument, error) {
	issuer := normalizeIssuer(rawIssuer)
	if !isHTTPURL(issuer) {
		return DiscoveryDocument{}, fmt.Errorf("issuer url: %w", ErrDiscoveryInvalid)
	}
	if !bypassCache {
		c.discMu.RLock()
		cached, ok := c.discovery[issuer]
		c.discMu.RUnlock()
		if ok && c.now().Sub(cached.fetchedAt) < discoveryMaxAge {
			return cached.doc, nil
		}
	}

	reqCtx, cancel := context.WithTimeout(ctx, requestTimeout)
	defer cancel()
	wellKnown := issuer + "/.well-known/openid-configuration"
	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, wellKnown, http.NoBody)
	if err != nil {
		return DiscoveryDocument{}, fmt.Errorf("discovery request: %w: %w", ErrDiscoveryInvalid, err)
	}
	status, body, err := c.do(req)
	if err != nil {
		return DiscoveryDocument{}, fmt.Errorf("discovery: %w", err)
	}
	if status != http.StatusOK {
		return DiscoveryDocument{}, fmt.Errorf("discovery status %d: %w", status, ErrUnavailable)
	}
	var doc DiscoveryDocument
	if err = json.Unmarshal(body, &doc); err != nil {
		return DiscoveryDocument{}, fmt.Errorf("discovery json: %w: %w", ErrDiscoveryInvalid, err)
	}
	if err = validateDiscovery(issuer, doc); err != nil {
		return DiscoveryDocument{}, err
	}
	c.discMu.Lock()
	c.discovery[issuer] = cachedDiscovery{doc: doc, fetchedAt: c.now()}
	c.discMu.Unlock()
	return doc, nil
}

func validateDiscovery(expectedIssuer string, doc DiscoveryDocument) error {
	if normalizeIssuer(doc.Issuer) != expectedIssuer {
		return fmt.Errorf("issuer mismatch: %w", ErrDiscoveryInvalid)
	}
	if !isHTTPURL(doc.AuthorizationEndpoint) {
		return fmt.Errorf("invalid authorization_endpoint: %w", ErrDiscoveryInvalid)
	}
	if !isHTTPURL(doc.TokenEndpoint) {
		return fmt.Errorf("invalid token_endpoint: %w", ErrDiscoveryInvalid)
	}
	if !isHTTPURL(doc.JWKSURI) {
		return fmt.Errorf("invalid jwks_uri: %w", ErrDiscoveryInvalid)
	}
	if doc.UserInfoEndpoint != "" && !isHTTPURL(doc.UserInfoEndpoint) {
		return fmt.Errorf("invalid userinfo_endpoint: %w", ErrDiscoveryInvalid)
	}
	return nil
}

func isHTTPURL(raw string) bool {
	u, err := url.Parse(raw)
	return err == nil && (u.Scheme == "https" || u.Scheme == "http") && u.Host != ""
}

type tokenResponse struct {
	IDToken     string `json:"id_token"`
	AccessToken string `json:"access_token"`
}

func (c *Client) redeem(ctx context.Context, tokenEndpoint string, exchange Exchange) (tokenResponse, error) {
	reqCtx, cancel := context.WithTimeout(ctx, requestTimeout)
	defer cancel()
	form := url.Values{
		"grant_type":    {"authorization_code"},
		"code":          {exchange.Code},
		"code_verifier": {exchange.CodeVerifier},
		"client_id":     {exchange.ClientID},
		"redirect_uri":  {exchange.RedirectURI},
	}
	if exchange.ClientSecret != "" {
		form.Set("client_secret", exchange.ClientSecret)
	}
	req, err := http.NewRequestWithContext(reqCtx, http.MethodPost, tokenEndpoint, strings.NewReader(form.Encode()))
	if err != nil {
		return tokenResponse{}, fmt.Errorf("token request: %w", err)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	status, body, err := c.do(req)
	if err != nil {
		return tokenResponse{}, fmt.Errorf("token request: %w", err)
	}
	if status != http.StatusOK {
		if status >= http.StatusBadRequest && status < http.StatusInternalServerError && status != http.StatusTooManyRequests {
			return tokenResponse{}, fmt.Errorf("token request: status %d, %s: %w", status, oauthError(body), ErrRejected)
		}
		return tokenResponse{}, fmt.Errorf("token request: status %d: %w", status, ErrUnavailable)
	}
	var answer tokenResponse
	if err = json.Unmarshal(body, &answer); err != nil {
		return tokenResponse{}, fmt.Errorf("token response: invalid json: %w", ErrUnavailable)
	}
	if answer.IDToken == "" {
		return tokenResponse{}, fmt.Errorf("token response: missing id_token: %w", ErrInvalidToken)
	}
	return answer, nil
}

type userInfoResponse struct {
	Sub               string          `json:"sub"`
	Email             string          `json:"email"`
	EmailVerified     json.RawMessage `json:"email_verified"`
	PreferredUsername string          `json:"preferred_username"`
	GivenName         string          `json:"given_name"`
	FamilyName        string          `json:"family_name"`
	Name              string          `json:"name"`
}

func (c *Client) fetchUserInfo(ctx context.Context, endpoint, accessToken string) (userInfoResponse, error) {
	reqCtx, cancel := context.WithTimeout(ctx, requestTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, endpoint, http.NoBody)
	if err != nil {
		return userInfoResponse{}, err
	}
	req.Header.Set("Authorization", "Bearer "+accessToken)
	status, body, err := c.do(req)
	if err != nil || status != http.StatusOK {
		return userInfoResponse{}, ErrUnavailable
	}
	var info userInfoResponse
	if err = json.Unmarshal(body, &info); err != nil {
		return userInfoResponse{}, ErrUnavailable
	}
	return info, nil
}

func (c *Client) do(request *http.Request) (status int, body []byte, err error) {
	request.Header.Set("Accept", "application/json")
	response, err := c.http.Do(request) // #nosec G704 -- URL validated against admin-configured OIDC issuer/discovery
	if err != nil {
		return 0, nil, fmt.Errorf("%w: %w", ErrUnavailable, err)
	}
	body, err = io.ReadAll(io.LimitReader(response.Body, maxResponseBytes))
	if closeErr := response.Body.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return 0, nil, fmt.Errorf("%w: read body: %w", ErrUnavailable, err)
	}
	return response.StatusCode, body, nil
}

func oauthError(body []byte) string {
	var answer struct {
		Error string `json:"error"`
	}
	if err := json.Unmarshal(body, &answer); err != nil || !oauthErrorPattern.MatchString(answer.Error) {
		return "no error code"
	}
	return answer.Error
}
