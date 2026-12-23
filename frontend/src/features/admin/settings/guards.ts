import { isDomainList, isRegistrationMode } from '../../iam/registration/guards.ts'
import { isSmtpEncryption, isSmtpFailure } from './settingsLogic.ts'
import type { AuthSettings, SmtpSettings, SmtpTestResponse } from './types.ts'

function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === 'object' && value !== null && !Array.isArray(value)
}

export function isSmtpSettings(value: unknown): value is SmtpSettings {
  return (
    isRecord(value) &&
    typeof value['enabled'] === 'boolean' &&
    typeof value['host'] === 'string' &&
    typeof value['port'] === 'number' &&
    isSmtpEncryption(value['encryption']) &&
    typeof value['username'] === 'string' &&
    typeof value['has_password'] === 'boolean' &&
    typeof value['from_name'] === 'string' &&
    typeof value['from_address'] === 'string' &&
    typeof value['configured'] === 'boolean' &&
    typeof value['updated_at'] === 'string'
  )
}

export function isSmtpTestResponse(value: unknown): value is SmtpTestResponse {
  if (!isRecord(value)) {
    return false
  }
  const reason = value['reason']
  const reply = value['server_reply']
  return (
    typeof value['success'] === 'boolean' &&
    (reason === undefined || isSmtpFailure(reason)) &&
    (reply === undefined || typeof reply === 'string')
  )
}

export function isAuthSettings(value: unknown): value is AuthSettings {
  return (
    isRecord(value) &&
    isRegistrationMode(value['registration_mode']) &&
    isDomainList(value['allowed_email_domains']) &&
    typeof value['smtp_configured'] === 'boolean' &&
    typeof value['google_oauth_enabled'] === 'boolean' &&
    typeof value['google_client_id'] === 'string' &&
    typeof value['has_google_client_secret'] === 'boolean' &&
    typeof value['google_configured'] === 'boolean' &&
    typeof value['google_redirect_uri'] === 'string' &&
    typeof value['updated_at'] === 'string'
  )
}
