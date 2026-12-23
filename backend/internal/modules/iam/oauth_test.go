package iam

import (
	"context"
	"errors"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
	"github.com/librian1601/elgo-lms/backend/internal/platform/googleoidc"
)

// fakeGoogle knows who signs in; the real client is tested on its own.
type fakeGoogle struct {
	who       googleoidc.Identity
	err       error
	exchanges []googleoidc.Exchange
}

func (g *fakeGoogle) AuthURL(request googleoidc.AuthRequest) string {
	return "https://google.example.test/auth?" + url.Values{
		"state": {request.State}, "nonce": {request.Nonce}, "client_id": {request.ClientID}, "redirect_uri": {request.RedirectURI},
	}.Encode()
}

func (g *fakeGoogle) Identify(_ context.Context, exchange googleoidc.Exchange) (googleoidc.Identity, error) {
	g.exchanges = append(g.exchanges, exchange)
	return g.who, g.err
}

type fakeStates struct {
	attempts map[string]OAuthAttempt
	ttl      time.Duration
	err      error
}

func (s *fakeStates) Save(_ context.Context, attempt OAuthAttempt, ttl time.Duration) error {
	if s.err != nil {
		return s.err
	}
	s.attempts[attempt.State], s.ttl = attempt, ttl
	return nil
}

func (s *fakeStates) Take(_ context.Context, state string) (OAuthAttempt, error) {
	if s.err != nil {
		return OAuthAttempt{}, s.err
	}
	attempt, ok := s.attempts[state]
	if !ok {
		return OAuthAttempt{}, apperr.ErrNotFound
	}
	delete(s.attempts, state)
	return attempt, nil
}

const googleSecret = "the-google-secret"

func newGoogleFixture(t *testing.T, mode string) (*fixture, *fakeGoogle, *fakeStates) {
	t.Helper()
	f, _ := newMailFixture(t, mode)
	google := &fakeGoogle{who: googleoidc.Identity{Subject: "sub-1", Email: "Budi.Santoso+lms@example.test", GivenName: "Budi", FamilyName: "Santoso"}}
	states := &fakeStates{attempts: map[string]OAuthAttempt{}}
	f.service.SetGoogleOAuth(GoogleOAuth{
		Client: google, States: states,
		RedirectURI: GoogleRedirectURI("https://lms.example.test/"), FrontendOrigin: "https://lms.example.test/",
	})
	on, id := true, "client-id"
	_, err := f.service.UpdateAuthSettings(t.Context(), f.adminID, AuthSettingsChanges{
		RegistrationMode: mode, GoogleOAuthEnabled: &on, GoogleClientID: &id, GoogleClientSecret: googleSecret,
	})
	if err != nil {
		t.Fatalf("UpdateAuthSettings: %v", err)
	}
	return f, google, states
}

// google signs in from the same browser that started.
func (f *fixture) google(t *testing.T) (Session, error) {
	t.Helper()
	start, err := f.service.StartGoogleOAuth(t.Context())
	if err != nil {
		t.Fatalf("StartGoogleOAuth: %v", err)
	}
	return f.service.CompleteGoogleOAuth(t.Context(),
		OAuthCallback{State: start.State, BrowserState: start.State, Code: "code"}, ClientInfo{})
}

func TestGoogleSettings(t *testing.T) {
	t.Parallel()
	f, _, _ := newGoogleFixture(t, RegistrationClosed)
	on, off, empty, spaced := true, false, "", "a b"
	sealed := f.store.auth.GoogleSecretSealed
	if len(sealed) == 0 || strings.Contains(string(sealed), googleSecret) || strings.Contains(f.logs.String(), googleSecret) {
		t.Fatalf("the secret is not kept secret: %q", sealed)
	}
	update := func(changes AuthSettingsChanges) (AuthConfig, error) {
		changes.RegistrationMode = RegistrationOpen
		return f.service.UpdateAuthSettings(t.Context(), f.adminID, changes)
	}

	// Leaving Google out changes nothing of it.
	config, err := update(AuthSettingsChanges{})
	if err != nil || !config.GoogleConfigured || config.GoogleClientID != "client-id" || !slices.Equal(f.store.auth.GoogleSecretSealed, sealed) {
		t.Errorf("config = %+v, %v", config, err)
	}
	if config.GoogleRedirectURI != "https://lms.example.test/api/v1/auth/oauth/google/callback" {
		t.Errorf("redirect uri = %q", config.GoogleRedirectURI)
	}
	for name, tt := range map[string]struct {
		changes AuthSettingsChanges
		field   string
	}{
		"no client id":       {AuthSettingsChanges{GoogleClientID: &empty}, "google_client_id"},
		"client id of words": {AuthSettingsChanges{GoogleClientID: &spaced}, "google_client_id"},
		"secret taken away":  {AuthSettingsChanges{ClearGoogleClientSecret: true}, "google_client_secret"},
		"set and cleared":    {AuthSettingsChanges{GoogleClientSecret: "x", ClearGoogleClientSecret: true}, "google_client_secret"},
	} {
		_, err = update(tt.changes)
		var invalid *apperr.ValidationError
		if !errors.As(err, &invalid) || invalid.Fields[tt.field] == "" {
			t.Errorf("%s: err = %v, want one about %s", name, err, tt.field)
		}
	}

	// Off, the secret can go; on again, it is missing.
	config, err = update(AuthSettingsChanges{GoogleOAuthEnabled: &off, ClearGoogleClientSecret: true})
	if err != nil || config.GoogleConfigured || f.store.auth.GoogleSecretSealed != nil {
		t.Errorf("config = %+v, %v", config, err)
	}
	if _, err = update(AuthSettingsChanges{GoogleOAuthEnabled: &on}); !errors.Is(err, apperr.ErrValidation) {
		t.Errorf("enabled without a secret: %v", err)
	}
	if _, err = f.service.StartGoogleOAuth(t.Context()); !errors.Is(err, errOAuthDisabled) {
		t.Errorf("start while off: %v", err)
	}

	// Sealed under another JWT_SECRET, it does not work, and visitors are not
	// offered it.
	f.store.auth.GoogleOAuthEnabled, f.store.auth.GoogleSecretSealed = true, slices.Repeat([]byte{1}, 60)
	if config, err = f.service.AuthConfig(t.Context()); err != nil || config.GoogleConfigured {
		t.Errorf("unreadable secret: %+v, %v", config, err)
	}

	if _, err = f.service.UpdateAuthSettings(t.Context(), f.userID, AuthSettingsChanges{RegistrationMode: RegistrationOpen}); !errors.Is(err, apperr.ErrForbidden) {
		t.Errorf("without system:manage: %v", err)
	}
}

func TestGoogleAttemptIsBoundAndSpent(t *testing.T) {
	t.Parallel()
	f, google, states := newGoogleFixture(t, RegistrationOpen)
	start, err := f.service.StartGoogleOAuth(t.Context())
	if err != nil {
		t.Fatalf("StartGoogleOAuth: %v", err)
	}
	attempt := states.attempts[start.State]
	if states.ttl != 10*time.Minute || attempt.Mode != oauthSignIn || attempt.Nonce == "" || attempt.CodeVerifier == "" ||
		attempt.Nonce == attempt.State || attempt.CodeVerifier == attempt.Nonce {
		t.Errorf("attempt = %+v for %s", attempt, states.ttl)
	}
	if strings.Contains(start.URL, attempt.CodeVerifier) || strings.Contains(start.URL, googleSecret) {
		t.Errorf("a secret is in %s", start.URL)
	}

	complete := func(callback OAuthCallback) error {
		_, completeErr := f.service.CompleteGoogleOAuth(t.Context(), callback, ClientInfo{})
		return completeErr
	}
	for name, callback := range map[string]OAuthCallback{
		"no state":        {Code: "code"},
		"no cookie":       {State: start.State, Code: "code"},
		"another browser": {State: start.State, BrowserState: "other", Code: "code"},
		"unknown state":   {State: "guess", BrowserState: "guess", Code: "code"},
	} {
		if err = complete(callback); !errors.Is(err, errOAuthState) {
			t.Errorf("%s: err = %v, want errOAuthState", name, err)
		}
	}
	if err = complete(OAuthCallback{Error: "access_denied", State: start.State, BrowserState: start.State}); !errors.Is(err, errOAuthCancelled) {
		t.Errorf("cancelled: %v", err)
	}
	if len(google.exchanges) != 0 {
		t.Fatalf("%d codes were redeemed", len(google.exchanges))
	}
	good := OAuthCallback{State: start.State, BrowserState: start.State, Code: "code"}
	if err = complete(good); err != nil {
		t.Fatalf("CompleteGoogleOAuth: %v", err)
	}
	if got := google.exchanges[0]; got.Nonce != attempt.Nonce || got.CodeVerifier != attempt.CodeVerifier || got.ClientSecret != googleSecret {
		t.Errorf("exchange = %+v", got)
	}
	if err = complete(good); !errors.Is(err, errOAuthState) {
		t.Errorf("second time: err = %v, want errOAuthState", err)
	}

	// An attempt that was started for something else signs nobody in.
	states.attempts["other"] = OAuthAttempt{State: "other", Nonce: "n", CodeVerifier: "v", Mode: "link"}
	if err = complete(OAuthCallback{State: "other", BrowserState: "other", Code: "code"}); !errors.Is(err, errOAuthState) {
		t.Errorf("other mode: err = %v, want errOAuthState", err)
	}
	states.err = errors.New("connection refused")
	if _, err = f.service.StartGoogleOAuth(t.Context()); !errors.Is(err, errOAuthStore) {
		t.Errorf("start without redis: %v", err)
	}
	if err = complete(good); !errors.Is(err, errOAuthStore) {
		t.Errorf("callback without redis: %v", err)
	}
}

func TestGoogleRegisters(t *testing.T) {
	t.Parallel()
	f, google, _ := newGoogleFixture(t, RegistrationOpen)
	f.publisher.events = nil
	session, err := f.google(t)
	if err != nil {
		t.Fatalf("google: %v", err)
	}
	user := session.User
	if user.Username != "budi.santoso" || user.Email != google.who.Email || user.FullName != "Budi Santoso" ||
		user.AuthMethod != AuthOAuth2 || !user.EmailVerified() || user.ApprovalStatus != ApprovalApproved {
		t.Errorf("user = %+v", user)
	}
	if want := []string{EventUserCreated, EventRoleAssigned}; !slices.Equal(f.publisher.events, want) {
		t.Errorf("events = %v, want %v", f.publisher.events, want)
	}
	// Its password is a real hash that nothing matches.
	if ok, verifyErr := VerifyPassword(t.Context(), "guess-the-password", user.PasswordHash); ok || verifyErr != nil {
		t.Errorf("VerifyPassword = %v, %v", ok, verifyErr)
	}
	if _, err = f.service.Login(t.Context(), user.Email, "guess-the-password", ClientInfo{}); !errors.Is(err, apperr.ErrUnauthorized) || codeOf(err) != "" {
		t.Errorf("password login: %v, want a plain 401", err)
	}

	// The subject decides from now on, not the address.
	google.who.Email = "renamed@example.test"
	again, err := f.google(t)
	if err != nil || again.User.ID != user.ID || f.store.identities["sub-1"].Email != "renamed@example.test" {
		t.Errorf("second sign-in: %s, %v", again.User.ID, err)
	}

	// Another person with the same name in front of the @ gets another username.
	google.who = googleoidc.Identity{Subject: "sub-2", Email: "budi.santoso@other.example.test"}
	other, err := f.google(t)
	if err != nil || other.User.Username != "budi.santoso2" || other.User.FirstName != "budi" || other.User.LastName != "santoso" {
		t.Errorf("namesake = %+v, %v", other.User, err)
	}
}

func TestGoogleFollowsTheRegistrationMode(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name    string
		mode    string
		domains []string
		want    error
		created bool
	}{
		{"closed", RegistrationClosed, nil, errRegistrationClosed, false},
		{"approval", RegistrationApproval, nil, errAccountPendingApproval, true},
		{"allowed domain", RegistrationOpen, []string{"example.test"}, nil, true},
		{"other domain", RegistrationOpen, []string{"example.org"}, errEmailDomainNotAllowed, false},
	} {
		f, _, _ := newGoogleFixture(t, tt.mode)
		f.store.auth.AllowedEmailDomains = tt.domains
		session, err := f.google(t)
		if !errors.Is(err, tt.want) || (session.RefreshToken != "") != (tt.want == nil) {
			t.Errorf("%s: err = %v, want %v", tt.name, err, tt.want)
		}
		if created := len(f.store.identities) == 1 && len(f.store.users) == 2; created != tt.created {
			t.Errorf("%s: created = %v, want %v", tt.name, created, tt.created)
		}
	}
}

func TestGoogleLinksByEmail(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name   string
		change func(*User)
		want   error
		linked bool
	}{
		{"manual", func(*User) {}, nil, true},
		{"pending", func(u *User) { u.ApprovalStatus = ApprovalPending }, errAccountPendingApproval, true},
		{"suspended", func(u *User) { u.Suspended = true }, errAccountSuspended, false},
		{"nologin", func(u *User) { u.AuthMethod = AuthNoLogin }, errLoginDisabled, false},
		{"rejected", func(u *User) { u.ApprovalStatus = ApprovalRejected }, errAccountRejected, false},
		{"rejected and unverified", func(u *User) { u.ApprovalStatus, u.EmailVerifiedAt = ApprovalRejected, nil }, errAccountRejected, false},
	} {
		// Linking needs no open registration.
		f, google, _ := newGoogleFixture(t, RegistrationClosed)
		google.who.Email = "ANI@example.com"
		before := f.store.users[f.userID]
		tt.change(&before)
		f.store.users[f.userID] = before
		session, err := f.google(t)
		if !errors.Is(err, tt.want) || (session.RefreshToken != "") != (tt.want == nil) {
			t.Errorf("%s: err = %v, want %v", tt.name, err, tt.want)
		}
		if linked := f.store.identities["sub-1"].UserID == f.userID; linked != tt.linked {
			t.Errorf("%s: linked = %v, want %v", tt.name, linked, tt.linked)
		}
		if after := f.store.users[f.userID]; after != before {
			t.Errorf("%s: linking changed the account to %+v", tt.name, after)
		}
		// Linked, it is refused for the same reason by its subject.
		if _, err = f.google(t); !errors.Is(err, tt.want) {
			t.Errorf("%s: second time: err = %v, want %v", tt.name, err, tt.want)
		}
	}
}

// Somebody may have registered another person's address, with a password they
// know, and be waiting for that person to turn up.
func TestGoogleTakesUnverifiedAccountsOver(t *testing.T) {
	t.Parallel()
	for _, mode := range []string{RegistrationOpen, RegistrationApproval} {
		f, google, _ := newGoogleFixture(t, mode)
		planted := f.register(t)
		google.who.Email = planted.Email
		f.publisher.events = nil

		_, err := f.google(t)
		if want := map[string]error{RegistrationApproval: errAccountPendingApproval}[mode]; !errors.Is(err, want) {
			t.Fatalf("%s: err = %v, want %v", mode, err, want)
		}
		user := f.store.users[planted.ID]
		if !user.EmailVerified() || user.AuthMethod != AuthOAuth2 || user.ApprovalStatus != planted.ApprovalStatus || len(f.store.verifications) != 0 {
			t.Errorf("%s: user = %+v with %d links", mode, user, len(f.store.verifications))
		}
		if _, err = f.service.Login(t.Context(), planted.Email, validRegistration().Password, ClientInfo{}); codeOf(err) != "" || !errors.Is(err, apperr.ErrUnauthorized) {
			t.Errorf("%s: the planted password: err = %v, want a plain 401", mode, err)
		}
		if want := []string{EventEmailVerified}; !slices.Equal(f.publisher.events, want) {
			t.Errorf("%s: events = %v, want %v", mode, f.publisher.events, want)
		}
	}
}

func TestGoogleIdentityConflicts(t *testing.T) {
	t.Parallel()
	f, google, _ := newGoogleFixture(t, RegistrationOpen)
	google.who.Email = "ani@example.com"
	if _, err := f.google(t); err != nil {
		t.Fatalf("google: %v", err)
	}
	// Another Google account that now has the address does not get the account.
	google.who.Subject = "sub-2"
	if _, err := f.google(t); !errors.Is(err, errOAuthIdentity) {
		t.Errorf("other subject: err = %v, want errOAuthIdentity", err)
	}

	// Once the account is deleted, its Google account may register anew.
	google.who.Subject = "sub-1"
	if err := f.service.DeleteUser(t.Context(), f.adminID, f.userID); err != nil {
		t.Fatalf("DeleteUser: %v", err)
	}
	session, err := f.google(t)
	if err != nil || session.User.ID == f.userID || f.store.identities["sub-1"].UserID != session.User.ID {
		t.Errorf("after deletion: %+v, %v", session.User, err)
	}
}

func TestGoogleRefusals(t *testing.T) {
	t.Parallel()
	f, google, _ := newGoogleFixture(t, RegistrationOpen)
	for name, tt := range map[string]struct{ err, want error }{
		"unverified":  {googleoidc.ErrEmailUnverified, errOAuthUnverified},
		"unavailable": {googleoidc.ErrUnavailable, errOAuthStore},
		"rejected":    {googleoidc.ErrRejected, errOAuthFailed},
		"invalid":     {googleoidc.ErrInvalidToken, errOAuthFailed},
	} {
		google.err = tt.err
		if _, err := f.google(t); !errors.Is(err, tt.want) {
			t.Errorf("%s: err = %v, want %v", name, err, tt.want)
		}
	}
	if len(f.store.users) != 1 || len(f.store.identities) != 0 {
		t.Errorf("%d users, %d identities", len(f.store.users), len(f.store.identities))
	}
}

func TestOAuthResult(t *testing.T) {
	t.Parallel()
	f, _, _ := newGoogleFixture(t, RegistrationOpen)
	h := NewHandler(f.service, true)
	for _, tt := range []struct {
		err  error
		want string
	}{
		{nil, "status=success"},
		{errOAuthCancelled, "status=cancelled"},
		{errAccountPendingApproval, "status=pending_approval"},
		{errOAuthState, "code=invalid_state&status=error"},
		{errOAuthUnverified, "code=email_unverified&status=error"},
		{errAccountSuspended, "code=account_suspended&status=error"},
		{errAccountRejected, "code=account_rejected&status=error"},
		{errLoginDisabled, "code=login_disabled&status=error"},
		{errRegistrationClosed, "code=registration_closed&status=error"},
		{errEmailDomainNotAllowed, "code=email_domain_not_allowed&status=error"},
		{errOAuthDisabled, "code=oauth_disabled&status=error"},
		{errOAuthIdentity, "code=identity_conflict&status=error"},
		{errors.New("no database"), "code=oauth_unavailable&status=error"},
	} {
		if got := h.oauthResult(t.Context(), tt.err); got != "https://lms.example.test/auth/oauth/callback?"+tt.want {
			t.Errorf("%v: %s, want %s", tt.err, got, tt.want)
		}
	}
	if cookie := h.oauthStateCookie("state", 600); cookie != "elgo_oauth_state=state; Path=/api/v1/auth/oauth; Max-Age=600; HttpOnly; Secure; SameSite=Lax" {
		t.Errorf("cookie = %s", cookie)
	}
}

func TestGoogleNames(t *testing.T) {
	t.Parallel()
	long := strings.Repeat("é", 150)
	for _, tt := range []struct {
		who         googleoidc.Identity
		first, last string
	}{
		{googleoidc.Identity{GivenName: " Budi ", FamilyName: "Santoso"}, "Budi", "Santoso"},
		{googleoidc.Identity{GivenName: "Siti Nur", Name: "Siti Nur"}, "Siti", "Nur"},
		{googleoidc.Identity{GivenName: "Suharto", Name: "Suharto"}, "Suharto", "Suharto"},
		{googleoidc.Identity{FamilyName: "Wijaya"}, "Wijaya", "Wijaya"},
		{googleoidc.Identity{Name: "Ana\nMaria  Lopez"}, "Ana", "Maria Lopez"},
		{googleoidc.Identity{Email: "budi_santoso@example.test"}, "budi", "santoso"},
		{googleoidc.Identity{Email: "...@example.test"}, "user", "user"},
		{googleoidc.Identity{GivenName: long, FamilyName: "\x00"}, long[:200], long[:200]},
	} {
		if first, last := googleNames(tt.who); first != tt.first || last != tt.last {
			t.Errorf("%+v = %q, %q, want %q, %q", tt.who, first, last, tt.first, tt.last)
		}
	}
}

func TestUsernameBase(t *testing.T) {
	t.Parallel()
	for email, want := range map[string]string{
		"Budi.Santoso@example.test":               "budi.santoso",
		"budi+lms@example.test":                   "budi",
		"al@example.test":                         "user-al",
		"王@example.test":                          "user",
		"_o'neil_@example.test":                   "oneil",
		strings.Repeat("a", 64) + "@example.test": strings.Repeat("a", 50),
		`"with@sign"@example.test`:                "withsign",
		"élodie.dupont-martin@example.test":       "lodie.dupont-martin",
	} {
		got := usernameBase(email)
		if got != want || !usernamePattern.MatchString(got) {
			t.Errorf("%s = %q, want %q", email, got, want)
		}
	}
}

func TestFreeUsernameFallsBackToRandom(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	taken := map[string]bool{}
	for range numberedUsernames + 2 {
		name, err := freeUsername(t.Context(), f.store, "budi@example.test")
		if err != nil || taken[name] || !usernamePattern.MatchString(name) {
			t.Fatalf("freeUsername = %q, %v", name, err)
		}
		taken[name] = true
		id := uuid.New()
		f.store.users[id] = User{ID: id, Username: name, Email: name + "@example.test"}
	}
	if !taken["budi"] || !taken["budi2"] || !taken["budi20"] {
		t.Errorf("names = %v", taken)
	}
}

// An oauth2 account has no password but one that was set for it.
func TestAdminOAuth2Accounts(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	oauth2, force, password := AuthOAuth2, true, "a-new-password"

	created, err := f.service.CreateUser(t.Context(), f.adminID, NewUser{
		Email: "cici@example.com", Username: "cici", FirstName: "Cici", LastName: "Baru", AuthMethod: AuthOAuth2, ForcePasswordChange: true,
	})
	if err != nil || created.User.ForcePasswordChange || created.GeneratedPassword != "" {
		t.Errorf("created = %+v, %v; nobody can change a password they do not know", created.User, err)
	}

	// Switching takes the password and the sessions away.
	session := f.login(t)
	if _, err = f.service.UpdateUser(t.Context(), f.adminID, f.userID, UserChanges{AuthMethod: &oauth2}); err != nil {
		t.Fatalf("UpdateUser: %v", err)
	}
	if _, err = f.refresh(t, session.RefreshToken); !errors.Is(err, apperr.ErrUnauthorized) {
		t.Errorf("refresh after the switch: %v", err)
	}
	if _, err = f.service.Login(t.Context(), "ani", userPassword, ClientInfo{}); !errors.Is(err, apperr.ErrUnauthorized) {
		t.Errorf("old password: %v", err)
	}
	hash := f.store.users[f.userID].PasswordHash
	var invalid *apperr.ValidationError
	if _, err = f.service.UpdateUser(t.Context(), f.adminID, f.userID, UserChanges{ForcePasswordChange: &force}); !errors.As(err, &invalid) || invalid.Fields["force_password_change"] == "" {
		t.Errorf("force without a password: %v", err)
	}
	if _, err = f.service.UpdateUser(t.Context(), f.adminID, f.userID, UserChanges{AuthMethod: &oauth2}); err != nil || f.store.users[f.userID].PasswordHash != hash {
		t.Errorf("the same method again changed the password: %v", err)
	}
	// One that is set works.
	if _, err = f.service.UpdateUser(t.Context(), f.adminID, f.userID, UserChanges{Password: &password, ForcePasswordChange: &force}); err != nil {
		t.Fatalf("UpdateUser: %v", err)
	}
	if session, err = f.service.Login(t.Context(), "ani", password, ClientInfo{}); err != nil || !session.User.ForcePasswordChange {
		t.Errorf("login with the password set: %v", err)
	}

	// Administrators keep their own way in.
	f.store.users[f.adminID] = User{ID: f.adminID, Username: "root", Email: "root@example.com", AuthMethod: AuthManual, ApprovalStatus: ApprovalApproved}
	if _, err = f.service.UpdateUser(t.Context(), f.adminID, f.adminID, UserChanges{AuthMethod: &oauth2}); codeOf(err) != "cannot_disable_own_login" {
		t.Errorf("own account: err = %v, want cannot_disable_own_login", err)
	}
}
