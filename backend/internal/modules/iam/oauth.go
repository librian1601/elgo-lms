package iam

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
	"github.com/librian1601/elgo-lms/backend/internal/platform/googleoidc"
)

const (
	googleCallbackPath = "/api/v1/auth/oauth/google/callback"

	// oauthStateTTL is how long a user may take to sign in at the provider.
	oauthStateTTL = 10 * time.Minute
	// oauthStoreTimeout bounds waiting for the store of the attempts.
	oauthStoreTimeout = 3 * time.Second
	// maxOAuthParamLen is far above what the provider sends.
	maxOAuthParamLen = 2048
	// oauthSignIn marks the attempts of this flow.
	oauthSignIn = "signin"
	// oauthTries is how often an account is looked up again after another request
	// changed it, such as concurrent callbacks of the same new user or colliding
	// username generation.
	oauthTries = 5
)

// Why signing in with Google did not work. Their codes are part of the address
// of the callback page of the frontend.
var (
	errOAuthDisabled = apperr.Unavailable("oauth_disabled", "signing in with Google is not available")
	errOAuthStore    = apperr.Unavailable("oauth_unavailable", "signing in with Google does not work right now")
	errOAuthFailed   = apperr.Unauthorized("oauth_failed", "Google did not confirm who you are")
	errOAuthState    = apperr.Unauthorized("invalid_state",
		"this attempt to sign in has expired or was started in another browser")
	errOAuthCancelled  = apperr.Unauthorized("oauth_cancelled", "signing in with Google was cancelled")
	errOAuthUnverified = apperr.Forbidden("email_unverified", "Google has not verified this email address")
	errOAuthIdentity   = apperr.Forbidden("identity_conflict", "this account is linked to another Google account")
)

// GoogleClient is satisfied by *googleoidc.Client.
type GoogleClient interface {
	AuthURL(request googleoidc.AuthRequest) string
	Identify(ctx context.Context, exchange googleoidc.Exchange) (googleoidc.Identity, error)
}

// GoogleOAuth is what the service needs to sign users in with Google.
type GoogleOAuth struct {
	Client GoogleClient
	States OAuthStates
	// RedirectURI is where Google sends the browser back to. It has to be on the
	// origin at which browsers reach this API, whose cookies the flow relies on.
	RedirectURI string
	// FrontendOrigin has the page that shows the outcome.
	FrontendOrigin string
}

// GoogleRedirectURI returns the redirect URI of an API that browsers reach at
// origin.
func GoogleRedirectURI(origin string) string {
	return strings.TrimRight(origin, "/") + googleCallbackPath
}

// SetGoogleOAuth attaches what signing in with Google takes. Without it, as in
// operator tools, nobody can.
func (s *Service) SetGoogleOAuth(google GoogleOAuth) {
	google.FrontendOrigin = strings.TrimRight(google.FrontendOrigin, "/")
	s.google = google
}

// googleCredentials identify this site at Google.
type googleCredentials struct{ id, secret string }

// googleClient returns the credentials of settings, or why nobody can sign in
// with Google.
func (s *Service) googleClient(settings AuthSettings) (googleCredentials, error) {
	switch {
	case !settings.GoogleOAuthEnabled || s.google.Client == nil || s.google.States == nil:
		return googleCredentials{}, errOAuthDisabled
	case settings.validateGoogle() != nil || s.mail.Box == nil:
		return googleCredentials{}, fmt.Errorf("incomplete settings: %w", errOAuthDisabled)
	}
	secret, err := s.mail.Box.Open(settings.GoogleSecretSealed, googleSecretPurpose)
	if err != nil {
		return googleCredentials{}, fmt.Errorf("client secret: %w: %w", errOAuthDisabled, err)
	}
	return googleCredentials{id: settings.GoogleClientID, secret: string(secret)}, nil
}

// OAuthStart is where to send a browser that wants to sign in, and the state to
// keep in it.
type OAuthStart struct {
	URL   string
	State string
}

// StartGoogleOAuth begins an attempt to sign in with Google.
func (s *Service) StartGoogleOAuth(ctx context.Context) (OAuthStart, error) {
	settings, err := s.store.GetAuthSettings(ctx)
	if err != nil {
		return OAuthStart{}, fmt.Errorf("iam.StartGoogleOAuth: %w", err)
	}
	client, err := s.googleClient(settings)
	if err != nil {
		return OAuthStart{}, fmt.Errorf("iam.StartGoogleOAuth: %w", err)
	}
	attempt := OAuthAttempt{Mode: oauthSignIn}
	for _, secret := range []*string{&attempt.State, &attempt.Nonce, &attempt.CodeVerifier} {
		if *secret, err = googleoidc.NewSecret(); err != nil {
			return OAuthStart{}, fmt.Errorf("iam.StartGoogleOAuth: %w", err)
		}
	}
	storeCtx, cancel := context.WithTimeout(ctx, oauthStoreTimeout)
	defer cancel()
	if err = s.google.States.Save(storeCtx, attempt, oauthStateTTL); err != nil {
		return OAuthStart{}, fmt.Errorf("iam.StartGoogleOAuth: %w: %w", errOAuthStore, err)
	}
	return OAuthStart{
		State: attempt.State,
		URL: s.google.Client.AuthURL(googleoidc.AuthRequest{
			ClientID: client.id, RedirectURI: s.google.RedirectURI,
			State: attempt.State, Nonce: attempt.Nonce, CodeVerifier: attempt.CodeVerifier,
		}),
	}, nil
}

// OAuthCallback is what comes back with the browser.
type OAuthCallback struct {
	// State and Code are from the address, and so is Error when Google did not
	// grant the request.
	State string
	Code  string
	Error string
	// BrowserState is from the cookie that StartGoogleOAuth had set.
	BrowserState string
}

// CompleteGoogleOAuth finishes an attempt: it signs in the account linked to the
// Google account, links the account with the same email address, or creates one
// as the registration mode allows. An account that waits for approval is linked
// or created too, but gets errAccountPendingApproval instead of a session.
func (s *Service) CompleteGoogleOAuth(ctx context.Context, callback OAuthCallback, device ClientInfo) (Session, error) {
	if callback.Error != "" {
		return Session{}, fmt.Errorf("iam.CompleteGoogleOAuth: %w", errOAuthCancelled)
	}
	attempt, err := s.takeAttempt(ctx, callback)
	if err != nil {
		return Session{}, fmt.Errorf("iam.CompleteGoogleOAuth: %w", err)
	}
	// Read now: an administrator may have changed them in the meantime.
	settings, err := s.store.GetAuthSettings(ctx)
	if err != nil {
		return Session{}, fmt.Errorf("iam.CompleteGoogleOAuth: %w", err)
	}
	client, err := s.googleClient(settings)
	if err != nil {
		return Session{}, fmt.Errorf("iam.CompleteGoogleOAuth: %w", err)
	}
	if callback.Code == "" || len(callback.Code) > maxOAuthParamLen {
		return Session{}, fmt.Errorf("iam.CompleteGoogleOAuth: no usable code: %w", errOAuthFailed)
	}
	who, err := s.google.Client.Identify(ctx, googleoidc.Exchange{
		ClientID: client.id, ClientSecret: client.secret, RedirectURI: s.google.RedirectURI,
		CodeVerifier: attempt.CodeVerifier, Code: callback.Code, Nonce: attempt.Nonce,
	})
	if err != nil {
		return Session{}, fmt.Errorf("iam.CompleteGoogleOAuth: %w: %w", identifyRefusal(err), err)
	}
	if who.Email, err = normalizeEmail(who.Email); err != nil || !validText(who.Subject) {
		return Session{}, fmt.Errorf("iam.CompleteGoogleOAuth: unusable identity: %w", errOAuthFailed)
	}

	session, err := s.completeExternalSignIn(ctx, settings, ExternalIdentity{
		Provider:   ProviderGoogle,
		AuthMethod: AuthOAuth2,
		Subject:    who.Subject,
		Email:      who.Email,
		GivenName:  who.GivenName,
		FamilyName: who.FamilyName,
		FullName:   who.Name,
	}, device)
	if err != nil {
		return Session{}, fmt.Errorf("iam.CompleteGoogleOAuth: %w", err)
	}
	return session, nil
}

// takeAttempt returns the attempt a callback belongs to, once. The state has to
// be the one in the cookie of the browser: otherwise someone could have the
// victim of a forged link signed in to the attacker's account.
func (s *Service) takeAttempt(ctx context.Context, callback OAuthCallback) (OAuthAttempt, error) {
	return s.takeProviderAttempt(ctx, callback.State, callback.BrowserState, oauthSignIn, errOAuthDisabled, errOAuthStore)
}

func identifyRefusal(err error) error {
	switch {
	case errors.Is(err, googleoidc.ErrEmailUnverified):
		return errOAuthUnverified
	case errors.Is(err, googleoidc.ErrUnavailable):
		return errOAuthStore
	default:
		return errOAuthFailed
	}
}

// unusableHash is the hash of a random password that nobody knows. Unlike a
// marker in its place, it makes a sign-in with a password fail like any wrong
// password does, in the same time.
func (s *Service) unusableHash(ctx context.Context) (string, error) {
	password, err := generatePassword()
	if err != nil {
		return "", err
	}
	return s.hash(ctx, password)
}
