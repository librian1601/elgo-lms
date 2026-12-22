package iam

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
	"github.com/librian1601/elgo-lms/backend/internal/platform/mailer"
	"github.com/librian1601/elgo-lms/backend/internal/platform/secretbox"
)

const (
	// smtpPasswordPurpose binds the sealed password to the column it is kept in.
	smtpPasswordPurpose = "smtp_settings.password" // #nosec G101 -- a label, not a password
	// reasonPasswordUnreadable: the password was sealed under another JWT_SECRET.
	reasonPasswordUnreadable mailer.Reason = "password_unreadable" // #nosec G101 -- not a password

	maxHostLen        = 253
	maxPort           = 65535
	maxAllowedDomains = 100
)

var (
	errSMTPNotConfigured = apperr.Unavailable("smtp_not_configured", "the server is not set up to send email")

	// hostPattern also allows underscores, which container networks use.
	hostPattern   = regexp.MustCompile(`^[a-z0-9_]([a-z0-9_-]*[a-z0-9_])?(\.[a-z0-9_]([a-z0-9_-]*[a-z0-9_])?)*$`)
	domainPattern = regexp.MustCompile(`^([a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?\.)+[a-z]([a-z0-9-]{0,61}[a-z0-9])$`)
)

// SiteInfo tells which portal the emails speak for.
type SiteInfo interface {
	MailSite(ctx context.Context) (mailer.Site, error)
}

// Mail is what the service needs to send email.
type Mail struct {
	// Box seals the SMTP password.
	Box *secretbox.Box
	// NewSender makes the Sender of the stored settings.
	NewSender func(mailer.Config) mailer.Sender
	Site      SiteInfo
	// FrontendOrigin starts the links in the emails.
	FrontendOrigin string
}

// SetMail attaches what sending email takes. Without it, as in operator tools,
// nothing can be sent.
func (s *Service) SetMail(mail Mail) {
	mail.FrontendOrigin = strings.TrimRight(mail.FrontendOrigin, "/")
	s.mail = mail
}

// GetSMTPSettings returns how the server sends email. Requires system:manage.
func (s *Service) GetSMTPSettings(ctx context.Context, actorID uuid.UUID) (SMTPSettings, error) {
	if err := s.require(ctx, actorID, CapSystemManage); err != nil {
		return SMTPSettings{}, fmt.Errorf("iam.GetSMTPSettings: %w", err)
	}
	settings, err := s.store.GetSMTPSettings(ctx)
	if err != nil {
		return SMTPSettings{}, fmt.Errorf("iam.GetSMTPSettings: %w", err)
	}
	return settings, nil
}

// UpdateSMTPSettings changes how the server sends email. The stored password is
// kept unless changes brings another or clears it. Requires system:manage.
func (s *Service) UpdateSMTPSettings(ctx context.Context, actorID uuid.UUID, changes SMTPChanges) (SMTPSettings, error) {
	if err := s.require(ctx, actorID, CapSystemManage); err != nil {
		return SMTPSettings{}, fmt.Errorf("iam.UpdateSMTPSettings: %w", err)
	}
	next, err := changes.normalize()
	if err != nil {
		return SMTPSettings{}, fmt.Errorf("iam.UpdateSMTPSettings: %w", err)
	}
	if changes.Password != "" {
		if s.mail.Box == nil {
			return SMTPSettings{}, errors.New("iam.UpdateSMTPSettings: no key to encrypt the password")
		}
		if next.PasswordSealed, err = s.mail.Box.Seal([]byte(changes.Password), smtpPasswordPurpose); err != nil {
			return SMTPSettings{}, fmt.Errorf("iam.UpdateSMTPSettings: %w", err)
		}
	}

	var saved SMTPSettings
	err = s.store.InTx(ctx, func(q Querier) error {
		current, txErr := q.LockSMTPSettings(ctx)
		if txErr != nil {
			return txErr
		}
		if changes.Password == "" && !changes.ClearPassword {
			next.PasswordSealed = current.PasswordSealed
		}
		saved, txErr = q.UpdateSMTPSettings(ctx, next)
		return txErr
	})
	if err != nil {
		return SMTPSettings{}, fmt.Errorf("iam.UpdateSMTPSettings: %w", err)
	}
	s.logger.InfoContext(ctx, "smtp settings changed", slog.String("actor_id", actorID.String()),
		slog.Bool("enabled", saved.Enabled), slog.String("host", saved.Host))
	return saved, nil
}

// normalize returns the settings without a password.
func (c SMTPChanges) normalize() (SMTPSettings, error) {
	f := fieldErrors{}
	host := strings.ToLower(strings.TrimSpace(c.Host))
	if host != "" && net.ParseIP(host) == nil && (len(host) > maxHostLen || !hostPattern.MatchString(host)) {
		f.add("host", "must be a host name or an IP address")
	}
	if c.Port < 1 || c.Port > maxPort {
		f.add("port", "must be between 1 and 65535")
	}
	encryption := mailer.Encryption(c.Encryption)
	if !encryption.Valid() {
		f.add("encryption", "must be starttls, tls or none")
	}
	address := strings.TrimSpace(c.FromAddress)
	if address != "" {
		if _, err := normalizeEmail(address); err != nil {
			f.add("from_address", "must be a valid email address")
		}
	}
	if c.Enabled {
		if host == "" {
			f.add("host", "is required")
		}
		if address == "" {
			f.add("from_address", "is required")
		}
	}
	switch {
	case c.Password == "":
	case c.ClearPassword:
		f.add("password", "cannot be set and cleared at once")
	case !validText(c.Password) || strings.ContainsFunc(c.Password, unicode.IsControl) ||
		utf8.RuneCountInString(c.Password) > maxShortTextLen:
		f.add("password", fmt.Sprintf("must be one line of at most %d characters", maxShortTextLen))
	}
	return SMTPSettings{
		Enabled: c.Enabled, Host: host, Port: c.Port, Encryption: encryption,
		Username: f.line("username", c.Username, maxShortTextLen),
		FromName: f.line("from_name", c.FromName, maxNameLen), FromAddress: address,
	}, f.err()
}

// SendTestEmail sends an email with the stored settings, enabled or not, and
// reports how that went. Requires system:manage.
func (s *Service) SendTestEmail(ctx context.Context, actorID uuid.UUID, to string) (SMTPTestResult, error) {
	if err := s.require(ctx, actorID, CapSystemManage); err != nil {
		return SMTPTestResult{}, fmt.Errorf("iam.SendTestEmail: %w", err)
	}
	to, err := normalizeEmail(to)
	if err != nil {
		return SMTPTestResult{}, fmt.Errorf("iam.SendTestEmail: %w",
			apperr.Invalid("to_email", "must be a valid email address"))
	}
	settings, err := s.store.GetSMTPSettings(ctx)
	if err != nil {
		return SMTPTestResult{}, fmt.Errorf("iam.SendTestEmail: %w", err)
	}
	if !settings.addressed() {
		return SMTPTestResult{}, fmt.Errorf("iam.SendTestEmail: %w", errSMTPNotConfigured)
	}
	err = s.send(ctx, settings, func(site mailer.Site) (mailer.Message, error) { return mailer.TestEmail(site, to) })
	var failed *mailer.SendError
	if errors.As(err, &failed) {
		s.logger.WarnContext(ctx, "smtp test failed", slog.Any("error", err))
		return SMTPTestResult{Reason: failed.Reason, ServerReply: failed.Reply}, nil
	}
	if err != nil {
		return SMTPTestResult{}, fmt.Errorf("iam.SendTestEmail: %w", err)
	}
	return SMTPTestResult{Success: true}, nil
}

// send composes a message for the site and hands it to the SMTP server of
// settings, whether or not they are enabled; callers check Configured.
func (s *Service) send(ctx context.Context, settings SMTPSettings, compose func(mailer.Site) (mailer.Message, error)) error {
	sender, err := s.sender(settings)
	if err != nil {
		return err
	}
	msg, err := compose(s.mailSite(ctx))
	if err != nil {
		return err
	}
	return sender.Send(ctx, msg)
}

func (s *Service) sender(settings SMTPSettings) (mailer.Sender, error) {
	if s.mail.NewSender == nil || !settings.addressed() {
		return mailer.NoopSender{}, nil
	}
	var password []byte
	if len(settings.PasswordSealed) > 0 {
		var err error
		if password, err = s.mail.Box.Open(settings.PasswordSealed, smtpPasswordPurpose); err != nil {
			return nil, &mailer.SendError{Reason: reasonPasswordUnreadable, Err: err}
		}
	}
	return s.mail.NewSender(mailer.Config{
		Host: settings.Host, Port: settings.Port, Encryption: settings.Encryption,
		Username: settings.Username, Password: string(password),
		FromName: settings.FromName, FromAddress: settings.FromAddress,
	}), nil
}

// mailSite falls back to the default name and language: an email in those is
// better than none.
func (s *Service) mailSite(ctx context.Context) mailer.Site {
	if s.mail.Site == nil {
		return mailer.Site{}
	}
	site, err := s.mail.Site.MailSite(ctx)
	if err != nil {
		s.logger.WarnContext(ctx, "read site name and language for email", slog.Any("error", err))
		return mailer.Site{}
	}
	return site
}

// GetAuthSettings returns who may register. Requires system:manage.
func (s *Service) GetAuthSettings(ctx context.Context, actorID uuid.UUID) (AuthConfig, error) {
	if err := s.require(ctx, actorID, CapSystemManage); err != nil {
		return AuthConfig{}, fmt.Errorf("iam.GetAuthSettings: %w", err)
	}
	return s.AuthConfig(ctx)
}

// UpdateAuthSettings changes who may register. Requires system:manage.
func (s *Service) UpdateAuthSettings(ctx context.Context, actorID uuid.UUID, mode string, domains []string) (AuthConfig, error) {
	if err := s.require(ctx, actorID, CapSystemManage); err != nil {
		return AuthConfig{}, fmt.Errorf("iam.UpdateAuthSettings: %w", err)
	}
	f := fieldErrors{}
	switch mode {
	case RegistrationClosed, RegistrationOpen, RegistrationApproval:
	default:
		f.add("registration_mode", "must be closed, open or approval")
	}
	domains = f.emailDomains("allowed_email_domains", domains)
	if err := f.err(); err != nil {
		return AuthConfig{}, fmt.Errorf("iam.UpdateAuthSettings: %w", err)
	}
	saved, err := s.store.UpdateAuthSettings(ctx, AuthSettings{RegistrationMode: mode, AllowedEmailDomains: domains})
	if err != nil {
		return AuthConfig{}, fmt.Errorf("iam.UpdateAuthSettings: %w", err)
	}
	s.logger.InfoContext(ctx, "registration settings changed", slog.String("actor_id", actorID.String()),
		slog.String("registration_mode", saved.RegistrationMode))
	smtp, err := s.store.GetSMTPSettings(ctx)
	if err != nil {
		return AuthConfig{}, fmt.Errorf("iam.UpdateAuthSettings: %w", err)
	}
	return AuthConfig{AuthSettings: saved, SMTPConfigured: smtp.Configured()}, nil
}

// emailDomains normalizes domains: lower case, without a leading @, blank
// entries or repeats, in the order given.
func (f fieldErrors) emailDomains(field string, domains []string) []string {
	out := make([]string, 0, len(domains))
	for _, domain := range domains {
		domain = strings.ToLower(strings.TrimPrefix(strings.TrimSpace(domain), "@"))
		if domain == "" || slices.Contains(out, domain) {
			continue
		}
		if len(domain) > maxHostLen || !domainPattern.MatchString(domain) {
			f.add(field, "each domain must look like example.org")
			continue
		}
		out = append(out, domain)
	}
	if len(out) > maxAllowedDomains {
		f.add(field, fmt.Sprintf("must list at most %d domains", maxAllowedDomains))
	}
	return out
}

// normalizeReason trims the reason of a rejection, which may have several lines.
func normalizeReason(reason string) (string, error) {
	reason = strings.TrimSpace(strings.ReplaceAll(reason, "\r\n", "\n"))
	if reason == "" {
		return "", nil
	}
	control := func(r rune) bool { return r != '\n' && r != '\t' && unicode.IsControl(r) }
	if !validText(reason) || strings.ContainsFunc(reason, control) {
		return "", apperr.Invalid("reason", "contains invalid characters")
	}
	if utf8.RuneCountInString(reason) > maxRejectionReasonLen {
		return "", apperr.Invalid("reason", fmt.Sprintf("must be at most %d characters", maxRejectionReasonLen))
	}
	return reason, nil
}
