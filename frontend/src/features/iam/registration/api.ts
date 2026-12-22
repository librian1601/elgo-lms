import { apiRequest } from '../../../api/client.ts'
import {
  isAuthConfig,
  isRegisterResponse,
  isResendVerificationResponse,
  isVerifyEmailResponse,
} from './guards.ts'
import type {
  AuthConfig,
  RegisterRequest,
  RegisterResponse,
  ResendVerificationResponse,
  VerifyEmailResponse,
} from './types.ts'

// These work without a session, so none of them sends or refreshes a token.

export function getAuthConfig(signal?: AbortSignal): Promise<AuthConfig> {
  return apiRequest<AuthConfig>('/api/v1/auth/config', { signal, validate: isAuthConfig })
}

export function register(body: RegisterRequest): Promise<RegisterResponse> {
  return apiRequest<RegisterResponse>('/api/v1/auth/register', {
    method: 'POST',
    jsonBody: body,
    validate: isRegisterResponse,
  })
}

export function verifyEmail(token: string): Promise<VerifyEmailResponse> {
  return apiRequest<VerifyEmailResponse>('/api/v1/auth/verify-email', {
    method: 'POST',
    jsonBody: { token },
    validate: isVerifyEmailResponse,
  })
}

export function resendVerification(email: string): Promise<ResendVerificationResponse> {
  return apiRequest<ResendVerificationResponse>('/api/v1/auth/resend-verification', {
    method: 'POST',
    jsonBody: { email },
    validate: isResendVerificationResponse,
  })
}
