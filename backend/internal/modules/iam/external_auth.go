package iam

import (
	"context"
	"crypto/subtle"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
	"github.com/librian1601/elgo-lms/backend/internal/platform/casclient"
	"github.com/librian1601/elgo-lms/backend/internal/platform/googleoidc"
	"github.com/librian1601/elgo-lms/backend/internal/platform/ldapauth"
	"github.com/librian1601/elgo-lms/backend/internal/platform/oidcclient"
	"github.com/librian1601/elgo-lms/backend/internal/platform/rbac"
)

const (
	oidcCallbackPath = "/api/v1/auth/oidc/callback"
	casCallbackPath  = "/api/v1/auth/cas/callback"

	oidcSignIn = "oidc"
	casSignIn  = "cas"
)

// Provider-specific error codes surfaced cleanly on callbacks or LDAP JSON login.
var (
	errOIDCDisabled    = apperr.Unavailable("oidc_disabled", "OIDC sign-in is not available")
	errOIDCUnavailable = apperr.Unavailable("oidc_unavailable", "the OIDC provider could not be reached")
	errOIDCFailed      = apperr.Unauthorized("oidc_failed", "the OIDC provider did not confirm your identity")
	errOIDCCancelled   = apperr.Unauthorized("oauth_cancelled", "OIDC sign-in was cancelled")
	errOIDCUnverified  = apperr.Forbidden("email_unverified", "the OIDC provider has not verified this email address")

	errLDAPDisabled    = apperr.Unavailable("ldap_disabled", "LDAP sign-in is not available")
	errLDAPUnavailable = apperr.Unavailable("ldap_unavailable", "the LDAP directory could not be reached")
	errLDAPInvalid     = apperr.Unauthorized("invalid_credentials", "invalid directory username or password")

	errCASDisabled    = apperr.Unavailable("cas_disabled", "CAS sign-in is not available")
	errCASUnavailable = apperr.Unavailable("cas_unavailable", "the CAS server could not be reached")
	errCASInvalid     = apperr.Unauthorized("invalid_ticket", "CAS ticket validation failed")
	errCASFailed      = apperr.Unauthorized("cas_failed", "CAS sign-in could not be completed")
)

// OIDCClient is satisfied by *oidcclient.Client.
type OIDCClient interface {
	AuthURL(ctx context.Context, req oidcclient.AuthRequest) (string, error)
	Identify(ctx context.Context, exchange oidcclient.Exchange) (oidcclient.Identity, error)
	TestDiscovery(ctx context.Context, issuerURL string) (oidcclient.DiscoveryTestResult, error)
}

// LDAPAuthenticator is satisfied by *ldapauth.Authenticator.
type LDAPAuthenticator interface {
	Authenticate(ctx context.Context, cfg ldapauth.Config, identifier, password string) (ldapauth.Identity, error)
	TestConnection(ctx context.Context, cfg ldapauth.Config) (string, error)
}

// CASClient is satisfied by *casclient.Client.
type CASClient interface {
	ValidateTicket(ctx context.Context, cfg casclient.Config, serviceURL, ticket string) (casclient.Identity, error)
}

// EnterpriseAuth wires Generic OIDC, LDAP / Active Directory, and CAS providers.
type EnterpriseAuth struct {
	OIDC            OIDCClient
	LDAP            LDAPAuthenticator
	CAS             CASClient
	States          OAuthStates
	OIDCRedirectURI string
	CASCallbackURI  string
	FrontendOrigin  string
}

// OIDCRedirectURI returns the callback URI registered with an OIDC IdP.
func OIDCRedirectURI(origin string) string {
	return strings.TrimRight(origin, "/") + oidcCallbackPath
}

// CASCallbackURI returns the service callback URL registered with a CAS server.
func CASCallbackURI(origin string) string {
	return strings.TrimRight(origin, "/") + casCallbackPath
}

// SetEnterpriseAuth attaches Generic OIDC, LDAP, and CAS providers.
func (s *Service) SetEnterpriseAuth(cfg EnterpriseAuth) {
	cfg.FrontendOrigin = strings.TrimRight(cfg.FrontendOrigin, "/")
	s.enterprise = cfg
}

func (s *Service) oauthStates() OAuthStates {
	if s.enterprise.States != nil {
		return s.enterprise.States
	}
	return s.google.States
}

func (s *Service) frontendOrigin() string {
	switch {
	case s.enterprise.FrontendOrigin != "":
		return s.enterprise.FrontendOrigin
	case s.google.FrontendOrigin != "":
		return s.google.FrontendOrigin
	default:
		return s.mail.FrontendOrigin
	}
}

// -----------------------------------------------------------------------------
// Shared External Identity Linking & Provisioning
// -----------------------------------------------------------------------------

// ExternalIdentity is the normalized, provider-verified identity passed into
// the shared account linking and provisioning rules across Google, OIDC, LDAP,
// and CAS.
type ExternalIdentity struct {
	Provider   string
	AuthMethod string
	Subject    string
	Email      string
	Username   string
	GivenName  string
	FamilyName string
	FullName   string
}

type externalSignInResult struct {
	user     User
	session  Session
	refusal  error
	linked   bool
	verified bool
	role     *RoleAssignment
}

// completeExternalSignIn runs the shared linking/provisioning flow with retry on
// transient conflicts, publishes post-commit events, and returns the session.
func (s *Service) completeExternalSignIn(ctx context.Context, settings AuthSettings, ext ExternalIdentity, device ClientInfo) (Session, error) {
	var (
		result externalSignInResult
		err    error
	)
	for range oauthTries {
		result, err = s.signInExternal(ctx, settings, ext, device)
		if !errors.Is(err, apperr.ErrConflict) {
			break
		}
	}
	if err != nil {
		return Session{}, err
	}
	s.announceExternal(ctx, ext.Provider, result)
	if result.refusal != nil {
		return Session{}, result.refusal
	}
	return result.session, nil
}

func (s *Service) signInExternal(ctx context.Context, settings AuthSettings, ext ExternalIdentity, device ClientInfo) (externalSignInResult, error) {
	userID, err := s.store.OAuthIdentityUser(ctx, ext.Provider, ext.Subject)
	if err == nil {
		return s.signInLinkedExternal(ctx, userID, ext, device)
	}
	if !errors.Is(err, apperr.ErrNotFound) {
		return externalSignInResult{}, err
	}
	user, err := s.store.GetUserByLogin(ctx, ext.Email)
	if err == nil && strings.EqualFold(user.Email, ext.Email) {
		return s.linkExternal(ctx, user, ext, device)
	}
	if err != nil && !errors.Is(err, apperr.ErrNotFound) {
		return externalSignInResult{}, err
	}
	return s.registerExternal(ctx, settings, ext, device)
}

func (s *Service) signInLinkedExternal(ctx context.Context, userID uuid.UUID, ext ExternalIdentity, device ClientInfo) (externalSignInResult, error) {
	var result externalSignInResult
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
		if err = q.UpdateOAuthIdentityEmail(ctx, ext.Provider, ext.Subject, ext.Email); err != nil {
			return err
		}
		result, err = s.openExternalSession(ctx, q, externalSignInResult{user: user}, device)
		return err
	})
	return result, err
}

func (s *Service) linkExternal(ctx context.Context, found User, ext ExternalIdentity, device ClientInfo) (externalSignInResult, error) {
	spareHash := ""
	if !found.EmailVerified() {
		var err error
		if spareHash, err = s.unusableHash(ctx); err != nil {
			return externalSignInResult{}, err
		}
	}
	var result externalSignInResult
	err := s.store.InTx(ctx, func(q Querier) error {
		result = externalSignInResult{}
		user, err := q.LockUser(ctx, found.ID)
		if errors.Is(err, apperr.ErrNotFound) ||
			(err == nil && (!strings.EqualFold(user.Email, ext.Email) || (!user.EmailVerified() && spareHash == ""))) {
			return fmt.Errorf("account changed meanwhile: %w", apperr.ErrConflict)
		}
		if err != nil {
			return err
		}
		// Another concurrent callback may have created and linked this exact
		// external identity between OAuthIdentityUser and GetUserByLogin (or
		// linked it while we waited on LockUser). Re-check under the user row
		// lock so same-subject races sign in cleanly instead of misreporting an
		// identity conflict.
		existingUserID, err := q.OAuthIdentityUser(ctx, ext.Provider, ext.Subject)
		switch {
		case err == nil && existingUserID == user.ID:
			if refusal := signInRefusal(user); refusal != nil {
				return refusal
			}
			if err = q.UpdateOAuthIdentityEmail(ctx, ext.Provider, ext.Subject, ext.Email); err != nil {
				return err
			}
			result, err = s.openExternalSession(ctx, q, externalSignInResult{user: user}, device)
			return err
		case err == nil:
			return fmt.Errorf("identity linked concurrently to another account: %w", apperr.ErrConflict)
		case !errors.Is(err, apperr.ErrNotFound):
			return err
		}
		now := s.now().UTC()
		verified := user
		if !verified.EmailVerified() {
			verified.EmailVerifiedAt = &now
		}
		refusal := signInRefusal(verified)
		if refusal != nil && !errors.Is(refusal, errAccountPendingApproval) {
			return refusal
		}
		linked, err := q.HasOAuthIdentity(ctx, user.ID, ext.Provider)
		if err != nil {
			return err
		}
		if linked {
			return errOAuthIdentity
		}
		if err = saveExternalIdentity(ctx, q, user.ID, ext); err != nil {
			return err
		}
		result = externalSignInResult{linked: true, refusal: refusal}
		if !user.EmailVerified() {
			result.verified = true
			if user, err = claimUnverifiedExternal(ctx, q, user.ID, ext.AuthMethod, spareHash, now); err != nil {
				return err
			}
		}
		result.user = user
		if result.refusal == nil {
			result, err = s.openExternalSession(ctx, q, result, device)
		}
		return err
	})
	return result, err
}

func claimUnverifiedExternal(ctx context.Context, q Querier, userID uuid.UUID, authMethod, hash string, now time.Time) (User, error) {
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
	user.AuthMethod, user.PasswordHash, user.ForcePasswordChange = authMethod, hash, false
	return q.UpdateUser(ctx, user)
}

func (s *Service) registerExternal(ctx context.Context, settings AuthSettings, ext ExternalIdentity, device ClientInfo) (externalSignInResult, error) {
	approval := ApprovalPending
	switch settings.RegistrationMode {
	case RegistrationOpen:
		approval = ApprovalApproved
	case RegistrationApproval:
	default:
		return externalSignInResult{}, errRegistrationClosed
	}
	if !settings.allows(ext.Email) {
		return externalSignInResult{}, errEmailDomainNotAllowed
	}
	hash, err := s.unusableHash(ctx)
	if err != nil {
		return externalSignInResult{}, err
	}
	id, err := uuid.NewV7()
	if err != nil {
		return externalSignInResult{}, err
	}
	now := s.now().UTC()
	user := User{
		ID: id, Email: ext.Email, PasswordHash: hash, AuthMethod: ext.AuthMethod,
		EmailVisibility: EmailVisibleToCourseParticipants, EmailVerifiedAt: &now, ApprovalStatus: approval,
	}
	user.FirstName, user.LastName = externalNames(ext.GivenName, ext.FamilyName, ext.FullName, ext.Email)

	var result externalSignInResult
	err = s.store.InTx(ctx, func(q Querier) error {
		var txErr error
		if user.Username, txErr = freeUsernamePreferred(ctx, q, ext.Username, ext.Email); txErr != nil {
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
		if txErr = saveExternalIdentity(ctx, q, id, ext); txErr != nil {
			return txErr
		}
		result = externalSignInResult{user: created, linked: true, role: &role, refusal: signInRefusal(created)}
		if result.refusal == nil {
			result, txErr = s.openExternalSession(ctx, q, result, device)
		}
		return txErr
	})
	return result, err
}

func (s *Service) openExternalSession(ctx context.Context, q Querier, result externalSignInResult, device ClientInfo) (externalSignInResult, error) {
	familyID, err := uuid.NewV7()
	if err != nil {
		return externalSignInResult{}, err
	}
	result.session, _, err = s.issueSession(ctx, q, result.user, familyID, device)
	return result, err
}

func saveExternalIdentity(ctx context.Context, q Querier, userID uuid.UUID, ext ExternalIdentity) error {
	id, err := uuid.NewV7()
	if err != nil {
		return err
	}
	return q.LinkOAuthIdentity(ctx, OAuthIdentity{
		ID: id, UserID: userID, Provider: ext.Provider, Subject: ext.Subject, Email: ext.Email,
	})
}

func (s *Service) announceExternal(ctx context.Context, provider string, result externalSignInResult) {
	user, now := result.user, s.now().UTC()
	if result.linked {
		s.logger.InfoContext(ctx, "external account linked",
			slog.String("provider", provider),
			slog.String("user_id", user.ID.String()),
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

// -----------------------------------------------------------------------------
// Generic OIDC Provider
// -----------------------------------------------------------------------------

type oidcCredentials struct {
	issuer   string
	clientID string
	secret   string
	scopes   string
}

func (s *Service) oidcCredentials(settings AuthSettings) (oidcCredentials, error) {
	switch {
	case !settings.OIDCEnabled || s.enterprise.OIDC == nil || s.oauthStates() == nil:
		return oidcCredentials{}, errOIDCDisabled
	case settings.validateOIDC() != nil:
		return oidcCredentials{}, fmt.Errorf("incomplete oidc settings: %w", errOIDCDisabled)
	}
	secret := ""
	if len(settings.OIDCSecretSealed) > 0 {
		if s.mail.Box == nil {
			return oidcCredentials{}, fmt.Errorf("missing secretbox: %w", errOIDCDisabled)
		}
		opened, err := s.mail.Box.Open(settings.OIDCSecretSealed, oidcSecretPurpose)
		if err != nil {
			return oidcCredentials{}, fmt.Errorf("oidc client secret: %w: %w", errOIDCDisabled, err)
		}
		secret = string(opened)
	}
	return oidcCredentials{
		issuer:   settings.OIDCIssuerURL,
		clientID: settings.OIDCClientID,
		secret:   secret,
		scopes:   settings.OIDCScopes,
	}, nil
}

// StartOIDCAuth initiates a Generic OIDC Authorization Code + PKCE (S256) flow.
func (s *Service) StartOIDCAuth(ctx context.Context) (OAuthStart, error) {
	settings, err := s.store.GetAuthSettings(ctx)
	if err != nil {
		return OAuthStart{}, fmt.Errorf("iam.StartOIDCAuth: %w", err)
	}
	creds, err := s.oidcCredentials(settings)
	if err != nil {
		return OAuthStart{}, fmt.Errorf("iam.StartOIDCAuth: %w", err)
	}
	attempt := OAuthAttempt{Mode: oidcSignIn}
	for _, secret := range []*string{&attempt.State, &attempt.Nonce, &attempt.CodeVerifier} {
		if *secret, err = googleoidc.NewSecret(); err != nil {
			return OAuthStart{}, fmt.Errorf("iam.StartOIDCAuth: %w", err)
		}
	}
	authURL, err := s.enterprise.OIDC.AuthURL(ctx, oidcclient.AuthRequest{
		IssuerURL:    creds.issuer,
		ClientID:     creds.clientID,
		RedirectURI:  s.enterprise.OIDCRedirectURI,
		Scopes:       creds.scopes,
		State:        attempt.State,
		Nonce:        attempt.Nonce,
		CodeVerifier: attempt.CodeVerifier,
	})
	if err != nil {
		return OAuthStart{}, fmt.Errorf("iam.StartOIDCAuth: %w: %w", errOIDCUnavailable, err)
	}
	storeCtx, cancel := context.WithTimeout(ctx, oauthStoreTimeout)
	defer cancel()
	if err = s.oauthStates().Save(storeCtx, attempt, oauthStateTTL); err != nil {
		return OAuthStart{}, fmt.Errorf("iam.StartOIDCAuth: %w: %w", errOIDCUnavailable, err)
	}
	return OAuthStart{State: attempt.State, URL: authURL}, nil
}

// CompleteOIDCAuth finishes a Generic OIDC callback, validates state/nonce/JWKS,
// and applies the shared linking/provisioning rules.
func (s *Service) CompleteOIDCAuth(ctx context.Context, callback OAuthCallback, device ClientInfo) (Session, error) {
	if callback.Error != "" {
		return Session{}, fmt.Errorf("iam.CompleteOIDCAuth: %w", errOIDCCancelled)
	}
	attempt, err := s.takeProviderAttempt(ctx, callback.State, callback.BrowserState, oidcSignIn, errOIDCDisabled, errOIDCUnavailable)
	if err != nil {
		return Session{}, fmt.Errorf("iam.CompleteOIDCAuth: %w", err)
	}
	settings, err := s.store.GetAuthSettings(ctx)
	if err != nil {
		return Session{}, fmt.Errorf("iam.CompleteOIDCAuth: %w", err)
	}
	creds, err := s.oidcCredentials(settings)
	if err != nil {
		return Session{}, fmt.Errorf("iam.CompleteOIDCAuth: %w", err)
	}
	if callback.Code == "" || len(callback.Code) > maxOAuthParamLen {
		return Session{}, fmt.Errorf("iam.CompleteOIDCAuth: missing code: %w", errOIDCFailed)
	}
	who, err := s.enterprise.OIDC.Identify(ctx, oidcclient.Exchange{
		IssuerURL:    creds.issuer,
		ClientID:     creds.clientID,
		ClientSecret: creds.secret,
		RedirectURI:  s.enterprise.OIDCRedirectURI,
		CodeVerifier: attempt.CodeVerifier,
		Code:         callback.Code,
		Nonce:        attempt.Nonce,
	})
	if err != nil {
		return Session{}, fmt.Errorf("iam.CompleteOIDCAuth: %w: %w", oidcIdentifyRefusal(err), err)
	}
	email, err := normalizeEmail(who.Email)
	if err != nil || !validText(who.Subject) {
		return Session{}, fmt.Errorf("iam.CompleteOIDCAuth: unusable identity: %w", errOIDCFailed)
	}
	session, err := s.completeExternalSignIn(ctx, settings, ExternalIdentity{
		Provider:   ProviderOIDC,
		AuthMethod: AuthOIDC,
		Subject:    who.Subject,
		Email:      email,
		Username:   who.PreferredUsername,
		GivenName:  who.GivenName,
		FamilyName: who.FamilyName,
		FullName:   who.Name,
	}, device)
	if err != nil {
		return Session{}, fmt.Errorf("iam.CompleteOIDCAuth: %w", err)
	}
	return session, nil
}

func oidcIdentifyRefusal(err error) error {
	switch {
	case errors.Is(err, oidcclient.ErrEmailUnverified):
		return errOIDCUnverified
	case errors.Is(err, oidcclient.ErrUnavailable), errors.Is(err, oidcclient.ErrDiscoveryInvalid):
		return errOIDCUnavailable
	default:
		return errOIDCFailed
	}
}

// TestOIDCSettings tests stored OIDC Discovery and JWKS reachability. Requires system:manage.
func (s *Service) TestOIDCSettings(ctx context.Context, actorID uuid.UUID) (AuthProviderTestResult, error) {
	if err := s.require(ctx, actorID, CapSystemManage); err != nil {
		return AuthProviderTestResult{}, fmt.Errorf("iam.TestOIDCSettings: %w", err)
	}
	settings, err := s.store.GetAuthSettings(ctx)
	if err != nil {
		return AuthProviderTestResult{}, fmt.Errorf("iam.TestOIDCSettings: %w", err)
	}
	if settings.OIDCIssuerURL == "" {
		return AuthProviderTestResult{}, apperr.Invalid("oidc_issuer_url", "is required before testing")
	}
	if s.enterprise.OIDC == nil {
		return AuthProviderTestResult{Success: false, Message: "OIDC client is not initialized"}, nil
	}
	if len(settings.OIDCSecretSealed) > 0 && s.mail.Box != nil {
		if _, openErr := s.mail.Box.Open(settings.OIDCSecretSealed, oidcSecretPurpose); openErr != nil {
			return AuthProviderTestResult{ //nolint:nilerr // test endpoint reports failures in structured 200 payload
				Success: false,
				Message: "stored client secret cannot be decrypted; re-enter the secret",
			}, nil
		}
	}
	res, err := s.enterprise.OIDC.TestDiscovery(ctx, settings.OIDCIssuerURL)
	if err != nil {
		return AuthProviderTestResult{
			Success: false,
			Message: "failed to verify OIDC discovery document or JWKS",
			Detail:  safeProviderError(err),
		}, nil
	}
	return AuthProviderTestResult{
		Success: true,
		Issuer:  res.Issuer,
		Message: fmt.Sprintf("OIDC discovery and JWKS verified (%d signing keys)", res.KeyCount),
	}, nil
}

// -----------------------------------------------------------------------------
// LDAP / Active Directory Provider
// -----------------------------------------------------------------------------

func (s *Service) ldapConfig(settings AuthSettings, requireEnabled bool) (ldapauth.Config, error) {
	if requireEnabled && !settings.LDAPEnabled {
		return ldapauth.Config{}, errLDAPDisabled
	}
	if s.enterprise.LDAP == nil {
		return ldapauth.Config{}, errLDAPDisabled
	}
	if settings.LDAPHost == "" || settings.LDAPBaseDN == "" || !strings.Contains(settings.LDAPUserFilter, "{{username}}") {
		if requireEnabled {
			return ldapauth.Config{}, fmt.Errorf("incomplete ldap settings: %w", errLDAPDisabled)
		}
		return ldapauth.Config{}, apperr.Invalid("ldap_host", "LDAP host, base DN, and user filter must be saved before testing")
	}
	bindPassword := ""
	if len(settings.LDAPBindPasswordSealed) > 0 {
		if s.mail.Box == nil {
			return ldapauth.Config{}, fmt.Errorf("missing secretbox: %w", errLDAPDisabled)
		}
		opened, err := s.mail.Box.Open(settings.LDAPBindPasswordSealed, ldapBindPasswordPurpose)
		if err != nil {
			return ldapauth.Config{}, fmt.Errorf("ldap bind password unreadable: %w", err)
		}
		bindPassword = string(opened)
	}
	return ldapauth.Config{
		Host:          settings.LDAPHost,
		Port:          settings.LDAPPort,
		Encryption:    settings.LDAPEncryption,
		BindDN:        settings.LDAPBindDN,
		BindPassword:  bindPassword,
		BaseDN:        settings.LDAPBaseDN,
		UserFilter:    settings.LDAPUserFilter,
		AttrID:        settings.LDAPAttrID,
		AttrUsername:  settings.LDAPAttrUsername,
		AttrEmail:     settings.LDAPAttrEmail,
		AttrFirstName: settings.LDAPAttrFirstName,
		AttrLastName:  settings.LDAPAttrLastName,
		TLSSkipVerify: settings.LDAPTLSSkipVerify,
	}, nil
}

// LoginWithLDAP authenticates username + password against the configured LDAP /
// Active Directory server and applies the shared linking/provisioning rules.
func (s *Service) LoginWithLDAP(ctx context.Context, username, password string, device ClientInfo) (Session, error) {
	username = strings.TrimSpace(username)
	// Reject empty/whitespace credentials before loading settings or touching LDAP.
	if !validText(username) || strings.TrimSpace(password) == "" || len(password) > maxPasswordLen {
		return Session{}, fmt.Errorf("iam.LoginWithLDAP: %w", errLDAPInvalid)
	}
	settings, err := s.store.GetAuthSettings(ctx)
	if err != nil {
		return Session{}, fmt.Errorf("iam.LoginWithLDAP: %w", err)
	}
	cfg, err := s.ldapConfig(settings, true)
	if err != nil {
		if errors.Is(err, errLDAPDisabled) {
			return Session{}, fmt.Errorf("iam.LoginWithLDAP: %w", err)
		}
		return Session{}, fmt.Errorf("iam.LoginWithLDAP: %w", errLDAPDisabled)
	}
	who, err := s.enterprise.LDAP.Authenticate(ctx, cfg, username, password)
	if err != nil {
		if errors.Is(err, ldapauth.ErrInvalidCredentials) {
			return Session{}, fmt.Errorf("iam.LoginWithLDAP: %w", errLDAPInvalid)
		}
		s.logger.WarnContext(ctx, "ldap authentication error", slog.Any("error", err))
		return Session{}, fmt.Errorf("iam.LoginWithLDAP: %w", errLDAPUnavailable)
	}
	email, err := normalizeEmail(who.Email)
	if err != nil || !validText(who.Subject) {
		return Session{}, fmt.Errorf("iam.LoginWithLDAP: directory entry missing valid email: %w", errLDAPInvalid)
	}
	session, err := s.completeExternalSignIn(ctx, settings, ExternalIdentity{
		Provider:   ProviderLDAP,
		AuthMethod: AuthLDAP,
		Subject:    who.Subject,
		Email:      email,
		Username:   who.Username,
		GivenName:  who.FirstName,
		FamilyName: who.LastName,
		FullName:   who.FullName,
	}, device)
	if err != nil {
		return Session{}, fmt.Errorf("iam.LoginWithLDAP: %w", err)
	}
	return session, nil
}

// TestLDAPSettings tests TCP/TLS dial, service bind, and BaseDN lookup using
// stored LDAP settings (even while disabled). Requires system:manage.
func (s *Service) TestLDAPSettings(ctx context.Context, actorID uuid.UUID) (AuthProviderTestResult, error) {
	if err := s.require(ctx, actorID, CapSystemManage); err != nil {
		return AuthProviderTestResult{}, fmt.Errorf("iam.TestLDAPSettings: %w", err)
	}
	settings, err := s.store.GetAuthSettings(ctx)
	if err != nil {
		return AuthProviderTestResult{}, fmt.Errorf("iam.TestLDAPSettings: %w", err)
	}
	cfg, err := s.ldapConfig(settings, false)
	if err != nil {
		var invalid *apperr.ValidationError
		if errors.As(err, &invalid) {
			return AuthProviderTestResult{}, err
		}
		return AuthProviderTestResult{
			Success: false,
			Message: "stored LDAP bind password cannot be decrypted or LDAP client is unavailable",
		}, nil
	}
	dn, err := s.enterprise.LDAP.TestConnection(ctx, cfg)
	if err != nil {
		if errors.Is(err, ldapauth.ErrInvalidCredentials) {
			return AuthProviderTestResult{
				Success: false,
				Message: "LDAP service bind credentials were rejected",
			}, nil
		}
		return AuthProviderTestResult{
			Success: false,
			Message: "LDAP connection or Base DN lookup failed",
			Detail:  safeProviderError(err),
		}, nil
	}
	return AuthProviderTestResult{
		Success: true,
		Issuer:  dn,
		Message: "LDAP connection, bind, and Base DN verified",
	}, nil
}

// -----------------------------------------------------------------------------
// CAS 2.0 / 3.0 Provider
// -----------------------------------------------------------------------------

// CASCallback holds the query parameters and browser cookie returning from CAS.
type CASCallback struct {
	State        string
	Ticket       string
	BrowserState string
}

func (s *Service) casConfig(settings AuthSettings) (casclient.Config, error) {
	switch {
	case !settings.CASEnabled || s.enterprise.CAS == nil || s.oauthStates() == nil:
		return casclient.Config{}, errCASDisabled
	case settings.validateCAS() != nil:
		return casclient.Config{}, fmt.Errorf("incomplete cas settings: %w", errCASDisabled)
	}
	return casclient.Config{
		BaseURL:             settings.CASBaseURL,
		Version:             settings.CASVersion,
		AttrEmail:           settings.CASAttrEmail,
		AttrFirstName:       settings.CASAttrFirstName,
		AttrLastName:        settings.CASAttrLastName,
		EmailDomainFallback: settings.CASEmailDomainFallback,
	}, nil
}

func (s *Service) casServiceURL(state string) string {
	return s.enterprise.CASCallbackURI + "?state=" + url.QueryEscape(state)
}

// StartCASAuth binds a single-use anti-CSRF state and returns the CAS /login redirect.
func (s *Service) StartCASAuth(ctx context.Context) (OAuthStart, error) {
	settings, err := s.store.GetAuthSettings(ctx)
	if err != nil {
		return OAuthStart{}, fmt.Errorf("iam.StartCASAuth: %w", err)
	}
	cfg, err := s.casConfig(settings)
	if err != nil {
		return OAuthStart{}, fmt.Errorf("iam.StartCASAuth: %w", err)
	}
	state, err := googleoidc.NewSecret()
	if err != nil {
		return OAuthStart{}, fmt.Errorf("iam.StartCASAuth: %w", err)
	}
	storeCtx, cancel := context.WithTimeout(ctx, oauthStoreTimeout)
	defer cancel()
	if err = s.oauthStates().Save(storeCtx, OAuthAttempt{State: state, Mode: casSignIn}, oauthStateTTL); err != nil {
		return OAuthStart{}, fmt.Errorf("iam.StartCASAuth: %w: %w", errCASUnavailable, err)
	}
	return OAuthStart{
		State: state,
		URL:   casclient.AuthURL(cfg.BaseURL, s.casServiceURL(state)),
	}, nil
}

// CompleteCASAuth validates the anti-CSRF state, redeems the CAS service ticket
// server-to-server, and applies the shared linking/provisioning rules.
func (s *Service) CompleteCASAuth(ctx context.Context, callback CASCallback, device ClientInfo) (Session, error) {
	attempt, err := s.takeProviderAttempt(ctx, callback.State, callback.BrowserState, casSignIn, errCASDisabled, errCASUnavailable)
	if err != nil {
		return Session{}, fmt.Errorf("iam.CompleteCASAuth: %w", err)
	}
	settings, err := s.store.GetAuthSettings(ctx)
	if err != nil {
		return Session{}, fmt.Errorf("iam.CompleteCASAuth: %w", err)
	}
	cfg, err := s.casConfig(settings)
	if err != nil {
		return Session{}, fmt.Errorf("iam.CompleteCASAuth: %w", err)
	}
	if callback.Ticket == "" || len(callback.Ticket) > maxOAuthParamLen {
		return Session{}, fmt.Errorf("iam.CompleteCASAuth: missing ticket: %w", errCASInvalid)
	}
	who, err := s.enterprise.CAS.ValidateTicket(ctx, cfg, s.casServiceURL(attempt.State), callback.Ticket)
	if err != nil {
		return Session{}, fmt.Errorf("iam.CompleteCASAuth: %w: %w", casValidateRefusal(err), err)
	}
	email, err := normalizeEmail(who.Email)
	if err != nil || !validText(who.Subject) {
		return Session{}, fmt.Errorf("iam.CompleteCASAuth: unusable identity: %w", errCASFailed)
	}
	session, err := s.completeExternalSignIn(ctx, settings, ExternalIdentity{
		Provider:   ProviderCAS,
		AuthMethod: AuthCAS,
		Subject:    who.Subject,
		Email:      email,
		Username:   who.Username,
		GivenName:  who.FirstName,
		FamilyName: who.LastName,
	}, device)
	if err != nil {
		return Session{}, fmt.Errorf("iam.CompleteCASAuth: %w", err)
	}
	return session, nil
}

func casValidateRefusal(err error) error {
	switch {
	case errors.Is(err, casclient.ErrInvalidTicket), errors.Is(err, casclient.ErrInvalidResponse):
		return errCASInvalid
	case errors.Is(err, casclient.ErrUnavailable):
		return errCASUnavailable
	default:
		return errCASFailed
	}
}

func (s *Service) takeProviderAttempt(ctx context.Context, state, browserState, expectedMode string, disabledErr, storeErr error) (OAuthAttempt, error) {
	if state == "" || len(state) > maxOAuthParamLen ||
		subtle.ConstantTimeCompare([]byte(state), []byte(browserState)) != 1 {
		return OAuthAttempt{}, errOAuthState
	}
	states := s.oauthStates()
	if states == nil {
		return OAuthAttempt{}, disabledErr
	}
	takeCtx, cancel := context.WithTimeout(ctx, oauthStoreTimeout)
	defer cancel()
	attempt, err := states.Take(takeCtx, state)
	if errors.Is(err, apperr.ErrNotFound) || (err == nil && (attempt.Mode != expectedMode || attempt.State != state)) {
		return OAuthAttempt{}, errOAuthState
	}
	if err != nil {
		return OAuthAttempt{}, fmt.Errorf("%w: %w", storeErr, err)
	}
	return attempt, nil
}

func safeProviderError(err error) string {
	msg := strings.TrimSpace(err.Error())
	if len(msg) > 200 {
		msg = msg[:200]
	}
	return msg
}
