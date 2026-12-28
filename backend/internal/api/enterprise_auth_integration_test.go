package api

// End-to-end integration tests for M7-04b Enterprise Auth Providers:
// Generic OIDC (mock Discovery + Token + JWKS), LDAP / Active Directory
// (in-process fake LDAP directory), CAS 2.0 / 3.0 (mock XML serviceValidate),
// admin secret storage, and local-login / password-reset isolation.

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/tls"
	"encoding/base64"
	"encoding/json"
	"errors"
	"math/big"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	ldap "github.com/go-ldap/ldap/v3"
	"github.com/golang-jwt/jwt/v5"

	"github.com/librian1601/elgo-lms/backend/internal/api/generated"
	"github.com/librian1601/elgo-lms/backend/internal/modules/iam"
	"github.com/librian1601/elgo-lms/backend/internal/platform/casclient"
	"github.com/librian1601/elgo-lms/backend/internal/platform/googleoidc"
	"github.com/librian1601/elgo-lms/backend/internal/platform/ldapauth"
	"github.com/librian1601/elgo-lms/backend/internal/platform/oidcclient"
)

// ---- local mock OIDC IdP ----

type integrationOIDC struct {
	server        *httptest.Server
	key           *rsa.PrivateKey
	rogueKey      *rsa.PrivateKey
	mu            sync.Mutex
	grants        map[string]oidcGrant
	claimsMutator func(jwt.MapClaims)
	signWithRogue bool
}

type oidcGrant struct {
	nonce         string
	codeChallenge string
	sub           string
	email         string
	given         string
	family        string
	username      string
}

func startIntegrationOIDC(t *testing.T) *integrationOIDC {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("rsa key: %v", err)
	}
	rogueKey, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("rogue rsa key: %v", err)
	}
	m := &integrationOIDC{key: key, rogueKey: rogueKey, grants: map[string]oidcGrant{}}
	mux := http.NewServeMux()
	writeJSON := func(w http.ResponseWriter, payload any) {
		if encErr := json.NewEncoder(w).Encode(payload); encErr != nil {
			t.Errorf("encode json: %v", encErr)
		}
	}
	mux.HandleFunc("/.well-known/openid-configuration", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, map[string]any{
			"issuer":                 m.server.URL,
			"authorization_endpoint": m.server.URL + "/authorize",
			"token_endpoint":         m.server.URL + "/token",
			"jwks_uri":               m.server.URL + "/jwks",
		})
	})
	mux.HandleFunc("/jwks", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, map[string]any{
			"keys": []any{map[string]any{
				"kty": "RSA", "use": "sig", "alg": "RS256", "kid": "oidc-k1",
				"n": base64.RawURLEncoding.EncodeToString(m.key.N.Bytes()),
				"e": base64.RawURLEncoding.EncodeToString(big.NewInt(int64(m.key.E)).Bytes()),
			}},
		})
	})
	mux.HandleFunc("/token", func(w http.ResponseWriter, r *http.Request) {
		if parseErr := r.ParseForm(); parseErr != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		code := r.Form.Get("code")
		m.mu.Lock()
		grant, ok := m.grants[code]
		delete(m.grants, code)
		mutator := m.claimsMutator
		useRogue := m.signWithRogue
		m.mu.Unlock()
		if !ok || googleoidc.Challenge(r.Form.Get("code_verifier")) != grant.codeChallenge {
			w.WriteHeader(http.StatusBadRequest)
			writeJSON(w, map[string]string{"error": "invalid_grant"})
			return
		}
		claims := jwt.MapClaims{
			"iss":                m.server.URL,
			"sub":                grant.sub,
			"aud":                r.Form.Get("client_id"),
			"exp":                time.Now().Add(time.Hour).Unix(),
			"iat":                time.Now().Unix(),
			"nonce":              grant.nonce,
			"email":              grant.email,
			"email_verified":     true,
			"preferred_username": grant.username,
			"given_name":         grant.given,
			"family_name":        grant.family,
		}
		if mutator != nil {
			mutator(claims)
		}
		signer := m.key
		if useRogue {
			signer = m.rogueKey
		}
		tok := jwt.NewWithClaims(jwt.SigningMethodRS256, claims)
		tok.Header["kid"] = "oidc-k1"
		signed, signErr := tok.SignedString(signer)
		if signErr != nil {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		writeJSON(w, map[string]any{"id_token": signed, "access_token": "tok"})
	})
	m.server = httptest.NewServer(mux)
	t.Cleanup(m.server.Close)
	return m
}

func (m *integrationOIDC) approve(authURL *url.URL, sub, email, username, given, family string) string {
	q := authURL.Query()
	code := "code-" + uniqueName()
	m.mu.Lock()
	m.grants[code] = oidcGrant{
		nonce: q.Get("nonce"), codeChallenge: q.Get("code_challenge"),
		sub: sub, email: email, username: username, given: given, family: family,
	}
	m.mu.Unlock()
	cb := url.Values{"state": {q.Get("state")}, "code": {code}}
	return q.Get("redirect_uri") + "?" + cb.Encode()
}

// ---- in-process mock LDAP directory ----

type mockLDAPDirectory struct {
	mu              sync.Mutex
	serviceBindDN   string
	serviceBindPass string
	entries         map[string]*ldap.Entry
	passwords       map[string]string
	lastFilter      string
	dialCount       int
}

func (d *mockLDAPDirectory) Dial(_ context.Context, _ ldapauth.Config) (ldapauth.Conn, error) {
	d.mu.Lock()
	d.dialCount++
	d.mu.Unlock()
	return &mockLDAPConn{dir: d}, nil
}

type mockLDAPConn struct{ dir *mockLDAPDirectory }

func (*mockLDAPConn) StartTLS(*tls.Config) error { return nil }
func (*mockLDAPConn) Close() error               { return nil }

func (c *mockLDAPConn) Bind(username, password string) error {
	c.dir.mu.Lock()
	defer c.dir.mu.Unlock()
	if username == c.dir.serviceBindDN {
		if password != c.dir.serviceBindPass {
			return ldap.NewError(ldap.LDAPResultInvalidCredentials, errors.New("bad service bind"))
		}
		return nil
	}
	if want, ok := c.dir.passwords[username]; ok && want == password {
		return nil
	}
	return ldap.NewError(ldap.LDAPResultInvalidCredentials, errors.New("invalid user password"))
}

func (c *mockLDAPConn) Search(req *ldap.SearchRequest) (*ldap.SearchResult, error) {
	c.dir.mu.Lock()
	defer c.dir.mu.Unlock()
	c.dir.lastFilter = req.Filter
	if req.Scope == ldap.ScopeBaseObject {
		if req.BaseDN == "dc=campus,dc=edu" {
			return &ldap.SearchResult{Entries: []*ldap.Entry{{DN: req.BaseDN}}}, nil
		}
		return &ldap.SearchResult{}, nil
	}
	var out []*ldap.Entry
	for _, entry := range c.dir.entries {
		uid := entry.GetAttributeValue("uid")
		mail := entry.GetAttributeValue("mail")
		if strings.Contains(req.Filter, "(uid="+ldap.EscapeFilter(uid)+")") ||
			strings.Contains(req.Filter, "(mail="+ldap.EscapeFilter(mail)+")") {
			out = append(out, entry)
		}
	}
	return &ldap.SearchResult{Entries: out}, nil
}

// ---- mock CAS 2.0/3.0 server ----

type mockCASServer struct {
	server  *httptest.Server
	mu      sync.Mutex
	tickets map[string]string // ticket -> XML body
}

func startMockCAS(t *testing.T) *mockCASServer {
	t.Helper()
	m := &mockCASServer{tickets: map[string]string{}}
	m.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ticket := r.URL.Query().Get("ticket")
		m.mu.Lock()
		xmlBody, ok := m.tickets[ticket]
		delete(m.tickets, ticket)
		m.mu.Unlock()
		if !ok {
			xmlBody = `<cas:serviceResponse xmlns:cas="http://www.yale.edu/tp/cas"><cas:authenticationFailure code="INVALID_TICKET">bad ticket</cas:authenticationFailure></cas:serviceResponse>`
		}
		if _, err := w.Write([]byte(xmlBody)); err != nil {
			t.Errorf("write cas xml: %v", err)
		}
	}))
	t.Cleanup(m.server.Close)
	return m
}

func (m *mockCASServer) issue(xmlBody string) string {
	ticket := "ST-" + uniqueName()
	m.mu.Lock()
	m.tickets[ticket] = xmlBody
	m.mu.Unlock()
	return ticket
}

func setupEnterprise(t *testing.T, domains ...string) (
	*integration, string, *integrationOIDC, *mockLDAPDirectory, *mockCASServer,
) {
	t.Helper()
	it, admin := newRegistration(t, generated.Open, domains...)
	oidcSrv := startIntegrationOIDC(t)
	ldapDir := &mockLDAPDirectory{
		serviceBindDN:   "cn=svc,dc=campus,dc=edu",
		serviceBindPass: "ldap-svc-secret-99",
		entries:         map[string]*ldap.Entry{},
		passwords:       map[string]string{},
	}
	casSrv := startMockCAS(t)
	it.service.SetEnterpriseAuth(iam.EnterpriseAuth{
		OIDC:            oidcclient.New(oidcclient.Options{}),
		LDAP:            ldapauth.New(ldapDir),
		CAS:             casclient.New(nil),
		States:          iam.NewRedisOAuthStates(it.redis),
		OIDCRedirectURI: iam.OIDCRedirectURI(it.server.URL),
		CASCallbackURI:  iam.CASCallbackURI(it.server.URL),
		FrontendOrigin:  frontendOrigin,
	})
	return it, admin, oidcSrv, ldapDir, casSrv
}

// ---- Tests ----

func TestIntegrationEnterpriseAuthSettingsAndSecrets(t *testing.T) {
	it, admin, oidcSrv, ldapDir, casSrv := setupEnterprise(t)
	student := it.login(t, it.createAccount(t, "student").Username).access

	const oidcSecret = "oidc-very-secret-42"
	const ldapSecret = "ldap-svc-secret-99"
	body := generated.UpdateAuthSettingsRequest{
		RegistrationMode:    generated.Open,
		AllowedEmailDomains: []string{},
		OidcEnabled:         refOf(true),
		OidcDisplayName:     refOf("Campus SSO"),
		OidcIssuerUrl:       refOf(oidcSrv.server.URL),
		OidcClientId:        refOf("campus-oidc"),
		OidcClientSecret:    refOf(oidcSecret),
		OidcScopes:          refOf("openid email profile"),
		LdapEnabled:         refOf(true),
		LdapDisplayName:     refOf("Campus Directory"),
		LdapHost:            refOf("ldap.campus.edu"),
		LdapPort:            refOf(636),
		LdapEncryption:      refOf(generated.LdapEncryptionLdaps),
		LdapBindDn:          refOf(ldapDir.serviceBindDN),
		LdapBindPassword:    refOf(ldapSecret),
		LdapBaseDn:          refOf("dc=campus,dc=edu"),
		LdapUserFilter:      refOf("(&(objectClass=person)(|(uid={{username}})(mail={{username}})))"),
		CasEnabled:          refOf(true),
		CasDisplayName:      refOf("Campus CAS"),
		CasBaseUrl:          refOf(casSrv.server.URL),
		CasVersion:          refOf(generated.CasVersion30),
	}

	// Non-admin rejected 403.
	it.expect(t, http.StatusForbidden, call{method: http.MethodPut, path: "/api/v1/admin/auth-settings", token: student, body: body})
	it.expect(t, http.StatusForbidden, call{method: http.MethodPost, path: "/api/v1/admin/auth-settings/oidc/test", token: student})
	it.expect(t, http.StatusForbidden, call{method: http.MethodPost, path: "/api/v1/admin/auth-settings/ldap/test", token: student})

	// Admin saves settings; secrets never appear in JSON response.
	res := it.expect(t, http.StatusOK, call{method: http.MethodPut, path: "/api/v1/admin/auth-settings", token: admin, body: body})
	if strings.Contains(string(res.body), oidcSecret) || strings.Contains(string(res.body), ldapSecret) {
		t.Fatalf("PUT response leaked secret: %s", res.body)
	}
	getRes := it.expect(t, http.StatusOK, call{method: http.MethodGet, path: "/api/v1/admin/auth-settings", token: admin})
	if strings.Contains(string(getRes.body), oidcSecret) || strings.Contains(string(getRes.body), ldapSecret) {
		t.Fatalf("GET response leaked secret: %s", getRes.body)
	}
	gotSettings := decode[generated.AuthSettings](t, getRes)
	if !gotSettings.HasOidcClientSecret || !gotSettings.OidcConfigured ||
		!gotSettings.HasLdapBindPassword || !gotSettings.LdapConfigured || !gotSettings.CasConfigured {
		t.Fatalf("unexpected settings state: %+v", gotSettings)
	}

	// Verify DB holds encrypted bytes, not plaintext.
	var oidcBytes, ldapBytes []byte
	if err := it.pool.QueryRow(t.Context(),
		`SELECT oidc_client_secret_encrypted, ldap_bind_password_encrypted FROM auth_settings WHERE id = 1`,
	).Scan(&oidcBytes, &ldapBytes); err != nil {
		t.Fatalf("scan encrypted secrets: %v", err)
	}
	if len(oidcBytes) == 0 || strings.Contains(string(oidcBytes), oidcSecret) {
		t.Fatal("oidc_client_secret_encrypted missing or plaintext")
	}
	if len(ldapBytes) == 0 || strings.Contains(string(ldapBytes), ldapSecret) {
		t.Fatal("ldap_bind_password_encrypted missing or plaintext")
	}

	// Public auth/config exposes enabled flags & display names only.
	cfg := decode[generated.AuthConfig](t, it.expect(t, http.StatusOK, call{method: http.MethodGet, path: "/api/v1/auth/config"}))
	if !cfg.OidcEnabled || cfg.OidcDisplayName != "Campus SSO" ||
		!cfg.LdapEnabled || cfg.LdapDisplayName != "Campus Directory" ||
		!cfg.CasEnabled || cfg.CasDisplayName != "Campus CAS" {
		t.Fatalf("public AuthConfig = %+v", cfg)
	}

	// Admin OIDC & LDAP connection tests succeed with stored settings.
	oidcTest := decode[generated.AuthProviderTestResponse](t, it.expect(t, http.StatusOK, call{
		method: http.MethodPost, path: "/api/v1/admin/auth-settings/oidc/test", token: admin,
	}))
	if !oidcTest.Success || oidcTest.Issuer == nil || *oidcTest.Issuer != oidcSrv.server.URL {
		t.Fatalf("OIDC test = %+v", oidcTest)
	}
	ldapTest := decode[generated.AuthProviderTestResponse](t, it.expect(t, http.StatusOK, call{
		method: http.MethodPost, path: "/api/v1/admin/auth-settings/ldap/test", token: admin,
	}))
	if !ldapTest.Success {
		t.Fatalf("LDAP test = %+v", ldapTest)
	}

	// Updating without secrets preserves existing secrets.
	updateNoSecret := generated.UpdateAuthSettingsRequest{
		RegistrationMode:    generated.Open,
		AllowedEmailDomains: []string{},
		OidcDisplayName:     refOf("Renamed OIDC"),
	}
	kept := decode[generated.AuthSettings](t, it.expect(t, http.StatusOK, call{
		method: http.MethodPut, path: "/api/v1/admin/auth-settings", token: admin, body: updateNoSecret,
	}))
	if !kept.HasOidcClientSecret || !kept.HasLdapBindPassword || kept.OidcDisplayName != "Renamed OIDC" {
		t.Fatalf("secrets were not preserved: %+v", kept)
	}
}

func TestIntegrationGenericOIDCFlowsAndSecurity(t *testing.T) {
	it, admin, oidcSrv, _, _ := setupEnterprise(t, "campus.edu")
	configureOIDC := func(mode generated.RegistrationMode, domains ...string) {
		if domains == nil {
			domains = []string{}
		}
		it.expect(t, http.StatusOK, call{
			method: http.MethodPut, path: "/api/v1/admin/auth-settings", token: admin,
			body: generated.UpdateAuthSettingsRequest{
				RegistrationMode: mode, AllowedEmailDomains: domains,
				OidcEnabled: refOf(true), OidcIssuerUrl: refOf(oidcSrv.server.URL),
				OidcClientId: refOf("client-oidc"), OidcClientSecret: refOf("sec-oidc"),
			},
		})
	}
	configureOIDC(generated.Open, "campus.edu")

	runOIDC := func(b *browser, sub, email, username string) (string, string) {
		_, authTarget := b.open(t, it.server.URL+"/api/v1/auth/oidc/start")
		cb := oidcSrv.approve(authTarget, sub, email, username, "Rina", "Putri")
		_, final := b.open(t, cb)
		q := final.Query()
		// Zero tokens in URL.
		for k := range q {
			if k != "status" && k != "code" {
				t.Errorf("unexpected query parameter %q in redirect URL", k)
			}
		}
		return q.Get("status"), q.Get("code")
	}

	// 1. Open mode: provisions new user with auth_method=oidc & sets refresh cookie.
	emailOpen := uniqueName() + "@campus.edu"
	b1 := it.browser(t)
	status, code := runOIDC(b1, "oidc-sub-"+uniqueName(), emailOpen, "rina.open")
	if status != "success" || code != "" {
		t.Fatalf("open OIDC = status:%q code:%q", status, code)
	}
	session := b1.session(t)
	it.removeAfterTest(t, session.User.Id)
	if session.User.AuthMethod != generated.Oidc || session.User.Email != emailOpen {
		t.Fatalf("user = %+v", session.User)
	}

	// Local password login & forgot-password isolation for oidc account.
	wantCode(t, it.expect(t, http.StatusUnauthorized, loginCall(session.User.Username, integrationPassword)), "unauthorized")
	sentinel := it.createAccount(t, "student")
	it.expect(t, http.StatusOK, forgotPasswordCall(emailOpen))
	it.expect(t, http.StatusOK, forgotPasswordCall(sentinel.Email))
	eventually(t, "sentinel reset email", func() bool { return len(it.mails.to(sentinel.Email)) == 1 })
	if len(it.mails.to(emailOpen)) != 0 {
		t.Fatalf("expected 0 reset emails for oidc user, got %d", len(it.mails.to(emailOpen)))
	}

	// 2. Disallowed email domain rejected.
	status, code = runOIDC(it.browser(t), "oidc-sub-"+uniqueName(), uniqueName()+"@outside.test", "outsider")
	if status != "error" || code != "email_domain_not_allowed" {
		t.Fatalf("disallowed domain = %q/%q", status, code)
	}

	// 3. Unverified email rejected (prevents account takeover).
	oidcSrv.mu.Lock()
	oidcSrv.claimsMutator = func(c jwt.MapClaims) { c["email_verified"] = false }
	oidcSrv.mu.Unlock()
	status, code = runOIDC(it.browser(t), "oidc-sub-"+uniqueName(), uniqueName()+"@campus.edu", "unverified")
	if status != "error" || code != "email_unverified" {
		t.Fatalf("unverified email = %q/%q, want error/email_unverified", status, code)
	}

	// 4. Forged RSA signature rejected.
	oidcSrv.mu.Lock()
	oidcSrv.claimsMutator = nil
	oidcSrv.signWithRogue = true
	oidcSrv.mu.Unlock()
	status, code = runOIDC(it.browser(t), "oidc-sub-"+uniqueName(), uniqueName()+"@campus.edu", "forged")
	if status != "error" || code != "oidc_failed" {
		t.Fatalf("forged signature = %q/%q, want error/oidc_failed", status, code)
	}
	oidcSrv.mu.Lock()
	oidcSrv.signWithRogue = false
	oidcSrv.mu.Unlock()

	// 5. CSRF state mismatch & single-use replay rejected.
	bStart := it.browser(t)
	_, authTarget := bStart.open(t, it.server.URL+"/api/v1/auth/oidc/start")
	cb := oidcSrv.approve(authTarget, "oidc-sub-"+uniqueName(), uniqueName()+"@campus.edu", "csrfuser", "A", "B")
	_, foreignFinal := it.browser(t).open(t, cb) // different browser lacks elgo_oidc_state cookie
	if foreignFinal.Query().Get("code") != "invalid_state" {
		t.Fatalf("CSRF replay code = %q, want invalid_state", foreignFinal.Query().Get("code"))
	}

	// 6. Approval mode: creates pending user without issuing session.
	configureOIDC(generated.Approval, "campus.edu")
	emailPending := uniqueName() + "@campus.edu"
	bPending := it.browser(t)
	status, _ = runOIDC(bPending, "oidc-sub-"+uniqueName(), emailPending, "pending.oidc")
	if status != "pending_approval" {
		t.Fatalf("approval mode status = %q, want pending_approval", status)
	}
	pendingID := it.userIDOf(t, emailPending)
	it.removeAfterTest(t, pendingID)

	// 7. Closed mode: rejects new user, links existing verified account.
	configureOIDC(generated.Closed)
	status, code = runOIDC(it.browser(t), "oidc-sub-"+uniqueName(), uniqueName()+"@campus.edu", "newclosed")
	if status != "error" || code != "registration_closed" {
		t.Fatalf("closed new user = %q/%q, want error/registration_closed", status, code)
	}
	existing := it.createAccount(t, "student")
	bLink := it.browser(t)
	status, _ = runOIDC(bLink, "oidc-sub-link-"+uniqueName(), existing.Email, existing.Username)
	if status != "success" || bLink.session(t).User.Id != existing.ID {
		t.Fatalf("closed link existing failed: status=%q", status)
	}
}

func TestIntegrationLDAPLoginSecurityAndIsolation(t *testing.T) {
	it, admin, _, ldapDir, _ := setupEnterprise(t)
	configureLDAP := func(mode generated.RegistrationMode) {
		it.expect(t, http.StatusOK, call{
			method: http.MethodPut, path: "/api/v1/admin/auth-settings", token: admin,
			body: generated.UpdateAuthSettingsRequest{
				RegistrationMode: mode, AllowedEmailDomains: []string{},
				LdapEnabled: refOf(true), LdapHost: refOf("ldap.campus.edu"),
				LdapPort: refOf(636), LdapEncryption: refOf(generated.LdapEncryptionLdaps),
				LdapBindDn: refOf(ldapDir.serviceBindDN), LdapBindPassword: refOf(ldapDir.serviceBindPass),
				LdapBaseDn:     refOf("dc=campus,dc=edu"),
				LdapUserFilter: refOf("(&(objectClass=person)(|(uid={{username}})(mail={{username}})))"),
			},
		})
	}
	configureLDAP(generated.Open)

	addEntry := func(uid, email, pass string) {
		dn := "uid=" + uid + ",ou=users,dc=campus,dc=edu"
		ldapDir.mu.Lock()
		ldapDir.entries[uid] = &ldap.Entry{
			DN: dn,
			Attributes: []*ldap.EntryAttribute{
				{Name: "entryUUID", Values: []string{"uuid-" + uid}},
				{Name: "uid", Values: []string{uid}},
				{Name: "mail", Values: []string{email}},
				{Name: "givenName", Values: []string{"Adi"}},
				{Name: "sn", Values: []string{"Nugroho"}},
			},
		}
		ldapDir.passwords[dn] = pass
		ldapDir.mu.Unlock()
	}

	ldapLogin := func(username, password string) call {
		return call{
			method: http.MethodPost, path: "/api/v1/auth/ldap/login",
			body: generated.LdapLoginRequest{Username: username, Password: password},
		}
	}

	uid1 := "ldap_" + uniqueName()
	email1 := uid1 + "@campus.edu"
	addEntry(uid1, email1, "DirPass!2026")

	// 1. Blank password rejected BEFORE touching LDAP.
	beforeDials := ldapDir.dialCount
	it.expect(t, http.StatusUnauthorized, ldapLogin(uid1, "   "))
	if ldapDir.dialCount != beforeDials {
		t.Fatal("LDAP was dialed on blank password")
	}

	// 2. LDAP injection payload escaped cleanly and fails with 401.
	wantCode(t, it.expect(t, http.StatusUnauthorized, ldapLogin("*)(uid=*))(|(uid=*", "DirPass!2026")), "invalid_credentials")
	if strings.Contains(ldapDir.lastFilter, "uid=*)") {
		t.Fatalf("LDAP filter injection not escaped: %s", ldapDir.lastFilter)
	}

	// 3. Wrong password -> 401 invalid_credentials.
	wantCode(t, it.expect(t, http.StatusUnauthorized, ldapLogin(uid1, "WrongPass!")), "invalid_credentials")

	// 4. Open mode login succeeds, creates auth_method=ldap user, sets refresh cookie.
	res := it.expect(t, http.StatusOK, ldapLogin(uid1, "DirPass!2026"))
	assertSessionCookie(t, res)
	sess := decode[generated.SessionResponse](t, res)
	it.removeAfterTest(t, sess.User.Id)
	if sess.User.AuthMethod != generated.Ldap || sess.User.Email != email1 {
		t.Fatalf("ldap session user = %+v", sess.User)
	}

	// Local login & password reset isolation.
	wantCode(t, it.expect(t, http.StatusUnauthorized, loginCall(sess.User.Username, "DirPass!2026")), "unauthorized")
	sentinel := it.createAccount(t, "student")
	it.expect(t, http.StatusOK, forgotPasswordCall(email1))
	it.expect(t, http.StatusOK, forgotPasswordCall(sentinel.Email))
	eventually(t, "sentinel reset email", func() bool { return len(it.mails.to(sentinel.Email)) == 1 })
	if len(it.mails.to(email1)) != 0 {
		t.Fatalf("expected 0 reset emails for ldap user")
	}

	// 5. Suspended account rejected even with valid LDAP credentials.
	it.expect(t, http.StatusOK, call{
		method: http.MethodPatch, path: userPath(sess.User.Id), token: admin,
		body: generated.UpdateUserRequest{Suspended: refOf(true)},
	})
	wantCode(t, it.expect(t, http.StatusUnauthorized, ldapLogin(uid1, "DirPass!2026")), "account_suspended")

	// 6. Approval mode creates pending user without session.
	configureLDAP(generated.Approval)
	uid2 := "ldap_" + uniqueName()
	email2 := uid2 + "@campus.edu"
	addEntry(uid2, email2, "DirPass!2026")
	wantCode(t, it.expect(t, http.StatusForbidden, ldapLogin(uid2, "DirPass!2026")), "account_pending_approval")
	it.removeAfterTest(t, it.userIDOf(t, email2))

	// 7. Closed mode links existing user and refuses unknown directory users.
	configureLDAP(generated.Closed)
	uid3 := "ldap_" + uniqueName()
	addEntry(uid3, uid3+"@campus.edu", "DirPass!2026")
	wantCode(t, it.expect(t, http.StatusForbidden, ldapLogin(uid3, "DirPass!2026")), "registration_closed")

	existing := it.createAccount(t, "student")
	addEntry(existing.Username, existing.Email, "DirPass!2026")
	linked := decode[generated.SessionResponse](t, it.expect(t, http.StatusOK, ldapLogin(existing.Username, "DirPass!2026")))
	if linked.User.Id != existing.ID {
		t.Fatalf("expected existing user %s, got %s", existing.ID, linked.User.Id)
	}
}

func TestIntegrationCAS20And30FlowsAndXXEProtection(t *testing.T) {
	it, admin, _, _, casSrv := setupEnterprise(t)
	configureCAS := func(mode generated.RegistrationMode, version generated.CasVersion, fallback string) {
		it.expect(t, http.StatusOK, call{
			method: http.MethodPut, path: "/api/v1/admin/auth-settings", token: admin,
			body: generated.UpdateAuthSettingsRequest{
				RegistrationMode: mode, AllowedEmailDomains: []string{},
				CasEnabled: refOf(true), CasBaseUrl: refOf(casSrv.server.URL),
				CasVersion: refOf(version), CasEmailDomainFallback: refOf(fallback),
			},
		})
	}

	runCAS := func(b *browser, xmlBody string) (string, string) {
		_, casLogin := b.open(t, it.server.URL+"/api/v1/auth/cas/start")
		serviceURL := casLogin.Query().Get("service")
		ticket := casSrv.issue(xmlBody)
		sep := "&"
		if !strings.Contains(serviceURL, "?") {
			sep = "?"
		}
		_, final := b.open(t, serviceURL+sep+"ticket="+ticket)
		q := final.Query()
		for k := range q {
			if k != "status" && k != "code" {
				t.Errorf("unexpected query param %q in CAS redirect", k)
			}
		}
		return q.Get("status"), q.Get("code")
	}

	// 1. CAS 3.0 with attributes in open mode.
	configureCAS(generated.Open, generated.CasVersion30, "")
	casUser1 := "cas_" + uniqueName()
	casEmail1 := casUser1 + "@campus.edu"
	b30 := it.browser(t)
	status, code := runCAS(b30, `<cas:serviceResponse xmlns:cas="http://www.yale.edu/tp/cas">
  <cas:authenticationSuccess>
    <cas:user>`+casUser1+`</cas:user>
    <cas:attributes>
      <cas:mail>`+casEmail1+`</cas:mail>
      <cas:givenName>Dian</cas:givenName>
      <cas:sn>Kusuma</cas:sn>
    </cas:attributes>
  </cas:authenticationSuccess>
</cas:serviceResponse>`)
	if status != "success" || code != "" {
		t.Fatalf("CAS 3.0 = %q/%q", status, code)
	}
	sess := b30.session(t)
	it.removeAfterTest(t, sess.User.Id)
	if sess.User.AuthMethod != generated.Cas || sess.User.Email != casEmail1 {
		t.Fatalf("CAS 3.0 user = %+v", sess.User)
	}

	// Local login & forgot-password isolation for cas user.
	wantCode(t, it.expect(t, http.StatusUnauthorized, loginCall(sess.User.Username, integrationPassword)), "unauthorized")
	sentinel := it.createAccount(t, "student")
	it.expect(t, http.StatusOK, forgotPasswordCall(casEmail1))
	it.expect(t, http.StatusOK, forgotPasswordCall(sentinel.Email))
	eventually(t, "sentinel reset email", func() bool { return len(it.mails.to(sentinel.Email)) == 1 })
	if len(it.mails.to(casEmail1)) != 0 {
		t.Fatalf("expected 0 reset emails for cas user")
	}

	// 2. CAS 2.0 using cas_email_domain_fallback.
	configureCAS(generated.Open, generated.CasVersion20, "students.campus.edu")
	casUser2 := "cas2_" + uniqueName()
	b20 := it.browser(t)
	status, _ = runCAS(b20, `<cas:serviceResponse xmlns:cas="http://www.yale.edu/tp/cas">
  <cas:authenticationSuccess><cas:user>`+casUser2+`</cas:user></cas:authenticationSuccess>
</cas:serviceResponse>`)
	if status != "success" {
		t.Fatalf("CAS 2.0 status = %q", status)
	}
	sess20 := b20.session(t)
	it.removeAfterTest(t, sess20.User.Id)
	if sess20.User.Email != casUser2+"@students.campus.edu" {
		t.Fatalf("CAS 2.0 email = %q", sess20.User.Email)
	}

	// 3. Invalid ticket -> invalid_ticket.
	status, code = runCAS(it.browser(t), `<cas:serviceResponse xmlns:cas="http://www.yale.edu/tp/cas">
  <cas:authenticationFailure code="INVALID_TICKET">expired</cas:authenticationFailure>
</cas:serviceResponse>`)
	if status != "error" || code != "invalid_ticket" {
		t.Fatalf("invalid ticket = %q/%q", status, code)
	}

	// 4. XXE XML payload -> hard rejected as invalid_ticket.
	status, code = runCAS(it.browser(t), `<?xml version="1.0"?>
<!DOCTYPE foo [<!ENTITY xxe SYSTEM "file:///etc/passwd">]>
<cas:serviceResponse xmlns:cas="http://www.yale.edu/tp/cas">
  <cas:authenticationSuccess><cas:user>&xxe;</cas:user></cas:authenticationSuccess>
</cas:serviceResponse>`)
	if status != "error" || code != "invalid_ticket" {
		t.Fatalf("XXE payload = %q/%q, want error/invalid_ticket", status, code)
	}

	// 5. Approval & closed modes.
	configureCAS(generated.Approval, generated.CasVersion20, "campus.edu")
	casUserPending := "casp_" + uniqueName()
	status, _ = runCAS(it.browser(t), `<cas:serviceResponse xmlns:cas="http://www.yale.edu/tp/cas">
  <cas:authenticationSuccess><cas:user>`+casUserPending+`</cas:user></cas:authenticationSuccess>
</cas:serviceResponse>`)
	if status != "pending_approval" {
		t.Fatalf("CAS approval status = %q", status)
	}
	it.removeAfterTest(t, it.userIDOf(t, casUserPending+"@campus.edu"))

	configureCAS(generated.Closed, generated.CasVersion20, "campus.edu")
	status, code = runCAS(it.browser(t), `<cas:serviceResponse xmlns:cas="http://www.yale.edu/tp/cas">
  <cas:authenticationSuccess><cas:user>brandnew_`+uniqueName()+`</cas:user></cas:authenticationSuccess>
</cas:serviceResponse>`)
	if status != "error" || code != "registration_closed" {
		t.Fatalf("CAS closed = %q/%q", status, code)
	}
}

func TestIntegrationEnterpriseAuthConcurrentSignIn(t *testing.T) {
	it, admin, oidcSrv, ldapDir, casSrv := setupEnterprise(t, "campus.edu")
	it.expect(t, http.StatusOK, call{
		method: http.MethodPut, path: "/api/v1/admin/auth-settings", token: admin,
		body: generated.UpdateAuthSettingsRequest{
			RegistrationMode:       generated.Open,
			AllowedEmailDomains:    []string{"campus.edu"},
			OidcEnabled:            refOf(true),
			OidcIssuerUrl:          refOf(oidcSrv.server.URL),
			OidcClientId:           refOf("client-oidc"),
			OidcClientSecret:       refOf("sec-oidc"),
			LdapEnabled:            refOf(true),
			LdapHost:               refOf("ldap.campus.edu"),
			LdapPort:               refOf(636),
			LdapEncryption:         refOf(generated.LdapEncryptionLdaps),
			LdapBindDn:             refOf(ldapDir.serviceBindDN),
			LdapBindPassword:       refOf(ldapDir.serviceBindPass),
			LdapBaseDn:             refOf("dc=campus,dc=edu"),
			LdapUserFilter:         refOf("(&(objectClass=person)(|(uid={{username}})(mail={{username}})))"),
			CasEnabled:             refOf(true),
			CasBaseUrl:             refOf(casSrv.server.URL),
			CasVersion:             refOf(generated.CasVersion30),
			CasEmailDomainFallback: refOf("campus.edu"),
		},
	})

	countIdentities := func(provider, subject string) int {
		t.Helper()
		var n int
		err := it.pool.QueryRow(t.Context(),
			`SELECT COUNT(*) FROM user_oauth_identities WHERE provider = $1 AND provider_subject = $2`,
			provider, subject,
		).Scan(&n)
		if err != nil {
			t.Fatalf("countIdentities(%s, %s): %v", provider, subject, err)
		}
		return n
	}

	const concurrency = 6

	t.Run("OIDC", func(t *testing.T) {
		sub := "oidc-race-" + uniqueName()
		email := uniqueName() + "@campus.edu"
		callbacks := make([]string, concurrency)
		browsers := make([]*browser, concurrency)
		for i := range concurrency {
			browsers[i] = it.browser(t)
			_, authTarget := browsers[i].open(t, it.server.URL+"/api/v1/auth/oidc/start")
			callbacks[i] = oidcSrv.approve(authTarget, sub, email, "oidc."+uniqueName(), "Rina", "Race")
		}
		locations := make([]string, concurrency)
		var wg sync.WaitGroup
		for i, cb := range callbacks {
			wg.Go(func() {
				res, err := browsers[i].do(t.Context(), http.MethodGet, cb)
				if err != nil {
					t.Errorf("oidc callback %d: %v", i, err)
					return
				}
				locations[i] = res.header.Get("Location")
			})
		}
		wg.Wait()
		uid := it.userIDOf(t, email)
		it.removeAfterTest(t, uid)
		for i, loc := range locations {
			if loc != frontendOrigin+"/auth/oauth/callback?status=success" {
				t.Errorf("oidc[%d] outcome = %s", i, loc)
			}
		}
		if got := countIdentities("oidc", sub); got != 1 {
			t.Errorf("oidc identities = %d, want 1", got)
		}
		// Genuine conflict: different OIDC subject for the same email is rejected.
		bConflict := it.browser(t)
		_, authTarget := bConflict.open(t, it.server.URL+"/api/v1/auth/oidc/start")
		cb := oidcSrv.approve(authTarget, "oidc-other-"+uniqueName(), email, "other", "Other", "Sub")
		_, final := bConflict.open(t, cb)
		if final.Query().Get("code") != "identity_conflict" {
			t.Errorf("oidc conflict code = %q, want identity_conflict", final.Query().Get("code"))
		}
	})

	t.Run("LDAP", func(t *testing.T) {
		uid := "ldap_race_" + uniqueName()
		email := uid + "@campus.edu"
		dn := "uid=" + uid + ",ou=users,dc=campus,dc=edu"
		ldapDir.mu.Lock()
		ldapDir.entries[uid] = &ldap.Entry{
			DN: dn,
			Attributes: []*ldap.EntryAttribute{
				{Name: "entryUUID", Values: []string{"uuid-" + uid}, ByteValues: [][]byte{[]byte("uuid-" + uid)}},
				{Name: "uid", Values: []string{uid}},
				{Name: "mail", Values: []string{email}},
				{Name: "givenName", Values: []string{"Adi"}},
				{Name: "sn", Values: []string{"Race"}},
			},
		}
		ldapDir.passwords[dn] = "DirPass!2026"
		ldapDir.mu.Unlock()

		results := make([]reply, concurrency)
		var wg sync.WaitGroup
		for i := range concurrency {
			wg.Go(func() {
				res, err := it.send(t.Context(), call{
					method: http.MethodPost,
					path:   "/api/v1/auth/ldap/login",
					body:   generated.LdapLoginRequest{Username: uid, Password: "DirPass!2026"},
				})
				if err != nil {
					t.Errorf("ldap[%d]: %v", i, err)
					return
				}
				results[i] = res
			})
		}
		wg.Wait()
		userID := it.userIDOf(t, email)
		it.removeAfterTest(t, userID)
		for i, res := range results {
			if res.status != http.StatusOK {
				t.Errorf("ldap[%d] status = %d body = %s", i, res.status, res.body)
				continue
			}
			sess := decode[generated.SessionResponse](t, res)
			if sess.User.Id != userID {
				t.Errorf("ldap[%d] user = %s, want %s", i, sess.User.Id, userID)
			}
		}
		if got := countIdentities("ldap", "uuid-"+uid); got != 1 {
			t.Errorf("ldap identities = %d, want 1", got)
		}
		// Genuine conflict: different LDAP entryUUID with the same email is rejected.
		uidOther := "ldap_other_" + uniqueName()
		dnOther := "uid=" + uidOther + ",ou=users,dc=campus,dc=edu"
		ldapDir.mu.Lock()
		ldapDir.entries[uidOther] = &ldap.Entry{
			DN: dnOther,
			Attributes: []*ldap.EntryAttribute{
				{Name: "entryUUID", Values: []string{"uuid-" + uidOther}, ByteValues: [][]byte{[]byte("uuid-" + uidOther)}},
				{Name: "uid", Values: []string{uidOther}},
				{Name: "mail", Values: []string{email}},
				{Name: "givenName", Values: []string{"Other"}},
				{Name: "sn", Values: []string{"Sub"}},
			},
		}
		ldapDir.passwords[dnOther] = "DirPass!2026"
		ldapDir.mu.Unlock()
		wantCode(t, it.expect(t, http.StatusForbidden, call{
			method: http.MethodPost,
			path:   "/api/v1/auth/ldap/login",
			body:   generated.LdapLoginRequest{Username: uidOther, Password: "DirPass!2026"},
		}), "identity_conflict")
	})

	t.Run("CAS", func(t *testing.T) {
		casUser := "cas_race_" + uniqueName()
		casEmail := casUser + "@campus.edu"
		xmlBody := `<cas:serviceResponse xmlns:cas="http://www.yale.edu/tp/cas">
  <cas:authenticationSuccess>
    <cas:user>` + casUser + `</cas:user>
    <cas:attributes>
      <cas:mail>` + casEmail + `</cas:mail>
      <cas:givenName>Dian</cas:givenName>
      <cas:sn>Race</cas:sn>
    </cas:attributes>
  </cas:authenticationSuccess>
</cas:serviceResponse>`
		callbacks := make([]string, concurrency)
		browsers := make([]*browser, concurrency)
		for i := range concurrency {
			browsers[i] = it.browser(t)
			_, casLogin := browsers[i].open(t, it.server.URL+"/api/v1/auth/cas/start")
			serviceURL := casLogin.Query().Get("service")
			ticket := casSrv.issue(xmlBody)
			sep := "&"
			if !strings.Contains(serviceURL, "?") {
				sep = "?"
			}
			callbacks[i] = serviceURL + sep + "ticket=" + ticket
		}
		locations := make([]string, concurrency)
		var wg sync.WaitGroup
		for i, cb := range callbacks {
			wg.Go(func() {
				res, err := browsers[i].do(t.Context(), http.MethodGet, cb)
				if err != nil {
					t.Errorf("cas callback %d: %v", i, err)
					return
				}
				locations[i] = res.header.Get("Location")
			})
		}
		wg.Wait()
		userID := it.userIDOf(t, casEmail)
		it.removeAfterTest(t, userID)
		for i, loc := range locations {
			if loc != frontendOrigin+"/auth/oauth/callback?status=success" {
				t.Errorf("cas[%d] outcome = %s", i, loc)
			}
		}
		if got := countIdentities("cas", casUser); got != 1 {
			t.Errorf("cas identities = %d, want 1", got)
		}
		// Genuine conflict: different CAS user with the same email is rejected.
		bConflict := it.browser(t)
		_, casLogin := bConflict.open(t, it.server.URL+"/api/v1/auth/cas/start")
		serviceURL := casLogin.Query().Get("service")
		ticket := casSrv.issue(`<cas:serviceResponse xmlns:cas="http://www.yale.edu/tp/cas">
  <cas:authenticationSuccess>
    <cas:user>cas_other_` + uniqueName() + `</cas:user>
    <cas:attributes><cas:mail>` + casEmail + `</cas:mail></cas:attributes>
  </cas:authenticationSuccess>
</cas:serviceResponse>`)
		_, final := bConflict.open(t, serviceURL+"&ticket="+ticket)
		if final.Query().Get("code") != "identity_conflict" {
			t.Errorf("cas conflict code = %q, want identity_conflict", final.Query().Get("code"))
		}
	})
}
