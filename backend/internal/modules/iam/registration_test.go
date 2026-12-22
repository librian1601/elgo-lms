package iam

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
	"github.com/librian1601/elgo-lms/backend/internal/platform/mailer"
	"github.com/librian1601/elgo-lms/backend/internal/platform/secretbox"
)

// fakeMail records the messages and the configuration they were sent with.
type fakeMail struct {
	configs  []mailer.Config
	messages []mailer.Message
	err      error
	// sending, if set, runs while a message is on its way.
	sending func()
}

func (m *fakeMail) Send(_ context.Context, msg mailer.Message) error {
	if m.sending != nil {
		m.sending()
	}
	if m.err != nil {
		return m.err
	}
	m.messages = append(m.messages, msg)
	return nil
}

func (m *fakeMail) MailSite(context.Context) (mailer.Site, error) {
	return mailer.Site{}, errors.New("no site settings")
}

// newMailFixture is newFixture with email set up and registration in mode.
func newMailFixture(t *testing.T, mode string) (*fixture, *fakeMail) {
	t.Helper()
	f := newFixture(t)
	f.authorizer.granted[f.adminID] = append(f.authorizer.granted[f.adminID], CapSystemManage)
	box, err := secretbox.New(testSecret)
	if err != nil {
		t.Fatalf("secretbox.New: %v", err)
	}
	mail := &fakeMail{}
	f.service.SetMail(Mail{
		Box: box, Site: mail, FrontendOrigin: "https://lms.example.test/",
		NewSender: func(cfg mailer.Config) mailer.Sender {
			mail.configs = append(mail.configs, cfg)
			return mail
		},
	})
	f.store.auth.RegistrationMode = mode
	f.store.smtp = SMTPSettings{
		Enabled: true, Host: "smtp.example.test", Port: 587, Encryption: mailer.EncryptionSTARTTLS, FromAddress: "no-reply@example.test",
	}
	return f, mail
}

func validRegistration() Registration {
	return Registration{FirstName: "Budi", LastName: "Baru", Username: "budi", Email: "budi@example.test", Password: "s3cret-password"}
}

func (f *fixture) userNamed(t *testing.T, username string) User {
	t.Helper()
	user, err := f.store.GetUserByLogin(t.Context(), username)
	if err != nil {
		t.Fatalf("user %s: %v", username, err)
	}
	return user
}

func (f *fixture) register(t *testing.T) User {
	t.Helper()
	if _, err := f.service.Register(t.Context(), validRegistration()); err != nil {
		t.Fatalf("Register: %v", err)
	}
	return f.userNamed(t, "budi")
}

func linkToken(t *testing.T, msg mailer.Message) string {
	t.Helper()
	_, after, found := strings.Cut(msg.Text, "https://lms.example.test/verify-email?token=")
	if !found {
		t.Fatalf("no link in %q", msg.Text)
	}
	token, _, _ := strings.Cut(after, "\n")
	return token
}

// codeOf is the code clients see for err, or empty.
func codeOf(err error) string {
	var denied *apperr.DeniedError
	var conflict *apperr.ConflictError
	var invalid *apperr.ValidationError
	var unavailable *apperr.UnavailableError
	switch {
	case errors.As(err, &denied):
		return denied.Code
	case errors.As(err, &conflict):
		return conflict.Code
	case errors.As(err, &invalid):
		return invalid.Code
	case errors.As(err, &unavailable):
		return unavailable.Code
	default:
		return ""
	}
}

func TestSignInRefusal(t *testing.T) {
	t.Parallel()
	now := time.Now()
	ok := User{AuthMethod: AuthEmail, EmailVerifiedAt: &now, ApprovalStatus: ApprovalApproved}
	for _, tt := range []struct {
		name   string
		change func(*User)
		code   string
		// kind of the refusal of a sign-in; a session always ends with 401.
		kind error
	}{
		{"complete", func(*User) {}, "", nil},
		{"unverified", func(u *User) { u.EmailVerifiedAt = nil }, "email_not_verified", apperr.ErrForbidden},
		{"pending", func(u *User) { u.ApprovalStatus = ApprovalPending }, "account_pending_approval", apperr.ErrForbidden},
		{"rejected", func(u *User) { u.ApprovalStatus = ApprovalRejected }, "account_rejected", apperr.ErrForbidden},
		{"pending and unverified", func(u *User) { u.ApprovalStatus, u.EmailVerifiedAt = ApprovalPending, nil }, "email_not_verified", apperr.ErrForbidden},
		{"rejected and unverified", func(u *User) { u.ApprovalStatus, u.EmailVerifiedAt = ApprovalRejected, nil }, "account_rejected", apperr.ErrForbidden},
		{"suspended and pending", func(u *User) { u.Suspended, u.ApprovalStatus = true, ApprovalPending }, "account_suspended", apperr.ErrUnauthorized},
		{"no status", func(u *User) { u.ApprovalStatus = "" }, "account_pending_approval", apperr.ErrForbidden},
	} {
		user := ok
		tt.change(&user)
		if err := signInRefusal(user); codeOf(err) != tt.code || !errors.Is(err, tt.kind) {
			t.Errorf("%s: sign-in refusal = %v, want %s", tt.name, err, tt.code)
		}
		err := sessionRefusal(user)
		if codeOf(err) != tt.code || (tt.code != "") != errors.Is(err, apperr.ErrUnauthorized) {
			t.Errorf("%s: session refusal = %v, want a 401 %s", tt.name, err, tt.code)
		}
	}
}

func TestRegisterPublishesOnlyWhatIsKept(t *testing.T) {
	t.Parallel()
	f, mail := newMailFixture(t, RegistrationOpen)
	mail.sending = func() {
		// The account is committed by now, and nobody has heard of it.
		if len(f.publisher.events) != 0 {
			t.Errorf("published %v before the email was sent", f.publisher.events)
		}
		if !f.store.mu.TryLock() {
			t.Error("a transaction is open while the email is sent")
			return
		}
		f.store.mu.Unlock()
	}
	mail.err = &mailer.SendError{Reason: mailer.ReasonTimeout}
	if _, err := f.service.Register(t.Context(), validRegistration()); codeOf(err) != "email_delivery_failed" || !errors.Is(err, apperr.ErrUnavailable) {
		t.Fatalf("err = %v, want email_delivery_failed", err)
	}
	if len(f.publisher.events) != 0 || len(f.store.users) != 1 || len(f.store.verifications) != 0 {
		t.Errorf("events = %v, %d users, %d tokens", f.publisher.events, len(f.store.users), len(f.store.verifications))
	}

	mail.err = nil
	user := f.register(t)
	if want := []string{EventUserCreated, EventRoleAssigned}; !slices.Equal(f.publisher.events, want) {
		t.Errorf("events = %v, want %v", f.publisher.events, want)
	}
	if user.AuthMethod != AuthEmail || user.EmailVerified() || user.ApprovalStatus != ApprovalApproved {
		t.Errorf("user = %+v", user)
	}
	if strings.Contains(f.logs.String(), linkToken(t, mail.messages[0])) {
		t.Error("the token was logged")
	}
}

func TestVerifyEmailExpires(t *testing.T) {
	t.Parallel()
	f, mail := newMailFixture(t, RegistrationOpen)
	f.register(t)
	token := linkToken(t, mail.messages[0])

	f.service.now = func() time.Time { return time.Now().Add(verificationTTL + time.Second) }
	if _, err := f.service.VerifyEmail(t.Context(), token); codeOf(err) != "invalid_or_expired_token" {
		t.Errorf("expired: err = %v", err)
	}
	f.service.now = func() time.Time { return time.Now().Add(verificationTTL - time.Minute) }
	if status, err := f.service.VerifyEmail(t.Context(), " "+token+"\n"); err != nil || status != ApprovalApproved {
		t.Errorf("in time: %q, %v", status, err)
	}
}

func TestChangedEmailNeedsNewLink(t *testing.T) {
	t.Parallel()
	f, mail := newMailFixture(t, RegistrationOpen)
	user := f.register(t)
	email := "other@example.test"
	if _, err := f.service.UpdateUser(t.Context(), f.adminID, user.ID, UserChanges{Email: &email}); err != nil {
		t.Fatalf("UpdateUser: %v", err)
	}
	if _, err := f.service.VerifyEmail(t.Context(), linkToken(t, mail.messages[0])); codeOf(err) != "invalid_or_expired_token" {
		t.Errorf("the link to the old address verified the new one: %v", err)
	}
}

func TestSendRequestedVerification(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name   string
		email  string
		change func(*fixture, *User)
		sent   bool
	}{
		{"waiting", "BUDI@example.test", nil, true},
		{"waiting for approval too", "budi@example.test", func(_ *fixture, u *User) { u.ApprovalStatus = ApprovalPending }, true},
		{"unknown", "nobody@example.test", nil, false},
		{"verified", "ani@example.com", nil, false},
		{"rejected", "budi@example.test", func(_ *fixture, u *User) { u.ApprovalStatus = ApprovalRejected }, false},
		{"suspended", "budi@example.test", func(_ *fixture, u *User) { u.Suspended = true }, false},
		{"not registered by email", "budi@example.test", func(_ *fixture, u *User) { u.AuthMethod = AuthManual }, false},
		{"email turned off", "budi@example.test", func(f *fixture, _ *User) { f.store.smtp.Enabled = false }, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			f, mail := newMailFixture(t, RegistrationOpen)
			user := f.register(t)
			if tt.change != nil {
				tt.change(f, &user)
				f.store.users[user.ID] = user
			}
			if err := f.service.SendRequestedVerification(t.Context(), VerificationRequested{Email: tt.email}); err != nil {
				t.Fatalf("SendRequestedVerification: %v", err)
			}
			if sent := len(mail.messages) == 2; sent != tt.sent {
				t.Fatalf("sent = %v, want %v", sent, tt.sent)
			}
			_, err := f.service.VerifyEmail(t.Context(), linkToken(t, mail.messages[0]))
			if tt.sent && err == nil {
				t.Error("the earlier link still works")
			}
		})
	}
}

// Asking for another email looks nothing up, so it cannot tell accounts apart.
func TestRequestVerificationOnlyPublishes(t *testing.T) {
	t.Parallel()
	f, mail := newMailFixture(t, RegistrationOpen)
	f.service.store = nil
	for _, email := range []string{"ani@example.com", "nobody@example.test", "not an address"} {
		f.service.RequestVerification(t.Context(), email)
	}
	if want := []string{EventVerificationRequested, EventVerificationRequested}; !slices.Equal(f.publisher.events, want) {
		t.Errorf("events = %v, want %v", f.publisher.events, want)
	}
	if len(mail.messages) != 0 {
		t.Error("an email was sent while the caller waits")
	}
}

func TestEnsureAdminRefusesIncompleteRegistration(t *testing.T) {
	t.Parallel()
	f, _ := newMailFixture(t, RegistrationOpen)
	user := f.register(t)
	input := NewUser{Email: user.Email, Username: "operator", FirstName: "Op", LastName: "Erator", Password: userPassword}
	if _, err := f.service.EnsureAdmin(t.Context(), input); codeOf(err) != "registration_incomplete" {
		t.Errorf("err = %v, want registration_incomplete", err)
	}
	if admin, err := f.service.isSystemAdmin(t.Context(), user.ID); err != nil || admin {
		t.Errorf("admin = %v, %v; want no role", admin, err)
	}
}

func TestSMTPPasswordIsSealed(t *testing.T) {
	t.Parallel()
	f, mail := newMailFixture(t, RegistrationClosed)
	const password = "smtp password"
	changes := SMTPChanges{
		Enabled: true, Host: "smtp.example.test", Port: 465, Encryption: "tls", Username: "mailer", Password: password, FromAddress: "a@example.test",
	}
	saved, err := f.service.UpdateSMTPSettings(t.Context(), f.adminID, changes)
	if err != nil || strings.Contains(string(saved.PasswordSealed), password) {
		t.Fatalf("saved = %+v, %v", saved, err)
	}
	if result, testErr := f.service.SendTestEmail(t.Context(), f.adminID, "b@example.test"); testErr != nil || !result.Success {
		t.Fatalf("SendTestEmail = %+v, %v", result, testErr)
	}
	if got := mail.configs[len(mail.configs)-1]; got.Password != password || got.Port != 465 || got.Encryption != mailer.EncryptionTLS {
		t.Errorf("config = %+v", got)
	}
	if strings.Contains(f.logs.String(), password) {
		t.Error("the password was logged")
	}
}

func TestOperatorToolsSendNoEmail(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	err := f.service.send(t.Context(), SMTPSettings{Enabled: true, Host: "smtp.example.test", FromAddress: "a@example.test"},
		func(site mailer.Site) (mailer.Message, error) { return mailer.TestEmail(site, "b@example.test") })
	if !errors.Is(err, mailer.ErrSMTPDisabled) {
		t.Errorf("err = %v, want ErrSMTPDisabled", err)
	}
}

func TestApprovalNeedsPendingAccount(t *testing.T) {
	t.Parallel()
	f, _ := newMailFixture(t, RegistrationApproval)
	if _, err := f.service.ApproveUser(t.Context(), f.adminID, f.userID, false); codeOf(err) != "approval_not_pending" {
		t.Errorf("approve: %v", err)
	}
	if _, err := f.service.RejectUser(t.Context(), f.adminID, f.userID, ""); codeOf(err) != "approval_not_pending" {
		t.Errorf("reject: %v", err)
	}
	if _, err := f.service.ApproveUser(t.Context(), f.adminID, uuid.New(), false); !errors.Is(err, apperr.ErrNotFound) {
		t.Errorf("unknown: %v", err)
	}
	if user := f.store.users[f.userID]; user.ApprovalStatus != ApprovalApproved {
		t.Errorf("status = %s", user.ApprovalStatus)
	}
}

func TestEmailDomains(t *testing.T) {
	t.Parallel()
	f := fieldErrors{}
	got := f.emailDomains("domains", []string{" Example.ORG ", "@mail.example.org", "example.org", "", "xn--bcher-kva.example"})
	if want := []string{"example.org", "mail.example.org", "xn--bcher-kva.example"}; !slices.Equal(got, want) || f.err() != nil {
		t.Errorf("domains = %q, %v; want %q", got, f, want)
	}
	for _, bad := range []string{
		"example", ".example.org", "example.org.", "exam ple.org", "a@example.org", "*.example.org", "192.0.2.1",
		strings.Repeat("a", 64) + ".org", strings.Repeat("a.", 130) + "org", "example.org\r\nx.org",
	} {
		f = fieldErrors{}
		if f.emailDomains("domains", []string{bad}); f["domains"] == "" {
			t.Errorf("%q was accepted", bad)
		}
	}
	many := make([]string, maxAllowedDomains+1)
	for i := range many {
		many[i] = "d" + strings.Repeat("x", i%60) + string(rune('a'+i/60)) + ".example.org"
	}
	f = fieldErrors{}
	if f.emailDomains("domains", many); f["domains"] == "" {
		t.Error("too many domains were accepted")
	}
}

func TestNormalizeReason(t *testing.T) {
	t.Parallel()
	if got, err := normalizeReason("  first\r\nsecond \n"); err != nil || got != "first\nsecond" {
		t.Errorf("reason = %q, %v", got, err)
	}
	for _, bad := range []string{"nul\x00", "bell\a", "\xff", strings.Repeat("a", maxRejectionReasonLen+1)} {
		if _, err := normalizeReason(bad); !errors.Is(err, apperr.ErrValidation) {
			t.Errorf("%q: err = %v, want a validation error", bad, err)
		}
	}
}
