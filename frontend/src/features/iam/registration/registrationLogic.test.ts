import assert from 'node:assert/strict'
import { describe, it } from 'node:test'
import { QueryClient, QueryObserver } from '@tanstack/react-query'
import { SESSION_NOTICE_CODES, SIGN_IN_REFUSAL_CODES } from '../../../core/auth/authStore.ts'
import { enMessages } from '../../../core/i18n/locales/en.ts'
import { idMessages } from '../../../core/i18n/locales/id.ts'
import { isAuthConfig, isRegisterResponse, isVerifyEmailResponse } from './guards.ts'
import {
  canRegister,
  EMPTY_REGISTRATION,
  isAllowedDomain,
  isAwaitingStep,
  isEmailAddress,
  registerRequest,
  registrationFailure,
  sessionNoticeKey,
  signInRefusalKey,
  validateRegistration,
  verificationFailure,
  verificationOutcome,
  verifyEmailOptions,
} from './registrationLogic.ts'
import type { RegistrationDraft } from './registrationLogic.ts'
import type { AuthConfig, VerifyEmailResponse } from './types.ts'

const VALID: RegistrationDraft = {
  firstName: 'Ani',
  lastName: 'Wijaya',
  username: 'ani.wijaya',
  email: 'ani@example.test',
  password: 'rahasia-panjang',
  confirmPassword: 'rahasia-panjang',
}

describe('the registration form', () => {
  it('accepts a complete form', () => {
    assert.deepEqual(validateRegistration(VALID, []), {})
  })

  it('reports every problem of an empty form at once', () => {
    assert.deepEqual(validateRegistration(EMPTY_REGISTRATION, []), {
      first_name: 'register.error.required',
      last_name: 'register.error.required',
      username: 'register.error.username',
      email: 'register.error.required',
      password: 'register.error.password',
    })
  })

  it('treats blanks as empty, and bounds the length of names', () => {
    const errors = validateRegistration(
      { ...VALID, firstName: '   ', lastName: 'x'.repeat(101) },
      [],
    )
    assert.deepEqual(errors, {
      first_name: 'register.error.required',
      last_name: 'register.error.nameLength',
    })
  })

  it('checks usernames as the server does, which stores them in lower case', () => {
    for (const username of ['abc', 'Ani.Wijaya', ' ani_w-1 ', 'a'.repeat(64)]) {
      assert.equal(validateRegistration({ ...VALID, username }, []).username, undefined, username)
    }
    for (const username of ['ab', 'a'.repeat(65), 'ani wijaya', 'ani@example.test', 'añi']) {
      assert.equal(
        validateRegistration({ ...VALID, username }, []).username,
        'register.error.username',
        username,
      )
    }
  })

  it('asks for 8 to 128 characters of password, however they are encoded', () => {
    const errorFor = (password: string) =>
      validateRegistration({ ...VALID, password, confirmPassword: password }, []).password
    assert.equal(errorFor('1234567'), 'register.error.password')
    assert.equal(errorFor('12345678'), undefined)
    assert.equal(errorFor('🔒'.repeat(7)), 'register.error.password')
    assert.equal(errorFor('🔒'.repeat(128)), undefined)
    assert.equal(errorFor('x'.repeat(129)), 'register.error.password')
  })

  it('compares the confirmation exactly', () => {
    for (const confirmPassword of ['', 'rahasia-panjang ', 'Rahasia-panjang']) {
      assert.deepEqual(validateRegistration({ ...VALID, confirmPassword }, []), {
        confirm_password: 'register.error.passwordMismatch',
      })
    }
  })

  it('limits the email to the allowed domains, subdomains excluded', () => {
    const domains = ['example.test', 'kampus.test']
    const errorFor = (email: string) => validateRegistration({ ...VALID, email }, domains).email
    assert.equal(errorFor('ani@example.test'), undefined)
    assert.equal(errorFor(' Ani@KAMPUS.test '), undefined)
    assert.equal(errorFor('ani@lain.test'), 'register.error.domain')
    assert.equal(errorFor('ani@sub.example.test'), 'register.error.domain')
    assert.equal(errorFor('bukan-email'), 'register.error.email')
    assert.equal(isAllowedDomain('ani@apa-saja.test', []), true)
  })

  it('recognizes an email address, so that a username is never sent as one', () => {
    assert.equal(isEmailAddress(' ani@example.test '), true)
    for (const value of ['', 'ani.wijaya', 'ani@', 'ani@example', 'a b@example.test']) {
      assert.equal(isEmailAddress(value), false, value)
    }
    assert.equal(isEmailAddress(`${'a'.repeat(250)}@x.test`), false)
  })

  it('sends trimmed names and the password as typed, without its confirmation', () => {
    assert.deepEqual(
      registerRequest({
        firstName: ' Ani ',
        lastName: ' Wijaya ',
        username: ' Ani.Wijaya ',
        email: ' ani@example.test ',
        password: ' spasi di tepi ',
        confirmPassword: ' spasi di tepi ',
      }),
      {
        first_name: 'Ani',
        last_name: 'Wijaya',
        username: 'ani.wijaya',
        email: 'ani@example.test',
        password: ' spasi di tepi ',
      },
    )
  })
})

describe('whether visitors can register', () => {
  const config = (changes: Partial<AuthConfig>): AuthConfig => ({
    registration_mode: 'open',
    smtp_configured: true,
    google_oauth_enabled: false,
    oidc_enabled: false,
    oidc_display_name: 'Single Sign-On (OIDC)',
    ldap_enabled: false,
    ldap_display_name: 'LDAP / Active Directory',
    cas_enabled: false,
    cas_display_name: 'CAS SSO',
    allowed_email_domains: [],
    ...changes,
  })

  it('needs an open mode and working email', () => {
    assert.equal(canRegister(config({})), true)
    assert.equal(canRegister(config({ registration_mode: 'approval' })), true)
    assert.equal(canRegister(config({ registration_mode: 'closed' })), false)
    assert.equal(canRegister(config({ smtp_configured: false })), false)
  })
})

describe('why a sign-in was refused', () => {
  it('has its own words for every refusal, in both languages', () => {
    const keys = SIGN_IN_REFUSAL_CODES.map((code) => signInRefusalKey(code))
    assert.equal(new Set(keys).size, SIGN_IN_REFUSAL_CODES.length)
    for (const key of keys) {
      assert.ok(key !== undefined)
      assert.ok(idMessages[key].length > 0)
      assert.ok(enMessages[key].length > 0)
    }
    assert.equal(signInRefusalKey('email_not_verified'), 'auth.emailNotVerified')
    assert.equal(signInRefusalKey('account_pending_approval'), 'auth.pendingApproval')
    assert.equal(signInRefusalKey('account_rejected'), 'auth.accountRejected')
  })

  it('tells an unfinished registration from an account that is shut out', () => {
    assert.deepEqual(SIGN_IN_REFUSAL_CODES.filter(isAwaitingStep), [
      'email_not_verified',
      'account_pending_approval',
    ])
  })

  it('explains a session that ended for the same reasons', () => {
    for (const code of SESSION_NOTICE_CODES) {
      assert.ok(sessionNoticeKey(code) !== undefined, code)
    }
    for (const code of SIGN_IN_REFUSAL_CODES) {
      assert.equal(sessionNoticeKey(code), signInRefusalKey(code))
    }
  })

  it('leaves any other code to the general message', () => {
    for (const code of ['unauthorized', 'rate_limited', '', 'toString', '__proto__']) {
      assert.equal(signInRefusalKey(code), undefined, code)
      assert.equal(sessionNoticeKey(code), undefined, code)
    }
  })
})

describe('why a registration failed', () => {
  it('points at the field to correct', () => {
    assert.equal(registrationFailure('email_taken')?.field, 'email')
    assert.equal(registrationFailure('username_taken')?.field, 'username')
    assert.equal(registrationFailure('email_domain_not_allowed')?.field, 'email')
  })

  it('knows when registration closed while the form was open', () => {
    assert.equal(registrationFailure('registration_closed')?.closed, true)
    assert.equal(registrationFailure('smtp_not_configured')?.closed, true)
    assert.equal(registrationFailure('email_delivery_failed')?.closed, undefined)
  })

  it('leaves any other code to the general message', () => {
    for (const code of ['validation_failed', 'rate_limited', 'internal', 'constructor']) {
      assert.equal(registrationFailure(code), null, code)
    }
  })
})

describe('the outcome of a verification link', () => {
  it('follows the approval status of the account', () => {
    assert.equal(verificationOutcome({ verified: true, approval_status: 'approved' }), 'active')
    assert.equal(verificationOutcome({ verified: true, approval_status: 'pending' }), 'pending')
    assert.equal(verificationOutcome({ verified: true, approval_status: 'rejected' }), 'rejected')
    assert.equal(verificationOutcome({ verified: false, approval_status: 'approved' }), 'invalid')
  })

  it('tells a dead link from a failure that may be retried', () => {
    assert.equal(verificationFailure('invalid_or_expired_token'), 'invalid')
    for (const code of ['internal', 'rate_limited', null]) {
      assert.equal(verificationFailure(code), 'failed', String(code))
    }
  })
})

describe('spending a verification link', () => {
  /** Mounts, unmounts and mounts again at once, as React StrictMode does. */
  async function mountTwice(verify: (token: string) => Promise<VerifyEmailResponse>) {
    const client = new QueryClient()
    const options = verifyEmailOptions('token-satu', verify)
    new QueryObserver(client, options).subscribe(() => undefined)()
    const observer = new QueryObserver(client, options)
    const unsubscribe = observer.subscribe(() => undefined)
    const settled = await new Promise<ReturnType<typeof observer.getCurrentResult>>((resolve) => {
      const check = () => {
        const result = observer.getCurrentResult()
        if (result.isSuccess || result.isError) {
          resolve(result)
        }
      }
      observer.subscribe(check)
      check()
    })
    unsubscribe()
    client.clear()
    return settled
  }

  it('sends the token once although the page mounts twice', async () => {
    const sent: string[] = []
    const result = await mountTwice(async (token) => {
      sent.push(token)
      await new Promise((resolve) => setTimeout(resolve, 5))
      if (sent.length > 1) {
        throw new Error('the link was already used')
      }
      return { verified: true, approval_status: 'approved' }
    })
    assert.deepEqual(sent, ['token-satu'])
    assert.equal(result.isSuccess, true)
    assert.deepEqual(result.data, { verified: true, approval_status: 'approved' })
  })

  it('does not try a refused link again by itself', async () => {
    let calls = 0
    const result = await mountTwice(async () => {
      calls += 1
      await new Promise((resolve) => setTimeout(resolve, 5))
      throw new Error('refused')
    })
    assert.equal(calls, 1)
    assert.equal(result.isError, true)
  })

  it('sends nothing without a token', () => {
    const options = verifyEmailOptions('', () => Promise.reject(new Error('must not be called')))
    assert.equal(options.enabled, false)
  })
})

describe('the server’s answers', () => {
  it('are checked before they are used', () => {
    const config = {
      registration_mode: 'open',
      smtp_configured: true,
      allowed_email_domains: ['a.test'],
      google_oauth_enabled: false,
      oidc_enabled: false,
      oidc_display_name: 'Single Sign-On (OIDC)',
      ldap_enabled: false,
      ldap_display_name: 'LDAP / Active Directory',
      cas_enabled: false,
      cas_display_name: 'CAS SSO',
    }
    assert.equal(isAuthConfig(config), true)
    assert.equal(isAuthConfig({ ...config, registration_mode: 'invite' }), false)
    assert.equal(isAuthConfig({ ...config, allowed_email_domains: null }), false)
    assert.equal(isRegisterResponse({ status: 'verification_required', requires_approval: false }), true)
    assert.equal(isRegisterResponse({ status: 'verification_required' }), false)
    assert.equal(isVerifyEmailResponse({ verified: true, approval_status: 'pending' }), true)
    assert.equal(isVerifyEmailResponse({ verified: true, approval_status: 'unknown' }), false)
    assert.equal(isVerifyEmailResponse(undefined), false)
  })
})
