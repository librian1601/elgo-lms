import type {
  AuthConfig,
  ForgotPasswordResponse,
  RegisterResponse,
  RegistrationMode,
  ResendVerificationResponse,
  ResetPasswordResponse,
  VerifyEmailResponse,
} from './types.ts'

// Runtime checks of the registration responses. They import nothing that needs
// Vite, so the node test runner can load them.

function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === 'object' && value !== null && !Array.isArray(value)
}

export function isRegistrationMode(value: unknown): value is RegistrationMode {
  return value === 'closed' || value === 'open' || value === 'approval'
}

export function isDomainList(value: unknown): value is string[] {
  return Array.isArray(value) && value.every((item) => typeof item === 'string')
}

export function isAuthConfig(value: unknown): value is AuthConfig {
  return (
    isRecord(value) &&
    isRegistrationMode(value['registration_mode']) &&
    typeof value['smtp_configured'] === 'boolean' &&
    isDomainList(value['allowed_email_domains']) &&
    typeof value['google_oauth_enabled'] === 'boolean' &&
    typeof value['oidc_enabled'] === 'boolean' &&
    typeof value['oidc_display_name'] === 'string' &&
    typeof value['ldap_enabled'] === 'boolean' &&
    typeof value['ldap_display_name'] === 'string' &&
    typeof value['cas_enabled'] === 'boolean' &&
    typeof value['cas_display_name'] === 'string'
  )
}

export function isRegisterResponse(value: unknown): value is RegisterResponse {
  return (
    isRecord(value) &&
    value['status'] === 'verification_required' &&
    typeof value['requires_approval'] === 'boolean'
  )
}

export function isVerifyEmailResponse(value: unknown): value is VerifyEmailResponse {
  if (!isRecord(value)) {
    return false
  }
  const status = value['approval_status']
  return (
    typeof value['verified'] === 'boolean' &&
    (status === 'approved' || status === 'pending' || status === 'rejected')
  )
}

export function isResendVerificationResponse(value: unknown): value is ResendVerificationResponse {
  return isRecord(value) && typeof value['message'] === 'string'
}

export function isForgotPasswordResponse(value: unknown): value is ForgotPasswordResponse {
  return isRecord(value) && typeof value['message'] === 'string'
}

export function isResetPasswordResponse(value: unknown): value is ResetPasswordResponse {
  return isRecord(value) && typeof value['reset'] === 'boolean'
}
