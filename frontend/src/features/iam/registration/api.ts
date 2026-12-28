import { apiRequest } from '../../../api/client.ts'
import {
  isAuthConfig,
  isForgotPasswordResponse,
  isRegisterResponse,
  isResendVerificationResponse,
  isResetPasswordResponse,
  isVerifyEmailResponse,
} from './guards.ts'
import type {
  AuthConfig,
  ForgotPasswordResponse,
  RegisterRequest,
  RegisterResponse,
  ResendVerificationResponse,
  ResetPasswordRequest,
  ResetPasswordResponse,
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

export function forgotPassword(email: string): Promise<ForgotPasswordResponse> {
  return apiRequest<ForgotPasswordResponse>('/api/v1/auth/forgot-password', {
    method: 'POST',
    jsonBody: { email },
    validate: isForgotPasswordResponse,
  })
}

export function resetPassword(body: ResetPasswordRequest): Promise<ResetPasswordResponse> {
  return apiRequest<ResetPasswordResponse>('/api/v1/auth/reset-password', {
    method: 'POST',
    jsonBody: body,
    validate: isResetPasswordResponse,
  })
}
