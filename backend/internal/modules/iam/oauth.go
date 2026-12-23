package iam

import (
	"context"
	"crypto/subtle"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
	"github.com/librian1601/elgo-lms/backend/internal/platform/googleoidc"
	"github.com/librian1601/elgo-lms/backend/internal/platform/rbac"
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
	// changed it, such as a second callback of the same new user.
	oauthTries = 3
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

	var result googleSignIn
	for range oauthTries {
		result, err = s.signInGoogle(ctx, settings, who, device)
		if !errors.Is(err, apperr.ErrConflict) {
			break
		}
	}
	if err != nil {
		return Session{}, fmt.Errorf("iam.CompleteGoogleOAuth: %w", err)
	}
	s.announceGoogle(ctx, result)
	if result.refusal != nil {
		return Session{}, fmt.Errorf("iam.CompleteGoogleOAuth: %w", result.refusal)
	}
	return result.session, nil
}

// takeAttempt returns the attempt a callback belongs to, once. The state has to
// be the one in the cookie of the browser: otherwise someone could have the
// victim of a forged link signed in to the attacker's account.
func (s *Service) takeAttempt(ctx context.Context, callback OAuthCallback) (OAuthAttempt, error) {
	if callback.State == "" || len(callback.State) > maxOAuthParamLen ||
		subtle.ConstantTimeCompare([]byte(callback.State), []byte(callback.BrowserState)) != 1 {
		return OAuthAttempt{}, errOAuthState
	}
	if s.google.States == nil {
		return OAuthAttempt{}, errOAuthDisabled
	}
	ctx, cancel := context.WithTimeout(ctx, oauthStoreTimeout)
	defer cancel()
	attempt, err := s.google.States.Take(ctx, callback.State)
	if errors.Is(err, apperr.ErrNotFound) || (err == nil && (attempt.Mode != oauthSignIn || attempt.State != callback.State)) {
		return OAuthAttempt{}, errOAuthState
	}
	if err != nil {
		return OAuthAttempt{}, fmt.Errorf("%w: %w", errOAuthStore, err)
	}
	return attempt, nil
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

// googleSignIn is what became of a verified Google identity, once committed.
type googleSignIn struct {
	user    User
	session Session
	// refusal is why there is no session although the account is linked.
	refusal error
	linked  bool
	// verified: linking confirmed the email address of the account.
	verified bool
	// role is set for an account that was created.
	role *RoleAssignment
}

// signInGoogle finds, links or creates the account of a verified identity. A
// plain ErrConflict means that another request got in between.
func (s *Service) signInGoogle(ctx context.Context, settings AuthSettings, who googleoidc.Identity, device ClientInfo) (googleSignIn, error) {
	userID, err := s.store.OAuthIdentityUser(ctx, ProviderGoogle, who.Subject)
	if err == nil {
		return s.signInLinked(ctx, userID, who, device)
	}
	if !errors.Is(err, apperr.ErrNotFound) {
		return googleSignIn{}, err
	}
	user, err := s.store.GetUserByLogin(ctx, who.Email)
	if err == nil {
		return s.linkGoogle(ctx, user, who, device)
	}
	if !errors.Is(err, apperr.ErrNotFound) {
		return googleSignIn{}, err
	}
	return s.registerGoogle(ctx, settings, who, device)
}

// signInLinked signs in the account the identity is linked to, whatever its
// email address is by now.
func (s *Service) signInLinked(ctx context.Context, userID uuid.UUID, who googleoidc.Identity, device ClientInfo) (googleSignIn, error) {
	var result googleSignIn
	err := s.store.InTx(ctx, func(q Querier) error {
		user, err := q.LockUser(ctx, userID)
		if errors.Is(err, apperr.ErrNotFound) {
			return fmt.Errorf("account deleted meanwhile: %w", apperr.ErrConflict)
		}
		if err != nil {
			return err
		}
		if refusal := signInRefusal(user); refusal != nil {
			return refusal
		}
		if err = q.UpdateOAuthIdentityEmail(ctx, ProviderGoogle, who.Subject, who.Email); err != nil {
			return err
		}
		result, err = s.openGoogleSession(ctx, q, googleSignIn{user: user}, device)
		return err
	})
	return result, err
}

// linkGoogle links an account to the identity with the same email address, which
// Google has verified. An account that may not sign in for another reason than
// waiting for approval is not linked.
//
// Nobody has confirmed the address of an unverified account, so somebody else may
// have registered it and be waiting for its owner to turn up. Its password, which
// never worked, is therefore taken away, and with it that person's access.
func (s *Service) linkGoogle(ctx context.Context, found User, who googleoidc.Identity, device ClientInfo) (googleSignIn, error) {
	spareHash := ""
	if !found.EmailVerified() {
		var err error
		if spareHash, err = s.unusableHash(ctx); err != nil {
			return googleSignIn{}, err
		}
	}
	result := googleSignIn{linked: true}
	err := s.store.InTx(ctx, func(q Querier) error {
		user, err := q.LockUser(ctx, found.ID)
		if errors.Is(err, apperr.ErrNotFound) ||
			(err == nil && (!strings.EqualFold(user.Email, who.Email) || (!user.EmailVerified() && spareHash == ""))) {
			return fmt.Errorf("account changed meanwhile: %w", apperr.ErrConflict)
		}
		if err != nil {
			return err
		}
		now := s.now().UTC()
		verified := user
		if !verified.EmailVerified() {
			verified.EmailVerifiedAt = &now
		}
		result.refusal = signInRefusal(verified)
		if result.refusal != nil && !errors.Is(result.refusal, errAccountPendingApproval) {
			return result.refusal
		}
		linked, err := q.HasOAuthIdentity(ctx, user.ID, ProviderGoogle)
		if err != nil {
			return err
		}
		if linked {
			return errOAuthIdentity
		}
		if err = saveGoogleIdentity(ctx, q, user.ID, who); err != nil {
			return err
		}
		if !user.EmailVerified() {
			result.verified = true
			if user, err = claimUnverified(ctx, q, user.ID, spareHash, now); err != nil {
				return err
			}
		}
		result.user = user
		if result.refusal == nil {
			result, err = s.openGoogleSession(ctx, q, result, device)
		}
		return err
	})
	return result, err
}

// claimUnverified gives an account that nobody has verified to the owner of its
// email address, who signs in with the provider from now on.
func claimUnverified(ctx context.Context, q Querier, userID uuid.UUID, hash string, now time.Time) (User, error) {
	if err := q.CancelEmailVerificationTokens(ctx, userID); err != nil {
		return User{}, err
	}
	if err := q.RevokeUserTokens(ctx, userID); err != nil {
		return User{}, err
	}
	user, err := q.MarkEmailVerified(ctx, userID, now)
	if err != nil {
		return User{}, err
	}
	user.AuthMethod, user.PasswordHash, user.ForcePasswordChange = AuthOAuth2, hash, false
	return q.UpdateUser(ctx, user)
}

// registerGoogle creates the account of a new user as the registration mode and
// the allowed domains say.
func (s *Service) registerGoogle(ctx context.Context, settings AuthSettings, who googleoidc.Identity, device ClientInfo) (googleSignIn, error) {
	approval := ApprovalPending
	switch settings.RegistrationMode {
	case RegistrationOpen:
		approval = ApprovalApproved
	case RegistrationApproval:
	default:
		return googleSignIn{}, errRegistrationClosed
	}
	if !settings.allows(who.Email) {
		return googleSignIn{}, errEmailDomainNotAllowed
	}
	hash, err := s.unusableHash(ctx)
	if err != nil {
		return googleSignIn{}, err
	}
	id, err := uuid.NewV7()
	if err != nil {
		return googleSignIn{}, err
	}
	now := s.now().UTC()
	user := User{
		ID: id, Email: who.Email, PasswordHash: hash, AuthMethod: AuthOAuth2,
		EmailVisibility: EmailVisibleToCourseParticipants, EmailVerifiedAt: &now, ApprovalStatus: approval,
	}
	user.FirstName, user.LastName = googleNames(who)

	var result googleSignIn
	err = s.store.InTx(ctx, func(q Querier) error {
		var txErr error
		if user.Username, txErr = freeUsername(ctx, q, who.Email); txErr != nil {
			return txErr
		}
		created, txErr := q.CreateUser(ctx, user)
		if txErr != nil {
			return txErr
		}
		role, txErr := assign(ctx, q, id, RoleStudent, rbac.ContextSystem, nil)
		if txErr != nil {
			return txErr
		}
		if txErr = saveGoogleIdentity(ctx, q, id, who); txErr != nil {
			return txErr
		}
		result = googleSignIn{user: created, linked: true, role: &role, refusal: signInRefusal(created)}
		if result.refusal == nil {
			result, txErr = s.openGoogleSession(ctx, q, result, device)
		}
		return txErr
	})
	return result, err
}

func (s *Service) openGoogleSession(ctx context.Context, q Querier, result googleSignIn, device ClientInfo) (googleSignIn, error) {
	familyID, err := uuid.NewV7()
	if err != nil {
		return googleSignIn{}, err
	}
	result.session, _, err = s.issueSession(ctx, q, result.user, familyID, device)
	return result, err
}

func saveGoogleIdentity(ctx context.Context, q Querier, userID uuid.UUID, who googleoidc.Identity) error {
	id, err := uuid.NewV7()
	if err != nil {
		return err
	}
	return q.LinkOAuthIdentity(ctx, OAuthIdentity{
		ID: id, UserID: userID, Provider: ProviderGoogle, Subject: who.Subject, Email: who.Email,
	})
}

// announceGoogle publishes what a sign-in has changed, after the commit.
func (s *Service) announceGoogle(ctx context.Context, result googleSignIn) {
	user, now := result.user, s.now().UTC()
	if result.linked {
		s.logger.InfoContext(ctx, "google account linked", slog.String("user_id", user.ID.String()),
			slog.Bool("new_user", result.role != nil))
	}
	if result.role != nil {
		s.publish(ctx, UserCreated{UserID: user.ID, Email: user.Email, Username: user.Username, OccurredAt: now})
		s.invalidate(ctx, user.ID)
		s.publish(ctx, RoleAssigned{s.roleChange(*result.role, nil)})
	}
	if result.verified {
		s.publish(ctx, EmailVerified{UserID: user.ID, ApprovalStatus: user.ApprovalStatus, OccurredAt: now})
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
