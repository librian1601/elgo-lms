package api

// Integration tests of signing in with Google, against the provider of oidctest
// on a loopback port. Like the tests of registration_integration_test.go they
// change the settings of the whole site, so none of them runs in parallel.

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"

	"github.com/librian1601/elgo-lms/backend/internal/api/generated"
	"github.com/librian1601/elgo-lms/backend/internal/modules/iam"
	"github.com/librian1601/elgo-lms/backend/internal/platform/googleoidc"
	"github.com/librian1601/elgo-lms/backend/internal/platform/googleoidc/oidctest"
	"github.com/librian1601/elgo-lms/backend/internal/platform/redis"
)

// ---- harness ----

const (
	oauthStartPath   = "/api/v1/auth/oauth/google/start"
	oauthStateCookie = "elgo_oauth_state"
)

// newGoogle is newRegistration with users who can sign in at a Google of their own.
func newGoogle(t *testing.T, mode generated.RegistrationMode) (it *integration, google *oidctest.Google, admin string) {
	t.Helper()
	it, admin = newRegistration(t, mode)
	google = oidctest.Start(t)
	it.useGoogle(google, iam.NewRedisOAuthStates(it.redis))
	it.expect(t, http.StatusOK, googleSettingsCall(admin, mode))
	return it, google, admin
}

func (it *integration) useGoogle(google *oidctest.Google, states iam.OAuthStates) {
	it.service.SetGoogleOAuth(iam.GoogleOAuth{
		Client: googleoidc.New(googleoidc.Options{Endpoints: google.Endpoints}), States: states,
		RedirectURI: iam.GoogleRedirectURI(it.server.URL), FrontendOrigin: frontendOrigin,
	})
}

func googleSettingsCall(admin string, mode generated.RegistrationMode) call {
	c := authSettingsCall(admin, mode)
	body := c.body.(generated.UpdateAuthSettingsRequest) //nolint:errcheck // authSettingsCall makes it
	body.GoogleOauthEnabled, body.GoogleClientId = refOf(true), refOf(oidctest.ClientID)
	body.GoogleClientSecret = refOf(oidctest.ClientSecret)
	c.body = body
	return c
}

func newGoogleUser() oidctest.User {
	name := uniqueName()
	return oidctest.User{Subject: "sub-" + name, Email: name + "@example.test", GivenName: "Siti", FamilyName: "Rahma"}
}

// browser keeps cookies the way a real one does, and shows every redirect.
type browser struct {
	it     *integration
	client *http.Client
}

func (it *integration) browser(t *testing.T) *browser {
	t.Helper()
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatalf("cookiejar: %v", err)
	}
	return &browser{it: it, client: &http.Client{
		Jar: jar, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}
}

func (b *browser) do(ctx context.Context, method, address string) (result reply, err error) {
	req, err := http.NewRequestWithContext(ctx, method, address, http.NoBody)
	if err != nil {
		return reply{}, err
	}
	res, err := b.client.Do(req)
	if err != nil {
		return reply{}, err
	}
	defer func() { err = errors.Join(err, res.Body.Close()) }()
	raw, err := io.ReadAll(res.Body)
	return reply{status: res.StatusCode, header: res.Header, cookies: res.Cookies(), body: raw}, err
}

// open follows no redirect but returns where it leads.
func (b *browser) open(t *testing.T, address string) (reply, *url.URL) {
	t.Helper()
	result, err := b.do(t.Context(), http.MethodGet, address)
	if err != nil {
		t.Fatalf("GET: %v", err)
	}
	if result.status != http.StatusFound {
		t.Fatalf("GET %s = %d %s, want a redirect", address, result.status, result.body)
	}
	target, err := url.Parse(result.header.Get("Location"))
	if err != nil {
		t.Fatalf("Location: %v", err)
	}
	return result, target
}

// atGoogle starts to sign in and returns the page at Google.
func (b *browser) atGoogle(t *testing.T) string {
	t.Helper()
	result, target := b.open(t, b.it.server.URL+oauthStartPath)
	state := target.Query().Get("state")
	if len(result.cookies) != 1 {
		t.Fatalf("cookies = %v, want the state alone", result.cookies)
	}
	cookie := result.cookies[0]
	if cookie.Name != oauthStateCookie || cookie.Value != state || !cookie.HttpOnly || cookie.SameSite != http.SameSiteLaxMode ||
		cookie.Path != "/api/v1/auth/oauth" || cookie.MaxAge != 600 {
		t.Errorf("state cookie = %s", cookie)
	}
	return target.String()
}

// outcome opens the callback and returns what the page of the frontend is told.
// Whatever happens, the state cookie is cleared and the address holds no token.
func (b *browser) outcome(t *testing.T, callback string) (status, code string) {
	t.Helper()
	result, target := b.open(t, callback)
	query := target.Query()
	target.RawQuery = ""
	if target.String() != frontendOrigin+"/auth/oauth/callback" {
		t.Errorf("sent to %s", target)
	}
	for name := range query {
		if name != "status" && name != "code" {
			t.Errorf("the address holds %s", name)
		}
	}
	status, code = query.Get("status"), query.Get("code")
	cleared, sessions := false, 0
	for _, cookie := range result.cookies {
		switch cookie.Name {
		case oauthStateCookie:
			cleared = cookie.Value == "" && cookie.MaxAge < 0 && cookie.Path == "/api/v1/auth/oauth"
		case refreshCookie:
			sessions++
			if strings.Contains(result.header.Get("Location"), cookie.Value) {
				t.Error("the refresh token is in the address")
			}
			assertSessionCookie(t, reply{cookies: []*http.Cookie{cookie}})
		default:
			t.Errorf("unexpected cookie %s", cookie.Name)
		}
	}
	if !cleared {
		t.Errorf("the state cookie was not cleared: %v", result.cookies)
	}
	if want := map[bool]int{true: 1}[status == "success"]; sessions != want {
		t.Errorf("%s %s: %d session cookies, want %d", status, code, sessions, want)
	}
	return status, code
}

// signIn goes the whole way as user.
func (b *browser) signIn(t *testing.T, google *oidctest.Google, user oidctest.User, tamper oidctest.Tamper) (status, code string) {
	t.Helper()
	return b.outcome(t, google.SignIn(t, b.atGoogle(t), user, tamper).String())
}

// session trades the refresh cookie for a session, as the frontend does.
func (b *browser) session(t *testing.T) generated.SessionResponse {
	t.Helper()
	result, err := b.do(t.Context(), http.MethodPost, b.it.server.URL+"/api/v1/auth/refresh")
	if err != nil || result.status != http.StatusOK {
		t.Fatalf("refresh = %d %s, %v", result.status, result.body, err)
	}
	return decode[generated.SessionResponse](t, result)
}

// want signs in as user in a new browser and checks the outcome.
func (it *integration) wantOutcome(t *testing.T, google *oidctest.Google, user oidctest.User, wantStatus, wantCode string) *browser {
	t.Helper()
	b := it.browser(t)
	if status, code := b.signIn(t, google, user, oidctest.Tamper{}); status != wantStatus || code != wantCode {
		t.Fatalf("outcome = %q %q, want %q %q", status, code, wantStatus, wantCode)
	}
	return b
}

// identities returns the accounts linked to a Google account.
func (it *integration) identities(t *testing.T, subject string) (userID uuid.UUID, count int) {
	t.Helper()
	err := it.pool.QueryRow(t.Context(), `SELECT COUNT(*), COALESCE((ARRAY_AGG(user_id))[1], $2)
		FROM user_oauth_identities WHERE provider = 'google' AND provider_subject = $1`, subject, uuid.Nil).Scan(&count, &userID)
	if err != nil {
		t.Fatalf("identities: %v", err)
	}
	return userID, count
}

func (it *integration) userDetail(t *testing.T, admin string, userID uuid.UUID) generated.UserDetail {
	t.Helper()
	return decode[generated.UserDetail](t, it.expect(t, http.StatusOK, call{method: http.MethodGet, path: userPath(userID), token: admin}))
}

// ---- settings ----

func TestIntegrationGoogleSettings(t *testing.T) {
	it, _, admin := newGoogle(t, generated.Closed)
	get := call{method: http.MethodGet, path: "/api/v1/admin/auth-settings", token: admin}
	sealed := func() (raw []byte) {
		t.Helper()
		if err := it.pool.QueryRow(t.Context(), "SELECT google_client_secret_encrypted FROM auth_settings").Scan(&raw); err != nil {
			t.Fatalf("read secret: %v", err)
		}
		return raw
	}

	first := sealed()
	if len(first) == 0 || bytes.Contains(first, []byte(oidctest.ClientSecret)) {
		t.Fatalf("stored secret = %q", first)
	}
	result := it.expect(t, http.StatusOK, get)
	if bytes.Contains(result.body, []byte(oidctest.ClientSecret)) || bytes.Contains(result.body, []byte(`"google_client_secret"`)) {
		t.Errorf("the settings show the secret: %s", result.body)
	}
	settings := decode[generated.AuthSettings](t, result)
	if !settings.GoogleOauthEnabled || !settings.HasGoogleClientSecret || !settings.GoogleConfigured ||
		settings.GoogleClientId != oidctest.ClientID || settings.GoogleRedirectUri != it.server.URL+"/api/v1/auth/oauth/google/callback" {
		t.Errorf("settings = %+v", settings)
	}
	if !publicConfig(t, it).GoogleOauthEnabled {
		t.Error("visitors are not offered Google")
	}

	// Without a secret, or without any word on Google, the stored one stays.
	kept := googleSettingsCall(admin, generated.Open)
	body := kept.body.(generated.UpdateAuthSettingsRequest) //nolint:errcheck // googleSettingsCall makes it
	body.GoogleClientSecret = refOf("")
	kept.body = body
	for _, c := range []call{kept, authSettingsCall(admin, generated.Approval)} {
		updated := decode[generated.AuthSettings](t, it.expect(t, http.StatusOK, c))
		if !updated.GoogleConfigured || !bytes.Equal(sealed(), first) {
			t.Errorf("settings = %+v; the stored secret changed: %v", updated, !bytes.Equal(sealed(), first))
		}
	}

	// It cannot be cleared while users sign in with it.
	body.ClearGoogleClientSecret = refOf(true)
	kept.body = body
	problem := problemOf(t, it.expect(t, http.StatusBadRequest, kept))
	if problem.Details == nil || (*problem.Details)["google_client_secret"] == "" {
		t.Errorf("problem = %+v", problem)
	}
	body.GoogleOauthEnabled = refOf(false)
	kept.body = body
	if cleared := decode[generated.AuthSettings](t, it.expect(t, http.StatusOK, kept)); cleared.HasGoogleClientSecret || sealed() != nil {
		t.Errorf("secret was not cleared: %+v", cleared)
	}

	// Turned off, visitors who start anyway are told so.
	if publicConfig(t, it).GoogleOauthEnabled {
		t.Error("visitors are still offered Google")
	}
	result, target := it.browser(t).open(t, it.server.URL+oauthStartPath)
	if target.String() != frontendOrigin+"/auth/oauth/callback?code=oauth_disabled&status=error" || len(result.cookies) != 0 {
		t.Errorf("start = %s with %v", target, result.cookies)
	}
	teacher := it.login(t, it.createAccount(t, "teacher").Username).access
	get.token = teacher
	it.expect(t, http.StatusForbidden, get)
}

// ---- signing in ----

func TestIntegrationGoogleRegistersInOpenMode(t *testing.T) {
	it, google, admin := newGoogle(t, generated.Open)
	user := newGoogleUser()
	b := it.wantOutcome(t, google, user, "success", "")
	userID := it.userIDOf(t, user.Email)
	it.removeAfterTest(t, userID)

	session := b.session(t)
	if session.User.Id != userID || session.User.AuthMethod != generated.Oauth2 || !session.User.EmailVerified ||
		session.User.FirstName != "Siti" || session.User.LastName != "Rahma" ||
		session.User.Username != strings.TrimSuffix(user.Email, "@example.test") {
		t.Errorf("user = %+v", session.User)
	}
	me := decode[generated.MeResponse](t, it.expect(t, http.StatusOK, call{method: http.MethodGet, path: "/api/v1/auth/me", token: session.AccessToken}))
	if len(me.Roles) != 1 || me.Roles[0].RoleSlug != "student" || me.Roles[0].ContextType != generated.ContextTypeSystem {
		t.Errorf("roles = %+v", me.Roles)
	}

	// The next sign-in finds the same identity, although the address changed.
	user.Email = "renamed-" + user.Email
	again := it.wantOutcome(t, google, user, "success", "")
	if got := again.session(t).User.Id; got != userID {
		t.Errorf("second sign-in = %s, want %s", got, userID)
	}
	if linked, count := it.identities(t, user.Subject); linked != userID || count != 1 {
		t.Errorf("%d identities of %s", count, linked)
	}

	// No password signs it in, and trying one is no server error.
	for _, password := range []string{integrationPassword, "x"} {
		wantCode(t, it.expect(t, http.StatusUnauthorized, loginCall(session.User.Username, password)), "unauthorized")
	}
	// Until one is set for it.
	it.expect(t, http.StatusOK, call{method: http.MethodPatch, path: userPath(userID), token: admin,
		body: generated.UpdateUserRequest{Password: refOf(integrationPassword)}})
	it.login(t, session.User.Username)
}

func TestIntegrationGoogleApproval(t *testing.T) {
	it, google, admin := newGoogle(t, generated.Approval)
	user := newGoogleUser()
	it.wantOutcome(t, google, user, "pending_approval", "")
	userID := it.userIDOf(t, user.Email)
	it.removeAfterTest(t, userID)

	detail := it.userDetail(t, admin, userID)
	if !detail.EmailVerified || detail.ApprovalStatus != generated.Pending || detail.AuthMethod != generated.Oauth2 {
		t.Errorf("user = %+v", detail)
	}
	it.wantOutcome(t, google, user, "pending_approval", "")

	it.expect(t, http.StatusOK, approveCall(admin, userID, nil))
	b := it.wantOutcome(t, google, user, "success", "")
	if got := b.session(t).User.Id; got != userID {
		t.Errorf("signed in as %s, want %s", got, userID)
	}

	turnedDown := newGoogleUser()
	it.wantOutcome(t, google, turnedDown, "pending_approval", "")
	otherID := it.userIDOf(t, turnedDown.Email)
	it.removeAfterTest(t, otherID)
	it.expect(t, http.StatusOK, rejectCall(admin, otherID, "unknown"))
	it.wantOutcome(t, google, turnedDown, "error", "account_rejected")
}

func TestIntegrationGoogleClosedMode(t *testing.T) {
	it, google, admin := newGoogle(t, generated.Closed)
	stranger := newGoogleUser()
	it.wantOutcome(t, google, stranger, "error", "registration_closed")
	if id := it.userIDOf(t, stranger.Email); id != uuid.Nil {
		t.Errorf("account %s was created", id)
	}

	// An account the administrator made is linked, and keeps its password.
	known := it.createAccount(t, "student")
	user := newGoogleUser()
	user.Email = strings.ToUpper(known.Email)
	b := it.wantOutcome(t, google, user, "success", "")
	if session := b.session(t); session.User.Id != known.ID || session.User.AuthMethod != generated.Manual {
		t.Errorf("signed in as %+v", session.User)
	}
	if linked, _ := it.identities(t, user.Subject); linked != known.ID {
		t.Errorf("linked to %s", linked)
	}
	it.login(t, known.Username)

	// Another Google account with that address does not get in.
	other := newGoogleUser()
	other.Email = known.Email
	it.wantOutcome(t, google, other, "error", "identity_conflict")

	// Neither does the first one once the account is suspended.
	it.expect(t, http.StatusOK, call{method: http.MethodPatch, path: userPath(known.ID), token: admin,
		body: generated.UpdateUserRequest{Suspended: refOf(true)}})
	it.wantOutcome(t, google, user, "error", "account_suspended")

	// A blocked account is not even linked.
	for name, tt := range map[string]struct {
		change generated.UpdateUserRequest
		code   string
	}{
		"suspended": {generated.UpdateUserRequest{Suspended: refOf(true)}, "account_suspended"},
		"nologin":   {generated.UpdateUserRequest{AuthMethod: refOf(generated.Nologin)}, "login_disabled"},
	} {
		blocked := it.createAccount(t, "")
		it.expect(t, http.StatusOK, call{method: http.MethodPatch, path: userPath(blocked.ID), token: admin, body: tt.change})
		blockedUser := newGoogleUser()
		blockedUser.Email = blocked.Email
		it.wantOutcome(t, google, blockedUser, "error", tt.code)
		if _, count := it.identities(t, blockedUser.Subject); count != 0 {
			t.Errorf("%s: linked", name)
		}
	}
}

// A deleted account keeps its row, and with it its Google account, until another
// account needs it.
func TestIntegrationGoogleAfterDeletion(t *testing.T) {
	it, google, admin := newGoogle(t, generated.Open)
	user := newGoogleUser()
	it.wantOutcome(t, google, user, "success", "")
	first := it.userIDOf(t, user.Email)
	it.removeAfterTest(t, first)
	it.expect(t, http.StatusNoContent, call{method: http.MethodDelete, path: userPath(first), token: admin})

	b := it.wantOutcome(t, google, user, "success", "")
	second := b.session(t).User.Id
	it.removeAfterTest(t, second)
	if linked, count := it.identities(t, user.Subject); second == first || linked != second || count != 1 {
		t.Errorf("first %s, second %s, linked %d to %s", first, second, count, linked)
	}
}

// Somebody registered another person's address and waits for that person.
func TestIntegrationGoogleTakesUnverifiedAccountOver(t *testing.T) {
	it, google, _ := newGoogle(t, generated.Open)
	planted := newRegisterRequest()
	userID, token := it.register(t, planted)
	owner := newGoogleUser()
	owner.Email = planted.Email
	b := it.wantOutcome(t, google, owner, "success", "")
	if session := b.session(t); session.User.Id != userID || session.User.AuthMethod != generated.Oauth2 || !session.User.EmailVerified {
		t.Errorf("signed in as %+v", session.User)
	}
	wantCode(t, it.expect(t, http.StatusUnauthorized, loginCall(planted.Username, planted.Password)), "unauthorized")
	wantCode(t, it.expect(t, http.StatusBadRequest, verifyCall(token)), "invalid_or_expired_token")
}

// A double click signs one new user in twice, not two users once.
func TestIntegrationGoogleConcurrentRegistration(t *testing.T) {
	it, google, _ := newGoogle(t, generated.Open)
	user := newGoogleUser()
	callbacks := make([]string, 6)
	browsers := make([]*browser, len(callbacks))
	for i := range callbacks {
		browsers[i] = it.browser(t)
		callbacks[i] = google.SignIn(t, browsers[i].atGoogle(t), user, oidctest.Tamper{}).String()
	}
	locations := make([]string, len(callbacks))
	var wg sync.WaitGroup
	for i, callback := range callbacks {
		wg.Go(func() {
			result, err := browsers[i].do(t.Context(), http.MethodGet, callback)
			if err != nil {
				t.Errorf("callback: %v", err)
				return
			}
			locations[i] = result.header.Get("Location")
		})
	}
	wg.Wait()
	it.removeAfterTest(t, it.userIDOf(t, user.Email))
	for _, location := range locations {
		if location != frontendOrigin+"/auth/oauth/callback?status=success" {
			t.Errorf("outcome = %s", location)
		}
	}
	if _, count := it.identities(t, user.Subject); count != 1 {
		t.Errorf("%d identities, want 1", count)
	}
}

// Concurrent first-time linking of an existing unverified account signs every
// browser in cleanly without misreporting identity_conflict or revoking sibling
// sessions, while a different Google subject for the same email is still refused.
func TestIntegrationGoogleConcurrentLinking(t *testing.T) {
	it, google, _ := newGoogle(t, generated.Open)
	planted := newRegisterRequest()
	userID, _ := it.register(t, planted)
	owner := newGoogleUser()
	owner.Email = planted.Email

	callbacks := make([]string, 6)
	browsers := make([]*browser, len(callbacks))
	for i := range callbacks {
		browsers[i] = it.browser(t)
		callbacks[i] = google.SignIn(t, browsers[i].atGoogle(t), owner, oidctest.Tamper{}).String()
	}
	locations := make([]string, len(callbacks))
	var wg sync.WaitGroup
	for i, callback := range callbacks {
		wg.Go(func() {
			result, err := browsers[i].do(t.Context(), http.MethodGet, callback)
			if err != nil {
				t.Errorf("callback: %v", err)
				return
			}
			locations[i] = result.header.Get("Location")
		})
	}
	wg.Wait()

	for i, location := range locations {
		if location != frontendOrigin+"/auth/oauth/callback?status=success" {
			t.Errorf("browser %d outcome = %s", i, location)
		}
		if sess := browsers[i].session(t); sess.User.Id != userID || !sess.User.EmailVerified {
			t.Errorf("browser %d session = %+v, want user %s verified", i, sess.User, userID)
		}
	}
	if linkedUserID, count := it.identities(t, owner.Subject); count != 1 || linkedUserID != userID {
		t.Errorf("identities = (%s, %d), want (%s, 1)", linkedUserID, count, userID)
	}

	// Genuine conflict: another Google subject with the same email must still fail.
	other := newGoogleUser()
	other.Email = planted.Email
	it.wantOutcome(t, google, other, "error", "identity_conflict")
}

// ---- attacks and failures ----

func TestIntegrationGoogleRefusesForgeries(t *testing.T) {
	it, google, admin := newGoogle(t, generated.Open)
	refused := func(name string, user oidctest.User, status, code, wantCode string) {
		t.Helper()
		if status != "error" || code != wantCode {
			t.Errorf("%s: outcome = %q %q, want error %q", name, status, code, wantCode)
		}
		if id := it.userIDOf(t, user.Email); id != uuid.Nil {
			it.removeAfterTest(t, id)
			t.Errorf("%s: an account was created", name)
		}
	}
	claim := func(name string, value any) oidctest.Tamper {
		return oidctest.Tamper{Claims: func(claims jwt.MapClaims) { claims[name] = value }}
	}
	for name, tt := range map[string]struct {
		tamper oidctest.Tamper
		code   string
	}{
		"nonce":            {claim("nonce", "another"), "oauth_failed"},
		"audience":         {claim("aud", "someone-else"), "oauth_failed"},
		"issuer":           {claim("iss", "https://evil.example.test"), "oauth_failed"},
		"expired":          {claim("exp", time.Now().Add(-time.Minute).Unix()), "oauth_failed"},
		"signature":        {oidctest.Tamper{Forge: true}, "oauth_failed"},
		"no signature":     {oidctest.Tamper{Method: jwt.SigningMethodNone}, "oauth_failed"},
		"unverified email": {claim("email_verified", false), "email_unverified"},
	} {
		user := newGoogleUser()
		status, code := it.browser(t).signIn(t, google, user, tt.tamper)
		refused(name, user, status, code, tt.code)
	}

	// Login CSRF: the callback of an attacker, opened by a victim who has no
	// attempt of their own, or another one.
	attacker, victim, user := it.browser(t), it.browser(t), newGoogleUser()
	callback := google.SignIn(t, attacker.atGoogle(t), user, oidctest.Tamper{}).String()
	status, code := victim.outcome(t, callback)
	refused("no cookie", user, status, code, "invalid_state")
	victim.atGoogle(t)
	status, code = victim.outcome(t, callback)
	refused("other cookie", user, status, code, "invalid_state")

	// It does not spend the attempt, which works once in its own browser. The
	// cookie put back shows that the server has forgotten the state too.
	state := attacker.client.Jar.Cookies(mustParse(t, it.server.URL+"/api/v1/auth/oauth/google/callback"))
	if status, code = attacker.outcome(t, callback); status != "success" {
		t.Fatalf("own browser: %q %q", status, code)
	}
	userID := it.userIDOf(t, user.Email)
	it.removeAfterTest(t, userID)
	replaying := it.browser(t)
	replaying.client.Jar.SetCookies(mustParse(t, it.server.URL+"/api/v1/auth/oauth/google/callback"), state)
	if status, code = replaying.outcome(t, callback); status != "error" || code != "invalid_state" {
		t.Errorf("replay: %q %q, want error invalid_state", status, code)
	}

	// Cancelled at Google.
	b := it.browser(t)
	page := mustParse(t, b.atGoogle(t))
	status, code = b.outcome(t, it.server.URL+"/api/v1/auth/oauth/google/callback?error=access_denied&state="+page.Query().Get("state"))
	if status != "cancelled" || code != "" {
		t.Errorf("cancelled: %q %q", status, code)
	}

	// Domains only bind new accounts.
	it.expect(t, http.StatusOK, authSettingsCall(admin, generated.Open, "example.org"))
	outsider := newGoogleUser()
	status, code = it.browser(t).signIn(t, google, outsider, oidctest.Tamper{})
	refused("domain", outsider, status, code, "email_domain_not_allowed")
	it.wantOutcome(t, google, user, "success", "")

	// Turned off while the user was at Google.
	b = it.browser(t)
	callback = google.SignIn(t, b.atGoogle(t), user, oidctest.Tamper{}).String()
	off := authSettingsCall(admin, generated.Open)
	body := off.body.(generated.UpdateAuthSettingsRequest) //nolint:errcheck // authSettingsCall makes it
	body.GoogleOauthEnabled = refOf(false)
	off.body = body
	it.expect(t, http.StatusOK, off)
	if status, code = b.outcome(t, callback); status != "error" || code != "oauth_disabled" {
		t.Errorf("turned off: %q %q", status, code)
	}
}

func TestIntegrationGoogleWithoutItsServices(t *testing.T) {
	it, google, _ := newGoogle(t, generated.Open)
	user := newGoogleUser()

	b := it.browser(t)
	callback := google.SignIn(t, b.atGoogle(t), user, oidctest.Tamper{}).String()
	google.FailWith(http.StatusServiceUnavailable)
	if status, code := b.outcome(t, callback); status != "error" || code != "oauth_unavailable" {
		t.Errorf("without google: %q %q", status, code)
	}
	google.FailWith(0)

	// The attempts are kept for ten minutes at most.
	state := mustParse(t, b.atGoogle(t)).Query().Get("state")
	if ttl := it.redis.TTL(t.Context(), "oauth:google:state:"+state).Val(); ttl <= 9*time.Minute || ttl > 10*time.Minute {
		t.Errorf("the state expires in %s", ttl)
	}

	// Port 1 refuses connections.
	unreachable := redis.New(redis.Options{Addr: "127.0.0.1:1"})
	t.Cleanup(func() {
		if err := unreachable.Close(); err != nil {
			t.Errorf("close redis: %v", err)
		}
	})
	it.useGoogle(google, iam.NewRedisOAuthStates(unreachable))
	result, target := it.browser(t).open(t, it.server.URL+oauthStartPath)
	if target.String() != frontendOrigin+"/auth/oauth/callback?code=oauth_unavailable&status=error" || len(result.cookies) != 0 {
		t.Errorf("without redis: %s with %v", target, result.cookies)
	}
}

func mustParse(t *testing.T, address string) *url.URL {
	t.Helper()
	parsed, err := url.Parse(address)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	return parsed
}
