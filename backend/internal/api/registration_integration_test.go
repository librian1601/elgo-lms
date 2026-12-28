package api

// Integration tests of the SMTP settings, self-registration and its approval,
// on the harness of iam_integration_test.go.
//
// They change the settings of the whole site and share the rate limit counters
// of the loopback address, so none of them runs in parallel. Go runs them before
// it resumes the parallel tests.

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"

	"github.com/librian1601/elgo-lms/backend/internal/api/generated"
	"github.com/librian1601/elgo-lms/backend/internal/platform/mailer"
	"github.com/librian1601/elgo-lms/backend/internal/platform/mailer/mailertest"
	"github.com/librian1601/elgo-lms/backend/internal/platform/ratelimit"
)

// ---- harness ----

// mailbox is a mailer.Sender that keeps what it is given.
type mailbox struct {
	mu       sync.Mutex
	messages []mailer.Message
	// fail, if set, is the outcome of every message.
	fail error
	// connect, if set, makes the senders instead.
	connect func(mailer.Config) mailer.Sender
}

func (m *mailbox) sender(cfg mailer.Config) mailer.Sender {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.connect != nil {
		return m.connect(cfg)
	}
	return m
}

// Send implements mailer.Sender.
func (m *mailbox) Send(_ context.Context, msg mailer.Message) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.fail != nil {
		return m.fail
	}
	m.messages = append(m.messages, msg)
	return nil
}

func (m *mailbox) setFailure(err error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.fail = err
}

// to returns the messages sent to an address so far.
func (m *mailbox) to(address string) []mailer.Message {
	m.mu.Lock()
	defer m.mu.Unlock()
	return slices.DeleteFunc(slices.Clone(m.messages), func(msg mailer.Message) bool { return msg.To != address })
}

const smtpSecret = "the-smtp-password" // #nosec G101 -- a test value

// newRegistration opens the site for registration as mode says, with email
// working, and puts the settings and counters back when the test ends.
func newRegistration(t *testing.T, mode generated.RegistrationMode, domains ...string) (it *integration, admin string) {
	t.Helper()
	it = newIntegration(t, nil)
	it.resetRegistration(t.Context(), t)
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), cleanupTimeout)
		defer cancel()
		it.resetRegistration(ctx, t)
	})
	admin = it.login(t, it.createAccount(t, "system_admin").Username).access
	it.expect(t, http.StatusOK, smtpCall(admin, smtpRequest()))
	it.expect(t, http.StatusOK, authSettingsCall(admin, mode, domains...))
	return it, admin
}

func (it *integration) resetRegistration(ctx context.Context, t *testing.T) {
	t.Helper()
	for _, statement := range []string{
		`UPDATE smtp_settings SET enabled = DEFAULT, host = DEFAULT, port = DEFAULT, encryption = DEFAULT,
			username = DEFAULT, password_encrypted = DEFAULT, from_name = DEFAULT, from_address = DEFAULT`,
		`UPDATE auth_settings SET registration_mode = DEFAULT, allowed_email_domains = DEFAULT,
			google_oauth_enabled = DEFAULT, google_client_id = DEFAULT, google_client_secret_encrypted = DEFAULT,
			oidc_enabled = DEFAULT, oidc_display_name = DEFAULT, oidc_issuer_url = DEFAULT, oidc_client_id = DEFAULT,
			oidc_client_secret_encrypted = DEFAULT, oidc_scopes = DEFAULT,
			ldap_enabled = DEFAULT, ldap_display_name = DEFAULT, ldap_host = DEFAULT, ldap_port = DEFAULT,
			ldap_encryption = DEFAULT, ldap_bind_dn = DEFAULT, ldap_bind_password_encrypted = DEFAULT,
			ldap_base_dn = DEFAULT, ldap_user_filter = DEFAULT, ldap_attr_id = DEFAULT,
			ldap_attr_username = DEFAULT, ldap_attr_email = DEFAULT, ldap_attr_first_name = DEFAULT,
			ldap_attr_last_name = DEFAULT, ldap_tls_skip_verify = DEFAULT,
			cas_enabled = DEFAULT, cas_display_name = DEFAULT, cas_base_url = DEFAULT, cas_version = DEFAULT,
			cas_attr_email = DEFAULT, cas_attr_first_name = DEFAULT, cas_attr_last_name = DEFAULT,
			cas_email_domain_fallback = DEFAULT`,
	} {
		if _, err := it.pool.Exec(ctx, statement); err != nil {
			t.Errorf("reset settings: %v", err)
		}
	}
	it.resetRegistrationCounters(ctx, t)
}

func (it *integration) resetRegistrationCounters(ctx context.Context, t *testing.T) {
	t.Helper()
	var keys []string
	for _, rule := range []ratelimit.Rule{
		it.limits.Register, it.limits.Resend, it.limits.ResendTo,
		it.limits.ForgotPassword, it.limits.ForgotPasswordTo, it.limits.ResetPassword,
		it.limits.OAuthStart, it.limits.LdapLogin, it.limits.LdapLoginIP,
	} {
		keys = append(keys, it.scanKeys(ctx, t, ratelimit.KeyPrefix+rule.Name+":*")...)
	}
	if len(keys) == 0 {
		return
	}
	if err := it.redis.Del(ctx, keys...).Err(); err != nil {
		t.Errorf("delete registration counters: %v", err)
	}
}

func smtpRequest() generated.UpdateSmtpSettingsRequest {
	return generated.UpdateSmtpSettingsRequest{
		Enabled: true, Host: "smtp.example.test", Port: 587, Encryption: generated.Starttls,
		Username: "mailer", Password: refOf(smtpSecret), FromName: "Portal", FromAddress: "no-reply@example.test",
	}
}

func smtpCall(token string, body generated.UpdateSmtpSettingsRequest) call {
	return call{method: http.MethodPut, path: "/api/v1/admin/smtp", token: token, body: body}
}

func smtpTestCall(token, to string) call {
	return call{method: http.MethodPost, path: "/api/v1/admin/smtp/test", token: token, body: generated.SmtpTestRequest{ToEmail: to}}
}

func authSettingsCall(token string, mode generated.RegistrationMode, domains ...string) call {
	return call{method: http.MethodPut, path: "/api/v1/admin/auth-settings", token: token,
		body: generated.UpdateAuthSettingsRequest{RegistrationMode: mode, AllowedEmailDomains: append([]string{}, domains...)}}
}

func newRegisterRequest() generated.RegisterRequest {
	name := uniqueName()
	return generated.RegisterRequest{
		FirstName: "New", LastName: "Student", Username: name, Email: name + "@example.test", Password: integrationPassword,
	}
}

func registerCall(body generated.RegisterRequest) call {
	return call{method: http.MethodPost, path: "/api/v1/auth/register", body: body}
}

func verifyCall(token string) call {
	return call{method: http.MethodPost, path: "/api/v1/auth/verify-email", body: generated.VerifyEmailRequest{Token: token}}
}

func resendCall(email string) call {
	return call{method: http.MethodPost, path: "/api/v1/auth/resend-verification", body: generated.ResendVerificationRequest{Email: email}}
}

func approveCall(token string, userID uuid.UUID, body *generated.ApproveUserRequest) call {
	c := call{method: http.MethodPost, path: userPath(userID) + "/approve", token: token}
	if body != nil {
		c.body = *body
	}
	return c
}

func rejectCall(token string, userID uuid.UUID, reason string) call {
	return call{method: http.MethodPost, path: userPath(userID) + "/reject", token: token,
		body: generated.RejectUserRequest{Reason: refOf(reason)}}
}

// userIDOf finds an account by its email, or returns uuid.Nil.
func (it *integration) userIDOf(t *testing.T, email string) uuid.UUID {
	t.Helper()
	var ids []uuid.UUID
	rows, err := it.pool.Query(t.Context(), "SELECT id FROM users WHERE LOWER(email) = LOWER($1)", email)
	if err != nil {
		t.Fatalf("find %s: %v", email, err)
	}
	defer rows.Close()
	for rows.Next() {
		var id uuid.UUID
		if err = rows.Scan(&id); err != nil {
			t.Fatalf("scan: %v", err)
		}
		ids = append(ids, id)
	}
	if err = rows.Err(); err != nil || len(ids) > 1 {
		t.Fatalf("find %s: %d accounts, %v", email, len(ids), err)
	}
	if len(ids) == 0 {
		return uuid.Nil
	}
	return ids[0]
}

// register signs a visitor up and returns the account and the token emailed.
func (it *integration) register(t *testing.T, body generated.RegisterRequest) (userID uuid.UUID, token string) {
	t.Helper()
	it.expect(t, http.StatusCreated, registerCall(body))
	userID = it.userIDOf(t, body.Email)
	it.removeAfterTest(t, userID)
	mails := it.mails.to(body.Email)
	if len(mails) != 1 {
		t.Fatalf("%d emails to %s, want 1", len(mails), body.Email)
	}
	return userID, tokenIn(t, mails[0])
}

var verificationLink = regexp.MustCompile(regexp.QuoteMeta(frontendOrigin+"/verify-email?token=") + `([A-Za-z0-9_-]+)`)

// tokenIn reads the token of the link in both versions of a verification email.
func tokenIn(t *testing.T, msg mailer.Message) string {
	t.Helper()
	inText, inHTML := verificationLink.FindStringSubmatch(msg.Text), verificationLink.FindStringSubmatch(msg.HTML)
	if inText == nil || inHTML == nil || inText[1] != inHTML[1] || len(inText[1]) != 43 {
		t.Fatalf("verification links = %v, %v in\n%s", inText, inHTML, msg.Text)
	}
	return inText[1]
}

func publicConfig(t *testing.T, it *integration) generated.AuthConfig {
	t.Helper()
	result := it.expect(t, http.StatusOK, call{method: http.MethodGet, path: "/api/v1/auth/config"})
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(result.body, &fields); err != nil || len(fields) != 10 {
		t.Errorf("public config = %s (%v), want ten public fields", result.body, err)
	}
	return decode[generated.AuthConfig](t, result)
}

// ---- SMTP settings ----

func TestIntegrationSMTPSettings(t *testing.T) {
	it, admin := newRegistration(t, generated.Closed)
	get := call{method: http.MethodGet, path: "/api/v1/admin/smtp", token: admin}
	sealed := func() (raw []byte) {
		t.Helper()
		if err := it.pool.QueryRow(t.Context(), "SELECT password_encrypted FROM smtp_settings").Scan(&raw); err != nil {
			t.Fatalf("read password: %v", err)
		}
		return raw
	}

	// The password goes in, encrypted, and never comes out.
	first := sealed()
	if len(first) == 0 || bytes.Contains(first, []byte(smtpSecret)) {
		t.Fatalf("stored password = %q", first)
	}
	result := it.expect(t, http.StatusOK, get)
	if bytes.Contains(result.body, []byte(smtpSecret)) || bytes.Contains(result.body, []byte(`"password`)) {
		t.Errorf("the settings show the password: %s", result.body)
	}
	settings := decode[generated.SmtpSettings](t, result)
	if !settings.HasPassword || !settings.Configured || settings.Host != "smtp.example.test" || settings.Username != "mailer" {
		t.Errorf("settings = %+v", settings)
	}

	// Left out or empty, the password stays as it is, down to the byte.
	for _, password := range []*string{nil, refOf("")} {
		request := smtpRequest()
		request.Password, request.Host = password, "  Other.Example.TEST "
		result = it.expect(t, http.StatusOK, smtpCall(admin, request))
		if updated := decode[generated.SmtpSettings](t, result); !updated.HasPassword || updated.Host != "other.example.test" {
			t.Errorf("settings = %+v", updated)
		}
		if !bytes.Equal(sealed(), first) {
			t.Error("the stored password changed")
		}
	}

	request := smtpRequest()
	request.Password, request.ClearPassword = nil, refOf(true)
	if cleared := decode[generated.SmtpSettings](t, it.expect(t, http.StatusOK, smtpCall(admin, request))); cleared.HasPassword || sealed() != nil {
		t.Errorf("password was not cleared: %+v", cleared)
	}

	for name, tt := range map[string]struct {
		change func(*generated.UpdateSmtpSettingsRequest)
		field  string
	}{
		"no host":         {func(r *generated.UpdateSmtpSettingsRequest) { r.Host = " " }, "host"},
		"host with port":  {func(r *generated.UpdateSmtpSettingsRequest) { r.Host = "smtp.example.test:25" }, "host"},
		"port":            {func(r *generated.UpdateSmtpSettingsRequest) { r.Port = 65536 }, "port"},
		"encryption":      {func(r *generated.UpdateSmtpSettingsRequest) { r.Encryption = "ssl" }, "encryption"},
		"no sender":       {func(r *generated.UpdateSmtpSettingsRequest) { r.FromAddress = "" }, "from_address"},
		"sender":          {func(r *generated.UpdateSmtpSettingsRequest) { r.FromAddress = "nobody" }, "from_address"},
		"injected sender": {func(r *generated.UpdateSmtpSettingsRequest) { r.FromName = "a\r\nBcc: b@example.test" }, "from_name"},
		"set and clear":   {func(r *generated.UpdateSmtpSettingsRequest) { r.ClearPassword = refOf(true) }, "password"},
	} {
		request = smtpRequest()
		tt.change(&request)
		problem := problemOf(t, it.expect(t, http.StatusBadRequest, smtpCall(admin, request)))
		if problem.Details == nil || (*problem.Details)[tt.field] == "" {
			t.Errorf("%s: problem = %+v, want one about %s", name, problem, tt.field)
		}
	}

	// Turned off, it may be left unfinished; visitors learn that much.
	it.expect(t, http.StatusOK, smtpCall(admin, generated.UpdateSmtpSettingsRequest{Port: 587, Encryption: generated.Starttls}))
	if publicConfig(t, it).SmtpConfigured {
		t.Error("smtp still counts as configured")
	}
	wantCode(t, it.expect(t, http.StatusServiceUnavailable, smtpTestCall(admin, "admin@example.test")), "smtp_not_configured")
}

// The test email takes the whole way: the stored password is decrypted and
// presented to a real SMTP server.
func TestIntegrationSMTPTestEmail(t *testing.T) {
	it, admin := newRegistration(t, generated.Closed)
	it.mails.connect = func(cfg mailer.Config) mailer.Sender { return mailer.NewSMTPSender(cfg) }
	use := func(server *mailertest.Server) {
		t.Helper()
		request := smtpRequest()
		// Works before the settings are enabled, so that they can be tried first.
		request.Enabled = false
		request.Host, request.Port, request.Encryption = server.Host, server.Port, generated.None
		it.expect(t, http.StatusOK, smtpCall(admin, request))
	}

	server := mailertest.Start(t, mailertest.Options{Auth: "PLAIN"})
	use(server)
	result := decode[generated.SmtpTestResponse](t, it.expect(t, http.StatusOK, smtpTestCall(admin, "admin@example.test")))
	mails := server.Mails()
	if !result.Success || result.Reason != nil || len(mails) != 1 {
		t.Fatalf("result = %+v with %d mails", result, len(mails))
	}
	if mails[0].To != "admin@example.test" || mails[0].From != "no-reply@example.test" || mails[0].Password != smtpSecret {
		t.Errorf("mail = %+v", mails[0])
	}

	use(mailertest.Start(t, mailertest.Options{Auth: "PLAIN", Replies: map[string]string{"AUTH": "535 5.7.8 bad credentials"}}))
	refused := it.expect(t, http.StatusOK, smtpTestCall(admin, "admin@example.test"))
	result = decode[generated.SmtpTestResponse](t, refused)
	if result.Success || result.Reason == nil || *result.Reason != generated.AuthFailed ||
		result.ServerReply == nil || *result.ServerReply != "535 5.7.8 bad credentials" {
		t.Errorf("result = %s", refused.body)
	}
	if bytes.Contains(refused.body, []byte(smtpSecret)) {
		t.Errorf("the failure shows the password: %s", refused.body)
	}

	// A password sealed under another JWT_SECRET cannot be read any more.
	if _, err := it.pool.Exec(t.Context(), "UPDATE smtp_settings SET password_encrypted = $1", bytes.Repeat([]byte{7}, 40)); err != nil {
		t.Fatalf("spoil password: %v", err)
	}
	result = decode[generated.SmtpTestResponse](t, it.expect(t, http.StatusOK, smtpTestCall(admin, "admin@example.test")))
	if result.Success || result.Reason == nil || *result.Reason != generated.PasswordUnreadable {
		t.Errorf("result = %+v, want password_unreadable", result)
	}

	for _, to := range []string{"", "nobody", "a@example.test\r\nRCPT TO:<b@example.test>"} {
		it.expect(t, http.StatusBadRequest, smtpTestCall(admin, to))
	}
}

// ---- registration ----

func TestIntegrationRegistrationClosed(t *testing.T) {
	it, admin := newRegistration(t, generated.Closed)
	body := newRegisterRequest()
	wantCode(t, it.expect(t, http.StatusForbidden, registerCall(body)), "registration_closed")
	if config := publicConfig(t, it); config.RegistrationMode != generated.Closed || !config.SmtpConfigured {
		t.Errorf("config = %+v", config)
	}

	// Open, but without email nobody could verify an address.
	it.expect(t, http.StatusOK, authSettingsCall(admin, generated.Open))
	request := smtpRequest()
	request.Enabled = false
	it.expect(t, http.StatusOK, smtpCall(admin, request))
	wantCode(t, it.expect(t, http.StatusServiceUnavailable, registerCall(body)), "smtp_not_configured")
	if config := publicConfig(t, it); config.RegistrationMode != generated.Open || config.SmtpConfigured {
		t.Errorf("config = %+v", config)
	}
	if it.userIDOf(t, body.Email) != uuid.Nil {
		t.Error("an account was created")
	}
}

func TestIntegrationOpenRegistration(t *testing.T) {
	it, _ := newRegistration(t, generated.Open)
	body := newRegisterRequest()
	result := it.expect(t, http.StatusCreated, registerCall(body))
	userID := it.userIDOf(t, body.Email)
	it.removeAfterTest(t, userID)
	if created := decode[generated.RegisterResponse](t, result); created.Status != generated.VerificationRequired || created.RequiresApproval {
		t.Errorf("response = %+v", created)
	}
	token := tokenIn(t, it.mails.to(body.Email)[0])
	if bytes.Contains(result.body, []byte(token)) {
		t.Error("the response shows the token")
	}

	// Only the hash is stored, for 24 hours.
	var hash string
	var validFor float64
	if err := it.pool.QueryRow(t.Context(), `SELECT token_hash, EXTRACT(EPOCH FROM expires_at - NOW())::float8
		FROM email_verification_tokens WHERE user_id = $1`, userID).Scan(&hash, &validFor); err != nil {
		t.Fatalf("read token: %v", err)
	}
	if len(hash) != 64 || hash == token || validFor < 23.9*3600 || validFor > 24*3600 {
		t.Errorf("token_hash = %q, valid for %.0f s", hash, validFor)
	}

	// Only who knows the password is told why they cannot sign in.
	it.expect(t, http.StatusUnauthorized, loginCall(body.Username, "wrong password"))
	wantCode(t, it.expect(t, http.StatusForbidden, loginCall(body.Username, integrationPassword)), "email_not_verified")

	verified := decode[generated.VerifyEmailResponse](t, it.expect(t, http.StatusOK, verifyCall(token)))
	if !verified.Verified || verified.ApprovalStatus != generated.Approved {
		t.Errorf("verified = %+v", verified)
	}
	login := it.login(t, body.Email)
	wantCode(t, it.expect(t, http.StatusBadRequest, verifyCall(token)), "invalid_or_expired_token")

	// An ordinary student, who registered by email.
	me := decode[generated.MeResponse](t, it.expect(t, http.StatusOK, meCall(login.access)))
	if me.AuthMethod != generated.Email || !me.EmailVerified || len(me.Roles) != 1 || me.Roles[0].RoleSlug != "student" ||
		me.Roles[0].ContextType != generated.ContextTypeSystem || slices.Contains(me.Capabilities, "user:read") {
		t.Errorf("me = %+v", me)
	}

	// Neither the email nor the username can be registered again.
	again := newRegisterRequest()
	again.Email = strings.ToUpper(body.Email)
	wantCode(t, it.expect(t, http.StatusConflict, registerCall(again)), "email_taken")
	again = newRegisterRequest()
	again.Username = strings.ToUpper(body.Username)
	wantCode(t, it.expect(t, http.StatusConflict, registerCall(again)), "username_taken")
}

func TestIntegrationRegisterRejectsBadInput(t *testing.T) {
	it, _ := newRegistration(t, generated.Open)
	for field, change := range map[string]func(*generated.RegisterRequest){
		"first_name": func(r *generated.RegisterRequest) { r.FirstName = " " },
		"last_name":  func(r *generated.RegisterRequest) { r.LastName = "" },
		"username":   func(r *generated.RegisterRequest) { r.Username = "a b" },
		"email":      func(r *generated.RegisterRequest) { r.Email = "victim@example.test\r\nBcc: other@example.test" },
		"password":   func(r *generated.RegisterRequest) { r.Password = "short" },
	} {
		body := newRegisterRequest()
		change(&body)
		problem := problemOf(t, it.expect(t, http.StatusBadRequest, registerCall(body)))
		if problem.Details == nil || len(*problem.Details) != 1 || (*problem.Details)[field] == "" {
			t.Errorf("%s: problem = %+v", field, problem)
		}
	}
}

// Two requests with one token: exactly one of them verifies the address.
func TestIntegrationVerifyEmailOnce(t *testing.T) {
	it, _ := newRegistration(t, generated.Open)
	_, token := it.register(t, newRegisterRequest())

	statuses := make([]int, 8)
	var group sync.WaitGroup
	for i := range statuses {
		group.Go(func() {
			if result, err := it.send(t.Context(), verifyCall(token)); err == nil {
				statuses[i] = result.status
			}
		})
	}
	group.Wait()
	slices.Sort(statuses)
	if statuses[0] != http.StatusOK || statuses[1] != http.StatusBadRequest || statuses[7] != http.StatusBadRequest {
		t.Errorf("statuses = %v, want one 200 and the rest 400", statuses)
	}

	// Neither an expired token nor a made-up one works.
	expiredID, expired := it.register(t, newRegisterRequest())
	if _, err := it.pool.Exec(t.Context(), "UPDATE email_verification_tokens SET expires_at = NOW() WHERE user_id = $1", expiredID); err != nil {
		t.Fatalf("expire token: %v", err)
	}
	for _, bad := range []string{expired, "", "made-up", strings.Repeat("a", 5000), "nul\x00"} {
		wantCode(t, it.expect(t, http.StatusBadRequest, verifyCall(bad)), "invalid_or_expired_token")
	}
}

// An account that could never be verified is not kept.
func TestIntegrationRegisterWithoutDelivery(t *testing.T) {
	it, _ := newRegistration(t, generated.Open)
	it.mails.setFailure(&mailer.SendError{Reason: mailer.ReasonTimeout, Err: errors.New("internal detail")})
	body := newRegisterRequest()
	result := it.expect(t, http.StatusServiceUnavailable, registerCall(body))
	wantCode(t, result, "email_delivery_failed")
	if bytes.Contains(result.body, []byte("internal detail")) {
		t.Errorf("the cause leaked: %s", result.body)
	}
	if it.userIDOf(t, body.Email) != uuid.Nil {
		t.Fatal("the account was kept")
	}

	// So the same person can try again.
	it.mails.setFailure(nil)
	it.register(t, body)
}

func TestIntegrationAllowedEmailDomains(t *testing.T) {
	it, admin := newRegistration(t, generated.Open, " @Example.TEST", "school.example.org", "example.test", "")
	if config := publicConfig(t, it); !slices.Equal(config.AllowedEmailDomains, []string{"example.test", "school.example.org"}) {
		t.Errorf("domains = %q", config.AllowedEmailDomains)
	}

	name := uniqueName()
	for _, email := range []string{
		name + "@other.test", name + "@sub.example.test", name + "@notexample.test",
	} {
		body := newRegisterRequest()
		body.Email = email
		wantCode(t, it.expect(t, http.StatusBadRequest, registerCall(body)), "email_domain_not_allowed")
	}
	body := newRegisterRequest()
	body.Email = name + "@School.Example.Org"
	it.register(t, body)

	for _, domain := range []string{"example", "http://example.test", "a b.test", "*.example.test", "exa_mple.test", "-a.test", "example.test,other.test"} {
		problem := problemOf(t, it.expect(t, http.StatusBadRequest, authSettingsCall(admin, generated.Open, domain)))
		if problem.Details == nil || (*problem.Details)["allowed_email_domains"] == "" {
			t.Errorf("%q: problem = %+v", domain, problem)
		}
	}
	it.expect(t, http.StatusBadRequest, authSettingsCall(admin, "everyone"))
}

func TestIntegrationResendVerification(t *testing.T) {
	it, _ := newRegistration(t, generated.Open)
	body := newRegisterRequest()
	_, firstToken := it.register(t, body)
	verified := it.createAccount(t, "")

	// Every answer is the same, whoever the address belongs to.
	unknown := uniqueName() + "@example.test"
	var answers []string
	for _, email := range []string{unknown, verified.Email, body.Email, "not an address"} {
		answers = append(answers, string(it.expect(t, http.StatusOK, resendCall(email)).body))
	}
	if len(slices.Compact(slices.Clone(answers))) != 1 {
		t.Errorf("answers differ: %q", answers)
	}

	eventually(t, "a second verification email", func() bool { return len(it.mails.to(body.Email)) == 2 })
	secondToken := tokenIn(t, it.mails.to(body.Email)[1])
	wantCode(t, it.expect(t, http.StatusBadRequest, verifyCall(firstToken)), "invalid_or_expired_token")
	it.expect(t, http.StatusOK, verifyCall(secondToken))

	// Once verified there is nothing left to send. The bus is drained first, so
	// that an email still on its way would be seen.
	it.expect(t, http.StatusOK, resendCall(body.Email))
	ctx, cancel := context.WithTimeout(t.Context(), cleanupTimeout)
	defer cancel()
	if err := it.bus.Close(ctx); err != nil {
		t.Fatalf("drain bus: %v", err)
	}
	if sent := len(it.mails.to(body.Email)); sent != 2 {
		t.Errorf("%d emails to the verified address, want 2", sent)
	}
	if len(it.mails.to(unknown)) != 0 || len(it.mails.to(verified.Email)) != 0 {
		t.Error("an address without a pending verification was emailed")
	}
}

func TestIntegrationRegistrationRateLimits(t *testing.T) {
	it, admin := newRegistration(t, generated.Open)

	// Per recipient, whether or not there is an account.
	unknown := uniqueName() + "@example.test"
	for range it.limits.ResendTo.Limit {
		it.expect(t, http.StatusOK, resendCall(unknown))
	}
	result := it.expect(t, http.StatusTooManyRequests, resendCall(" "+strings.ToUpper(unknown)))
	wantCode(t, result, "rate_limited")
	// Per client address, whoever the recipient is.
	for range it.limits.Resend.Limit - it.limits.ResendTo.Limit - 1 {
		it.expect(t, http.StatusOK, resendCall(uniqueName()+"@example.test"))
	}
	wantRateLimited(t, it.expect(t, http.StatusTooManyRequests, resendCall(uniqueName()+"@example.test")))

	it.expect(t, http.StatusOK, authSettingsCall(admin, generated.Closed))
	for range it.limits.Register.Limit {
		it.expect(t, http.StatusForbidden, registerCall(newRegisterRequest()))
	}
	wantRateLimited(t, it.expect(t, http.StatusTooManyRequests, registerCall(newRegisterRequest())))
}

// ---- approval ----

func TestIntegrationRegistrationApproval(t *testing.T) {
	it, admin := newRegistration(t, generated.Approval)
	body := newRegisterRequest()
	created := decode[generated.RegisterResponse](t, it.expect(t, http.StatusCreated, registerCall(body)))
	userID := it.userIDOf(t, body.Email)
	it.removeAfterTest(t, userID)
	if !created.RequiresApproval {
		t.Errorf("response = %+v", created)
	}

	// Listed as waiting, whatever else is filtered.
	queue := it.listUsers(t, admin, url.Values{"approval_status": {"pending"}, "search": {body.Username}})
	if queue.Total != 1 || queue.PendingApprovalCount < 1 || queue.Items[0].EmailVerified ||
		queue.Items[0].ApprovalStatus != generated.Pending {
		t.Fatalf("queue = %+v", queue)
	}
	if others := it.listUsers(t, admin, url.Values{"approval_status": {"approved"}, "search": {body.Username}}); others.Total != 0 || others.PendingApprovalCount < 1 {
		t.Errorf("approved = %+v", others)
	}
	it.expect(t, http.StatusBadRequest, call{method: http.MethodGet, path: "/api/v1/users?approval_status=new", token: admin})

	// Not while the address is unverified.
	wantCode(t, it.expect(t, http.StatusConflict, approveCall(admin, userID, nil)), "email_not_verified")

	verified := decode[generated.VerifyEmailResponse](t, it.expect(t, http.StatusOK, verifyCall(tokenIn(t, it.mails.to(body.Email)[0]))))
	if verified.ApprovalStatus != generated.Pending {
		t.Errorf("verified = %+v", verified)
	}
	it.expect(t, http.StatusUnauthorized, loginCall(body.Username, "wrong password"))
	wantCode(t, it.expect(t, http.StatusForbidden, loginCall(body.Username, integrationPassword)), "account_pending_approval")

	approval := decode[generated.UserApprovalResponse](t, it.expect(t, http.StatusOK, approveCall(admin, userID, nil)))
	if !approval.EmailNotified || approval.User.ApprovalStatus != generated.Approved {
		t.Errorf("approval = %+v", approval)
	}
	mails := it.mails.to(body.Email)
	if len(mails) != 2 || !strings.Contains(mails[1].Text, frontendOrigin+"/login") {
		t.Errorf("mails = %+v", mails)
	}
	it.login(t, body.Username)
	var recorded bool
	if err := it.pool.QueryRow(t.Context(), "SELECT approved_by IS NOT NULL AND approved_at IS NOT NULL FROM users WHERE id = $1", userID).Scan(&recorded); err != nil || !recorded {
		t.Errorf("approval was not recorded: %v", err)
	}

	// Decided once.
	wantCode(t, it.expect(t, http.StatusConflict, approveCall(admin, userID, nil)), "approval_not_pending")
	wantCode(t, it.expect(t, http.StatusConflict, rejectCall(admin, userID, "")), "approval_not_pending")
	it.expect(t, http.StatusNotFound, approveCall(admin, uuid.New(), nil))
}

func TestIntegrationApproveUnverified(t *testing.T) {
	it, admin := newRegistration(t, generated.Approval)
	body := newRegisterRequest()
	userID, token := it.register(t, body)
	// A mail server that is down does not hold the approval up.
	it.mails.setFailure(&mailer.SendError{Reason: mailer.ReasonConnectionFailed})
	approval := decode[generated.UserApprovalResponse](t, it.expect(t, http.StatusOK,
		approveCall(admin, userID, &generated.ApproveUserRequest{VerifyEmail: refOf(true)})))
	if approval.EmailNotified || !approval.User.EmailVerified || approval.User.ApprovalStatus != generated.Approved {
		t.Errorf("approval = %+v", approval)
	}
	it.login(t, body.Username)
	wantCode(t, it.expect(t, http.StatusBadRequest, verifyCall(token)), "invalid_or_expired_token")
}

func TestIntegrationRejectRegistration(t *testing.T) {
	it, admin := newRegistration(t, generated.Approval)
	body := newRegisterRequest()
	userID, token := it.register(t, body)
	it.expect(t, http.StatusOK, verifyCall(token))

	it.expect(t, http.StatusBadRequest, rejectCall(admin, userID, strings.Repeat("a", 501)))
	const reason = "Incomplete <b>details</b>"
	rejection := decode[generated.UserApprovalResponse](t, it.expect(t, http.StatusOK, rejectCall(admin, userID, reason)))
	if !rejection.EmailNotified || rejection.User.ApprovalStatus != generated.Rejected ||
		rejection.User.RejectionReason == nil || *rejection.User.RejectionReason != reason {
		t.Errorf("rejection = %+v", rejection)
	}
	mails := it.mails.to(body.Email)
	if len(mails) != 2 || !strings.Contains(mails[1].Text, reason) || strings.Contains(mails[1].HTML, "<b>details") {
		t.Errorf("mails = %+v", mails)
	}
	it.expect(t, http.StatusUnauthorized, loginCall(body.Username, "wrong password"))
	wantCode(t, it.expect(t, http.StatusForbidden, loginCall(body.Username, integrationPassword)), "account_rejected")
	wantCode(t, it.expect(t, http.StatusConflict, approveCall(admin, userID, nil)), "approval_not_pending")

	// An address nobody confirmed is not written to again.
	unverified := newRegisterRequest()
	unverifiedID, unverifiedToken := it.register(t, unverified)
	rejection = decode[generated.UserApprovalResponse](t, it.expect(t, http.StatusOK, rejectCall(admin, unverifiedID, "")))
	if rejection.EmailNotified || len(it.mails.to(unverified.Email)) != 1 {
		t.Errorf("rejection = %+v", rejection)
	}
	wantCode(t, it.expect(t, http.StatusBadRequest, verifyCall(unverifiedToken)), "invalid_or_expired_token")
	wantCode(t, it.expect(t, http.StatusForbidden, loginCall(unverified.Username, integrationPassword)), "account_rejected")
}

// A session does not outlive the conditions of a sign-in.
func TestIntegrationSessionNeedsApproval(t *testing.T) {
	it, _ := newRegistration(t, generated.Open)
	for code, change := range map[string]string{
		"email_not_verified":       "UPDATE users SET email_verified_at = NULL WHERE id = $1",
		"account_pending_approval": "UPDATE users SET approval_status = 'pending' WHERE id = $1",
		"account_rejected":         "UPDATE users SET approval_status = 'rejected' WHERE id = $1",
	} {
		t.Run(code, func(t *testing.T) {
			user := it.createAccount(t, "")
			device := it.login(t, user.Username)
			it.expect(t, http.StatusOK, meCall(device.access))
			if _, err := it.pool.Exec(t.Context(), change, user.ID); err != nil {
				t.Fatalf("change account: %v", err)
			}
			it.expect(t, http.StatusUnauthorized, meCall(device.access))
			result := it.expect(t, http.StatusUnauthorized,
				call{method: http.MethodPost, path: "/api/v1/auth/refresh", refresh: device.refresh})
			wantCode(t, result, code)
			assertClearedCookie(t, result)
		})
	}
}

func TestIntegrationRegistrationPermissions(t *testing.T) {
	it, admin := newRegistration(t, generated.Approval)
	pendingID, _ := it.register(t, newRegisterRequest())
	calls := func(token string) []call {
		return []call{
			{method: http.MethodGet, path: "/api/v1/admin/smtp", token: token},
			smtpCall(token, smtpRequest()),
			smtpTestCall(token, "admin@example.test"),
			{method: http.MethodGet, path: "/api/v1/admin/auth-settings", token: token},
			authSettingsCall(token, generated.Closed),
			approveCall(token, pendingID, &generated.ApproveUserRequest{VerifyEmail: refOf(true)}),
			rejectCall(token, pendingID, ""),
		}
	}
	for _, role := range []string{"student", "teacher", "course_creator"} {
		token := it.login(t, it.createAccount(t, role).Username).access
		for _, c := range calls(token) {
			it.expect(t, http.StatusForbidden, c)
		}
	}
	for _, c := range calls("") {
		it.expect(t, http.StatusUnauthorized, c)
	}
	// Nothing changed.
	queue := it.listUsers(t, admin, url.Values{"approval_status": {"pending"}})
	if !slices.ContainsFunc(queue.Items, func(u generated.User) bool { return u.Id == pendingID }) {
		t.Error("the registration is not pending any more")
	}
	if publicConfig(t, it).RegistrationMode != generated.Approval {
		t.Error("the registration mode changed")
	}
}

// Those who cannot sign in yet are not offered for enrolment.
func TestIntegrationPendingUsersAreNotCandidates(t *testing.T) {
	it, admin := newRegistration(t, generated.Approval)
	body := newRegisterRequest()
	userID, _ := it.register(t, body)
	found := func() int64 {
		t.Helper()
		_, total, err := it.repo.SearchActiveUserSummaryRecords(t.Context(), "%"+body.Username+"%", []uuid.UUID{}, uuid.New(), true, 10, 0)
		if err != nil {
			t.Fatalf("search: %v", err)
		}
		return total
	}
	if found() != 0 {
		t.Error("a pending registration is offered")
	}
	it.expect(t, http.StatusOK, approveCall(admin, userID, &generated.ApproveUserRequest{VerifyEmail: refOf(true)}))
	if found() != 1 {
		t.Error("an approved registration is not offered")
	}
}
