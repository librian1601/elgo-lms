import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { authConfigKey } from '../../iam/registration/hooks.ts'
import {
  getAuthSettings,
  getSmtpSettings,
  sendSmtpTest,
  testLdapSettings,
  testOidcSettings,
  updateAuthSettings,
  updateSmtpSettings,
} from './api.ts'
import type {
  AuthProviderTestResponse,
  AuthSettings,
  SmtpSettings,
  SmtpTestResponse,
  UpdateAuthSettingsRequest,
  UpdateSmtpSettingsRequest,
} from './types.ts'

const smtpKey = ['admin', 'smtp'] as const
const authSettingsKey = ['admin', 'auth-settings'] as const

export function useSmtpSettingsQuery() {
  return useQuery<SmtpSettings, Error>({
    queryKey: smtpKey,
    queryFn: ({ signal }) => getSmtpSettings(signal),
  })
}

export function useUpdateSmtpSettingsMutation() {
  const client = useQueryClient()
  return useMutation<SmtpSettings, Error, UpdateSmtpSettingsRequest>({
    mutationFn: updateSmtpSettings,
    onSuccess: (saved) => {
      client.setQueryData(smtpKey, saved)
      // Both say whether email works, which decides whether anyone can register.
      void client.invalidateQueries({ queryKey: authSettingsKey })
      void client.invalidateQueries({ queryKey: authConfigKey })
    },
  })
}

export function useSendSmtpTestMutation() {
  return useMutation<SmtpTestResponse, Error, string>({ mutationFn: sendSmtpTest })
}

export function useAuthSettingsQuery() {
  return useQuery<AuthSettings, Error>({
    queryKey: authSettingsKey,
    queryFn: ({ signal }) => getAuthSettings(signal),
  })
}

export function useUpdateAuthSettingsMutation() {
  const client = useQueryClient()
  return useMutation<AuthSettings, Error, UpdateAuthSettingsRequest>({
    mutationFn: updateAuthSettings,
    onSuccess: (saved) => {
      client.setQueryData(authSettingsKey, saved)
      void client.invalidateQueries({ queryKey: authConfigKey })
    },
  })
}

export function useTestOidcSettingsMutation() {
  return useMutation<AuthProviderTestResponse, Error, void>({
    mutationFn: () => testOidcSettings(),
  })
}

export function useTestLdapSettingsMutation() {
  return useMutation<AuthProviderTestResponse, Error, void>({
    mutationFn: () => testLdapSettings(),
  })
}
