import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import type {
  LanguagePackList,
  LanguagePackSummary,
  PatchLanguagePackRequest,
  SiteLocale,
  UpsertLanguagePackRequest,
} from '../../../api/types.ts'
import { invalidateLocaleDictionary, siteSettingsQueryKey } from '../../../core/i18n/index.ts'
import {
  deleteLanguagePackApi,
  listAdminLanguagesApi,
  updateLanguagePackApi,
  upsertLanguagePackApi,
} from './api.ts'

export const adminLanguagesQueryKey = ['admin', 'languages'] as const

export function useAdminLanguagesQuery(enabled = true) {
  return useQuery<LanguagePackList, Error>({
    queryKey: adminLanguagesQueryKey,
    queryFn: ({ signal }) => listAdminLanguagesApi(signal),
    enabled,
  })
}

export function useUpsertLanguagePackMutation() {
  const client = useQueryClient()
  return useMutation<
    LanguagePackSummary,
    Error,
    { readonly code: SiteLocale; readonly body: UpsertLanguagePackRequest }
  >({
    mutationFn: ({ code, body }) => upsertLanguagePackApi(code, body),
    onSuccess: async (_saved, variables) => {
      invalidateLocaleDictionary(variables.code)
      await Promise.all([
        client.invalidateQueries({ queryKey: adminLanguagesQueryKey }),
        client.invalidateQueries({ queryKey: siteSettingsQueryKey }),
      ])
    },
  })
}

export function useUpdateLanguagePackMutation() {
  const client = useQueryClient()
  return useMutation<
    LanguagePackSummary,
    Error,
    { readonly code: SiteLocale; readonly body: PatchLanguagePackRequest }
  >({
    mutationFn: ({ code, body }) => updateLanguagePackApi(code, body),
    onSuccess: async (_saved, variables) => {
      invalidateLocaleDictionary(variables.code)
      await Promise.all([
        client.invalidateQueries({ queryKey: adminLanguagesQueryKey }),
        client.invalidateQueries({ queryKey: siteSettingsQueryKey }),
      ])
    },
  })
}

export function useDeleteLanguagePackMutation() {
  const client = useQueryClient()
  return useMutation<void, Error, SiteLocale>({
    mutationFn: (code) => deleteLanguagePackApi(code),
    onSuccess: async (_data, code) => {
      invalidateLocaleDictionary(code)
      await Promise.all([
        client.invalidateQueries({ queryKey: adminLanguagesQueryKey }),
        client.invalidateQueries({ queryKey: siteSettingsQueryKey }),
      ])
    },
  })
}
