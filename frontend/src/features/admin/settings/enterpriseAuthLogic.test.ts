import assert from 'node:assert/strict'
import { describe, it } from 'node:test'
import { isAuthMethod } from '../../../api/types.ts'
import { enMessages } from '../../../core/i18n/locales/en.ts'
import { idMessages } from '../../../core/i18n/locales/id.ts'
import {
  casCallbackUri,
  casStartUrl,
  hasAnyRedirectProvider,
  ldapErrorKey,
  oauthOutcome,
  oidcRedirectUri,
  oidcStartUrl,
} from '../../iam/oauth/oauthLogic.ts'
import type { AuthConfig } from '../../iam/registration/types.ts'
import { canForcePasswordChange, createRequest, emptyDraft } from '../../iam/utils/userDraft.ts'
import { isAuthProviderTestResponse, isAuthSettings } from './guards.ts'
import {
  authDraftOf,
  authRequestOf,
  canTestLdap,
  canTestOidc,
  isAuthDraftDirty,
  isLdapPasswordUnreadable,
  isOidcSecretUnreadable,
  validateEnterpriseAuth,
  withLdapEncryption,
} from './settingsLogic.ts'
import type { AuthSettings } from './types.ts'

const BASE_SETTINGS: AuthSettings = {
  registration_mode: 'closed',
  allowed_email_domains: [],
  smtp_configured: true,
  google_oauth_enabled: false,
  google_client_id: '',
  has_google_client_secret: false,
  google_configured: false,
  google_redirect_uri: 'https://lms.campus.edu/api/v1/auth/oauth/google/callback',
  oidc_enabled: false,
  oidc_display_name: 'Single Sign-On (OIDC)',
  oidc_issuer_url: '',
  oidc_client_id: '',
  has_oidc_client_secret: false,
  oidc_configured: false,
  oidc_scopes: 'openid email profile',
  oidc_redirect_uri: 'https://lms.campus.edu/api/v1/auth/oidc/callback',
  ldap_enabled: false,
  ldap_display_name: 'LDAP / Active Directory',
  ldap_host: '',
  ldap_port: 636,
  ldap_encryption: 'ldaps',
  ldap_bind_dn: '',
  has_ldap_bind_password: false,
  ldap_configured: false,
  ldap_base_dn: '',
  ldap_user_filter: '(&(objectClass=person)(uid={{username}}))',
  ldap_attr_id: 'entryUUID',
  ldap_attr_username: 'uid',
  ldap_attr_email: 'mail',
  ldap_attr_first_name: 'givenName',
  ldap_attr_last_name: 'sn',
  ldap_tls_skip_verify: false,
  cas_enabled: false,
  cas_display_name: 'CAS SSO',
  cas_base_url: '',
  cas_version: '3.0',
  cas_attr_email: 'mail',
  cas_attr_first_name: 'givenName',
  cas_attr_last_name: 'sn',
  cas_email_domain_fallback: '',
  cas_configured: false,
  cas_callback_uri: 'https://lms.campus.edu/api/v1/auth/cas/callback',
  updated_at: '2026-12-28T00:00:00Z',
}

describe('enterprise auth URL builders', () => {
  it('constructs OIDC and CAS start and callback URLs consistently', () => {
    assert.equal(oidcStartUrl('https://api.campus.edu'), 'https://api.campus.edu/api/v1/auth/oidc/start')
    assert.equal(oidcStartUrl(''), '/api/v1/auth/oidc/start')
    assert.equal(
      oidcRedirectUri('', 'https://lms.campus.edu'),
      'https://lms.campus.edu/api/v1/auth/oidc/callback',
    )
    assert.equal(casStartUrl('https://api.campus.edu'), 'https://api.campus.edu/api/v1/auth/cas/start')
    assert.equal(
      casCallbackUri('https://api.campus.edu', 'https://lms.campus.edu'),
      'https://api.campus.edu/api/v1/auth/cas/callback',
    )
  })
})

describe('enterprise auth settings validation & secret handling', () => {
  it('validates OIDC, LDAP, and CAS fields when enabled or malformed', () => {
    const draft = authDraftOf(BASE_SETTINGS)
    assert.deepEqual(validateEnterpriseAuth(draft, BASE_SETTINGS), {})

    const invalid = validateEnterpriseAuth(
      {
        ...draft,
        oidcEnabled: true,
        oidcIssuerUrl: '',
        oidcClientId: '',
        oidcScopes: 'email profile',
        ldapEnabled: true,
        ldapHost: '',
        ldapPort: '70000',
        ldapBaseDn: '',
        ldapUserFilter: '(uid=static)',
        casEnabled: true,
        casBaseUrl: 'javascript:alert(1)',
      },
      BASE_SETTINGS,
    )
    assert.equal(invalid.oidc_issuer_url, 'admin.auth.oidcIssuerMissing')
    assert.equal(invalid.oidc_client_id, 'admin.auth.oidcClientIdMissing')
    assert.equal(invalid.oidc_scopes, 'admin.auth.oidcScopesMissingOpenid')
    assert.equal(invalid.ldap_host, 'admin.auth.ldapHostMissing')
    assert.equal(invalid.ldap_port, 'admin.auth.ldapPortInvalid')
    assert.equal(invalid.ldap_base_dn, 'admin.auth.ldapBaseDnMissing')
    assert.equal(invalid.ldap_user_filter, 'admin.auth.ldapFilterMissingToken')
    assert.equal(invalid.cas_base_url, 'admin.auth.errInvalidUrl')
  })

  it('auto-updates default LDAP port only when unchanged from standard port', () => {
    const draft = authDraftOf(BASE_SETTINGS)
    assert.deepEqual(withLdapEncryption(draft, 'starttls'), {
      ldapEncryption: 'starttls',
      ldapPort: '389',
    })
    assert.deepEqual(withLdapEncryption({ ...draft, ldapPort: '1636' }, 'starttls'), {
      ldapEncryption: 'starttls',
      ldapPort: '1636',
    })
  })

  it('preserves stored OIDC secret and LDAP password unless replaced or cleared', () => {
    const stored: AuthSettings = {
      ...BASE_SETTINGS,
      oidc_enabled: true,
      oidc_issuer_url: 'https://idp.campus.edu',
      oidc_client_id: 'elgo',
      has_oidc_client_secret: true,
      oidc_configured: true,
      ldap_enabled: true,
      ldap_host: 'ldap.campus.edu',
      ldap_base_dn: 'dc=campus,dc=edu',
      has_ldap_bind_password: true,
      ldap_configured: true,
    }
    assert.equal(isAuthSettings(stored), true)
    assert.equal(canTestOidc(stored), true)
    assert.equal(canTestLdap(stored), true)

    const initial = authDraftOf(stored)
    assert.equal(isAuthDraftDirty(initial, stored), false)
    const untouchedReq = authRequestOf(initial)
    assert.equal('oidc_client_secret' in untouchedReq, false)
    assert.equal('clear_oidc_client_secret' in untouchedReq, false)
    assert.equal('ldap_bind_password' in untouchedReq, false)
    assert.equal('clear_ldap_bind_password' in untouchedReq, false)

    const clearedReq = authRequestOf({
      ...initial,
      oidcSecretAction: 'clear',
      ldapPasswordAction: 'replace',
      ldapPassword: '  spaced secret  ',
    })
    assert.equal(clearedReq.clear_oidc_client_secret, true)
    assert.equal(clearedReq.ldap_bind_password, '  spaced secret  ')

    assert.equal(isOidcSecretUnreadable({ ...stored, oidc_configured: false }), true)
    assert.equal(isLdapPasswordUnreadable({ ...stored, ldap_configured: false }), true)
    assert.equal(isAuthProviderTestResponse({ success: true, issuer: 'https://idp.campus.edu' }), true)
    assert.equal(isAuthProviderTestResponse({ success: 'yes' }), false)
  })
})

describe('enterprise callback & LDAP error mapping and user drafts', () => {
  it('maps every OIDC, CAS, and LDAP error code to bilingual i18n keys', () => {
    const callbackCodes = [
      'oidc_disabled',
      'oidc_unavailable',
      'oidc_failed',
      'cas_disabled',
      'cas_unavailable',
      'cas_failed',
      'invalid_ticket',
      'provider_error',
    ]
    for (const code of callbackCodes) {
      const outcome = oauthOutcome(new URLSearchParams(`status=error&code=${code}`))
      assert.equal(outcome.kind, 'error', code)
      if (outcome.kind === 'error') {
        assert.ok(Object.hasOwn(idMessages, outcome.messageKey), outcome.messageKey)
        assert.ok(Object.hasOwn(enMessages, outcome.messageKey), outcome.messageKey)
      }
    }

    const ldapCodes = [
      'invalid_credentials',
      'ldap_disabled',
      'ldap_unavailable',
      'registration_closed',
      'account_pending_approval',
      'account_suspended',
      'login_disabled',
      'account_rejected',
      'email_domain_not_allowed',
      'identity_conflict',
      'rate_limited',
    ]
    for (const code of ldapCodes) {
      const key = ldapErrorKey(code)
      assert.ok(key !== undefined, code)
      assert.ok(Object.hasOwn(idMessages, key), key)
      assert.ok(Object.hasOwn(enMessages, key), key)
    }
  })

  it('recognizes oidc, ldap, and cas as valid external AuthMethods without local passwords', () => {
    for (const method of ['oidc', 'ldap', 'cas'] as const) {
      assert.equal(isAuthMethod(method), true)
      const draft = { ...emptyDraft('id'), username: 'u', email: 'u@campus.edu', authMethod: method }
      assert.equal(canForcePasswordChange(draft, null), false)
      const req = createRequest({ ...draft, forcePasswordChange: true }, false)
      assert.equal(req.auth_method, method)
      assert.equal(req.force_password_change, false)
      assert.equal('password' in req, false)
    }
    const cfg: AuthConfig = {
      registration_mode: 'closed',
      smtp_configured: false,
      allowed_email_domains: [],
      google_oauth_enabled: false,
      oidc_enabled: true,
      oidc_display_name: 'Entra ID',
      ldap_enabled: false,
      ldap_display_name: 'LDAP',
      cas_enabled: false,
      cas_display_name: 'CAS',
    }
    assert.equal(hasAnyRedirectProvider(cfg), true)
  })
})
