import type { components } from '../../../api/generated/schema.d.ts'

type Schemas = components['schemas']

export type RegistrationMode = Schemas['RegistrationMode']
export type AuthConfig = Schemas['AuthConfig']
export type RegisterRequest = Schemas['RegisterRequest']
export type RegisterResponse = Schemas['RegisterResponse']
export type VerifyEmailResponse = Schemas['VerifyEmailResponse']
export type ResendVerificationResponse = Schemas['ResendVerificationResponse']
export type ForgotPasswordRequest = Schemas['ForgotPasswordRequest']
export type ForgotPasswordResponse = Schemas['ForgotPasswordResponse']
export type ResetPasswordRequest = Schemas['ResetPasswordRequest']
export type ResetPasswordResponse = Schemas['ResetPasswordResponse']
