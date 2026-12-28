import assert from 'node:assert/strict'
import { describe, it } from 'node:test'
import { isForgotPasswordResponse, isResetPasswordResponse } from './guards.ts'
import {
  canUsePasswordReset,
  classifyResetPasswordFailure,
  validateForgotPasswordEmail,
  validateResetPasswordDraft,
} from './passwordResetLogic.ts'
import type { AuthConfig } from './types.ts'

const BASE_CONFIG: AuthConfig = {
  registration_mode: 'closed',
  smtp_configured: false,
  allowed_email_domains: [],
  google_oauth_enabled: false,
  oidc_enabled: false,
  oidc_display_name: 'Single Sign-On (OIDC)',
  ldap_enabled: false,
  ldap_display_name: 'LDAP / Active Directory',
  cas_enabled: false,
  cas_display_name: 'CAS SSO',
}

describe('canUsePasswordReset', () => {
  it('returns true only when smtp_configured is true', () => {
    assert.equal(canUsePasswordReset(undefined), false)
    assert.equal(canUsePasswordReset(BASE_CONFIG), false)
    assert.equal(canUsePasswordReset({ ...BASE_CONFIG, smtp_configured: true }), true)
  })
})

describe('validateForgotPasswordEmail', () => {
  it('rejects empty and malformed addresses and accepts valid emails', () => {
    assert.equal(validateForgotPasswordEmail(''), 'register.error.required')
    assert.equal(validateForgotPasswordEmail('   '), 'register.error.required')
    assert.equal(validateForgotPasswordEmail('not-an-email'), 'register.error.email')
    assert.equal(validateForgotPasswordEmail('user@'), 'register.error.email')
    assert.equal(validateForgotPasswordEmail('student@example.edu'), null)
    assert.equal(validateForgotPasswordEmail('  student+1@sub.example.edu  '), null)
  })
})

describe('validateResetPasswordDraft', () => {
  it('enforces 8..128 code points and matching confirmation', () => {
    assert.deepEqual(validateResetPasswordDraft('short', 'short'), {
      new_password: 'register.error.password',
    })
    assert.deepEqual(validateResetPasswordDraft('a'.repeat(129), 'a'.repeat(129)), {
      new_password: 'register.error.password',
    })
    // 8 Unicode code points counts as 8 characters even when UTF-16 length > 8.
    assert.deepEqual(validateResetPasswordDraft('🔑🔑🔑🔑🔑🔑🔑🔑', '🔑🔑🔑🔑🔑🔑🔑🔑'), {})
    assert.deepEqual(validateResetPasswordDraft('ValidPass123!', 'Different123!'), {
      confirm_password: 'register.error.passwordMismatch',
    })
    assert.deepEqual(validateResetPasswordDraft('short', 'mismatch'), {
      new_password: 'register.error.password',
      confirm_password: 'register.error.passwordMismatch',
    })
    assert.deepEqual(validateResetPasswordDraft('StrongPass!2026', 'StrongPass!2026'), {})
  })
})

describe('classifyResetPasswordFailure', () => {
  it('distinguishes invalid/expired tokens, rate limits, and generic errors', () => {
    assert.equal(classifyResetPasswordFailure(400, 'invalid_or_expired_token'), 'invalid_token')
    assert.equal(classifyResetPasswordFailure(429, 'rate_limited'), 'rate_limited')
    assert.equal(classifyResetPasswordFailure(429, ''), 'rate_limited')
    assert.equal(classifyResetPasswordFailure(400, 'validation_error'), 'other')
    assert.equal(classifyResetPasswordFailure(500, 'internal_error'), 'other')
  })
})

describe('password reset response guards', () => {
  it('validates ForgotPasswordResponse and ResetPasswordResponse payloads', () => {
    assert.equal(isForgotPasswordResponse({ message: 'Sent if registered.' }), true)
    assert.equal(isForgotPasswordResponse({}), false)
    assert.equal(isForgotPasswordResponse(null), false)

    assert.equal(isResetPasswordResponse({ reset: true }), true)
    assert.equal(isResetPasswordResponse({ reset: 'true' }), false)
    assert.equal(isResetPasswordResponse([]), false)
  })
})
