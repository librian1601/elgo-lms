package iam

import (
	"errors"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
	"github.com/librian1601/elgo-lms/backend/internal/platform/rbac"
)

func TestLogin(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name, login, password string
		mutate                func(*User)
		ok                    bool
		// code is that of an apperr.DeniedError, if the refusal has one.
		code string
	}{
		{name: "username", login: "ani", password: userPassword, ok: true},
		{name: "email ignores case and spaces", login: "  ANI@Example.com ", password: userPassword, ok: true},
		{name: "wrong password", login: "ani", password: "nope-nope"},
		{name: "unknown user", login: "budi", password: userPassword},
		{name: "suspended user", login: "ani", password: userPassword,
			mutate: func(u *User) { u.Suspended = true }, code: "account_suspended"},
		{name: "nologin user", login: "ani", password: userPassword,
			mutate: func(u *User) { u.AuthMethod = AuthNoLogin }, code: "login_disabled"},
		// The reason is only told to someone who knows the password.
		{name: "suspended user, wrong password", login: "ani", password: "nope-nope",
			mutate: func(u *User) { u.Suspended = true }},
		{name: "empty login", password: userPassword},
		{name: "empty password", login: "ani"},
		{name: "nul byte", login: "ani\x00", password: userPassword},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			f := newFixture(t)
			if tt.mutate != nil {
				user := f.store.users[f.userID]
				tt.mutate(&user)
				f.store.users[f.userID] = user
			}
			session, err := f.service.Login(t.Context(), tt.login, tt.password, ClientInfo{IPAddress: "127.0.0.1"})
			if !tt.ok {
				if !errors.Is(err, apperr.ErrUnauthorized) || len(f.store.tokens) != 0 {
					t.Errorf("err = %v, tokens = %d", err, len(f.store.tokens))
				}
				if got := deniedCode(err); got != tt.code {
					t.Errorf("code = %q, want %q", got, tt.code)
				}
				return
			}
			if err != nil {
				t.Fatalf("Login: %v", err)
			}
			if got, err := f.service.Authenticate(t.Context(), session.AccessToken); err != nil || got != f.userID {
				t.Errorf("access token = %v, %v", got, err)
			}
			for _, token := range f.store.tokens {
				if token.TokenHash == session.RefreshToken || token.TokenHash != hashRefreshToken(session.RefreshToken) {
					t.Error("only the hash of the refresh token may be stored")
				}
			}
		})
	}
}

func TestRefreshRotation(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	first := f.login(t)

	second, err := f.refresh(t, first.RefreshToken)
	if err != nil {
		t.Fatalf("first refresh: %v", err)
	}
	third, err := f.refresh(t, second.RefreshToken)
	if err != nil {
		t.Fatalf("second refresh: %v", err)
	}
	if third.RefreshToken == second.RefreshToken || second.RefreshToken == first.RefreshToken {
		t.Fatal("refresh token was not rotated")
	}

	families := map[uuid.UUID]bool{}
	active := 0
	for _, token := range f.store.tokens {
		families[token.FamilyID] = true
		if token.RevokedAt == nil {
			active++
		}
	}
	if len(families) != 1 || active != 1 {
		t.Errorf("families = %d, active tokens = %d", len(families), active)
	}
}

func TestRefreshReuseRevokesFamily(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	stolen := f.login(t)
	otherDevice := f.login(t)
	current, err := f.refresh(t, stolen.RefreshToken)
	if err != nil {
		t.Fatalf("refresh: %v", err)
	}

	if _, err := f.refresh(t, stolen.RefreshToken); !errors.Is(err, apperr.ErrUnauthorized) {
		t.Fatalf("reuse: %v", err)
	}
	if _, err := f.refresh(t, current.RefreshToken); !errors.Is(err, apperr.ErrUnauthorized) {
		t.Errorf("the family survived the reuse: %v", err)
	}
	if _, err := f.refresh(t, otherDevice.RefreshToken); err != nil {
		t.Errorf("another family was revoked: %v", err)
	}
}

func TestConcurrentRefreshHasOneWinner(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	session := f.login(t)

	var wg sync.WaitGroup
	results := make([]error, 8)
	for i := range results {
		wg.Go(func() {
			_, results[i] = f.service.Refresh(t.Context(), session.RefreshToken, ClientInfo{})
		})
	}
	wg.Wait()

	winners := 0
	for _, err := range results {
		if err == nil {
			winners++
		} else if !errors.Is(err, apperr.ErrUnauthorized) {
			t.Errorf("unexpected error: %v", err)
		}
	}
	if winners != 1 {
		t.Errorf("winners = %d", winners)
	}
}

func TestRefreshRejections(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		sabotage func(*testing.T, *fixture, *Session)
	}{
		{"missing", func(_ *testing.T, _ *fixture, s *Session) { s.RefreshToken = "" }},
		{"unknown", func(_ *testing.T, _ *fixture, s *Session) { s.RefreshToken = "forged" }},
		{"expired", func(_ *testing.T, f *fixture, _ *Session) {
			f.service.now = func() time.Time { return time.Now().Add(2 * time.Hour) }
		}},
		{"logged out", func(t *testing.T, f *fixture, s *Session) {
			if err := f.service.Logout(t.Context(), s.RefreshToken); err != nil {
				t.Fatalf("Logout: %v", err)
			}
		}},
		{"suspended", func(t *testing.T, f *fixture, _ *Session) {
			suspended := true
			if _, err := f.service.UpdateUser(t.Context(), f.adminID, f.userID, UserChanges{Suspended: &suspended}); err != nil {
				t.Fatalf("UpdateUser: %v", err)
			}
		}},
		{"set to nologin", func(t *testing.T, f *fixture, _ *Session) {
			method := AuthNoLogin
			if _, err := f.service.UpdateUser(t.Context(), f.adminID, f.userID, UserChanges{AuthMethod: &method}); err != nil {
				t.Fatalf("UpdateUser: %v", err)
			}
		}},
		{"password changed", func(t *testing.T, f *fixture, _ *Session) {
			password := "a-new-password"
			if _, err := f.service.UpdateUser(t.Context(), f.adminID, f.userID, UserChanges{Password: &password}); err != nil {
				t.Fatalf("UpdateUser: %v", err)
			}
		}},
		{"deleted", func(t *testing.T, f *fixture, _ *Session) {
			if err := f.service.DeleteUser(t.Context(), f.adminID, f.userID); err != nil {
				t.Fatalf("DeleteUser: %v", err)
			}
		}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			f := newFixture(t)
			session := f.login(t)
			tt.sabotage(t, f, &session)
			// Cases that leave the session itself alone keep the access token.
			wantEnded := !slices.Contains([]string{"missing", "unknown"}, tt.name)
			_, authErr := f.service.Authenticate(t.Context(), session.AccessToken)
			if ended := errors.Is(authErr, apperr.ErrUnauthorized); ended != wantEnded {
				t.Errorf("Authenticate: %v, want ended = %v", authErr, wantEnded)
			}
			if _, err := f.refresh(t, session.RefreshToken); !errors.Is(err, apperr.ErrUnauthorized) {
				t.Errorf("err = %v", err)
			}
		})
	}
}

func TestAuthenticateFollowsTheSession(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	first := f.login(t)
	otherDevice := f.login(t)
	ok := func(session Session) bool {
		t.Helper()
		_, err := f.service.Authenticate(t.Context(), session.AccessToken)
		if err != nil && !errors.Is(err, apperr.ErrUnauthorized) {
			t.Fatalf("Authenticate: %v", err)
		}
		return err == nil
	}

	second, err := f.refresh(t, first.RefreshToken)
	if err != nil {
		t.Fatalf("refresh: %v", err)
	}
	if !ok(first) || !ok(second) {
		t.Error("rotation must not end the access tokens of the session")
	}
	if _, err := f.refresh(t, first.RefreshToken); err == nil {
		t.Fatal("reuse was accepted")
	}
	if ok(first) || ok(second) || !ok(otherDevice) {
		t.Error("reuse must end exactly the sessions of that family")
	}
}

func TestPermissions(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	ctx, actor, target := t.Context(), f.userID, f.adminID

	_, listErr := f.service.ListUsers(ctx, actor, UserQuery{Limit: 20})
	_, getErr := f.service.GetUser(ctx, actor, target)
	_, createErr := f.service.CreateUser(ctx, actor, NewUser{})
	_, updateErr := f.service.UpdateUser(ctx, actor, target, UserChanges{})
	_, rolesErr := f.service.ListRoles(ctx, actor)
	_, assignErr := f.service.AssignRole(ctx, actor, actor, RoleSystemAdmin, rbac.ContextSystem, nil)

	for name, err := range map[string]error{
		"list": listErr, "get": getErr, "create": createErr, "update": updateErr,
		"delete": f.service.DeleteUser(ctx, actor, target), "roles": rolesErr, "assign": assignErr,
		"revoke unknown": f.service.RevokeRole(ctx, actor, actor, uuid.New()),
	} {
		if !errors.Is(err, apperr.ErrForbidden) {
			t.Errorf("%s: %v, want forbidden", name, err)
		}
	}

	// Creating with a role needs role:assign on top of user:manage.
	f.authorizer.granted[actor] = []string{CapUserManage}
	_, err := f.service.CreateUser(ctx, actor, NewUser{
		Email: "x@example.com", Username: "xavier", FirstName: "X", LastName: "Avier", Password: "password-1",
		RoleSlug: RoleSystemAdmin,
	})
	if !errors.Is(err, apperr.ErrForbidden) || len(f.store.users) != 1 {
		t.Errorf("create with role: %v, users = %d", err, len(f.store.users))
	}
}

func TestCreateUser(t *testing.T) {
	t.Parallel()

	valid := NewUser{
		Email: "budi@example.com", Username: " Budi ", FirstName: "Budi", LastName: "Santoso",
		Password: "password-1", RoleSlug: "student",
	}
	tests := []struct {
		name   string
		mutate func(*NewUser)
		want   error
		events []string
	}{
		{"with role", func(*NewUser) {}, nil, []string{EventUserCreated, EventRoleAssigned}},
		{"without role", func(u *NewUser) { u.RoleSlug = "" }, nil, []string{EventUserCreated}},
		{"bad email", func(u *NewUser) { u.Email = "Budi <budi@example.com>" }, apperr.ErrValidation, nil},
		{"username like an email", func(u *NewUser) { u.Username = "a@b.com" }, apperr.ErrValidation, nil},
		{"blank first name", func(u *NewUser) { u.FirstName = "  " }, apperr.ErrValidation, nil},
		{"blank last name", func(u *NewUser) { u.LastName = "" }, apperr.ErrValidation, nil},
		{"multi-line name", func(u *NewUser) { u.LastName = "San\ntoso" }, apperr.ErrValidation, nil},
		{"unconfigured auth method", func(u *NewUser) { u.AuthMethod = "shibboleth" }, apperr.ErrValidation, nil},
		{"nologin without password", func(u *NewUser) { u.AuthMethod, u.Password = AuthNoLogin, "" },
			nil, []string{EventUserCreated, EventRoleAssigned}},
		{"bad email visibility", func(u *NewUser) { u.EmailVisibility = "friends" }, apperr.ErrValidation, nil},
		{"unknown country", func(u *NewUser) { u.Profile.Country = ptr("XX") }, apperr.ErrValidation, nil},
		{"unknown time zone", func(u *NewUser) { u.Profile.Timezone = ptr("Mars/Olympus") }, apperr.ErrValidation, nil},
		{"host time zone", func(u *NewUser) { u.Profile.Timezone = ptr("Local") }, apperr.ErrValidation, nil},
		{"unsupported language", func(u *NewUser) { u.Profile.PreferredLanguage = ptr("fr") }, apperr.ErrValidation, nil},
		{"short password", func(u *NewUser) { u.Password = "short" }, apperr.ErrValidation, nil},
		{"duplicate email", func(u *NewUser) { u.Email = "ANI@example.com" }, apperr.ErrConflict, nil},
		{"unknown role rolls back", func(u *NewUser) { u.RoleSlug = "wizard" }, apperr.ErrValidation, nil},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			f := newFixture(t)
			input := valid
			tt.mutate(&input)
			profile, err := f.service.CreateUser(t.Context(), f.adminID, input)
			if !errors.Is(err, tt.want) {
				t.Fatalf("err = %v, want %v", err, tt.want)
			}
			if !slices.Equal(f.publisher.events, tt.events) {
				t.Errorf("events = %v, want %v", f.publisher.events, tt.events)
			}
			wantUsers := 1
			if tt.want == nil {
				wantUsers = 2
				if profile.User.Username != "budi" || profile.User.ID.Version() != 7 ||
					profile.User.FullName != "Budi Santoso" || profile.User.Suspended {
					t.Errorf("user = %+v", profile.User)
				}
			}
			if len(f.store.users) != wantUsers {
				t.Errorf("users = %d, want %d", len(f.store.users), wantUsers)
			}
		})
	}
}

func TestRoleChangesPublishAfterCommitAndInvalidate(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	ctx := t.Context()

	f.store.commitErr = errors.New("commit failed")
	if _, err := f.service.AssignRole(ctx, f.adminID, f.userID, "teacher", rbac.ContextSystem, nil); err == nil {
		t.Fatal("expected the commit failure")
	}
	if len(f.publisher.events) != 0 || len(f.authorizer.invalidated) != 0 {
		t.Fatalf("published before commit: %v", f.publisher.events)
	}
	f.store.commitErr = nil

	assignment, err := f.service.AssignRole(ctx, f.adminID, f.userID, "teacher", rbac.ContextSystem, nil)
	if err != nil {
		t.Fatalf("AssignRole: %v", err)
	}
	if err := f.service.RevokeRole(ctx, f.adminID, f.adminID, assignment.ID); !errors.Is(err, apperr.ErrNotFound) {
		t.Errorf("revoke through another user: %v", err)
	}
	if err := f.service.RevokeRole(ctx, f.adminID, f.userID, assignment.ID); err != nil {
		t.Fatalf("RevokeRole: %v", err)
	}

	if want := []string{EventRoleAssigned, EventRoleRevoked}; !slices.Equal(f.publisher.events, want) {
		t.Errorf("events = %v", f.publisher.events)
	}
	if want := []uuid.UUID{f.userID, f.userID}; !slices.Equal(f.authorizer.invalidated, want) {
		t.Errorf("invalidated = %v", f.authorizer.invalidated)
	}
}

func TestCannotRemoveYourself(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	suspended, nologin := true, AuthNoLogin
	_, err := f.service.UpdateUser(t.Context(), f.adminID, f.adminID, UserChanges{Suspended: &suspended})
	if !errors.Is(err, apperr.ErrConflict) {
		t.Errorf("suspend: %v", err)
	}
	_, err = f.service.UpdateUser(t.Context(), f.adminID, f.adminID, UserChanges{AuthMethod: &nologin})
	if !errors.Is(err, apperr.ErrConflict) {
		t.Errorf("nologin: %v", err)
	}
	if err := f.service.DeleteUser(t.Context(), f.adminID, f.adminID); !errors.Is(err, apperr.ErrConflict) {
		t.Errorf("delete: %v", err)
	}
}

func TestEnsureAdminIsIdempotent(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	input := NewUser{
		Email: "admin@elgo.local", Username: "admin", FirstName: "Admin", LastNameOptional: true,
		Password: "elgo-dev-admin",
	}

	first, err := f.service.EnsureAdmin(t.Context(), input)
	if err != nil || !first.Created || !first.RoleGranted {
		t.Fatalf("first = %+v, %v", first, err)
	}
	input.Password = "another-password"
	second, err := f.service.EnsureAdmin(t.Context(), input)
	if err != nil || second.Created || second.RoleGranted || second.UserID != first.UserID {
		t.Fatalf("second = %+v, %v", second, err)
	}
	if _, err := f.service.Login(t.Context(), "admin", "elgo-dev-admin", ClientInfo{}); err != nil {
		t.Errorf("the password changed: %v", err)
	}

	input.Email = "ani" // a username must not select an account to promote
	if _, err := f.service.EnsureAdmin(t.Context(), input); !errors.Is(err, apperr.ErrValidation) {
		t.Errorf("username as email: %v", err)
	}
	if roles, err := f.store.ListRoleAssignments(t.Context(), f.userID); err != nil || len(roles) != 0 {
		t.Errorf("ani was promoted: %v, %v", roles, err)
	}
}

func ptr[T any](v T) *T { return &v }

// deniedCode is the code of an apperr.DeniedError in err, or empty.
func deniedCode(err error) string {
	var denied *apperr.DeniedError
	if errors.As(err, &denied) {
		return denied.Code
	}
	return ""
}
