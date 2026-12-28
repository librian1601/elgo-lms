package iam

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
	"github.com/librian1601/elgo-lms/backend/internal/platform/casclient"
	"github.com/librian1601/elgo-lms/backend/internal/platform/ldapauth"
	"github.com/librian1601/elgo-lms/backend/internal/platform/oidcclient"
	"github.com/librian1601/elgo-lms/backend/internal/platform/secretbox"
)

type fakeOIDCClient struct {
	authURL string
	id      oidcclient.Identity
	err     error
	testRes oidcclient.DiscoveryTestResult
	testErr error
}

func (f *fakeOIDCClient) AuthURL(_ context.Context, _ oidcclient.AuthRequest) (string, error) {
	if f.err != nil {
		return "", f.err
	}
	return f.authURL, nil
}

func (f *fakeOIDCClient) Identify(_ context.Context, _ oidcclient.Exchange) (oidcclient.Identity, error) {
	return f.id, f.err
}

func (f *fakeOIDCClient) TestDiscovery(_ context.Context, _ string) (oidcclient.DiscoveryTestResult, error) {
	return f.testRes, f.testErr
}

type fakeLDAPAuth struct {
	id         ldapauth.Identity
	err        error
	testDN     string
	testErr    error
	lastCfg    ldapauth.Config
	calledAuth bool
}

func (f *fakeLDAPAuth) Authenticate(_ context.Context, cfg ldapauth.Config, _, _ string) (ldapauth.Identity, error) {
	f.calledAuth = true
	f.lastCfg = cfg
	return f.id, f.err
}

func (f *fakeLDAPAuth) TestConnection(_ context.Context, cfg ldapauth.Config) (string, error) {
	f.lastCfg = cfg
	return f.testDN, f.testErr
}

type fakeCASClient struct {
	id  casclient.Identity
	err error
}

func (f *fakeCASClient) ValidateTicket(_ context.Context, _ casclient.Config, _, _ string) (casclient.Identity, error) {
	return f.id, f.err
}

func newEnterpriseFixture(t *testing.T) (*fixture, *fakeLDAPAuth) {
	t.Helper()
	f := newFixture(t)
	f.authorizer.granted[f.adminID] = append(f.authorizer.granted[f.adminID], CapSystemManage)
	box, err := secretbox.New("test-enterprise-secret-key-at-least-32-chars")
	if err != nil {
		t.Fatalf("secretbox: %v", err)
	}
	f.service.SetMail(Mail{Box: box, FrontendOrigin: "https://lms.example.test"})
	oidcFake := &fakeOIDCClient{authURL: "https://idp.example.test/authorize"}
	ldapFake := &fakeLDAPAuth{}
	casFake := &fakeCASClient{}
	states := &fakeStates{attempts: map[string]OAuthAttempt{}}
	f.service.SetEnterpriseAuth(EnterpriseAuth{
		OIDC:            oidcFake,
		LDAP:            ldapFake,
		CAS:             casFake,
		States:          states,
		OIDCRedirectURI: OIDCRedirectURI("https://lms.example.test"),
		CASCallbackURI:  CASCallbackURI("https://lms.example.test"),
		FrontendOrigin:  "https://lms.example.test",
	})
	return f, ldapFake
}

func TestEnterpriseSettingsSecretsAndValidation(t *testing.T) {
	t.Parallel()
	f, _ := newEnterpriseFixture(t)

	const oidcSecret = "super-secret-oidc-value"
	const ldapPass = "super-secret-ldap-bind-pw"
	trueVal := true
	issuer := "https://idp.campus.edu/realms/main/"
	clientID := "elgo-app"
	host := "ldap.campus.edu"
	port := 636
	enc := ldapauth.EncryptionLDAPS
	bindDN := "cn=svc,dc=campus,dc=edu"
	baseDN := "dc=campus,dc=edu"
	filter := "(&(objectClass=person)(uid={{username}}))"
	casURL := "https://sso.campus.edu/cas/"
	casVer := casclient.Version30

	saved, err := f.service.UpdateAuthSettings(t.Context(), f.adminID, AuthSettingsChanges{
		RegistrationMode:    RegistrationOpen,
		AllowedEmailDomains: []string{"campus.edu"},
		OIDCEnabled:         &trueVal,
		OIDCIssuerURL:       &issuer,
		OIDCClientID:        &clientID,
		OIDCClientSecret:    oidcSecret,
		LDAPEnabled:         &trueVal,
		LDAPHost:            &host,
		LDAPPort:            &port,
		LDAPEncryption:      &enc,
		LDAPBindDN:          &bindDN,
		LDAPBindPassword:    ldapPass,
		LDAPBaseDN:          &baseDN,
		LDAPUserFilter:      &filter,
		CASEnabled:          &trueVal,
		CASBaseURL:          &casURL,
		CASVersion:          &casVer,
	})
	if err != nil {
		t.Fatalf("UpdateAuthSettings: %v", err)
	}
	if !saved.OIDCConfigured || !saved.LDAPConfigured || !saved.CASConfigured {
		t.Fatalf("expected all three configured: oidc=%v ldap=%v cas=%v",
			saved.OIDCConfigured, saved.LDAPConfigured, saved.CASConfigured)
	}
	if saved.OIDCIssuerURL != "https://idp.campus.edu/realms/main" || saved.CASBaseURL != "https://sso.campus.edu/cas" {
		t.Errorf("trailing slashes should be trimmed: oidc=%q cas=%q", saved.OIDCIssuerURL, saved.CASBaseURL)
	}
	if strings.Contains(string(f.store.auth.OIDCSecretSealed), oidcSecret) ||
		strings.Contains(string(f.store.auth.LDAPBindPasswordSealed), ldapPass) {
		t.Fatal("secrets must be encrypted at rest, never plaintext")
	}
	if strings.Contains(f.logs.String(), oidcSecret) || strings.Contains(f.logs.String(), ldapPass) {
		t.Fatal("secrets leaked into logs")
	}

	// Updating without resending secrets preserves both sealed values.
	oidcSealedBefore := string(f.store.auth.OIDCSecretSealed)
	ldapSealedBefore := string(f.store.auth.LDAPBindPasswordSealed)
	if _, err = f.service.UpdateAuthSettings(t.Context(), f.adminID, AuthSettingsChanges{
		RegistrationMode:    RegistrationApproval,
		AllowedEmailDomains: []string{"campus.edu"},
	}); err != nil {
		t.Fatalf("second UpdateAuthSettings: %v", err)
	}
	if string(f.store.auth.OIDCSecretSealed) != oidcSealedBefore || string(f.store.auth.LDAPBindPasswordSealed) != ldapSealedBefore {
		t.Fatal("omitted secrets were overwritten")
	}

	// Reject bad filter (missing {{username}}), bad URL, missing openid scope.
	badFilter := "(uid=fixed)"
	badURL := "javascript:alert(1)"
	badScope := "email profile"
	if _, err = f.service.UpdateAuthSettings(t.Context(), f.adminID, AuthSettingsChanges{
		RegistrationMode: RegistrationClosed,
		OIDCIssuerURL:    &badURL,
		OIDCScopes:       &badScope,
		LDAPUserFilter:   &badFilter,
		CASBaseURL:       &badURL,
	}); err == nil {
		t.Fatal("expected validation error for bad URL, scope, and filter")
	} else {
		var valErr *apperr.ValidationError
		if !errors.As(err, &valErr) {
			t.Fatalf("expected ValidationError, got %v", err)
		}
		for _, field := range []string{"oidc_issuer_url", "oidc_scopes", "ldap_user_filter", "cas_base_url"} {
			if valErr.Fields[field] == "" {
				t.Errorf("expected field error on %s, got %+v", field, valErr.Fields)
			}
		}
	}
}

func TestEnterpriseLocalLoginAndPasswordResetIsolation(t *testing.T) {
	t.Parallel()
	f, _ := newEnterpriseFixture(t)

	for _, method := range []string{AuthOIDC, AuthLDAP, AuthCAS} {
		created, err := f.service.CreateUser(t.Context(), f.adminID, NewUser{
			Email:      method + "@campus.edu",
			Username:   method + "user",
			FirstName:  "User",
			LastName:   strings.ToUpper(method),
			AuthMethod: method,
		})
		if err != nil {
			t.Fatalf("CreateUser(%s): %v", method, err)
		}
		if created.User.ForcePasswordChange {
			t.Errorf("%s: force_password_change must be false when no password set", method)
		}
		// Even if an admin forced a password hash onto the user row, local Login
		// must still refuse oidc/ldap/cas accounts.
		knownHash, hashErr := f.service.hash(t.Context(), "KnownPass!2026")
		if hashErr != nil {
			t.Fatalf("hash: %v", hashErr)
		}
		u := f.store.users[created.User.ID]
		u.PasswordHash = knownHash
		f.store.users[created.User.ID] = u

		if _, loginErr := f.service.Login(t.Context(), u.Username, "KnownPass!2026", ClientInfo{}); !errors.Is(loginErr, apperr.ErrUnauthorized) {
			t.Errorf("local Login(%s) = %v, want ErrUnauthorized", method, loginErr)
		}
		if canResetPassword(u) {
			t.Errorf("canResetPassword(%s) = true, want false", method)
		}
	}
}

func TestEnterpriseLDAPRejectsEmptyPasswordBeforeCallingAuthenticator(t *testing.T) {
	t.Parallel()
	f, ldapFake := newEnterpriseFixture(t)
	_, err := f.service.LoginWithLDAP(t.Context(), "budi", "   ", ClientInfo{})
	if !errors.Is(err, errLDAPInvalid) {
		t.Fatalf("err = %v, want errLDAPInvalid", err)
	}
	if ldapFake.calledAuth {
		t.Fatal("LDAP authenticator must not be called for blank password")
	}
}

func TestExternalLinkConcurrentSameSubjectAndConflict(t *testing.T) {
	t.Parallel()
	providers := []struct {
		provider   string
		authMethod string
	}{
		{ProviderGoogle, AuthOAuth2},
		{ProviderOIDC, AuthOIDC},
		{ProviderLDAP, AuthLDAP},
		{ProviderCAS, AuthCAS},
	}

	for _, p := range providers {
		t.Run(p.provider, func(t *testing.T) {
			t.Parallel()
			f, _ := newEnterpriseFixture(t)

			// Simulate the exact race window:
			// Goroutine A created/linked (provider, sub-same) to user U and issued a
			// session (marking U verified), while Goroutine B still holds the stale
			// pre-link User snapshot and enters linkExternal(U).
			user := f.store.users[f.userID]
			staleUnverified := user
			staleUnverified.EmailVerifiedAt = nil

			siblingTokID := uuid.New()
			f.store.tokens[siblingTokID] = RefreshToken{
				ID: siblingTokID, UserID: user.ID, FamilyID: uuid.New(), TokenHash: "sibling-token-hash",
			}
			f.store.identities[fakeIdentityKey(p.provider, "sub-same")] = OAuthIdentity{
				ID: uuid.New(), UserID: user.ID, Provider: p.provider, Subject: "sub-same", Email: "old@example.com",
			}

			ext := ExternalIdentity{
				Provider: p.provider, AuthMethod: p.authMethod,
				Subject: "sub-same", Email: user.Email,
			}
			res, err := f.service.linkExternal(t.Context(), staleUnverified, ext, ClientInfo{})
			if err != nil {
				t.Fatalf("same-subject concurrent linkExternal failed: %v", err)
			}
			if res.user.ID != user.ID || res.session.RefreshToken == "" {
				t.Fatalf("expected active session for %s, got %+v", user.ID, res)
			}
			if res.linked || res.verified {
				t.Errorf("concurrent replay must not re-flag linked/verified: linked=%v verified=%v", res.linked, res.verified)
			}
			if f.store.tokens[siblingTokID].RevokedAt != nil {
				t.Fatal("sibling session token was revoked by concurrent linkExternal")
			}
			if gotEmail := f.store.identities[fakeIdentityKey(p.provider, "sub-same")].Email; gotEmail != user.Email {
				t.Errorf("provider email = %q, want %q", gotEmail, user.Email)
			}

			// Pending approval user with same-subject race still gets pending refusal,
			// never identity_conflict and never a session.
			pending := user
			pending.ApprovalStatus = ApprovalPending
			f.store.users[user.ID] = pending
			if _, err = f.service.linkExternal(t.Context(), pending, ext, ClientInfo{}); !errors.Is(err, errAccountPendingApproval) {
				t.Fatalf("pending same-subject race err = %v, want errAccountPendingApproval", err)
			}
			f.store.users[user.ID] = user

			// Genuine conflict: a DIFFERENT subject on the same provider MUST still
			// return errOAuthIdentity (identity_conflict).
			otherSub := ext
			otherSub.Subject = "sub-different"
			if _, err = f.service.linkExternal(t.Context(), user, otherSub, ClientInfo{}); !errors.Is(err, errOAuthIdentity) {
				t.Fatalf("different subject err = %v, want errOAuthIdentity", err)
			}

			// If (provider, subject) was concurrently linked to a DIFFERENT live user,
			// linkExternal must signal ErrConflict so completeExternalSignIn retries
			// and routes to the owning account via signInLinkedExternal.
			otherUserID := uuid.New()
			f.store.users[otherUserID] = User{
				ID: otherUserID, Email: "other@example.com", Username: "otheruser",
				FirstName: "Other", LastName: "User", FullName: "Other User",
				AuthMethod: p.authMethod, ApprovalStatus: ApprovalApproved, EmailVerifiedAt: user.EmailVerifiedAt,
			}
			f.store.identities[fakeIdentityKey(p.provider, "sub-owned-by-other")] = OAuthIdentity{
				ID: uuid.New(), UserID: otherUserID, Provider: p.provider, Subject: "sub-owned-by-other", Email: "other@example.com",
			}
			movedSub := ext
			movedSub.Subject = "sub-owned-by-other"
			if _, err = f.service.linkExternal(t.Context(), user, movedSub, ClientInfo{}); !errors.Is(err, apperr.ErrConflict) {
				t.Fatalf("subject owned by another account err = %v, want apperr.ErrConflict", err)
			}

			// Linking a DIFFERENT provider on the same user remains allowed.
			otherProvider := ProviderOIDC
			otherMethod := AuthOIDC
			if p.provider == ProviderOIDC {
				otherProvider = ProviderGoogle
				otherMethod = AuthOAuth2
			}
			crossRes, err := f.service.linkExternal(t.Context(), user, ExternalIdentity{
				Provider: otherProvider, AuthMethod: otherMethod,
				Subject: "sub-cross", Email: user.Email,
			}, ClientInfo{})
			if err != nil || !crossRes.linked || crossRes.user.ID != user.ID {
				t.Fatalf("cross-provider link = (%+v, %v), want linked session", crossRes, err)
			}
		})
	}
}
