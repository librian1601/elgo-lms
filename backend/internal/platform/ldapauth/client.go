// Package ldapauth authenticates users against LDAP and Active Directory
// servers using github.com/go-ldap/ldap/v3 behind a testable Dialer interface.
//
// Security invariants:
//   - Empty or whitespace-only passwords are rejected before touching LDAP
//     (prevents anonymous/unauthenticated bind bypass).
//   - User-supplied identifiers are escaped with ldap.EscapeFilter prior to
//     substituting {{username}} into the configured search filter.
//   - Passwords are never included in error messages or logs.
package ldapauth

import (
	"context"
	"crypto/tls"
	"encoding/hex"
	"errors"
	"fmt"
	"net"
	"strings"
	"time"

	ldap "github.com/go-ldap/ldap/v3"
	"github.com/google/uuid"
)

const (
	// EncryptionLDAPS uses implicit TLS (typically port 636).
	EncryptionLDAPS = "ldaps"
	// EncryptionStartTLS upgrades a plain connection to TLS (typically port 389).
	EncryptionStartTLS = "starttls"
	// EncryptionNone uses plaintext LDAP (only for trusted local networks).
	EncryptionNone = "none"

	dialTimeout      = 10 * time.Second
	searchTimeLimit  = 10
	usernameToken    = "{{username}}"
	defaultIDAttr    = "entryUUID"
	defaultUserAttr  = "uid"
	defaultEmailAttr = "mail"
	defaultFirstAttr = "givenName"
	defaultLastAttr  = "sn"
)

var (
	// ErrInvalidCredentials reports empty input, unknown/ambiguous user, or wrong password.
	ErrInvalidCredentials = errors.New("ldapauth: invalid credentials")
	// ErrUnavailable reports network, TLS, service bind, or directory errors.
	ErrUnavailable = errors.New("ldapauth: directory unavailable")
)

// Config holds the directory connection, filter, and attribute mapping.
type Config struct {
	Host          string
	Port          int
	Encryption    string
	BindDN        string
	BindPassword  string
	BaseDN        string
	UserFilter    string
	AttrID        string
	AttrUsername  string
	AttrEmail     string
	AttrFirstName string
	AttrLastName  string
	TLSSkipVerify bool
}

// Identity is the authenticated directory entry mapped to application fields.
type Identity struct {
	Subject   string
	Username  string
	Email     string
	FirstName string
	LastName  string
	FullName  string
}

// Conn is the subset of *ldap.Conn used by Authenticator, allowing in-process
// fakes in unit and integration tests without an external LDAP server.
type Conn interface {
	StartTLS(config *tls.Config) error
	Bind(username, password string) error
	Search(searchRequest *ldap.SearchRequest) (*ldap.SearchResult, error)
	Close() error
}

// Dialer opens an LDAP connection for cfg.
type Dialer interface {
	Dial(ctx context.Context, cfg Config) (Conn, error)
}

// DialerFunc adapts a function into a Dialer.
type DialerFunc func(ctx context.Context, cfg Config) (Conn, error)

// Dial implements Dialer.
func (f DialerFunc) Dial(ctx context.Context, cfg Config) (Conn, error) { return f(ctx, cfg) }

// DefaultDialer dials real LDAP/LDAPS servers via github.com/go-ldap/ldap/v3.
func DefaultDialer(ctx context.Context, cfg Config) (Conn, error) {
	scheme := "ldap"
	if cfg.Encryption == EncryptionLDAPS {
		scheme = "ldaps"
	}
	addr := net.JoinHostPort(cfg.Host, fmt.Sprintf("%d", cfg.Port))
	endpoint := fmt.Sprintf("%s://%s", scheme, addr)

	// DialContext respects ctx cancellation bounded by dialTimeout.
	dialer := &net.Dialer{Timeout: dialTimeout}
	dialOpts := []ldap.DialOpt{ldap.DialWithDialer(dialer)}
	if cfg.Encryption == EncryptionLDAPS {
		dialOpts = append(dialOpts, ldap.DialWithTLSConfig(tlsConfig(cfg)))
	}
	if err := ctx.Err(); err != nil {
		return nil, fmt.Errorf("%w: %w", ErrUnavailable, err)
	}
	conn, err := ldap.DialURL(endpoint, dialOpts...)
	if err != nil {
		return nil, fmt.Errorf("%w: dial %s: %w", ErrUnavailable, scheme, err)
	}
	conn.SetTimeout(dialTimeout)
	if cfg.Encryption == EncryptionStartTLS {
		if startErr := conn.StartTLS(tlsConfig(cfg)); startErr != nil {
			return nil, fmt.Errorf("%w: starttls: %w", ErrUnavailable, errors.Join(startErr, conn.Close()))
		}
	}
	return conn, nil
}

func tlsConfig(cfg Config) *tls.Config {
	return &tls.Config{
		ServerName:         cfg.Host,
		MinVersion:         tls.VersionTLS12,
		InsecureSkipVerify: cfg.TLSSkipVerify, // #nosec G402 -- explicit admin opt-in for self-signed campus CAs
	}
}

// Authenticator authenticates users and tests directory connectivity.
type Authenticator struct {
	dialer Dialer
}

// New creates an Authenticator. Passing nil uses DefaultDialer.
func New(dialer Dialer) *Authenticator {
	if dialer == nil {
		dialer = DialerFunc(DefaultDialer)
	}
	return &Authenticator{dialer: dialer}
}

// BuildFilter safely substitutes {{username}} with the RFC 4515 escaped identifier.
func BuildFilter(template, identifier string) (string, error) {
	if !strings.Contains(template, usernameToken) {
		return "", fmt.Errorf("filter missing %s placeholder", usernameToken)
	}
	escaped := ldap.EscapeFilter(identifier)
	return strings.ReplaceAll(template, usernameToken, escaped), nil
}

// Authenticate searches for identifier in LDAP and verifies password by binding
// as the resolved entry DN.
func (a *Authenticator) Authenticate(ctx context.Context, cfg Config, identifier, password string) (Identity, error) {
	identifier = strings.TrimSpace(identifier)
	// Hard reject empty or whitespace-only passwords BEFORE touching LDAP so
	// unauthenticated/anonymous binds can never succeed.
	if identifier == "" || strings.TrimSpace(password) == "" {
		return Identity{}, fmt.Errorf("ldapauth.Authenticate: %w", ErrInvalidCredentials)
	}
	filter, err := BuildFilter(cfg.UserFilter, identifier)
	if err != nil {
		return Identity{}, fmt.Errorf("ldapauth.Authenticate: %w: %w", ErrUnavailable, err)
	}

	conn, err := a.dialer.Dial(ctx, cfg)
	if err != nil {
		return Identity{}, fmt.Errorf("ldapauth.Authenticate: %w: %w", ErrUnavailable, err)
	}
	defer func() {
		if closeErr := conn.Close(); closeErr != nil {
			_ = closeErr
		}
	}()

	if cfg.BindDN != "" {
		if bindErr := conn.Bind(cfg.BindDN, cfg.BindPassword); bindErr != nil {
			return Identity{}, fmt.Errorf("ldapauth.Authenticate: service bind failed: %w", ErrUnavailable)
		}
	}

	attrs := requestedAttributes(cfg)
	searchReq := ldap.NewSearchRequest(
		cfg.BaseDN,
		ldap.ScopeWholeSubtree,
		ldap.NeverDerefAliases,
		2, // size limit: need exactly 1 match
		searchTimeLimit,
		false,
		filter,
		attrs,
		nil,
	)
	res, err := conn.Search(searchReq)
	if err != nil {
		if ldap.IsErrorWithCode(err, ldap.LDAPResultSizeLimitExceeded) {
			return Identity{}, fmt.Errorf("ldapauth.Authenticate: ambiguous match: %w", ErrInvalidCredentials)
		}
		return Identity{}, fmt.Errorf("ldapauth.Authenticate: search failed: %w: %w", ErrUnavailable, err)
	}
	if res == nil || len(res.Entries) != 1 {
		return Identity{}, fmt.Errorf("ldapauth.Authenticate: %w", ErrInvalidCredentials)
	}
	entry := res.Entries[0]
	if entry.DN == "" {
		return Identity{}, fmt.Errorf("ldapauth.Authenticate: empty entry dn: %w", ErrInvalidCredentials)
	}

	// Verify the user's password by re-binding as the discovered user DN.
	if err = conn.Bind(entry.DN, password); err != nil {
		if isAuthFailure(err) {
			return Identity{}, fmt.Errorf("ldapauth.Authenticate: %w", ErrInvalidCredentials)
		}
		return Identity{}, fmt.Errorf("ldapauth.Authenticate: user bind failed: %w: %w", ErrUnavailable, err)
	}

	return mapEntry(cfg, entry, identifier), nil
}

// TestConnection verifies TCP/TLS dial, optional service bind, and readability
// of BaseDN.
func (a *Authenticator) TestConnection(ctx context.Context, cfg Config) (string, error) {
	conn, err := a.dialer.Dial(ctx, cfg)
	if err != nil {
		return "", fmt.Errorf("ldapauth.TestConnection: %w: %w", ErrUnavailable, err)
	}
	defer func() {
		if closeErr := conn.Close(); closeErr != nil {
			_ = closeErr
		}
	}()

	if cfg.BindDN != "" {
		if bindErr := conn.Bind(cfg.BindDN, cfg.BindPassword); bindErr != nil {
			return "", fmt.Errorf("ldapauth.TestConnection: service bind failed: %w", ErrInvalidCredentials)
		}
	}
	req := ldap.NewSearchRequest(
		cfg.BaseDN,
		ldap.ScopeBaseObject,
		ldap.NeverDerefAliases,
		1,
		searchTimeLimit,
		false,
		"(objectClass=*)",
		[]string{"dn"},
		nil,
	)
	res, err := conn.Search(req)
	if err != nil {
		return "", fmt.Errorf("ldapauth.TestConnection: base dn search failed: %w", ErrUnavailable)
	}
	if res == nil || len(res.Entries) == 0 {
		return "", fmt.Errorf("ldapauth.TestConnection: base dn not found: %w", ErrUnavailable)
	}
	return res.Entries[0].DN, nil
}

func isAuthFailure(err error) bool {
	return ldap.IsErrorWithCode(err, ldap.LDAPResultInvalidCredentials) ||
		ldap.IsErrorWithCode(err, ldap.LDAPResultInappropriateAuthentication) ||
		ldap.IsErrorWithCode(err, ldap.LDAPResultUnwillingToPerform) ||
		errors.Is(err, ErrInvalidCredentials)
}

func requestedAttributes(cfg Config) []string {
	candidates := []string{
		fallbackAttr(cfg.AttrID, defaultIDAttr),
		fallbackAttr(cfg.AttrUsername, defaultUserAttr),
		fallbackAttr(cfg.AttrEmail, defaultEmailAttr),
		fallbackAttr(cfg.AttrFirstName, defaultFirstAttr),
		fallbackAttr(cfg.AttrLastName, defaultLastAttr),
		"cn",
		"displayName",
	}
	seen := map[string]bool{}
	out := make([]string, 0, len(candidates))
	for _, attr := range candidates {
		lower := strings.ToLower(strings.TrimSpace(attr))
		if lower == "" || seen[lower] {
			continue
		}
		seen[lower] = true
		out = append(out, strings.TrimSpace(attr))
	}
	return out
}

func fallbackAttr(value, def string) string {
	if strings.TrimSpace(value) != "" {
		return strings.TrimSpace(value)
	}
	return def
}

func mapEntry(cfg Config, entry *ldap.Entry, identifier string) Identity {
	subject := extractSubject(entry, fallbackAttr(cfg.AttrID, defaultIDAttr))
	username := strings.TrimSpace(entry.GetEqualFoldAttributeValue(fallbackAttr(cfg.AttrUsername, defaultUserAttr)))
	if username == "" {
		username = identifier
	}
	email := strings.TrimSpace(entry.GetEqualFoldAttributeValue(fallbackAttr(cfg.AttrEmail, defaultEmailAttr)))
	firstName := strings.TrimSpace(entry.GetEqualFoldAttributeValue(fallbackAttr(cfg.AttrFirstName, defaultFirstAttr)))
	lastName := strings.TrimSpace(entry.GetEqualFoldAttributeValue(fallbackAttr(cfg.AttrLastName, defaultLastAttr)))
	fullName := strings.TrimSpace(entry.GetEqualFoldAttributeValue("displayName"))
	if fullName == "" {
		fullName = strings.TrimSpace(entry.GetEqualFoldAttributeValue("cn"))
	}
	return Identity{
		Subject:   subject,
		Username:  username,
		Email:     email,
		FirstName: firstName,
		LastName:  lastName,
		FullName:  fullName,
	}
}

// extractSubject reads the stable ID attribute. Active Directory stores
// objectGUID as 16 raw binary bytes; format it deterministically as UUID/hex so
// it is always valid UTF-8 for PostgreSQL. Falls back to the entry DN.
func extractSubject(entry *ldap.Entry, attr string) string {
	raw := entry.GetEqualFoldRawAttributeValue(attr)
	if len(raw) == 0 {
		return entry.DN
	}
	if len(raw) == 16 {
		if id, err := uuid.FromBytes(raw); err == nil {
			return id.String()
		}
	}
	text := strings.TrimSpace(string(raw))
	if text == "" || strings.ContainsRune(text, 0) || !isPrintableASCIIOrUTF8(raw) {
		return hex.EncodeToString(raw)
	}
	return text
}

func isPrintableASCIIOrUTF8(raw []byte) bool {
	for _, b := range raw {
		if b < 0x20 || b == 0x7f {
			return false
		}
	}
	return true
}
