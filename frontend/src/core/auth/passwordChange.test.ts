import assert from 'node:assert/strict'
import { afterEach, describe, it } from 'node:test'
import type { MeResponse } from '../../api/types.ts'
import { CHANGE_PASSWORD_ROUTE } from '../../features/iam/utils/routes.ts'
import { useAuthStore } from './authStore.ts'
import {
  isPasswordChangeRequired,
  PASSWORD_CHANGE_REQUIRED,
  passwordChangeRedirect,
} from './passwordChange.ts'

const USER: MeResponse = {
  id: '01900000-0000-7000-8000-000000000040',
  email: 'ani@example.test',
  username: 'ani',
  first_name: 'Ani',
  last_name: 'Wijaya',
  full_name: 'Ani Wijaya',
  auth_method: 'manual',
  suspended: false,
  is_active: true,
  force_password_change: false,
  email_visibility: 'course_participants',
  email_verified: true,
  approval_status: 'approved',
  created_at: '2026-12-01T00:00:00Z',
  updated_at: '2026-12-01T00:00:00Z',
  roles: [],
  capabilities: [],
}

describe('the password change guard', () => {
  it('holds a session that must change its password at the change', () => {
    for (const path of ['/dashboard', '/admin/users', '/account/profile', '/login', '/']) {
      assert.equal(passwordChangeRedirect(true, path), CHANGE_PASSWORD_ROUTE, path)
    }
  })

  it('leaves the password change page itself alone', () => {
    assert.equal(passwordChangeRedirect(true, CHANGE_PASSWORD_ROUTE), null)
  })

  it('lets every other session go anywhere', () => {
    assert.equal(passwordChangeRedirect(false, '/dashboard'), null)
    assert.equal(passwordChangeRedirect(false, CHANGE_PASSWORD_ROUTE), null)
  })
})

describe('the server holding a session', () => {
  it('is a 403 with the password_change_required code', () => {
    assert.equal(isPasswordChangeRequired(403, { code: PASSWORD_CHANGE_REQUIRED, message: 'x' }), true)
  })

  it('is not any other refusal', () => {
    assert.equal(isPasswordChangeRequired(403, { code: 'forbidden', message: 'x' }), false)
    assert.equal(isPasswordChangeRequired(401, { code: PASSWORD_CHANGE_REQUIRED }), false)
    assert.equal(isPasswordChangeRequired(403, undefined), false)
    assert.equal(isPasswordChangeRequired(403, 'password_change_required'), false)
  })

  it('flags the signed-in user, which sends the guard to the change', () => {
    useAuthStore.getState().setSession('token', 900, USER)
    useAuthStore.getState().requirePasswordChange()
    const state = useAuthStore.getState()
    assert.equal(state.user?.force_password_change, true)
    assert.equal(passwordChangeRedirect(state.user?.force_password_change === true, '/dashboard'), CHANGE_PASSWORD_ROUTE)
  })

  it('does nothing without a signed-in user', () => {
    useAuthStore.getState().clearSession()
    useAuthStore.getState().requirePasswordChange()
    assert.equal(useAuthStore.getState().user, null)
  })
})

afterEach(() => {
  useAuthStore.getState().clearSession()
})
