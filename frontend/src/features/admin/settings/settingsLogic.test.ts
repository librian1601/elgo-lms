import assert from 'node:assert/strict'
import { describe, it } from 'node:test'
import { isAuthSettings, isSmtpSettings, isSmtpTestResponse } from './guards.ts'
import {
  authDraftOf,
  authRequestOf,
  canTestSmtp,
  isAuthDraftDirty,
  isGoogleSecretUnreadable,
  isRegistrationBlocked,
  isSmtpDraftDirty,
  parseDomains,
  smtpDraftOf,
  smtpRequestOf,
  validateGoogle,
  withEncryption,
} from './settingsLogic.ts'
import type { AuthDraft } from './settingsLogic.ts'
import type { AuthSettings, SmtpSettings } from './types.ts'

const SAVED: SmtpSettings = {
  enabled: true,
  host: 'mail.example.test',
  port: 587,
  encryption: 'starttls',
  username: 'portal',
  has_password: true,
  from_name: 'Portal',
  from_address: 'portal@example.test',
  configured: true,
  updated_at: '2026-12-22T00:00:00Z',
}

const AUTH: AuthSettings = {
  registration_mode: 'approval',
  allowed_email_domains: ['kampus.test'],
  smtp_configured: false,
  google_oauth_enabled: true,
  google_client_id: 'client.example.test',
  has_google_client_secret: true,
  google_configured: true,
  google_redirect_uri: 'https://api.example.test/api/v1/auth/oauth/google/callback',
  oidc_enabled: false,
  oidc_display_name: 'Single Sign-On (OIDC)',
  oidc_issuer_url: '',
  oidc_client_id: '',
  has_oidc_client_secret: false,
  oidc_configured: false,
  oidc_scopes: 'openid email profile',
  oidc_redirect_uri: 'https://api.example.test/api/v1/auth/oidc/callback',
  ldap_enabled: false,
  ldap_display_name: 'LDAP / Active Directory',
  ldap_host: '',
  ldap_port: 636,
  ldap_encryption: 'ldaps',
  ldap_bind_dn: '',
  has_ldap_bind_password: false,
  ldap_configured: false,
  ldap_base_dn: '',
  ldap_user_filter: '(&(objectClass=person)(|(uid={{username}})(mail={{username}})(sAMAccountName={{username}})))',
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
  cas_callback_uri: 'https://api.example.test/api/v1/auth/cas/callback',
  updated_at: '2026-12-22T00:00:00Z',
}

/** The settings of a portal where nobody has set up Google yet. */
const WITHOUT_GOOGLE: AuthSettings = {
  ...AUTH,
  google_oauth_enabled: false,
  google_client_id: '',
  has_google_client_secret: false,
  google_configured: false,
}

describe('the stored SMTP password', () => {
  it('is kept without being mentioned when nothing about it changes', () => {
    const body = smtpRequestOf({ ...smtpDraftOf(SAVED), host: 'lain.example.test' })
    assert.equal('password' in body, false)
    assert.equal('clear_password' in body, false)
  })

  it('is replaced only by a password that was typed', () => {
    const draft = { ...smtpDraftOf(SAVED), passwordAction: 'replace' as const }
    assert.equal('password' in smtpRequestOf(draft), false)
    assert.equal(isSmtpDraftDirty(draft, SAVED), false)
    assert.equal(smtpRequestOf({ ...draft, password: ' baru ' }).password, ' baru ')
    assert.equal(isSmtpDraftDirty({ ...draft, password: 'baru' }, SAVED), true)
  })

  it('is removed on request, and never set at the same time', () => {
    const body = smtpRequestOf({
      ...smtpDraftOf(SAVED),
      passwordAction: 'clear',
      password: 'tertinggal',
    })
    assert.equal(body.clear_password, true)
    assert.equal('password' in body, false)
  })

  it('has an open field when there is none', () => {
    assert.equal(smtpDraftOf({ ...SAVED, has_password: false }).passwordAction, 'replace')
    assert.equal(smtpDraftOf(SAVED).passwordAction, 'keep')
  })
})

describe('the SMTP form', () => {
  it('is clean as loaded, and blanks around a value do not count', () => {
    const draft = smtpDraftOf(SAVED)
    assert.equal(isSmtpDraftDirty(draft, SAVED), false)
    assert.equal(isSmtpDraftDirty({ ...draft, host: ' mail.example.test ' }, SAVED), false)
    assert.equal(isSmtpDraftDirty({ ...draft, enabled: false }, SAVED), true)
  })

  it('brings the usual port along with the encryption, but not over a custom one', () => {
    const draft = smtpDraftOf(SAVED)
    assert.deepEqual(withEncryption(draft, 'tls'), { encryption: 'tls', port: '465' })
    assert.deepEqual(withEncryption(draft, 'none'), { encryption: 'none', port: '25' })
    assert.deepEqual(withEncryption({ ...draft, port: '2525' }, 'tls'), {
      encryption: 'tls',
      port: '2525',
    })
  })

  it('sends zero for what is not a port, so that the server names the field', () => {
    const portOf = (port: string) => smtpRequestOf({ ...smtpDraftOf(SAVED), port }).port
    assert.equal(portOf(' 465 '), 465)
    for (const text of ['', 'abc', '25.5', '-1', '65536', '1e9']) {
      assert.equal(portOf(text), 0, text)
    }
  })

  it('can be tested once a server and a sender are stored, on or off', () => {
    assert.equal(canTestSmtp({ ...SAVED, enabled: false }), true)
    assert.equal(canTestSmtp({ ...SAVED, host: '' }), false)
    assert.equal(canTestSmtp({ ...SAVED, from_address: '' }), false)
  })
})

describe('the registration settings', () => {
  it('reads domains however they are separated', () => {
    assert.deepEqual(parseDomains(' Example.test\n@kampus.test, lain.test;example.test \n\n'), [
      'example.test',
      'kampus.test',
      'lain.test',
    ])
    assert.deepEqual(parseDomains(' \n '), [])
  })

  it('warns when visitors could register but not be emailed', () => {
    assert.equal(isRegistrationBlocked('open', false), true)
    assert.equal(isRegistrationBlocked('approval', false), true)
    assert.equal(isRegistrationBlocked('closed', false), false)
    assert.equal(isRegistrationBlocked('open', true), false)
  })
})

describe('the server’s answers', () => {
  it('are checked before they are used', () => {
    assert.equal(isSmtpSettings(SAVED), true)
    assert.equal(isSmtpSettings({ ...SAVED, encryption: 'ssl' }), false)
    assert.equal(isSmtpTestResponse({ success: true }), true)
    assert.equal(isSmtpTestResponse({ success: false, reason: 'auth_failed', server_reply: '535' }), true)
    assert.equal(isSmtpTestResponse({ success: false, reason: 'unknown' }), false)
    assert.equal(isAuthSettings(AUTH), true)
    assert.equal(isAuthSettings({ ...AUTH, registration_mode: '' }), false)
    assert.equal(isAuthSettings({ ...AUTH, google_redirect_uri: undefined }), false)
  })
})

describe('the Google settings', () => {
  const draftWith = (changes: Partial<AuthDraft>, settings = AUTH): AuthDraft => ({
    ...authDraftOf(settings),
    ...changes,
  })

  it('are clean as loaded, and blanks around a value do not count', () => {
    assert.equal(isAuthDraftDirty(authDraftOf(AUTH), AUTH), false)
    assert.equal(isAuthDraftDirty(authDraftOf(WITHOUT_GOOGLE), WITHOUT_GOOGLE), false)
    assert.equal(isAuthDraftDirty(draftWith({ googleClientId: ' client.example.test ' }), AUTH), false)
    assert.equal(isAuthDraftDirty(draftWith({ googleEnabled: false }), AUTH), true)
    assert.equal(isAuthDraftDirty(draftWith({ mode: 'open' }), AUTH), true)
    assert.equal(isAuthDraftDirty(draftWith({ domains: 'KAMPUS.test\n' }), AUTH), false)
  })

  it('keep the stored secret without mentioning it', () => {
    const body = authRequestOf(draftWith({ googleClientId: 'lain.example.test' }))
    assert.equal(body.google_client_id, 'lain.example.test')
    assert.equal('google_client_secret' in body, false)
    assert.equal('clear_google_client_secret' in body, false)
  })

  it('replace the secret only by one that was typed, without the blanks copied along', () => {
    const opened = draftWith({ googleSecretAction: 'replace', googleSecret: '  ' })
    assert.equal('google_client_secret' in authRequestOf(opened), false)
    assert.equal(isAuthDraftDirty(opened, AUTH), false)
    const typed = draftWith({ googleSecretAction: 'replace', googleSecret: ' rahasia-baru\n' })
    assert.equal(authRequestOf(typed).google_client_secret, 'rahasia-baru')
    assert.equal(isAuthDraftDirty(typed, AUTH), true)
  })

  it('remove the secret on request, and never set one at the same time', () => {
    const body = authRequestOf(draftWith({ googleSecretAction: 'clear', googleSecret: 'tertinggal' }))
    assert.equal(body.clear_google_client_secret, true)
    assert.equal('google_client_secret' in body, false)
  })

  it('need a client ID and a secret, new or stored, to be turned on', () => {
    assert.deepEqual(validateGoogle(authDraftOf(AUTH), true), {})
    assert.deepEqual(validateGoogle(draftWith({ googleEnabled: true }, WITHOUT_GOOGLE), false), {
      google_client_id: 'admin.auth.googleIdMissing',
      google_client_secret: 'admin.auth.googleSecretMissing',
    })
    const complete = draftWith(
      { googleEnabled: true, googleClientId: 'client.example.test', googleSecret: 'rahasia' },
      WITHOUT_GOOGLE,
    )
    assert.deepEqual(validateGoogle(complete, false), {})
    // An opened but empty field leaves the stored secret in place.
    assert.deepEqual(validateGoogle(draftWith({ googleSecretAction: 'replace' }), true), {})
    assert.deepEqual(validateGoogle(draftWith({ googleSecretAction: 'clear' }), true), {
      google_client_secret: 'admin.auth.googleSecretMissing',
    })
  })

  it('may be incomplete while turned off', () => {
    assert.deepEqual(validateGoogle(authDraftOf(WITHOUT_GOOGLE), false), {})
    const cleared = draftWith({ googleEnabled: false, googleClientId: '', googleSecretAction: 'clear' })
    assert.deepEqual(validateGoogle(cleared, true), {})
  })

  it('say when the stored secret can no longer be read', () => {
    assert.equal(isGoogleSecretUnreadable(AUTH), false)
    assert.equal(isGoogleSecretUnreadable({ ...AUTH, google_configured: false }), true)
    assert.equal(isGoogleSecretUnreadable(WITHOUT_GOOGLE), false)
  })
})
