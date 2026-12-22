import assert from 'node:assert/strict'
import { describe, it } from 'node:test'
import { isAuthSettings, isSmtpSettings, isSmtpTestResponse } from './guards.ts'
import {
  canTestSmtp,
  isRegistrationBlocked,
  isSmtpDraftDirty,
  parseDomains,
  smtpDraftOf,
  smtpRequestOf,
  withEncryption,
} from './settingsLogic.ts'
import type { SmtpSettings } from './types.ts'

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
    const settings = {
      registration_mode: 'approval',
      allowed_email_domains: [],
      smtp_configured: false,
      updated_at: '2026-12-22T00:00:00Z',
    }
    assert.equal(isAuthSettings(settings), true)
    assert.equal(isAuthSettings({ ...settings, registration_mode: '' }), false)
  })
})
