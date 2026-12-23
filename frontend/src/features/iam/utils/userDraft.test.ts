import assert from 'node:assert/strict'
import { describe, it } from 'node:test'
import {
  canForcePasswordChange,
  createRequest,
  emptyDraft,
  forcesPasswordChange,
  updateRequest,
} from './userDraft.ts'
import type { UserDraft } from './userDraft.ts'

const MANUAL: UserDraft = { ...emptyDraft('id'), username: 'ani', email: 'ani@example.test' }
const GOOGLE: UserDraft = { ...MANUAL, authMethod: 'oauth2' }

describe('an account that signs in with Google', () => {
  it('is created without a password, and without a password to change', () => {
    const body = createRequest({ ...GOOGLE, forcePasswordChange: true }, false)
    assert.equal(body.auth_method, 'oauth2')
    assert.equal('password' in body, false)
    assert.equal(body.force_password_change, false)
  })

  it('can be made to change the password it is given', () => {
    const given = { ...GOOGLE, password: 'kata-sandi-awal', forcePasswordChange: true }
    assert.equal(createRequest(given, false).force_password_change, true)
    assert.equal(canForcePasswordChange({ ...GOOGLE, generatePassword: true }, null), true)
    assert.equal(updateRequest(given, GOOGLE).force_password_change, true)
  })

  it('drops the demand when a manual account is switched without a new password', () => {
    const before = { ...MANUAL, forcePasswordChange: true }
    const switched: UserDraft = { ...before, authMethod: 'oauth2' }
    assert.deepEqual(updateRequest(switched, before), {
      auth_method: 'oauth2',
      force_password_change: false,
    })
  })

  it('keeps a demand that is already saved, until it is taken back', () => {
    const before = { ...GOOGLE, forcePasswordChange: true }
    assert.equal(canForcePasswordChange(before, before), true)
    assert.deepEqual(updateRequest(before, before), {})
    assert.deepEqual(updateRequest({ ...before, forcePasswordChange: false }, before), {
      force_password_change: false,
    })
  })
})

describe('other accounts', () => {
  it('are asked as chosen, except that a nologin account has nothing to change', () => {
    assert.equal(canForcePasswordChange(MANUAL, null), true)
    assert.equal(canForcePasswordChange({ ...MANUAL, authMethod: 'nologin' }, null), false)
    assert.equal(forcesPasswordChange({ ...MANUAL, forcePasswordChange: true }, null), true)
    assert.equal(forcesPasswordChange(MANUAL, null), false)
  })
})
