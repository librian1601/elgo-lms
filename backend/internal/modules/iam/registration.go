package iam

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
	"github.com/librian1601/elgo-lms/backend/internal/platform/eventbus"
	"github.com/librian1601/elgo-lms/backend/internal/platform/mailer"
	"github.com/librian1601/elgo-lms/backend/internal/platform/rbac"
)

const (
	verificationTTL = 24 * time.Hour
	// undoTimeout bounds taking back a registration whose email was not sent.
	undoTimeout = 5 * time.Second
	// maxVerificationTokenLen is well above the 43 characters of a token.
	maxVerificationTokenLen = 200
	maxRejectionReasonLen   = 500
)

var (
	errRegistrationClosed    = apperr.Forbidden("registration_closed", "registration is closed")
	errEmailTaken            = apperr.Conflict("email_taken", "an account with this email already exists")
	errUsernameTaken         = apperr.Conflict("username_taken", "this username is already in use")
	errEmailDomainNotAllowed = apperr.InvalidCode("email_domain_not_allowed",
		"registration is limited to certain email domains",
		map[string]string{"email": "must be an address of an allowed domain"})
	errEmailNotDelivered = apperr.Unavailable("email_delivery_failed",
		"the verification email could not be sent; nothing was registered, try again later")
	errInvalidVerification = apperr.InvalidCode("invalid_or_expired_token",
		"the verification link is not valid or has expired", nil)
	errApprovalNotPending = apperr.Conflict("approval_not_pending", "this account is not waiting for approval")
	errApproveUnverified  = apperr.Conflict("email_not_verified",
		"the user has not verified their email address yet; set verify_email to approve anyway")
)

// AuthConfig returns what visitors may know about registering and signing in.
func (s *Service) AuthConfig(ctx context.Context) (AuthConfig, error) {
	settings, err := s.store.GetAuthSettings(ctx)
	if err != nil {
		return AuthConfig{}, fmt.Errorf("iam.AuthConfig: %w", err)
	}
	return s.authConfigOf(ctx, settings)
}

func (s *Service) authConfigOf(ctx context.Context, settings AuthSettings) (AuthConfig, error) {
	smtp, err := s.store.GetSMTPSettings(ctx)
	if err != nil {
		return AuthConfig{}, fmt.Errorf("iam.AuthConfig: %w", err)
	}
	_, googleErr := s.googleClient(settings)
	_, oidcErr := s.oidcCredentials(settings)
	_, ldapErr := s.ldapConfig(settings, true)
	_, casErr := s.casConfig(settings)
	return AuthConfig{
		AuthSettings:      settings,
		SMTPConfigured:    smtp.Configured(),
		GoogleConfigured:  googleErr == nil,
		GoogleRedirectURI: s.google.RedirectURI,
		OIDCConfigured:    oidcErr == nil,
		OIDCRedirectURI:   s.enterprise.OIDCRedirectURI,
		LDAPConfigured:    ldapErr == nil,
		CASConfigured:     casErr == nil,
		CASCallbackURI:    s.enterprise.CASCallbackURI,
	}, nil
}

// Register creates the account of a visitor and emails them a link to verify
// their address. It reports whether an administrator has to approve the account
// after that. An account whose email could not be sent is not kept.
func (s *Service) Register(ctx context.Context, input Registration) (requiresApproval bool, err error) {
	settings, err := s.store.GetAuthSettings(ctx)
	if err != nil {
		return false, fmt.Errorf("iam.Register: %w", err)
	}
	if settings.RegistrationMode != RegistrationOpen && settings.RegistrationMode != RegistrationApproval {
		return false, fmt.Errorf("iam.Register: %w", errRegistrationClosed)
	}
	smtp, err := s.store.GetSMTPSettings(ctx)
	if err != nil {
		return false, fmt.Errorf("iam.Register: %w", err)
	}
	if !smtp.Configured() {
		return false, fmt.Errorf("iam.Register: %w", errSMTPNotConfigured)
	}

	account, err := normalizeNewUser(NewUser{
		Email: input.Email, Username: input.Username, FirstName: input.FirstName, LastName: input.LastName,
		Password: input.Password, AuthMethod: AuthEmail,
	})
	if err != nil {
		return false, fmt.Errorf("iam.Register: %w", err)
	}
	if !settings.allows(account.Email) {
		return false, fmt.Errorf("iam.Register: %w", errEmailDomainNotAllowed)
	}

	user := User{
		Email: account.Email, Username: account.Username, FirstName: account.FirstName, LastName: account.LastName,
		AuthMethod: AuthEmail, EmailVisibility: account.EmailVisibility, ApprovalStatus: ApprovalApproved,
	}
	if settings.RegistrationMode == RegistrationApproval {
		user.ApprovalStatus = ApprovalPending
	}
	if user.PasswordHash, err = s.hash(ctx, account.Password); err != nil {
		return false, fmt.Errorf("iam.Register: %w", err)
	}
	if user.ID, err = uuid.NewV7(); err != nil {
		return false, fmt.Errorf("iam.Register: %w", err)
	}

	var token string
	var role RoleAssignment
	err = s.store.InTx(ctx, func(q Querier) error {
		if takenErr := checkNamesFree(ctx, q, user); takenErr != nil {
			return takenErr
		}
		created, createErr := q.CreateUser(ctx, user)
		if createErr != nil {
			return createErr
		}
		user = created
		if role, createErr = assign(ctx, q, user.ID, RoleStudent, rbac.ContextSystem, nil); createErr != nil {
			return createErr
		}
		token, createErr = s.newVerificationToken(ctx, q, user.ID)
		return createErr
	})
	if err != nil {
		return false, fmt.Errorf("iam.Register: %w", err)
	}

	// Only now: a slow mail server must not hold a transaction open.
	if err = s.sendVerification(ctx, smtp, user, token); err != nil {
		s.logger.ErrorContext(ctx, "registration taken back: verification email not sent",
			slog.String("user_id", user.ID.String()), slog.Any("error", err))
		s.undoRegistration(ctx, user.ID)
		return false, fmt.Errorf("iam.Register: %w", errEmailNotDelivered)
	}

	s.publish(ctx, UserCreated{
		UserID: user.ID, Email: user.Email, Username: user.Username, OccurredAt: s.now().UTC(),
	})
	s.invalidate(ctx, user.ID)
	s.publish(ctx, RoleAssigned{s.roleChange(role, nil)})
	return user.ApprovalStatus == ApprovalPending, nil
}

// allows reports whether an address may register. Subdomains of an allowed
// domain are not included.
func (a AuthSettings) allows(email string) bool {
	if len(a.AllowedEmailDomains) == 0 {
		return true
	}
	domain := strings.ToLower(email[strings.LastIndexByte(email, '@')+1:])
	return slices.Contains(a.AllowedEmailDomains, domain)
}

// checkNamesFree tells a registering visitor which name is in use. Of two who
// register at once, the unique indexes stop the second with a plain conflict.
func checkNamesFree(ctx context.Context, q Querier, user User) error {
	emails, err := q.ListExistingEmailsLower(ctx, []string{strings.ToLower(user.Email)})
	if err != nil {
		return err
	}
	if len(emails) > 0 {
		return errEmailTaken
	}
	usernames, err := q.ListExistingUsernames(ctx, []string{user.Username})
	if err != nil {
		return err
	}
	if len(usernames) > 0 {
		return errUsernameTaken
	}
	return nil
}

// newVerificationToken replaces the verification links of a user with a new
// one, and returns its token. Only the hash is stored.
func (s *Service) newVerificationToken(ctx context.Context, q Querier, userID uuid.UUID) (string, error) {
	if err := q.CancelEmailVerificationTokens(ctx, userID); err != nil {
		return "", err
	}
	id, err := uuid.NewV7()
	if err != nil {
		return "", err
	}
	// The same kind of secret as a refresh token: 32 random bytes.
	raw, hash, err := newRefreshToken()
	if err != nil {
		return "", err
	}
	return raw, q.CreateEmailVerificationToken(ctx, EmailVerificationToken{
		ID: id, UserID: userID, TokenHash: hash, ExpiresAt: s.now().UTC().Add(verificationTTL),
	})
}

func (s *Service) sendVerification(ctx context.Context, smtp SMTPSettings, user User, token string) error {
	link := s.mail.FrontendOrigin + "/verify-email?token=" + url.QueryEscape(token)
	return s.send(ctx, smtp, func(site mailer.Site) (mailer.Message, error) {
		return mailer.VerificationEmail(site, user.Email, link, verificationTTL)
	})
}

// undoRegistration deletes an account that nobody could ever verify, also when
// the request has ended. If that fails the account stays, unverified, and its
// owner can ask for another email.
func (s *Service) undoRegistration(ctx context.Context, userID uuid.UUID) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), undoTimeout)
	defer cancel()
	if err := s.store.DeleteUnverifiedUser(ctx, userID); err != nil {
		s.logger.ErrorContext(ctx, "delete registration without verification email",
			slog.String("user_id", userID.String()), slog.Any("error", err))
	}
}

// VerifyEmail spends the token of a verification link and returns the approval
// status of its account.
func (s *Service) VerifyEmail(ctx context.Context, token string) (approvalStatus string, err error) {
	token = strings.TrimSpace(token)
	if !validText(token) || len(token) > maxVerificationTokenLen {
		return "", fmt.Errorf("iam.VerifyEmail: %w", errInvalidVerification)
	}
	now := s.now().UTC()
	var user User
	err = s.store.InTx(ctx, func(q Querier) error {
		userID, txErr := q.UseEmailVerificationToken(ctx, hashRefreshToken(token), now)
		if txErr != nil {
			return txErr
		}
		user, txErr = q.MarkEmailVerified(ctx, userID, now)
		return txErr
	})
	// Either there is no such token, or its account was deleted.
	if errors.Is(err, apperr.ErrNotFound) {
		return "", fmt.Errorf("iam.VerifyEmail: %w", errInvalidVerification)
	}
	if err != nil {
		return "", fmt.Errorf("iam.VerifyEmail: %w", err)
	}
	s.publish(ctx, EmailVerified{UserID: user.ID, ApprovalStatus: user.ApprovalStatus, OccurredAt: now})
	return user.ApprovalStatus, nil
}

// RequestVerification asks for another verification email. It looks nothing up:
// the work happens in the background (SendRequestedVerification), so neither the
// answer nor the time it takes tells whether the address has an account.
func (s *Service) RequestVerification(ctx context.Context, email string) {
	email, err := normalizeEmail(email)
	if err != nil {
		return
	}
	s.publish(ctx, VerificationRequested{Email: email})
}

// Bus is satisfied by *eventbus.Bus.
type Bus interface {
	Subscribe(name string, handler eventbus.Handler) (unsubscribe func())
}

// Subscribe attaches the work this module does in the background. The returned
// function removes all subscriptions.
func (s *Service) Subscribe(bus Bus) (unsubscribe func()) {
	unsubVerify := bus.Subscribe(EventVerificationRequested, s.SendRequestedVerification)
	unsubReset := bus.Subscribe(EventPasswordResetRequested, s.SendRequestedPasswordReset)
	return func() {
		unsubVerify()
		unsubReset()
	}
}

// SendRequestedVerification handles VerificationRequested. It emails a new link,
// which replaces the earlier ones, if the address belongs to a registration
// that still has to be verified, and does nothing otherwise.
func (s *Service) SendRequestedVerification(ctx context.Context, event eventbus.Event) error {
	requested, ok := event.(VerificationRequested)
	if !ok {
		return fmt.Errorf("iam.SendRequestedVerification: unexpected event %T", event)
	}
	smtp, err := s.store.GetSMTPSettings(ctx)
	if err != nil {
		return fmt.Errorf("iam.SendRequestedVerification: %w", err)
	}
	if !smtp.Configured() {
		return nil
	}
	user, err := s.store.GetUserByLogin(ctx, requested.Email)
	if errors.Is(err, apperr.ErrNotFound) || (err == nil && !awaitsVerification(user)) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("iam.SendRequestedVerification: %w", err)
	}

	var token string
	err = s.store.InTx(ctx, func(q Querier) error {
		var txErr error
		if user, txErr = q.LockUser(ctx, user.ID); txErr != nil {
			return txErr
		}
		// It may have been verified, or given another address, just now.
		if !awaitsVerification(user) || !strings.EqualFold(user.Email, requested.Email) {
			return apperr.ErrNotFound
		}
		token, txErr = s.newVerificationToken(ctx, q, user.ID)
		return txErr
	})
	if errors.Is(err, apperr.ErrNotFound) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("iam.SendRequestedVerification: %w", err)
	}
	if err = s.sendVerification(ctx, smtp, user, token); err != nil {
		return fmt.Errorf("iam.SendRequestedVerification: user %s: %w", user.ID, err)
	}
	return nil
}

func awaitsVerification(user User) bool {
	return !user.EmailVerified() && user.AuthMethod == AuthEmail && !user.Suspended &&
		user.ApprovalStatus != ApprovalRejected
}

// ApproveUser lets a pending registration in and emails the user. With
// verifyEmail the administrator also vouches for an address that its owner has
// not confirmed.
func (s *Service) ApproveUser(ctx context.Context, actorID, userID uuid.UUID, verifyEmail bool) (ApprovalResult, error) {
	if err := s.require(ctx, actorID, CapUserManage); err != nil {
		return ApprovalResult{}, fmt.Errorf("iam.ApproveUser: %w", err)
	}
	now := s.now().UTC()
	user, err := s.decide(ctx, userID, func(q Querier, user User) (User, error) {
		if !user.EmailVerified() {
			if !verifyEmail {
				return User{}, errApproveUnverified
			}
			if err := q.CancelEmailVerificationTokens(ctx, userID); err != nil {
				return User{}, err
			}
			if _, err := q.MarkEmailVerified(ctx, userID, now); err != nil {
				return User{}, err
			}
		}
		user.ApprovalStatus, user.ApprovedBy, user.ApprovedAt = ApprovalApproved, &actorID, &now
		return user, nil
	})
	if err != nil {
		return ApprovalResult{}, fmt.Errorf("iam.ApproveUser: %w", err)
	}
	s.publish(ctx, RegistrationApproved{RegistrationDecision{UserID: userID, ActorID: actorID, OccurredAt: now}})
	return ApprovalResult{User: user, EmailNotified: s.notify(ctx, user, func(site mailer.Site) (mailer.Message, error) {
		return mailer.ApprovedEmail(site, user.Email, user.FullName, s.mail.FrontendOrigin+"/login")
	})}, nil
}

// RejectUser turns a pending registration down, ends whatever sessions it has
// and emails the user, unless they never confirmed that the address is theirs.
func (s *Service) RejectUser(ctx context.Context, actorID, userID uuid.UUID, reason string) (ApprovalResult, error) {
	if err := s.require(ctx, actorID, CapUserManage); err != nil {
		return ApprovalResult{}, fmt.Errorf("iam.RejectUser: %w", err)
	}
	reason, reasonErr := normalizeReason(reason)
	if reasonErr != nil {
		return ApprovalResult{}, fmt.Errorf("iam.RejectUser: %w", reasonErr)
	}
	user, err := s.decide(ctx, userID, func(q Querier, user User) (User, error) {
		if err := q.CancelEmailVerificationTokens(ctx, userID); err != nil {
			return User{}, err
		}
		if err := q.RevokeUserTokens(ctx, userID); err != nil {
			return User{}, err
		}
		user.ApprovalStatus, user.RejectionReason = ApprovalRejected, reason
		return user, nil
	})
	if err != nil {
		return ApprovalResult{}, fmt.Errorf("iam.RejectUser: %w", err)
	}
	s.publish(ctx, RegistrationRejected{RegistrationDecision{UserID: userID, ActorID: actorID, OccurredAt: s.now().UTC()}})
	result := ApprovalResult{User: user}
	if user.EmailVerified() {
		result.EmailNotified = s.notify(ctx, user, func(site mailer.Site) (mailer.Message, error) {
			return mailer.RejectedEmail(site, user.Email, user.FullName, reason)
		})
	}
	return result, nil
}

// decide saves what change makes of the approval of a pending registration. Of
// two administrators who decide at once, the second gets a conflict.
func (s *Service) decide(ctx context.Context, userID uuid.UUID, change func(Querier, User) (User, error)) (User, error) {
	var decided User
	err := s.store.InTx(ctx, func(q Querier) error {
		user, err := q.LockUser(ctx, userID)
		if err != nil {
			return err
		}
		if user.ApprovalStatus != ApprovalPending {
			return errApprovalNotPending
		}
		if user, err = change(q, user); err != nil {
			return err
		}
		decided, err = q.SaveApproval(ctx, user)
		return err
	})
	if err != nil {
		return User{}, err
	}
	s.invalidate(ctx, userID)
	return decided, nil
}

// notify emails a user about something that has already happened, and reports
// whether the mail server took it. A failure is only logged.
func (s *Service) notify(ctx context.Context, user User, compose func(mailer.Site) (mailer.Message, error)) bool {
	smtp, err := s.store.GetSMTPSettings(ctx)
	if err == nil && !smtp.Configured() {
		return false
	}
	if err == nil {
		err = s.send(ctx, smtp, compose)
	}
	if err != nil {
		s.logger.WarnContext(ctx, "email to user not sent",
			slog.String("user_id", user.ID.String()), slog.Any("error", err))
	}
	return err == nil
}
