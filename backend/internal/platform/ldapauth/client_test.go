package ldapauth_test

import (
	"context"
	"crypto/tls"
	"errors"
	"strings"
	"testing"

	ldap "github.com/go-ldap/ldap/v3"

	"github.com/librian1601/elgo-lms/backend/internal/platform/ldapauth"
)

type fakeConn struct {
	serviceBindDN   string
	serviceBindPass string
	entries         map[string]*ldap.Entry
	userPasswords   map[string]string
	lastFilter      string
	dialed          *bool
}

func (f *fakeConn) StartTLS(*tls.Config) error { return nil }
func (f *fakeConn) Close() error               { return nil }

func (f *fakeConn) Bind(username, password string) error {
	if username == f.serviceBindDN {
		if password != f.serviceBindPass {
			return ldap.NewError(ldap.LDAPResultInvalidCredentials, errors.New("bad service bind"))
		}
		return nil
	}
	if want, ok := f.userPasswords[username]; ok && want == password {
		return nil
	}
	return ldap.NewError(ldap.LDAPResultInvalidCredentials, errors.New("bad user password"))
}

func (f *fakeConn) Search(req *ldap.SearchRequest) (*ldap.SearchResult, error) {
	f.lastFilter = req.Filter
	if req.Scope == ldap.ScopeBaseObject {
		if req.BaseDN == "dc=campus,dc=edu" {
			return &ldap.SearchResult{Entries: []*ldap.Entry{{DN: req.BaseDN}}}, nil
		}
		return &ldap.SearchResult{}, nil
	}
	// Exact-match mock lookup against escaped uid value.
	var matches []*ldap.Entry
	for _, entry := range f.entries {
		uid := entry.GetAttributeValue("uid")
		mail := entry.GetAttributeValue("mail")
		if strings.Contains(req.Filter, "(uid="+ldap.EscapeFilter(uid)+")") ||
			strings.Contains(req.Filter, "(mail="+ldap.EscapeFilter(mail)+")") {
			matches = append(matches, entry)
		}
	}
	return &ldap.SearchResult{Entries: matches}, nil
}

func testConfig() ldapauth.Config {
	return ldapauth.Config{
		Host: "ldap.campus.edu", Port: 636, Encryption: ldapauth.EncryptionLDAPS,
		BindDN: "cn=svc,dc=campus,dc=edu", BindPassword: "svc-secret",
		BaseDN:     "dc=campus,dc=edu",
		UserFilter: "(&(objectClass=person)(|(uid={{username}})(mail={{username}})))",
	}
}

func TestLDAPAuthenticateSecurityAndMapping(t *testing.T) {
	t.Parallel()
	dialed := false
	guid := []byte{0x01, 0x02, 0x03, 0x04, 0x05, 0x06, 0x07, 0x08, 0x09, 0x0a, 0x0b, 0x0c, 0x0d, 0x0e, 0x0f, 0x10}
	conn := &fakeConn{
		serviceBindDN:   "cn=svc,dc=campus,dc=edu",
		serviceBindPass: "svc-secret",
		dialed:          &dialed,
		entries: map[string]*ldap.Entry{
			"budi": {
				DN: "uid=budi,ou=users,dc=campus,dc=edu",
				Attributes: []*ldap.EntryAttribute{
					{Name: "entryUUID", ByteValues: [][]byte{guid}},
					{Name: "uid", Values: []string{"budi"}},
					{Name: "mail", Values: []string{"budi@campus.edu"}},
					{Name: "givenName", Values: []string{"Budi"}},
					{Name: "sn", Values: []string{"Santoso"}},
				},
			},
		},
		userPasswords: map[string]string{
			"uid=budi,ou=users,dc=campus,dc=edu": "CorrectPass!2026",
		},
	}
	auth := ldapauth.New(ldapauth.DialerFunc(func(context.Context, ldapauth.Config) (ldapauth.Conn, error) {
		dialed = true
		return conn, nil
	}))

	// 1. Empty or whitespace password must fail BEFORE dialing LDAP.
	for _, blank := range []string{"", "   ", "\t\n"} {
		if _, err := auth.Authenticate(t.Context(), testConfig(), "budi", blank); !errors.Is(err, ldapauth.ErrInvalidCredentials) {
			t.Errorf("blank password %q: err = %v, want ErrInvalidCredentials", blank, err)
		}
	}
	if dialed {
		t.Fatal("LDAP was dialed for empty password")
	}

	// 2. Injection attempt must be RFC 4515 escaped and fail cleanly.
	injection := "*)(uid=*))(|(uid=*"
	if _, err := auth.Authenticate(t.Context(), testConfig(), injection, "CorrectPass!2026"); !errors.Is(err, ldapauth.ErrInvalidCredentials) {
		t.Fatalf("injection err = %v, want ErrInvalidCredentials", err)
	}
	if strings.Contains(conn.lastFilter, "uid=*)") {
		t.Fatalf("unescaped filter injection detected: %s", conn.lastFilter)
	}
	if !strings.Contains(conn.lastFilter, `\2a\29\28uid=\2a`) {
		t.Fatalf("expected escaped filter characters, got %s", conn.lastFilter)
	}

	// 3. Wrong password must fail with ErrInvalidCredentials.
	if _, err := auth.Authenticate(t.Context(), testConfig(), "budi", "WrongPass!"); !errors.Is(err, ldapauth.ErrInvalidCredentials) {
		t.Fatalf("wrong password err = %v, want ErrInvalidCredentials", err)
	}

	// 4. Valid login maps binary 16-byte GUID to UUID string and all attributes.
	id, err := auth.Authenticate(t.Context(), testConfig(), "budi", "CorrectPass!2026")
	if err != nil {
		t.Fatalf("valid login failed: %v", err)
	}
	if id.Subject != "01020304-0506-0708-090a-0b0c0d0e0f10" || id.Username != "budi" ||
		id.Email != "budi@campus.edu" || id.FirstName != "Budi" || id.LastName != "Santoso" {
		t.Fatalf("identity = %+v", id)
	}

	// 5. TestConnection succeeds for valid BaseDN and fails for bad service password.
	dn, err := auth.TestConnection(t.Context(), testConfig())
	if err != nil || dn != "dc=campus,dc=edu" {
		t.Fatalf("TestConnection = %q, %v", dn, err)
	}
	badCfg := testConfig()
	badCfg.BindPassword = "wrong"
	if _, err = auth.TestConnection(t.Context(), badCfg); !errors.Is(err, ldapauth.ErrInvalidCredentials) {
		t.Fatalf("bad service password err = %v, want ErrInvalidCredentials", err)
	}
}
