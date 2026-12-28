package iam

import (
	"context"
	"errors"
	"log/slog"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
	"github.com/librian1601/elgo-lms/backend/internal/platform/mailer"
)

type spySender struct {
	messages []mailer.Message
	err      error
}

func (s *spySender) Send(_ context.Context, msg mailer.Message) error {
	if s.err != nil {
		return s.err
	}
	s.messages = append(s.messages, msg)
	return nil
}

func newResetHarness(t *testing.T) (*Service, *fakeStore, *spySender, *syncBuffer, uuid.UUID) {
	t.Helper()
	store := newFakeStore()
	adminID := uuid.New()
	auth := &fakeAuthorizer{granted: map[uuid.UUID][]string{
		adminID: {CapUserRead, CapUserManage, CapRoleAssign, CapSystemManage},
	}}
	var logBuf syncBuffer
	logger := slog.New(slog.NewTextHandler(&logBuf, &slog.HandlerOptions{Level: slog.LevelDebug}))
	svc, err := NewService(t.Context(), store, auth, &fakePublisher{}, nil,
		NewTokenIssuer("test-secret-0123456789abcdef0123456789", 15*time.Minute), time.Hour, logger)
	if err != nil {
		t.Fatalf("NewService: %v", err)
	}
	svc.SetPasswordHasherForTest(HashPasswordFastForTest)
	sender := &spySender{}
	svc.SetMail(Mail{
		NewSender:      func(mailer.Config) mailer.Sender { return sender },
		FrontendOrigin: "https://lms.example.test",
	})
	store.smtp = SMTPSettings{
		Enabled:     true,
		Host:        "smtp.example.test",
		Port:        587,
		Encryption:  mailer.EncryptionSTARTTLS,
		FromName:    "Campus",
		FromAddress: "no-reply@example.test",
	}
	return svc, store, sender, &logBuf, adminID
}

func TestCreateUserGeneratedPasswordNotifySMTP(t *testing.T) {
	t.Parallel()

	t.Run("sends email when SMTP enabled and never logs password", func(t *testing.T) {
		t.Parallel()
		svc, _, sender, logBuf, adminID := newResetHarness(t)

		created, err := svc.CreateUser(t.Context(), adminID, NewUser{
			Email:            "lina@example.test",
			Username:         "lina_user",
			FirstName:        "Lina",
			LastName:         "Wati",
			GeneratePassword: true,
			NotifyUser:       true,
		})
		if err != nil {
			t.Fatalf("CreateUser: %v", err)
		}
		if created.GeneratedPassword == "" || !created.EmailNotified || !created.User.ForcePasswordChange {
			t.Fatalf("created = %+v", created)
		}
		if len(sender.messages) != 1 {
			t.Fatalf("sent %d messages, want 1", len(sender.messages))
		}
		msg := sender.messages[0]
		if msg.To != "lina@example.test" || !strings.Contains(msg.Text, created.GeneratedPassword) ||
			!strings.Contains(msg.Text, "https://lms.example.test/login") {
			t.Errorf("unexpected mail: %+v", msg)
		}
		if strings.Contains(logBuf.String(), created.GeneratedPassword) {
			t.Error("generated password leaked into logs")
		}
	})

	t.Run("falls back gracefully when SMTP disabled", func(t *testing.T) {
		t.Parallel()
		svc, store, sender, _, adminID := newResetHarness(t)
		store.smtp.Enabled = false

		created, err := svc.CreateUser(t.Context(), adminID, NewUser{
			Email:            "budi@example.test",
			Username:         "budi_user",
			FirstName:        "Budi",
			LastName:         "Santoso",
			GeneratePassword: true,
			NotifyUser:       true,
		})
		if err != nil {
			t.Fatalf("CreateUser: %v", err)
		}
		if created.GeneratedPassword == "" || created.EmailNotified {
			t.Fatalf("created = %+v, want generated password and EmailNotified=false", created)
		}
		if len(sender.messages) != 0 {
			t.Fatalf("sent %d messages when SMTP disabled", len(sender.messages))
		}
	})

	t.Run("keeps user on SMTP error and never logs password", func(t *testing.T) {
		t.Parallel()
		svc, _, sender, logBuf, adminID := newResetHarness(t)
		sender.err = &mailer.SendError{Reason: mailer.ReasonTimeout, Err: errors.New("dial timeout")}

		created, err := svc.CreateUser(t.Context(), adminID, NewUser{
			Email:            "citra@example.test",
			Username:         "citra_user",
			FirstName:        "Citra",
			LastName:         "Dewi",
			GeneratePassword: true,
			NotifyUser:       true,
		})
		if err != nil {
			t.Fatalf("CreateUser should succeed despite SMTP error: %v", err)
		}
		if created.GeneratedPassword == "" || created.EmailNotified {
			t.Fatalf("created = %+v, want EmailNotified=false", created)
		}
		if strings.Contains(logBuf.String(), created.GeneratedPassword) {
			t.Error("generated password leaked into error logs")
		}
	})
}

func TestPasswordResetLifecycleAndAntiEnumeration(t *testing.T) {
	t.Parallel()
	svc, store, sender, _, adminID := newResetHarness(t)
	now := time.Date(2026, 12, 27, 10, 0, 0, 0, time.UTC)
	svc.now = func() time.Time { return now }

	active, err := svc.CreateUser(t.Context(), adminID, NewUser{
		Email: "active@example.test", Username: "active_user",
		FirstName: "Active", LastName: "User", Password: "OldPassword123!", ForcePasswordChange: true,
	})
	if err != nil {
		t.Fatalf("create active: %v", err)
	}
	suspended, err := svc.CreateUser(t.Context(), adminID, NewUser{
		Email: "susp@example.test", Username: "susp_user",
		FirstName: "Susp", LastName: "User", Password: "OldPassword123!", Suspended: true,
	})
	if err != nil {
		t.Fatalf("create suspended: %v", err)
	}
	nologin, err := svc.CreateUser(t.Context(), adminID, NewUser{
		Email: "nologin@example.test", Username: "nologin_user",
		FirstName: "No", LastName: "Login", AuthMethod: AuthNoLogin,
	})
	if err != nil {
		t.Fatalf("create nologin: %v", err)
	}
	oauthUser, err := svc.CreateUser(t.Context(), adminID, NewUser{
		Email: "oauth@example.test", Username: "oauth_user",
		FirstName: "OAuth", LastName: "User", AuthMethod: AuthOAuth2,
	})
	if err != nil {
		t.Fatalf("create oauth: %v", err)
	}

	// Invalid email rejected.
	if reqErr := svc.RequestPasswordReset(t.Context(), "not-an-email"); !errors.Is(reqErr, apperr.ErrValidation) {
		t.Fatalf("invalid email err = %v, want ErrValidation", reqErr)
	}

	// SMTP disabled returns ErrUnavailable.
	store.smtp.Enabled = false
	if reqErr := svc.RequestPasswordReset(t.Context(), active.User.Email); !errors.Is(reqErr, apperr.ErrUnavailable) {
		t.Fatalf("smtp disabled err = %v, want ErrUnavailable", reqErr)
	}
	store.smtp.Enabled = true

	// Ineligible and unknown emails produce zero emails without error.
	for _, email := range []string{"unknown@example.test", suspended.User.Email, nologin.User.Email, oauthUser.User.Email} {
		if sendErr := svc.SendRequestedPasswordReset(t.Context(), PasswordResetRequested{Email: email}); sendErr != nil {
			t.Fatalf("SendRequestedPasswordReset(%s): %v", email, sendErr)
		}
	}
	if len(sender.messages) != 0 {
		t.Fatalf("sent %d emails to ineligible accounts, want 0", len(sender.messages))
	}

	// Eligible account receives reset link; requesting again invalidates the first token.
	if sendErr := svc.SendRequestedPasswordReset(t.Context(), PasswordResetRequested{Email: active.User.Email}); sendErr != nil {
		t.Fatalf("first reset: %v", sendErr)
	}
	if sendErr := svc.SendRequestedPasswordReset(t.Context(), PasswordResetRequested{Email: active.User.Email}); sendErr != nil {
		t.Fatalf("second reset: %v", sendErr)
	}
	if len(sender.messages) != 2 {
		t.Fatalf("sent %d emails, want 2", len(sender.messages))
	}
	extractToken := func(msg mailer.Message) string {
		t.Helper()
		const prefix = "https://lms.example.test/reset-password?token="
		idx := strings.Index(msg.Text, prefix)
		if idx < 0 {
			t.Fatalf("reset link missing in %s", msg.Text)
		}
		rest := msg.Text[idx+len(prefix):]
		end := strings.IndexAny(rest, " \r\n")
		if end > 0 {
			rest = rest[:end]
		}
		decoded, unescErr := url.QueryUnescape(rest)
		if unescErr != nil {
			t.Fatalf("unescape: %v", unescErr)
		}
		return decoded
	}
	firstToken := extractToken(sender.messages[0])
	secondToken := extractToken(sender.messages[1])

	// First token was cancelled.
	if resetErr := svc.ResetPassword(t.Context(), firstToken, "NewSecurePass456!"); !errors.Is(resetErr, apperr.ErrValidation) {
		t.Fatalf("reusing cancelled token = %v, want ErrValidation", resetErr)
	}

	// Short password fails validation without spending secondToken.
	if resetErr := svc.ResetPassword(t.Context(), secondToken, "short"); !errors.Is(resetErr, apperr.ErrValidation) {
		t.Fatalf("short password = %v, want ErrValidation", resetErr)
	}

	// Start a session so we can assert revocation.
	session, err := svc.Login(t.Context(), active.User.Username, "OldPassword123!", ClientInfo{})
	if err != nil {
		t.Fatalf("Login before reset: %v", err)
	}

	// Valid reset succeeds, clears force_password_change, revokes sessions.
	if resetErr := svc.ResetPassword(t.Context(), secondToken, "NewSecurePass456!"); resetErr != nil {
		t.Fatalf("ResetPassword: %v", resetErr)
	}
	updatedUser, err := store.GetUser(t.Context(), active.User.ID)
	if err != nil {
		t.Fatalf("GetUser: %v", err)
	}
	if updatedUser.ForcePasswordChange {
		t.Error("ForcePasswordChange was not cleared")
	}
	if _, refreshErr := svc.Refresh(t.Context(), session.RefreshToken, ClientInfo{}); !errors.Is(refreshErr, apperr.ErrUnauthorized) {
		t.Fatalf("refresh after reset = %v, want ErrUnauthorized", refreshErr)
	}
	if _, loginErr := svc.Login(t.Context(), active.User.Username, "NewSecurePass456!", ClientInfo{}); loginErr != nil {
		t.Fatalf("Login with new password: %v", loginErr)
	}

	// Single-use: secondToken cannot be used again.
	if resetErr := svc.ResetPassword(t.Context(), secondToken, "AnotherPass789!"); !errors.Is(resetErr, apperr.ErrValidation) {
		t.Fatalf("reusing spent token = %v, want ErrValidation", resetErr)
	}

	// Expired token rejected.
	if sendErr := svc.SendRequestedPasswordReset(t.Context(), PasswordResetRequested{Email: active.User.Email}); sendErr != nil {
		t.Fatalf("third reset: %v", sendErr)
	}
	expiredToken := extractToken(sender.messages[2])
	now = now.Add(passwordResetTTL + time.Second)
	if resetErr := svc.ResetPassword(t.Context(), expiredToken, "AnotherPass789!"); !errors.Is(resetErr, apperr.ErrValidation) {
		t.Fatalf("expired token = %v, want ErrValidation", resetErr)
	}
}
