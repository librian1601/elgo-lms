import { isDomainList, isRegistrationMode } from '../../iam/registration/guards.ts'
import {
  isCasVersion,
  isLdapEncryption,
  isSmtpEncryption,
  isSmtpFailure,
} from './settingsLogic.ts'
import type {
  AuthProviderTestResponse,
  AuthSettings,
  SmtpSettings,
  SmtpTestResponse,
} from './types.ts'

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

export function isAuthProviderTestResponse(value: unknown): value is AuthProviderTestResponse {
  if (!isRecord(value)) {
    return false
  }
  const issuer = value['issuer']
  const message = value['message']
  const detail = value['detail']
  return (
    typeof value['success'] === 'boolean' &&
    (issuer === undefined || typeof issuer === 'string') &&
    (message === undefined || typeof message === 'string') &&
    (detail === undefined || typeof detail === 'string')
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
    typeof value['oidc_enabled'] === 'boolean' &&
    typeof value['oidc_display_name'] === 'string' &&
    typeof value['oidc_issuer_url'] === 'string' &&
    typeof value['oidc_client_id'] === 'string' &&
    typeof value['has_oidc_client_secret'] === 'boolean' &&
    typeof value['oidc_configured'] === 'boolean' &&
    typeof value['oidc_scopes'] === 'string' &&
    typeof value['oidc_redirect_uri'] === 'string' &&
    typeof value['ldap_enabled'] === 'boolean' &&
    typeof value['ldap_display_name'] === 'string' &&
    typeof value['ldap_host'] === 'string' &&
    typeof value['ldap_port'] === 'number' &&
    isLdapEncryption(value['ldap_encryption']) &&
    typeof value['ldap_bind_dn'] === 'string' &&
    typeof value['has_ldap_bind_password'] === 'boolean' &&
    typeof value['ldap_configured'] === 'boolean' &&
    typeof value['ldap_base_dn'] === 'string' &&
    typeof value['ldap_user_filter'] === 'string' &&
    typeof value['ldap_attr_id'] === 'string' &&
    typeof value['ldap_attr_username'] === 'string' &&
    typeof value['ldap_attr_email'] === 'string' &&
    typeof value['ldap_attr_first_name'] === 'string' &&
    typeof value['ldap_attr_last_name'] === 'string' &&
    typeof value['ldap_tls_skip_verify'] === 'boolean' &&
    typeof value['cas_enabled'] === 'boolean' &&
    typeof value['cas_display_name'] === 'string' &&
    typeof value['cas_base_url'] === 'string' &&
    isCasVersion(value['cas_version']) &&
    typeof value['cas_attr_email'] === 'string' &&
    typeof value['cas_attr_first_name'] === 'string' &&
    typeof value['cas_attr_last_name'] === 'string' &&
    typeof value['cas_email_domain_fallback'] === 'string' &&
    typeof value['cas_configured'] === 'boolean' &&
    typeof value['cas_callback_uri'] === 'string' &&
    typeof value['updated_at'] === 'string'
  )
}
