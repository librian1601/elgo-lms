import { useMutation, useQuery } from '@tanstack/react-query'
import { getAuthConfig, register, resendVerification, verifyEmail } from './api.ts'
import { verifyEmailOptions } from './registrationLogic.ts'
import type {
  AuthConfig,
  RegisterRequest,
  RegisterResponse,
  ResendVerificationResponse,
  VerifyEmailResponse,
} from './types.ts'

export const authConfigKey = ['iam', 'auth-config'] as const

/** What visitors may know about registering, for the sign-in and register pages. */
export function useAuthConfigQuery() {
  return useQuery<AuthConfig, Error>({
    queryKey: authConfigKey,
    queryFn: ({ signal }) => getAuthConfig(signal),
    retry: false,
  })
}

export function useRegisterMutation() {
  return useMutation<RegisterResponse, Error, RegisterRequest>({ mutationFn: register })
}

export function useVerifyEmailQuery(token: string) {
  return useQuery<VerifyEmailResponse, Error, VerifyEmailResponse, readonly string[]>(
    verifyEmailOptions(token, verifyEmail),
  )
}

export function useResendVerificationMutation() {
  return useMutation<ResendVerificationResponse, Error, string>({ mutationFn: resendVerification })
}
