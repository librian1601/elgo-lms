import { apiRequest } from '../../../api/client.ts'
import {
  isAuthProviderTestResponse,
  isAuthSettings,
  isSmtpSettings,
  isSmtpTestResponse,
} from './guards.ts'
import type {
  AuthProviderTestResponse,
  AuthSettings,
  SmtpSettings,
  SmtpTestResponse,
  UpdateAuthSettingsRequest,
  UpdateSmtpSettingsRequest,
} from './types.ts'

const SMTP_PATH = '/api/v1/admin/smtp'
const AUTH_SETTINGS_PATH = '/api/v1/admin/auth-settings'

export function getSmtpSettings(signal?: AbortSignal): Promise<SmtpSettings> {
  return apiRequest<SmtpSettings>(SMTP_PATH, { auth: true, signal, validate: isSmtpSettings })
}

export function updateSmtpSettings(body: UpdateSmtpSettingsRequest): Promise<SmtpSettings> {
  return apiRequest<SmtpSettings>(SMTP_PATH, {
    method: 'PUT',
    auth: true,
    jsonBody: body,
    validate: isSmtpSettings,
  })
}

/** A refusal by the SMTP server is an answer, not an error: see `success`. */
export function sendSmtpTest(toEmail: string): Promise<SmtpTestResponse> {
  return apiRequest<SmtpTestResponse>(`${SMTP_PATH}/test`, {
    method: 'POST',
    auth: true,
    jsonBody: { to_email: toEmail },
    validate: isSmtpTestResponse,
  })
}

export function getAuthSettings(signal?: AbortSignal): Promise<AuthSettings> {
  return apiRequest<AuthSettings>(AUTH_SETTINGS_PATH, {
    auth: true,
    signal,
    validate: isAuthSettings,
  })
}

export function updateAuthSettings(body: UpdateAuthSettingsRequest): Promise<AuthSettings> {
  return apiRequest<AuthSettings>(AUTH_SETTINGS_PATH, {
    method: 'PUT',
    auth: true,
    jsonBody: body,
    validate: isAuthSettings,
  })
}

export function testOidcSettings(): Promise<AuthProviderTestResponse> {
  return apiRequest<AuthProviderTestResponse>(`${AUTH_SETTINGS_PATH}/oidc/test`, {
    method: 'POST',
    auth: true,
    validate: isAuthProviderTestResponse,
  })
}

export function testLdapSettings(): Promise<AuthProviderTestResponse> {
  return apiRequest<AuthProviderTestResponse>(`${AUTH_SETTINGS_PATH}/ldap/test`, {
    method: 'POST',
    auth: true,
    validate: isAuthProviderTestResponse,
  })
}
