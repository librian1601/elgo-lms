package iam

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/librian1601/elgo-lms/backend/internal/platform/casclient"
	"github.com/librian1601/elgo-lms/backend/internal/platform/ldapauth"
)

// Secretbox purpose labels bind each sealed secret strictly to its column.
const (
	googleSecretPurpose     = "auth_settings.google_client_secret" // #nosec G101 -- a label, not a secret
	oidcSecretPurpose       = "auth_settings.oidc_client_secret"   // #nosec G101 -- a label, not a secret
	ldapBindPasswordPurpose = "auth_settings.ldap_bind_password"   // #nosec G101 -- a label, not a secret

	defaultOIDCDisplayName = "Single Sign-On (OIDC)"
	defaultOIDCScopes      = "openid email profile"

	defaultLDAPDisplayName = "LDAP / Active Directory"
	defaultLDAPPort        = 636
	defaultLDAPEncryption  = ldapauth.EncryptionLDAPS
	defaultLDAPUserFilter  = "(&(objectClass=person)(|(uid={{username}})(mail={{username}})(sAMAccountName={{username}})))"
	defaultLDAPAttrID      = "entryUUID"
	defaultLDAPAttrUser    = "uid"
	defaultLDAPAttrEmail   = "mail"
	defaultLDAPAttrFirst   = "givenName"
	defaultLDAPAttrLast    = "sn"

	defaultCASDisplayName = "CAS SSO"
	defaultCASVersion     = casclient.Version30
	defaultCASAttrEmail   = "mail"
	defaultCASAttrFirst   = "givenName"
	defaultCASAttrLast    = "sn"

	maxDisplayNameLen = 100
	maxProviderURLLen = 500
	maxDNLen          = 500
	maxAttrLen        = 64
	maxPortNumber     = 65535
)

var (
	defaultLDAPAttrUsername  = defaultLDAPAttrUser
	defaultLDAPAttrFirstName = defaultLDAPAttrFirst
	defaultLDAPAttrLastName  = defaultLDAPAttrLast
	defaultCASAttrFirstName  = defaultCASAttrFirst
	defaultCASAttrLastName   = defaultCASAttrLast
	ldapAttrNamePattern      = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9;_-]{0,63}$`)
)

// GetAuthSettings returns who may register and how enterprise sign-in providers
// are configured. Requires system:manage.
func (s *Service) GetAuthSettings(ctx context.Context, actorID uuid.UUID) (AuthConfig, error) {
	if err := s.require(ctx, actorID, CapSystemManage); err != nil {
		return AuthConfig{}, fmt.Errorf("iam.GetAuthSettings: %w", err)
	}
	return s.AuthConfig(ctx)
}

// UpdateAuthSettings changes registration rules and Google/OIDC/LDAP/CAS
// provider settings. Stored secrets are preserved unless explicitly replaced or
// cleared. Requires system:manage.
func (s *Service) UpdateAuthSettings(ctx context.Context, actorID uuid.UUID, changes AuthSettingsChanges) (AuthConfig, error) {
	if err := s.require(ctx, actorID, CapSystemManage); err != nil {
		return AuthConfig{}, fmt.Errorf("iam.UpdateAuthSettings: %w", err)
	}
	changes, f := changes.normalize()
	if err := f.err(); err != nil {
		return AuthConfig{}, fmt.Errorf("iam.UpdateAuthSettings: %w", err)
	}

	sealSecret := func(plaintext, purpose string) ([]byte, error) {
		if plaintext == "" {
			return nil, nil
		}
		if s.mail.Box == nil {
			return nil, errors.New("no encryption key configured for provider secrets")
		}
		return s.mail.Box.Seal([]byte(plaintext), purpose)
	}

	googleSealed, err := sealSecret(changes.GoogleClientSecret, googleSecretPurpose)
	if err != nil {
		return AuthConfig{}, fmt.Errorf("iam.UpdateAuthSettings: %w", err)
	}
	oidcSealed, err := sealSecret(changes.OIDCClientSecret, oidcSecretPurpose)
	if err != nil {
		return AuthConfig{}, fmt.Errorf("iam.UpdateAuthSettings: %w", err)
	}
	ldapSealed, err := sealSecret(changes.LDAPBindPassword, ldapBindPasswordPurpose)
	if err != nil {
		return AuthConfig{}, fmt.Errorf("iam.UpdateAuthSettings: %w", err)
	}

	var before, saved AuthSettings
	err = s.store.InTx(ctx, func(q Querier) error {
		next, txErr := q.LockAuthSettings(ctx)
		if txErr != nil {
			return txErr
		}
		before = next
		applyAuthSettingsChanges(&next, changes, googleSealed, oidcSealed, ldapSealed)
		if txErr = next.validateProviders(); txErr != nil {
			return txErr
		}
		saved, txErr = q.UpdateAuthSettings(ctx, next)
		return txErr
	})
	if err != nil {
		return AuthConfig{}, fmt.Errorf("iam.UpdateAuthSettings: %w", err)
	}
	s.logger.InfoContext(ctx, "registration and sign-in settings changed",
		slog.String("actor_id", actorID.String()),
		slog.String("registration_mode", saved.RegistrationMode),
		slog.Bool("google_oauth_enabled", saved.GoogleOAuthEnabled),
		slog.Bool("oidc_enabled", saved.OIDCEnabled),
		slog.Bool("ldap_enabled", saved.LDAPEnabled),
		slog.Bool("cas_enabled", saved.CASEnabled))
	s.publish(ctx, AuthSettingsUpdated{
		RegistrationMode: saved.RegistrationMode, Changes: changedAuthAreas(before, saved),
		ActorID: actorID, OccurredAt: s.now().UTC(),
	})
	return s.authConfigOf(ctx, saved)
}

// changedAuthAreas names the fields that differ, area by area. A secret that
// was entered again counts as changed: its sealed form is different every time.
func changedAuthAreas(before, after AuthSettings) []AuthAreaChange {
	areas := []AuthAreaChange{
		{Area: AreaRegistration, Enabled: after.RegistrationMode != RegistrationClosed, ChangedFields: changedFields([]fieldChange{
			{"registration_mode", before.RegistrationMode != after.RegistrationMode},
			{"allowed_email_domains", !slices.Equal(before.AllowedEmailDomains, after.AllowedEmailDomains)},
		})},
		{Area: AreaGoogle, Enabled: after.GoogleOAuthEnabled, ChangedFields: changedFields([]fieldChange{
			{"enabled", before.GoogleOAuthEnabled != after.GoogleOAuthEnabled},
			{"client_id", before.GoogleClientID != after.GoogleClientID},
			{"client_secret", !bytes.Equal(before.GoogleSecretSealed, after.GoogleSecretSealed)},
		})},
		{Area: AreaOIDC, Enabled: after.OIDCEnabled, Host: hostOf(after.OIDCIssuerURL), ChangedFields: changedFields([]fieldChange{
			{"enabled", before.OIDCEnabled != after.OIDCEnabled},
			{"display_name", before.OIDCDisplayName != after.OIDCDisplayName},
			{"issuer_url", before.OIDCIssuerURL != after.OIDCIssuerURL},
			{"client_id", before.OIDCClientID != after.OIDCClientID},
			{"client_secret", !bytes.Equal(before.OIDCSecretSealed, after.OIDCSecretSealed)},
			{"scopes", before.OIDCScopes != after.OIDCScopes},
		})},
		{Area: AreaLDAP, Enabled: after.LDAPEnabled, Host: after.LDAPHost, ChangedFields: changedFields([]fieldChange{
			{"enabled", before.LDAPEnabled != after.LDAPEnabled},
			{"display_name", before.LDAPDisplayName != after.LDAPDisplayName},
			{"host", before.LDAPHost != after.LDAPHost},
			{"port", before.LDAPPort != after.LDAPPort},
			{"encryption", before.LDAPEncryption != after.LDAPEncryption},
			{"bind_dn", before.LDAPBindDN != after.LDAPBindDN},
			{"bind_password", !bytes.Equal(before.LDAPBindPasswordSealed, after.LDAPBindPasswordSealed)},
			{"base_dn", before.LDAPBaseDN != after.LDAPBaseDN},
			{"user_filter", before.LDAPUserFilter != after.LDAPUserFilter},
			{"attributes", before.LDAPAttrID != after.LDAPAttrID || before.LDAPAttrUsername != after.LDAPAttrUsername ||
				before.LDAPAttrEmail != after.LDAPAttrEmail || before.LDAPAttrFirstName != after.LDAPAttrFirstName ||
				before.LDAPAttrLastName != after.LDAPAttrLastName},
			{"tls_skip_verify", before.LDAPTLSSkipVerify != after.LDAPTLSSkipVerify},
		})},
		{Area: AreaCAS, Enabled: after.CASEnabled, Host: hostOf(after.CASBaseURL), ChangedFields: changedFields([]fieldChange{
			{"enabled", before.CASEnabled != after.CASEnabled},
			{"display_name", before.CASDisplayName != after.CASDisplayName},
			{"base_url", before.CASBaseURL != after.CASBaseURL},
			{"version", before.CASVersion != after.CASVersion},
			{"attributes", before.CASAttrEmail != after.CASAttrEmail || before.CASAttrFirstName != after.CASAttrFirstName ||
				before.CASAttrLastName != after.CASAttrLastName},
			{"email_domain_fallback", before.CASEmailDomainFallback != after.CASEmailDomainFallback},
		})},
	}
	return slices.DeleteFunc(areas, func(area AuthAreaChange) bool { return len(area.ChangedFields) == 0 })
}

// hostOf returns the host of an address, without the credentials it may carry.
func hostOf(address string) string {
	parsed, err := url.Parse(address)
	if err != nil {
		return ""
	}
	return parsed.Host
}

func applyAuthSettingsChanges(next *AuthSettings, c AuthSettingsChanges, googleSealed, oidcSealed, ldapSealed []byte) {
	next.RegistrationMode = c.RegistrationMode
	next.AllowedEmailDomains = c.AllowedEmailDomains

	setBool(&next.GoogleOAuthEnabled, c.GoogleOAuthEnabled)
	setStr(&next.GoogleClientID, c.GoogleClientID)
	if googleSealed != nil || c.ClearGoogleClientSecret {
		next.GoogleSecretSealed = googleSealed
	}

	setBool(&next.OIDCEnabled, c.OIDCEnabled)
	setStrDefault(&next.OIDCDisplayName, c.OIDCDisplayName, defaultOIDCDisplayName)
	setStr(&next.OIDCIssuerURL, c.OIDCIssuerURL)
	setStr(&next.OIDCClientID, c.OIDCClientID)
	if oidcSealed != nil || c.ClearOIDCClientSecret {
		next.OIDCSecretSealed = oidcSealed
	}
	setStrDefault(&next.OIDCScopes, c.OIDCScopes, defaultOIDCScopes)

	setBool(&next.LDAPEnabled, c.LDAPEnabled)
	setStrDefault(&next.LDAPDisplayName, c.LDAPDisplayName, defaultLDAPDisplayName)
	setStr(&next.LDAPHost, c.LDAPHost)
	if c.LDAPPort != nil {
		next.LDAPPort = *c.LDAPPort
	}
	if next.LDAPPort <= 0 {
		next.LDAPPort = defaultLDAPPort
	}
	setStrDefault(&next.LDAPEncryption, c.LDAPEncryption, defaultLDAPEncryption)
	setStr(&next.LDAPBindDN, c.LDAPBindDN)
	if ldapSealed != nil || c.ClearLDAPBindPassword {
		next.LDAPBindPasswordSealed = ldapSealed
	}
	setStr(&next.LDAPBaseDN, c.LDAPBaseDN)
	setStr(&next.LDAPUserFilter, c.LDAPUserFilter)
	setStrDefault(&next.LDAPAttrID, c.LDAPAttrID, defaultLDAPAttrID)
	setStrDefault(&next.LDAPAttrUsername, c.LDAPAttrUsername, defaultLDAPAttrUsername)
	setStrDefault(&next.LDAPAttrEmail, c.LDAPAttrEmail, defaultLDAPAttrEmail)
	setStrDefault(&next.LDAPAttrFirstName, c.LDAPAttrFirstName, defaultLDAPAttrFirstName)
	setStrDefault(&next.LDAPAttrLastName, c.LDAPAttrLastName, defaultLDAPAttrLastName)
	setBool(&next.LDAPTLSSkipVerify, c.LDAPTLSSkipVerify)

	setBool(&next.CASEnabled, c.CASEnabled)
	setStrDefault(&next.CASDisplayName, c.CASDisplayName, defaultCASDisplayName)
	setStr(&next.CASBaseURL, c.CASBaseURL)
	setStrDefault(&next.CASVersion, c.CASVersion, defaultCASVersion)
	setStrDefault(&next.CASAttrEmail, c.CASAttrEmail, defaultCASAttrEmail)
	setStrDefault(&next.CASAttrFirstName, c.CASAttrFirstName, defaultCASAttrFirstName)
	setStrDefault(&next.CASAttrLastName, c.CASAttrLastName, defaultCASAttrLastName)
	setStr(&next.CASEmailDomainFallback, c.CASEmailDomainFallback)
}

func setBool(dst, src *bool) {
	if src != nil {
		*dst = *src
	}
}

func setStr(dst, src *string) {
	if src != nil {
		*dst = *src
	}
}

func setStrDefault(dst, src *string, def string) {
	if src != nil {
		if strings.TrimSpace(*src) == "" {
			*dst = def
		} else {
			*dst = *src
		}
	} else if strings.TrimSpace(*dst) == "" {
		*dst = def
	}
}

// normalize checks what can be validated independently of the stored row.
func (c AuthSettingsChanges) normalize() (AuthSettingsChanges, fieldErrors) {
	f := fieldErrors{}
	switch c.RegistrationMode {
	case RegistrationClosed, RegistrationOpen, RegistrationApproval:
	default:
		f.add("registration_mode", "must be closed, open or approval")
	}
	c.AllowedEmailDomains = f.emailDomains("allowed_email_domains", c.AllowedEmailDomains)

	// Google
	if c.GoogleClientID != nil {
		id := f.credential("google_client_id", *c.GoogleClientID)
		c.GoogleClientID = &id
	}
	c.GoogleClientSecret = f.credential("google_client_secret", c.GoogleClientSecret)
	if c.GoogleClientSecret != "" && c.ClearGoogleClientSecret {
		f.add("google_client_secret", "cannot be set and cleared at once")
	}

	// Generic OIDC
	if c.OIDCDisplayName != nil {
		v := f.line("oidc_display_name", *c.OIDCDisplayName, maxDisplayNameLen)
		c.OIDCDisplayName = &v
	}
	if c.OIDCIssuerURL != nil {
		v := f.providerURL("oidc_issuer_url", *c.OIDCIssuerURL)
		c.OIDCIssuerURL = &v
	}
	if c.OIDCClientID != nil {
		v := f.credential("oidc_client_id", *c.OIDCClientID)
		c.OIDCClientID = &v
	}
	c.OIDCClientSecret = f.credential("oidc_client_secret", c.OIDCClientSecret)
	if c.OIDCClientSecret != "" && c.ClearOIDCClientSecret {
		f.add("oidc_client_secret", "cannot be set and cleared at once")
	}
	if c.OIDCScopes != nil {
		v := f.line("oidc_scopes", *c.OIDCScopes, maxShortTextLen)
		if v != "" {
			scopes := strings.Fields(v)
			if !slices.Contains(scopes, "openid") {
				f.add("oidc_scopes", "must include openid")
			}
			v = strings.Join(scopes, " ")
		}
		c.OIDCScopes = &v
	}

	// LDAP / Active Directory
	if c.LDAPDisplayName != nil {
		v := f.line("ldap_display_name", *c.LDAPDisplayName, maxDisplayNameLen)
		c.LDAPDisplayName = &v
	}
	if c.LDAPHost != nil {
		v := f.credential("ldap_host", *c.LDAPHost)
		if strings.Contains(v, "://") || strings.ContainsAny(v, "/?") {
			f.add("ldap_host", "must be a host name or IP address without scheme")
		}
		c.LDAPHost = &v
	}
	if c.LDAPPort != nil && (*c.LDAPPort < 1 || *c.LDAPPort > maxPortNumber) {
		f.add("ldap_port", "must be between 1 and 65535")
	}
	if c.LDAPEncryption != nil {
		switch *c.LDAPEncryption {
		case ldapauth.EncryptionLDAPS, ldapauth.EncryptionStartTLS, ldapauth.EncryptionNone:
		default:
			f.add("ldap_encryption", "must be ldaps, starttls or none")
		}
	}
	if c.LDAPBindDN != nil {
		v := f.line("ldap_bind_dn", *c.LDAPBindDN, maxDNLen)
		c.LDAPBindDN = &v
	}
	// Preserve leading/trailing spaces in LDAP bind passwords just like SMTP.
	if c.LDAPBindPassword != "" {
		if !utf8.ValidString(c.LDAPBindPassword) || strings.ContainsFunc(c.LDAPBindPassword, unicode.IsControl) ||
			utf8.RuneCountInString(c.LDAPBindPassword) > maxShortTextLen {
			f.add("ldap_bind_password", fmt.Sprintf("must be one line of at most %d characters", maxShortTextLen))
		}
	}
	if c.LDAPBindPassword != "" && c.ClearLDAPBindPassword {
		f.add("ldap_bind_password", "cannot be set and cleared at once")
	}
	if c.LDAPBaseDN != nil {
		v := f.line("ldap_base_dn", *c.LDAPBaseDN, maxDNLen)
		c.LDAPBaseDN = &v
	}
	if c.LDAPUserFilter != nil {
		v := f.line("ldap_user_filter", *c.LDAPUserFilter, maxDNLen)
		if v != "" && !strings.Contains(v, "{{username}}") {
			f.add("ldap_user_filter", "must contain {{username}} placeholder")
		}
		c.LDAPUserFilter = &v
	}
	c.LDAPAttrID = f.attrName("ldap_attr_id", c.LDAPAttrID)
	c.LDAPAttrUsername = f.attrName("ldap_attr_username", c.LDAPAttrUsername)
	c.LDAPAttrEmail = f.attrName("ldap_attr_email", c.LDAPAttrEmail)
	c.LDAPAttrFirstName = f.attrName("ldap_attr_first_name", c.LDAPAttrFirstName)
	c.LDAPAttrLastName = f.attrName("ldap_attr_last_name", c.LDAPAttrLastName)

	// CAS
	if c.CASDisplayName != nil {
		v := f.line("cas_display_name", *c.CASDisplayName, maxDisplayNameLen)
		c.CASDisplayName = &v
	}
	if c.CASBaseURL != nil {
		v := f.providerURL("cas_base_url", *c.CASBaseURL)
		c.CASBaseURL = &v
	}
	if c.CASVersion != nil {
		switch *c.CASVersion {
		case casclient.Version20, casclient.Version30:
		default:
			f.add("cas_version", "must be 2.0 or 3.0")
		}
	}
	c.CASAttrEmail = f.attrName("cas_attr_email", c.CASAttrEmail)
	c.CASAttrFirstName = f.attrName("cas_attr_first_name", c.CASAttrFirstName)
	c.CASAttrLastName = f.attrName("cas_attr_last_name", c.CASAttrLastName)
	if c.CASEmailDomainFallback != nil {
		raw := strings.TrimSpace(*c.CASEmailDomainFallback)
		if raw != "" {
			normalized := f.emailDomains("cas_email_domain_fallback", []string{raw})
			if len(normalized) == 1 {
				raw = normalized[0]
			}
		}
		c.CASEmailDomainFallback = &raw
	}

	return c, f
}

// credential trims a value copied from a provider console, which never contains
// internal whitespace.
func (f fieldErrors) credential(field, value string) string {
	value = f.line(field, value, maxShortTextLen)
	if strings.ContainsFunc(value, unicode.IsSpace) {
		f.add(field, "contains invalid characters")
	}
	return value
}

func (f fieldErrors) providerURL(field, raw string) string {
	value := f.line(field, raw, maxProviderURLLen)
	if value == "" {
		return ""
	}
	if strings.ContainsFunc(value, unicode.IsSpace) {
		f.add(field, "must be a valid http or https URL without spaces")
		return value
	}
	parsed, err := url.Parse(value)
	if err != nil || (parsed.Scheme != "https" && parsed.Scheme != "http") ||
		parsed.Host == "" || parsed.RawQuery != "" || parsed.Fragment != "" {
		f.add(field, "must be a valid http or https URL without query or fragment")
		return value
	}
	return strings.TrimRight(value, "/")
}

func (f fieldErrors) attrName(field string, ptr *string) *string {
	if ptr == nil {
		return nil
	}
	v := f.line(field, *ptr, maxAttrLen)
	if v != "" && !ldapAttrNamePattern.MatchString(v) {
		f.add(field, "must be a valid attribute name")
	}
	return &v
}

// validateGoogle refuses to turn on Google OAuth without required fields.
func (a AuthSettings) validateGoogle() error {
	f := fieldErrors{}
	a.collectGoogleErrors(f)
	return f.err()
}

func (a AuthSettings) collectGoogleErrors(f fieldErrors) {
	if a.GoogleOAuthEnabled && a.GoogleClientID == "" {
		f.add("google_client_id", "is required")
	}
	if a.GoogleOAuthEnabled && len(a.GoogleSecretSealed) == 0 {
		f.add("google_client_secret", "is required")
	}
}

func (a AuthSettings) validateOIDC() error {
	f := fieldErrors{}
	a.collectOIDCErrors(f)
	return f.err()
}

func (a AuthSettings) collectOIDCErrors(f fieldErrors) {
	if !a.OIDCEnabled {
		return
	}
	if a.OIDCIssuerURL == "" {
		f.add("oidc_issuer_url", "is required")
	}
	if a.OIDCClientID == "" {
		f.add("oidc_client_id", "is required")
	}
	if !slices.Contains(strings.Fields(a.OIDCScopes), "openid") {
		f.add("oidc_scopes", "must include openid")
	}
}

func (a AuthSettings) collectLDAPErrors(f fieldErrors) {
	if !a.LDAPEnabled {
		return
	}
	if a.LDAPHost == "" {
		f.add("ldap_host", "is required")
	}
	if a.LDAPPort < 1 || a.LDAPPort > maxPortNumber {
		f.add("ldap_port", "must be between 1 and 65535")
	}
	if a.LDAPBaseDN == "" {
		f.add("ldap_base_dn", "is required")
	}
	if !strings.Contains(a.LDAPUserFilter, "{{username}}") {
		f.add("ldap_user_filter", "must contain {{username}} placeholder")
	}
}

func (a AuthSettings) validateCAS() error {
	f := fieldErrors{}
	a.collectCASErrors(f)
	return f.err()
}

func (a AuthSettings) collectCASErrors(f fieldErrors) {
	if !a.CASEnabled {
		return
	}
	if a.CASBaseURL == "" {
		f.add("cas_base_url", "is required")
	}
}

func (a AuthSettings) validateProviders() error {
	f := fieldErrors{}
	a.collectGoogleErrors(f)
	a.collectOIDCErrors(f)
	a.collectLDAPErrors(f)
	a.collectCASErrors(f)
	return f.err()
}
