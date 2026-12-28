import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { describe, it } from 'node:test'
import { enMessages } from '../../../core/i18n/locales/en.ts'
import { idMessages } from '../../../core/i18n/locales/id.ts'
import { isAuthConfig } from '../registration/guards.ts'
import type { AuthConfig } from '../registration/types.ts'
import {
  canRegisterWithGoogle,
  GOOGLE_CANCELLED_STATE,
  googleRedirectUri,
  googleStartUrl,
  isGoogleCancelled,
  isOtherRedirectUri,
  oauthOutcome,
} from './oauthLogic.ts'
import type { OAuthOutcome } from './oauthLogic.ts'

const CODES = [
  'oauth_disabled',
  'oauth_unavailable',
  'oauth_failed',
  'invalid_state',
  'email_unverified',
  'registration_closed',
  'email_domain_not_allowed',
  'account_suspended',
  'login_disabled',
  'account_rejected',
  'identity_conflict',
]

const outcomeOf = (query: string): OAuthOutcome => oauthOutcome(new URLSearchParams(query))

function messageOf(query: string): string {
  const outcome = outcomeOf(query)
  assert.equal(outcome.kind, 'error', query)
  return outcome.kind === 'error' ? outcome.messageKey : ''
}

describe('coming back from Google', () => {
  it('knows each status', () => {
    assert.deepEqual(outcomeOf('status=success'), { kind: 'success' })
    assert.deepEqual(outcomeOf('status=pending_approval'), { kind: 'pending' })
    assert.deepEqual(outcomeOf('status=cancelled'), { kind: 'cancelled' })
  })

  it('has its own message for every code, in both languages', () => {
    const keys = CODES.map((code) => messageOf(`status=error&code=${code}`))
    assert.equal(new Set(keys).size, CODES.length)
    for (const key of keys) {
      assert.ok(Object.hasOwn(idMessages, key), key)
      assert.ok(Object.hasOwn(enMessages, key), key)
    }
  })

  it('covers the codes the API contract lists', () => {
    const contract = readFileSync(
      new URL('../../../../../api/openapi.yaml', import.meta.url),
      'utf8',
    )
    const callback = contract.slice(contract.indexOf('/api/v1/auth/oauth/google/callback:'))
    const description = callback.slice(0, callback.indexOf('responses:'))
    for (const code of CODES) {
      assert.ok(description.includes(`\`${code}\``), code)
    }
  })

  it('has a general message for what it does not know, and never signs in on it', () => {
    const general = messageOf('status=error&code=oauth_failed')
    for (const query of [
      '',
      'status=error',
      'status=error&code=toString',
      'status=error&code=%3Cb%3E',
      'status=SUCCESS',
      'code=success',
    ]) {
      assert.equal(messageOf(query), general, query)
    }
  })

  it('tells the sign-in page that the user turned back', () => {
    assert.equal(isGoogleCancelled(GOOGLE_CANCELLED_STATE), true)
    for (const state of [null, undefined, 'googleCancelled', {}, { googleCancelled: 'true' }]) {
      assert.equal(isGoogleCancelled(state), false)
    }
  })
})

describe('the addresses of the Google sign-in', () => {
  it('are at the API, or at the portal when both are one', () => {
    assert.equal(
      googleStartUrl('http://localhost:8080'),
      'http://localhost:8080/api/v1/auth/oauth/google/start',
    )
    assert.equal(googleStartUrl(''), '/api/v1/auth/oauth/google/start')
    assert.equal(
      googleRedirectUri('http://localhost:8080', 'http://localhost:5173'),
      'http://localhost:8080/api/v1/auth/oauth/google/callback',
    )
    assert.equal(
      googleRedirectUri('', 'https://lms.example.test'),
      'https://lms.example.test/api/v1/auth/oauth/google/callback',
    )
  })

  it('differ when the server and the browser use another host, port or scheme', () => {
    const browser = googleRedirectUri('', 'https://lms.example.test')
    const path = '/api/v1/auth/oauth/google/callback'
    assert.equal(isOtherRedirectUri(browser, browser), false)
    assert.equal(isOtherRedirectUri(`https://LMS.example.test:443${path}`, browser), false)
    assert.equal(isOtherRedirectUri(`https://api.example.test${path}`, browser), true)
    assert.equal(isOtherRedirectUri(`https://lms.example.test:8443${path}`, browser), true)
    assert.equal(isOtherRedirectUri(`http://lms.example.test${path}`, browser), true)
    assert.equal(isOtherRedirectUri('', browser), true)
  })
})

describe('registering with Google', () => {
  const config = (changes: Partial<AuthConfig>): AuthConfig => ({
    registration_mode: 'open',
    smtp_configured: false,
    allowed_email_domains: [],
    google_oauth_enabled: true,
    oidc_enabled: false,
    oidc_display_name: 'Single Sign-On (OIDC)',
    ldap_enabled: false,
    ldap_display_name: 'LDAP / Active Directory',
    cas_enabled: false,
    cas_display_name: 'CAS SSO',
    ...changes,
  })

  it('follows the registration mode, and needs no email server', () => {
    assert.equal(canRegisterWithGoogle(config({})), true)
    assert.equal(canRegisterWithGoogle(config({ registration_mode: 'approval' })), true)
    assert.equal(canRegisterWithGoogle(config({ registration_mode: 'closed' })), false)
    assert.equal(canRegisterWithGoogle(config({ google_oauth_enabled: false })), false)
  })

  it('is only offered when the server says so', () => {
    assert.equal(isAuthConfig(config({})), true)
    assert.equal(isAuthConfig({ ...config({}), google_oauth_enabled: undefined }), false)
  })
})
