import assert from 'node:assert/strict'
import { describe, it } from 'node:test'
import { accountStatus, approvalFailureKey } from './accountStatus.ts'

const ACTIVE = { approval_status: 'approved', email_verified: true, suspended: false } as const

describe('accountStatus', () => {
  it('shows an ordinary account as active or inactive', () => {
    assert.equal(accountStatus(ACTIVE).labelKey, 'common.active')
    assert.equal(accountStatus({ ...ACTIVE, suspended: true }).labelKey, 'common.inactive')
  })

  it('makes only a pending registration stand out', () => {
    for (const email_verified of [true, false]) {
      const status = accountStatus({ ...ACTIVE, approval_status: 'pending', email_verified })
      assert.equal(status.labelKey, 'users.statusPending')
      assert.equal(status.actionable, true)
    }
    for (const user of [
      ACTIVE,
      { ...ACTIVE, suspended: true },
      { ...ACTIVE, email_verified: false },
      { ...ACTIVE, approval_status: 'rejected' as const },
    ]) {
      assert.equal(accountStatus(user).actionable, false)
    }
  })

  it('never shows an account that cannot sign in as active', () => {
    assert.equal(
      accountStatus({ ...ACTIVE, approval_status: 'rejected' }).labelKey,
      'users.statusRejected',
    )
    assert.equal(
      accountStatus({ ...ACTIVE, email_verified: false }).labelKey,
      'users.statusUnverified',
    )
  })
})

describe('approvalFailureKey', () => {
  it('explains a decision that came too late', () => {
    assert.equal(approvalFailureKey('approval_not_pending'), 'users.approval.alreadyDecided')
    assert.equal(approvalFailureKey('email_not_verified'), 'users.approval.unverified')
    assert.equal(approvalFailureKey('not_found'), 'users.approval.gone')
  })

  it('leaves any other code to the general message', () => {
    assert.equal(approvalFailureKey('forbidden'), undefined)
    assert.equal(approvalFailureKey('toString'), undefined)
  })
})
