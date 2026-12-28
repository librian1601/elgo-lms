// Package iam owns accounts, sessions, roles and role assignments.
package iam

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
	"github.com/librian1601/elgo-lms/backend/internal/platform/eventbus"
	"github.com/librian1601/elgo-lms/backend/internal/platform/rbac"
	"github.com/librian1601/elgo-lms/backend/internal/platform/storage"
)

const maxUserAgentLen = 512

// Querier is the persistence the service needs.
type Querier interface {
	GetUser(ctx context.Context, id uuid.UUID) (User, error)
	GetUserByLogin(ctx context.Context, login string) (User, error)
	// LockUser also serializes session changes of the user until commit.
	LockUser(ctx context.Context, id uuid.UUID) (User, error)
	// ListUsers matches every approval status when approvalStatus is empty.
	ListUsers(ctx context.Context, pattern, approvalStatus string, limit, offset int32) ([]User, int64, error)
	CountPendingApprovals(ctx context.Context) (int64, error)
	CreateUser(ctx context.Context, user User) (User, error)
	UpdateUser(ctx context.Context, user User) (User, error)
	SoftDeleteUser(ctx context.Context, id uuid.UUID) error
	// MarkEmailVerified keeps the time of an address that is verified already.
	MarkEmailVerified(ctx context.Context, id uuid.UUID, at time.Time) (User, error)
	// SaveApproval stores the approval fields of user, and nothing else of it.
	SaveApproval(ctx context.Context, user User) (User, error)
	// DeleteUnverifiedUser removes a registration for good, unless its email was
	// verified in the meantime.
	DeleteUnverifiedUser(ctx context.Context, id uuid.UUID) error
	CreateEmailVerificationToken(ctx context.Context, token EmailVerificationToken) error
	// UseEmailVerificationToken spends a token that is neither used nor expired
	// and returns its user.
	UseEmailVerificationToken(ctx context.Context, tokenHash string, now time.Time) (uuid.UUID, error)
	CancelEmailVerificationTokens(ctx context.Context, userID uuid.UUID) error
	CreatePasswordResetToken(ctx context.Context, token PasswordResetToken) error
	// UsePasswordResetToken spends a password reset token that is neither used
	// nor expired and returns its user.
	UsePasswordResetToken(ctx context.Context, tokenHash string, now time.Time) (uuid.UUID, error)
	CancelPasswordResetTokens(ctx context.Context, userID uuid.UUID) error
	// AvatarInUse reports whether a picture belongs to an account that is not
	// deleted.
	AvatarInUse(ctx context.Context, key string) (bool, error)
	// GetUserProfile returns DefaultProfile for a user who never saved one.
	GetUserProfile(ctx context.Context, userID uuid.UUID) (UserProfile, error)
	// GetUserPreferredLanguage returns the saved preferred_language, or empty
	// string when the user has not saved a profile row yet.
	GetUserPreferredLanguage(ctx context.Context, userID uuid.UUID) (string, error)
	SaveUserProfile(ctx context.Context, userID uuid.UUID, profile UserProfile) error
	ListUserInterests(ctx context.Context, userID uuid.UUID) ([]string, error)
	// ReplaceUserInterests must run in a transaction.
	ReplaceUserInterests(ctx context.Context, userID uuid.UUID, tags []string) error
	SearchInterests(ctx context.Context, pattern string, limit int32) ([]string, error)

	CreateRefreshToken(ctx context.Context, token RefreshToken) error
	GetRefreshToken(ctx context.Context, tokenHash string) (RefreshToken, error)
	MarkRefreshTokenReplaced(ctx context.Context, id, replacedByID uuid.UUID) error
	RevokeTokenFamily(ctx context.Context, familyID uuid.UUID) error
	RevokeUserTokens(ctx context.Context, userID uuid.UUID) error
	// SessionState reports whether a user who may sign in still has a usable
	// token in the family.
	SessionState(ctx context.Context, userID, familyID uuid.UUID, now time.Time) (SessionState, error)
	ListUserSummaryRecords(ctx context.Context, ids []uuid.UUID) ([]SummaryRecord, error)
	SearchActiveUserSummaryRecords(ctx context.Context, pattern string, excludeIDs []uuid.UUID,
		viewerID uuid.UUID, seeAllEmails bool, limit, offset int32) ([]SummaryRecord, int64, error)
	SearchUserSummaryRecordsInSet(ctx context.Context, ids []uuid.UUID, pattern string,
		viewerID uuid.UUID, seeAllEmails bool, limit, offset int32) ([]SummaryRecord, int64, error)

	ListRoles(ctx context.Context) ([]Role, error)
	GetRoleBySlug(ctx context.Context, slug string) (Role, error)
	CreateRoleAssignment(ctx context.Context, assignment RoleAssignment) (RoleAssignment, error)
	GetRoleAssignment(ctx context.Context, id uuid.UUID) (RoleAssignment, error)
	ListRoleAssignments(ctx context.Context, userID uuid.UUID) ([]RoleAssignment, error)
	DeleteRoleAssignment(ctx context.Context, id uuid.UUID) error
	ListSystemCapabilities(ctx context.Context, userID uuid.UUID) ([]string, error)

	ListExistingUsernames(ctx context.Context, usernames []string) ([]string, error)
	ListExistingEmailsLower(ctx context.Context, emailsLower []string) ([]string, error)
	BulkCreateUsers(ctx context.Context, users []User) ([]uuid.UUID, error)
	BulkCreateSystemRoleAssignments(ctx context.Context, assignments []RoleAssignment) error

	GetSMTPSettings(ctx context.Context) (SMTPSettings, error)
	// LockSMTPSettings also holds other changes off until commit.
	LockSMTPSettings(ctx context.Context) (SMTPSettings, error)
	UpdateSMTPSettings(ctx context.Context, settings SMTPSettings) (SMTPSettings, error)
	GetAuthSettings(ctx context.Context) (AuthSettings, error)
	// LockAuthSettings also holds other changes off until commit.
	LockAuthSettings(ctx context.Context) (AuthSettings, error)
	UpdateAuthSettings(ctx context.Context, settings AuthSettings) (AuthSettings, error)

	// OAuthIdentityUser returns the account linked to a provider's user, unless
	// that account is deleted.
	OAuthIdentityUser(ctx context.Context, provider, subject string) (uuid.UUID, error)
	HasOAuthIdentity(ctx context.Context, userID uuid.UUID, provider string) (bool, error)
	// LinkOAuthIdentity takes the provider's user over from a deleted account. It
	// is an ErrConflict if another account has it, or this account has another.
	LinkOAuthIdentity(ctx context.Context, identity OAuthIdentity) error
	UpdateOAuthIdentityEmail(ctx context.Context, provider, subject, email string) error
}

// Store is a Querier that can also run transactions.
type Store interface {
	Querier
	InTx(ctx context.Context, fn func(Querier) error) error
}

// Authorizer is satisfied by *rbac.Checker.
type Authorizer interface {
	Require(ctx context.Context, userID uuid.UUID, capability string, contextType rbac.ContextType, contextID *uuid.UUID) error
	InvalidateUser(ctx context.Context, userID uuid.UUID) error
}

// Publisher is satisfied by *eventbus.Bus.
type Publisher interface {
	PublishAsync(ctx context.Context, event eventbus.Event) error
}

// ClientInfo describes the device behind a session.
type ClientInfo struct {
	UserAgent string
	IPAddress string
}

// Session is the result of a login or refresh.
type Session struct {
	AccessToken      string
	ExpiresIn        time.Duration
	RefreshToken     string
	RefreshExpiresAt time.Time
	User             User
}

// SessionState is the state of a session as of one request.
type SessionState struct {
	Active bool
	// MustChangePassword limits the session to changing the password.
	MustChangePassword bool
}

// Caller is the user behind a live session.
type Caller struct {
	UserID uuid.UUID
	// MustChangePassword limits the session to changing the password.
	MustChangePassword bool
}

// Profile is a user with their roles and system capabilities, and with their
// profile details where the operation returns them.
type Profile struct {
	User         User
	Roles        []RoleAssignment
	Capabilities []string
	Details      UserProfile
	Interests    []string
}

// Files stores pictures. platform/storage.Store implements it.
type Files interface {
	Put(ctx context.Context, key string, r io.Reader, size int64, contentType string) (storage.ObjectInfo, error)
	Open(ctx context.Context, key string) (io.ReadCloser, storage.ObjectInfo, error)
	Delete(ctx context.Context, key string) error
}

// ResolvedCohort describes an active cohort matched by id_number during CSV
// bulk user import.
type ResolvedCohort struct {
	ID         uuid.UUID
	IDNumber   string
	Scope      string
	CategoryID *uuid.UUID
}

// CohortResolver connects CSV bulk user import to the cohort module without
// querying cohort tables from iam.
type CohortResolver interface {
	ResolveByIDNumbers(ctx context.Context, idNumbers []string) (map[string]ResolvedCohort, error)
	CanManage(ctx context.Context, actorID uuid.UUID, cohort ResolvedCohort) (bool, error)
	AddImportedMembers(ctx context.Context, actorID, cohortID uuid.UUID, userIDs []uuid.UUID) error
}

// LocaleValidator checks whether a locale code is currently active in site
// settings (built-in id/en or an enabled dynamic language pack) without
// querying site tables from iam.
type LocaleValidator interface {
	IsLocaleEnabled(ctx context.Context, code string) (bool, error)
}

// The reasons a correct password still does not sign in. They are only given
// once the password has been checked, so that they reveal nothing to others.
var (
	errAccountSuspended = apperr.Unauthorized("account_suspended",
		"this account is suspended; contact an administrator")
	errLoginDisabled    = apperr.Unauthorized("login_disabled", "this account cannot sign in")
	errEmailNotVerified = apperr.Forbidden("email_not_verified",
		"verify your email address before you sign in")
	errAccountPendingApproval = apperr.Forbidden("account_pending_approval",
		"an administrator has not approved this account yet")
	errAccountRejected = apperr.Forbidden("account_rejected",
		"an administrator did not approve this account")
	errPasswordChangeRequired = apperr.Forbidden("password_change_required",
		"change your password before you continue")
)

// signInRefusal is why user may not sign in, or nil.
func signInRefusal(user User) error {
	switch {
	case user.AuthMethod == AuthNoLogin:
		return errLoginDisabled
	case user.Suspended:
		return errAccountSuspended
	// Before the email: verifying it would not help.
	case user.ApprovalStatus == ApprovalRejected:
		return errAccountRejected
	case !user.EmailVerified():
		return errEmailNotVerified
	// Whatever else is stored counts as not approved.
	case user.ApprovalStatus != ApprovalApproved:
		return errAccountPendingApproval
	default:
		return nil
	}
}

// sessionRefusal is why user may not keep a session, or nil: the refusal of a
// sign-in, but always as ErrUnauthorized, which ends the session of the client.
func sessionRefusal(user User) error {
	refusal := signInRefusal(user)
	var denied *apperr.DeniedError
	if errors.As(refusal, &denied) {
		return apperr.Unauthorized(denied.Code, denied.Message)
	}
	return refusal
}

// Service holds the IAM business rules and permission checks.
type Service struct {
	store      Store
	authorizer Authorizer
	publisher  Publisher
	// files is nil where pictures are not handled, such as in operator tools.
	files         Files
	cohorts       CohortResolver
	locales       LocaleValidator
	asyncEnqueuer AsyncImportEnqueuer
	importBlobs   EphemeralBlobStore
	importSecret  string
	tokens        *TokenIssuer
	refreshTTL    time.Duration
	logger        *slog.Logger
	now           func() time.Time
	hashPassword  PasswordHasher
	// mail is not set in operator tools, which send no email.
	mail Mail
	// google is not set in operator tools, where nobody signs in.
	google GoogleOAuth
	// enterprise wires Generic OIDC, LDAP / AD, and CAS providers.
	enterprise EnterpriseAuth
	// decoyHash is verified for unknown logins, so that response times do not
	// reveal which accounts exist.
	decoyHash string
}

// NewService creates a Service. files may be nil where pictures are not
// handled.
func NewService(ctx context.Context, store Store, authorizer Authorizer, publisher Publisher, files Files,
	tokens *TokenIssuer, refreshTTL time.Duration, logger *slog.Logger,
) (*Service, error) {
	decoyHash, err := HashPassword(ctx, uuid.NewString())
	if err != nil {
		return nil, fmt.Errorf("iam.NewService: %w", err)
	}
	return &Service{
		store: store, authorizer: authorizer, publisher: publisher, files: files, tokens: tokens,
		refreshTTL: refreshTTL, logger: logger, now: time.Now, hashPassword: HashPassword, decoyHash: decoyHash,
	}, nil
}

// SetCohorts attaches the cohort integration used by CSV bulk user import.
func (s *Service) SetCohorts(cohorts CohortResolver) {
	s.cohorts = cohorts
}

// SetLocaleValidator attaches dynamic active-language validation from the site
// module. When unset (in isolated unit fixtures), only built-in id and en are
// accepted.
func (s *Service) SetLocaleValidator(v LocaleValidator) {
	s.locales = v
}

func (s *Service) checkPreferredLanguage(ctx context.Context, f fieldErrors, code string) error {
	if _, alreadyInvalid := f["preferred_language"]; alreadyInvalid {
		return nil
	}
	if !localeCodePattern.MatchString(code) {
		f.add("preferred_language", "must be an active site language")
		return nil
	}
	if s.locales == nil {
		if code != "id" && code != "en" {
			f.add("preferred_language", "must be id or en")
		}
		return nil
	}
	enabled, err := s.locales.IsLocaleEnabled(ctx, code)
	if err != nil {
		return fmt.Errorf("validate preferred_language: %w", err)
	}
	if !enabled {
		f.add("preferred_language", "must be an active site language")
	}
	return nil
}

// SetPasswordHasherForTest overrides the password hasher for high-volume test
// fixtures. Passing nil restores the production OWASP Argon2id HashPassword.
// Callers must configure this before handling concurrent requests.
func (s *Service) SetPasswordHasherForTest(hasher PasswordHasher) {
	if hasher == nil {
		s.hashPassword = HashPassword
		return
	}
	s.hashPassword = hasher
}

func (s *Service) hash(ctx context.Context, password string) (string, error) {
	if s.hashPassword != nil {
		return s.hashPassword(ctx, password)
	}
	return HashPassword(ctx, password)
}

// Login starts a new token family for valid credentials of a user who may sign
// in. A suspended or nologin account is told so only after its password matched.
func (s *Service) Login(ctx context.Context, login, password string, client ClientInfo) (Session, error) {
	login = strings.TrimSpace(login)
	if !validText(login) || password == "" || utf8.RuneCountInString(password) > maxPasswordLen {
		return Session{}, fmt.Errorf("iam.Login: %w", apperr.ErrUnauthorized)
	}

	user, err := s.store.GetUserByLogin(ctx, login)
	found := err == nil
	if err != nil && !errors.Is(err, apperr.ErrNotFound) {
		return Session{}, fmt.Errorf("iam.Login: %w", err)
	}
	hash := s.decoyHash
	if found {
		hash = user.PasswordHash
	}
	matches, err := VerifyPassword(ctx, password, hash)
	if err != nil {
		return Session{}, fmt.Errorf("iam.Login: %w", err)
	}
	if !found || !matches || isStrictExternalAuth(user.AuthMethod) {
		return Session{}, fmt.Errorf("iam.Login: %w", apperr.ErrUnauthorized)
	}
	if refusal := signInRefusal(user); refusal != nil {
		return Session{}, fmt.Errorf("iam.Login: %w", refusal)
	}

	familyID, err := uuid.NewV7()
	if err != nil {
		return Session{}, fmt.Errorf("iam.Login: %w", err)
	}
	var session Session
	err = s.store.InTx(ctx, func(q Querier) error {
		// A password change or suspension may have happened while hashing.
		locked, lockErr := q.LockUser(ctx, user.ID)
		if errors.Is(lockErr, apperr.ErrNotFound) {
			return apperr.ErrUnauthorized
		}
		if lockErr != nil {
			return lockErr
		}
		if locked.PasswordHash != user.PasswordHash || isStrictExternalAuth(locked.AuthMethod) {
			return apperr.ErrUnauthorized
		}
		if refusal := signInRefusal(locked); refusal != nil {
			return refusal
		}
		issued, _, issueErr := s.issueSession(ctx, q, locked, familyID, client)
		session = issued
		return issueErr
	})
	if err != nil {
		return Session{}, fmt.Errorf("iam.Login: %w", err)
	}
	return session, nil
}

// Refresh exchanges a refresh token for a new one. Presenting a token that was
// already rotated or revoked means it may have been stolen, so the whole family
// is revoked. So is the family of a user who may no longer sign in, who is told
// why.
func (s *Service) Refresh(ctx context.Context, raw string, client ClientInfo) (Session, error) {
	if raw == "" {
		return Session{}, fmt.Errorf("iam.Refresh: %w", apperr.ErrUnauthorized)
	}
	hash := hashRefreshToken(raw)

	var session Session
	// rejection is returned once the transaction has committed the revocation.
	var rejection error
	var reused *RefreshToken
	// Rejections that revoke tokens return nil so that the revocation commits.
	err := s.store.InTx(ctx, func(q Querier) error {
		token, err := q.GetRefreshToken(ctx, hash)
		if errors.Is(err, apperr.ErrNotFound) {
			return apperr.ErrUnauthorized
		}
		if err != nil {
			return err
		}

		user, err := q.LockUser(ctx, token.UserID)
		if errors.Is(err, apperr.ErrNotFound) {
			rejection = apperr.ErrUnauthorized
			return q.RevokeTokenFamily(ctx, token.FamilyID)
		}
		if err != nil {
			return err
		}
		// Read again: a concurrent request may have rotated it before the lock.
		if token, err = q.GetRefreshToken(ctx, hash); err != nil {
			return err
		}

		// First: suspending a user revokes their tokens, which must then not
		// look like a stolen token being reused.
		if refusal := sessionRefusal(user); refusal != nil {
			rejection = refusal
			return q.RevokeTokenFamily(ctx, token.FamilyID)
		}
		switch {
		case token.RevokedAt != nil || token.ReplacedByID != nil:
			rejection, reused = apperr.ErrUnauthorized, &token
			return q.RevokeTokenFamily(ctx, token.FamilyID)
		case !s.now().Before(token.ExpiresAt):
			return apperr.ErrUnauthorized
		}

		next, nextID, err := s.issueSession(ctx, q, user, token.FamilyID, client)
		if err != nil {
			return err
		}
		session = next
		return q.MarkRefreshTokenReplaced(ctx, token.ID, nextID)
	})
	if err != nil {
		return Session{}, fmt.Errorf("iam.Refresh: %w", err)
	}
	if reused != nil {
		s.logger.WarnContext(ctx, "refresh token reuse detected, family revoked",
			slog.String("user_id", reused.UserID.String()), slog.String("family_id", reused.FamilyID.String()))
	}
	if rejection != nil {
		return Session{}, fmt.Errorf("iam.Refresh: %w", rejection)
	}
	return session, nil
}

// issueSession stores a new refresh token and signs an access token.
func (s *Service) issueSession(ctx context.Context, q Querier, user User, familyID uuid.UUID, client ClientInfo) (Session, uuid.UUID, error) {
	id, err := uuid.NewV7()
	if err != nil {
		return Session{}, uuid.Nil, err
	}
	raw, hash, err := newRefreshToken()
	if err != nil {
		return Session{}, uuid.Nil, err
	}
	access, err := s.tokens.Issue(Claims{UserID: user.ID, SessionID: familyID})
	if err != nil {
		return Session{}, uuid.Nil, err
	}
	expiresAt := s.now().UTC().Add(s.refreshTTL)
	err = q.CreateRefreshToken(ctx, RefreshToken{
		ID: id, UserID: user.ID, FamilyID: familyID, TokenHash: hash,
		UserAgent: sanitize(client.UserAgent, maxUserAgentLen), IPAddress: client.IPAddress,
		ExpiresAt: expiresAt,
	})
	if err != nil {
		return Session{}, uuid.Nil, err
	}
	return Session{
		AccessToken: access, ExpiresIn: s.tokens.TTL(),
		RefreshToken: raw, RefreshExpiresAt: expiresAt, User: user,
	}, id, nil
}

// Logout revokes the session the token belongs to. Unknown tokens are ignored.
func (s *Service) Logout(ctx context.Context, raw string) error {
	if raw == "" {
		return nil
	}
	err := s.store.InTx(ctx, func(q Querier) error {
		token, err := q.GetRefreshToken(ctx, hashRefreshToken(raw))
		if errors.Is(err, apperr.ErrNotFound) {
			return nil
		}
		if err != nil {
			return err
		}
		// Wait for a rotation in flight, so that its new token is revoked too.
		if _, err := q.LockUser(ctx, token.UserID); err != nil && !errors.Is(err, apperr.ErrNotFound) {
			return err
		}
		return q.RevokeTokenFamily(ctx, token.FamilyID)
	})
	if err != nil {
		return fmt.Errorf("iam.Logout: %w", err)
	}
	return nil
}

// AuthenticateSession returns the caller of an access token whose session has
// not ended. It reads the database on every call, so that revocation and
// suspension take effect at once. The caller may still have to change their
// password before doing anything else.
func (s *Service) AuthenticateSession(ctx context.Context, accessToken string) (Caller, error) {
	claims, err := s.tokens.Verify(accessToken)
	if err != nil {
		return Caller{}, fmt.Errorf("iam.Authenticate: %w", err)
	}
	state, err := s.store.SessionState(ctx, claims.UserID, claims.SessionID, s.now().UTC())
	if err != nil {
		return Caller{}, fmt.Errorf("iam.Authenticate: %w", err)
	}
	if !state.Active {
		return Caller{}, fmt.Errorf("iam.Authenticate: session ended: %w", apperr.ErrUnauthorized)
	}
	return Caller{UserID: claims.UserID, MustChangePassword: state.MustChangePassword}, nil
}

// Authenticate returns the user of an access token whose session has not ended
// and may do more than change its password.
func (s *Service) Authenticate(ctx context.Context, accessToken string) (uuid.UUID, error) {
	caller, err := s.AuthenticateSession(ctx, accessToken)
	if err != nil {
		return uuid.Nil, err
	}
	if caller.MustChangePassword {
		return uuid.Nil, fmt.Errorf("iam.Authenticate: %w", errPasswordChangeRequired)
	}
	return caller.UserID, nil
}

// Me returns the profile of the caller.
func (s *Service) Me(ctx context.Context, userID uuid.UUID) (Profile, error) {
	user, err := s.store.GetUser(ctx, userID)
	// A valid token of a removed account, or of one that may no longer sign in,
	// is no longer accepted.
	if errors.Is(err, apperr.ErrNotFound) || (err == nil && signInRefusal(user) != nil) {
		return Profile{}, fmt.Errorf("iam.Me: %w", apperr.ErrUnauthorized)
	}
	if err != nil {
		return Profile{}, fmt.Errorf("iam.Me: %w", err)
	}
	roles, err := s.store.ListRoleAssignments(ctx, userID)
	if err != nil {
		return Profile{}, fmt.Errorf("iam.Me: %w", err)
	}
	capabilities, err := s.store.ListSystemCapabilities(ctx, userID)
	if err != nil {
		return Profile{}, fmt.Errorf("iam.Me: %w", err)
	}
	preferredLanguage, err := s.store.GetUserPreferredLanguage(ctx, userID)
	if err != nil {
		return Profile{}, fmt.Errorf("iam.Me: %w", err)
	}
	return Profile{
		User:         user,
		Roles:        roles,
		Capabilities: capabilities,
		Details:      UserProfile{PreferredLanguage: preferredLanguage},
	}, nil
}

// publish is called only after a successful commit. Failures are logged because
// the change itself already happened.
func (s *Service) publish(ctx context.Context, event eventbus.Event) {
	if err := s.publisher.PublishAsync(ctx, event); err != nil {
		s.logger.ErrorContext(ctx, "publish event",
			slog.String("event", event.EventName()), slog.Any("error", err))
	}
}

// invalidate drops cached permissions after a committed change. If it fails the
// cache stays stale for at most rbac.CacheTTL.
func (s *Service) invalidate(ctx context.Context, userID uuid.UUID) {
	if err := s.authorizer.InvalidateUser(ctx, userID); err != nil {
		s.logger.WarnContext(ctx, "invalidate permissions",
			slog.String("user_id", userID.String()), slog.Any("error", err))
	}
}
