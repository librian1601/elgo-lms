package api

// Integration tests for M7-04a: generated password SMTP notification,
// password reset (forgot/reset) with zero enumeration and session revocation,
// rate limiting, and public/admin editable legal pages.
//
// Like registration_integration_test.go, these modify site-wide SMTP settings
// and share loopback rate-limit counters, so they run sequentially.

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/librian1601/elgo-lms/backend/internal/api/generated"
	"github.com/librian1601/elgo-lms/backend/internal/platform/mailer"
)

func forgotPasswordCall(email string) call {
	return call{
		method: http.MethodPost,
		path:   "/api/v1/auth/forgot-password",
		body:   generated.ForgotPasswordRequest{Email: email},
	}
}

func resetPasswordCall(token, newPassword string) call {
	return call{
		method: http.MethodPost,
		path:   "/api/v1/auth/reset-password",
		body:   generated.ResetPasswordRequest{Token: token, NewPassword: newPassword},
	}
}

var resetPasswordLink = regexp.MustCompile(regexp.QuoteMeta(frontendOrigin+"/reset-password?token=") + `([A-Za-z0-9_-]+)`)

func resetTokenIn(t *testing.T, msg mailer.Message) string {
	t.Helper()
	inText, inHTML := resetPasswordLink.FindStringSubmatch(msg.Text), resetPasswordLink.FindStringSubmatch(msg.HTML)
	if inText == nil || inHTML == nil || inText[1] != inHTML[1] || len(inText[1]) != 43 {
		t.Fatalf("reset links = %v, %v in\n%s", inText, inHTML, msg.Text)
	}
	return inText[1]
}

func TestIntegrationCreateUserGeneratedPasswordNotifySMTP(t *testing.T) {
	it, admin := newRegistration(t, generated.Closed)

	// 1) SMTP active -> sends credentials email, email_notified = true.
	req := newUserRequest("Notify Active")
	req.Password = nil
	req.GeneratePassword = refOf(true)
	req.NotifyUser = refOf(true)
	created := decode[generated.CreateUserResponse](t, it.createViaAPI(t, http.StatusCreated, admin, req))
	if created.GeneratedPassword == nil || len(*created.GeneratedPassword) < 16 || !created.EmailNotified || !created.ForcePasswordChange {
		t.Fatalf("created (SMTP active) = %+v", created)
	}
	mails := it.mails.to(created.Email)
	if len(mails) != 1 {
		t.Fatalf("mails to %s = %d, want 1", created.Email, len(mails))
	}
	if !strings.Contains(mails[0].Text, created.Username) ||
		!strings.Contains(mails[0].Text, *created.GeneratedPassword) ||
		!strings.Contains(mails[0].Text, frontendOrigin+"/login") {
		t.Errorf("credentials email missing expected fields:\n%s", mails[0].Text)
	}

	// 2) SMTP error -> user creation still succeeds with email_notified = false.
	it.mails.setFailure(&mailer.SendError{Reason: mailer.ReasonTimeout, Err: errors.New("smtp timeout")})
	reqFail := newUserRequest("Notify Failure")
	reqFail.Password = nil
	reqFail.GeneratePassword = refOf(true)
	reqFail.NotifyUser = refOf(true)
	createdFail := decode[generated.CreateUserResponse](t, it.createViaAPI(t, http.StatusCreated, admin, reqFail))
	if createdFail.GeneratedPassword == nil || len(*createdFail.GeneratedPassword) < 16 || createdFail.EmailNotified {
		t.Fatalf("created (SMTP error) = %+v", createdFail)
	}
	it.mails.setFailure(nil)

	// 3) SMTP disabled -> graceful fallback email_notified = false, password still returned once.
	disabled := smtpRequest()
	disabled.Enabled = false
	it.expect(t, http.StatusOK, smtpCall(admin, disabled))

	reqOff := newUserRequest("Notify Off")
	reqOff.Password = nil
	reqOff.GeneratePassword = refOf(true)
	reqOff.NotifyUser = refOf(true)
	createdOff := decode[generated.CreateUserResponse](t, it.createViaAPI(t, http.StatusCreated, admin, reqOff))
	if createdOff.GeneratedPassword == nil || len(*createdOff.GeneratedPassword) < 16 || createdOff.EmailNotified {
		t.Fatalf("created (SMTP off) = %+v", createdOff)
	}
	if len(it.mails.to(createdOff.Email)) != 0 {
		t.Error("sent email while SMTP was disabled")
	}
}

func TestIntegrationPasswordResetEndToEndAndAntiEnumeration(t *testing.T) {
	it, admin := newRegistration(t, generated.Closed)

	// When SMTP is disabled, forgot-password returns 503 smtp_not_configured.
	off := smtpRequest()
	off.Enabled = false
	it.expect(t, http.StatusOK, smtpCall(admin, off))
	wantCode(t, it.expect(t, http.StatusServiceUnavailable, forgotPasswordCall("anyone@example.test")), "smtp_not_configured")

	// Re-enable SMTP.
	it.expect(t, http.StatusOK, smtpCall(admin, smtpRequest()))

	// Create accounts in different states.
	active := it.createAccount(t, "student")
	if _, err := it.pool.Exec(t.Context(), "UPDATE users SET force_password_change = TRUE WHERE id = $1", active.ID); err != nil {
		t.Fatalf("set force_password_change: %v", err)
	}

	suspReq := newUserRequest("Suspended User")
	suspReq.Suspended = refOf(true)
	suspUser := decode[generated.CreateUserResponse](t, it.createViaAPI(t, http.StatusCreated, admin, suspReq))

	noLoginReq := newUserRequest("NoLogin User")
	noLoginReq.Password = nil
	noLoginReq.AuthMethod = refOf(generated.Nologin)
	noLoginUser := decode[generated.CreateUserResponse](t, it.createViaAPI(t, http.StatusCreated, admin, noLoginReq))

	// Invalid email format rejected with 400.
	it.expect(t, http.StatusBadRequest, forgotPasswordCall("not-an-email"))

	// Zero Account Enumeration: active, unknown, suspended, and nologin all get identical 200 body.
	unknownEmail := uniqueName() + "@example.test"
	var bodies []string
	for _, email := range []string{unknownEmail, suspUser.Email, noLoginUser.Email, active.Email} {
		res := it.expect(t, http.StatusOK, forgotPasswordCall(email))
		bodies = append(bodies, string(res.body))
	}
	if len(slices.Compact(slices.Clone(bodies))) != 1 {
		t.Fatalf("forgot-password responses differed across account states: %q", bodies)
	}

	// Only the active eligible user receives an email.
	eventually(t, "first reset email", func() bool { return len(it.mails.to(active.Email)) == 1 })
	firstToken := resetTokenIn(t, it.mails.to(active.Email)[0])

	// Verify only SHA-256 hash is stored with ~1 hour TTL.
	var storedHash string
	var validFor float64
	if err := it.pool.QueryRow(t.Context(), `SELECT token_hash, EXTRACT(EPOCH FROM expires_at - NOW())::float8
		FROM password_reset_tokens WHERE user_id = $1 AND used_at IS NULL`, active.ID).Scan(&storedHash, &validFor); err != nil {
		t.Fatalf("read password_reset_tokens: %v", err)
	}
	if len(storedHash) != 64 || storedHash == firstToken || validFor < 3500 || validFor > 3600 {
		t.Errorf("stored token_hash = %q, validFor = %.0fs", storedHash, validFor)
	}

	// Second request cancels the first token.
	it.expect(t, http.StatusOK, forgotPasswordCall(active.Email))
	eventually(t, "second reset email", func() bool { return len(it.mails.to(active.Email)) == 2 })
	secondToken := resetTokenIn(t, it.mails.to(active.Email)[1])
	wantCode(t, it.expect(t, http.StatusBadRequest, resetPasswordCall(firstToken, "BrandNewPass!2026")), "invalid_or_expired_token")

	// Open an active session before resetting password.
	device := it.login(t, active.Username)
	it.expect(t, http.StatusOK, meCall(device.access))

	// Concurrent reset with the same valid token: exactly 1 succeeds (single-use).
	const newPass = "ResetPassword!2026"
	statuses := make([]int, 8)
	var wg sync.WaitGroup
	for i := range statuses {
		wg.Go(func() {
			if res, err := it.send(t.Context(), resetPasswordCall(secondToken, newPass)); err == nil {
				statuses[i] = res.status
			}
		})
	}
	wg.Wait()
	slices.Sort(statuses)
	if statuses[0] != http.StatusOK || statuses[1] != http.StatusBadRequest || statuses[7] != http.StatusBadRequest {
		t.Fatalf("concurrent reset statuses = %v, want one 200 and rest 400", statuses)
	}

	// Old sessions & refresh tokens are immediately revoked.
	it.expect(t, http.StatusUnauthorized, meCall(device.access))
	it.expect(t, http.StatusUnauthorized, refreshCall(device.refresh))

	// Old password fails; new password logs in cleanly with force_password_change=false.
	it.expect(t, http.StatusUnauthorized, loginCall(active.Username, integrationPassword))
	fresh := sessionFrom(t, it.expect(t, http.StatusOK, loginCall(active.Username, newPass)))
	me := decode[generated.MeResponse](t, it.expect(t, http.StatusOK, meCall(fresh.access)))
	if me.ForcePasswordChange {
		t.Error("force_password_change should be false after password reset")
	}

	// Expired token is rejected.
	it.expect(t, http.StatusOK, forgotPasswordCall(active.Email))
	eventually(t, "third reset email", func() bool { return len(it.mails.to(active.Email)) == 3 })
	expiredToken := resetTokenIn(t, it.mails.to(active.Email)[2])
	if _, err := it.pool.Exec(t.Context(), "UPDATE password_reset_tokens SET expires_at = NOW() WHERE user_id = $1 AND used_at IS NULL", active.ID); err != nil {
		t.Fatalf("expire reset token: %v", err)
	}
	wantCode(t, it.expect(t, http.StatusBadRequest, resetPasswordCall(expiredToken, "AnotherPass!2026")), "invalid_or_expired_token")

	// Drain event bus and confirm ineligible accounts were never emailed.
	ctx, cancel := context.WithTimeout(t.Context(), cleanupTimeout)
	defer cancel()
	if err := it.bus.Close(ctx); err != nil {
		t.Fatalf("drain bus: %v", err)
	}
	if len(it.mails.to(unknownEmail)) != 0 || len(it.mails.to(suspUser.Email)) != 0 || len(it.mails.to(noLoginUser.Email)) != 0 {
		t.Error("an ineligible or unknown address received a password reset email")
	}
}

func TestIntegrationPasswordResetRateLimits(t *testing.T) {
	it, _ := newRegistration(t, generated.Closed)

	// Per-recipient forgot-password limit (even for non-existent emails).
	unknown := uniqueName() + "@example.test"
	for range it.limits.ForgotPasswordTo.Limit {
		it.expect(t, http.StatusOK, forgotPasswordCall(unknown))
	}
	wantCode(t, it.expect(t, http.StatusTooManyRequests, forgotPasswordCall(" "+strings.ToUpper(unknown))), "rate_limited")

	// Per-IP forgot-password limit across distinct recipients.
	for range it.limits.ForgotPassword.Limit - it.limits.ForgotPasswordTo.Limit - 1 {
		it.expect(t, http.StatusOK, forgotPasswordCall(uniqueName()+"@example.test"))
	}
	wantRateLimited(t, it.expect(t, http.StatusTooManyRequests, forgotPasswordCall(uniqueName()+"@example.test")))

	// Per-IP reset-password limit.
	for range it.limits.ResetPassword.Limit {
		wantCode(t, it.expect(t, http.StatusBadRequest, resetPasswordCall("invalid-token", "ValidPassword123!")), "invalid_or_expired_token")
	}
	wantRateLimited(t, it.expect(t, http.StatusTooManyRequests, resetPasswordCall("invalid-token", "ValidPassword123!")))
}

func TestIntegrationLegalPagesPublicAndAdmin(t *testing.T) {
	t.Parallel()
	it := newIntegration(t, nil)
	admin := it.login(t, it.createAccount(t, "system_admin").Username).access
	teacher := it.login(t, it.createAccount(t, "teacher").Username).access
	student := it.login(t, it.createAccount(t, "student").Username).access

	// Read original privacy page so we restore it on cleanup.
	origPrivacy := decode[generated.LegalPage](t, it.expect(t, http.StatusOK, call{
		method: http.MethodGet,
		path:   "/api/v1/site/legal/privacy",
	}))
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), cleanupTimeout)
		defer cancel()
		if _, err := it.send(ctx, call{
			method: http.MethodPut,
			path:   "/api/v1/admin/site/legal/privacy",
			token:  admin,
			body: generated.UpdateLegalPageRequest{
				TitleId:       origPrivacy.TitleId,
				TitleEn:       origPrivacy.TitleEn,
				ContentHtmlId: origPrivacy.ContentHtmlId,
				ContentHtmlEn: origPrivacy.ContentHtmlEn,
			},
		}); err != nil {
			t.Errorf("restore privacy page: %v", err)
		}
	})

	// Anonymous access returns seeded privacy and terms defaults.
	if origPrivacy.Slug != generated.Privacy || origPrivacy.TitleId == "" || origPrivacy.TitleEn == "" ||
		origPrivacy.ContentHtmlId == "" || origPrivacy.ContentHtmlEn == "" {
		t.Fatalf("seeded privacy = %+v", origPrivacy)
	}
	terms := decode[generated.LegalPage](t, it.expect(t, http.StatusOK, call{
		method: http.MethodGet,
		path:   "/api/v1/site/legal/terms",
	}))
	if terms.Slug != generated.Terms || terms.TitleId == "" || terms.TitleEn == "" {
		t.Fatalf("seeded terms = %+v", terms)
	}
	it.expect(t, http.StatusNotFound, call{method: http.MethodGet, path: "/api/v1/site/legal/unknown"})

	// Non-admin roles cannot list or update legal pages.
	updateBody := generated.UpdateLegalPageRequest{
		TitleId:       "Kebijakan Privasi Uji",
		TitleEn:       "Test Privacy Policy",
		ContentHtmlId: "<p>Isi aman</p><script>alert(1)</script><img src=x onerror=alert(2)>",
		ContentHtmlEn: "<p>Safe body</p><a href=\"javascript:alert(3)\">Bad</a>",
	}
	for _, token := range []string{teacher, student} {
		it.expect(t, http.StatusForbidden, call{method: http.MethodGet, path: "/api/v1/admin/site/legal", token: token})
		it.expect(t, http.StatusForbidden, call{method: http.MethodPut, path: "/api/v1/admin/site/legal/privacy", token: token, body: updateBody})
	}
	it.expect(t, http.StatusUnauthorized, call{method: http.MethodGet, path: "/api/v1/admin/site/legal"})

	// Admin lists both legal pages.
	listed := decode[generated.LegalPageList](t, it.expect(t, http.StatusOK, call{
		method: http.MethodGet,
		path:   "/api/v1/admin/site/legal",
		token:  admin,
	}))
	if len(listed.Items) != 2 || listed.Items[0].Slug != generated.Privacy || listed.Items[1].Slug != generated.Terms {
		t.Fatalf("admin legal list = %+v", listed.Items)
	}

	// Admin updates privacy page; HTML is sanitized on write and visible publicly.
	saved := decode[generated.LegalPage](t, it.expect(t, http.StatusOK, call{
		method: http.MethodPut,
		path:   "/api/v1/admin/site/legal/privacy",
		token:  admin,
		body:   updateBody,
	}))
	if bytes.Contains([]byte(saved.ContentHtmlId), []byte("<script")) ||
		bytes.Contains([]byte(saved.ContentHtmlId), []byte("onerror")) ||
		bytes.Contains([]byte(saved.ContentHtmlEn), []byte("javascript:")) {
		t.Fatalf("unsanitized HTML stored: %+v", saved)
	}

	publicAfter := decode[generated.LegalPage](t, it.expect(t, http.StatusOK, call{
		method: http.MethodGet,
		path:   "/api/v1/site/legal/privacy",
	}))
	if publicAfter.TitleId != "Kebijakan Privasi Uji" || publicAfter.TitleEn != "Test Privacy Policy" {
		t.Fatalf("public page did not reflect update: %+v", publicAfter)
	}
}
