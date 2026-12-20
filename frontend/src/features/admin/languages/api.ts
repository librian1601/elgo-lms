import { apiRequest } from '../../../api/client.ts'
import {
  isEmptyPayload,
  isLanguagePackList,
  isLanguagePackSummary,
} from '../../../api/types.ts'
import type {
  LanguagePackList,
  LanguagePackSummary,
  PatchLanguagePackRequest,
  SiteLocale,
  UpsertLanguagePackRequest,
} from '../../../api/types.ts'

export async function listAdminLanguagesApi(signal?: AbortSignal): Promise<LanguagePackList> {
  return apiRequest<LanguagePackList>('/api/v1/admin/languages', {
    method: 'GET',
    auth: true,
    signal,
    validate: isLanguagePackList,
  })
}

export async function upsertLanguagePackApi(
  code: SiteLocale,
  body: UpsertLanguagePackRequest,
): Promise<LanguagePackSummary> {
  return apiRequest<LanguagePackSummary>(
    `/api/v1/admin/languages/${encodeURIComponent(code)}`,
    {
      method: 'PUT',
      auth: true,
      jsonBody: body,
      validate: isLanguagePackSummary,
    },
  )
}

export async function updateLanguagePackApi(
  code: SiteLocale,
  body: PatchLanguagePackRequest,
): Promise<LanguagePackSummary> {
  return apiRequest<LanguagePackSummary>(
    `/api/v1/admin/languages/${encodeURIComponent(code)}`,
    {
      method: 'PATCH',
      auth: true,
      jsonBody: body,
      validate: isLanguagePackSummary,
    },
  )
}

export async function deleteLanguagePackApi(code: SiteLocale): Promise<void> {
  await apiRequest<undefined>(`/api/v1/admin/languages/${encodeURIComponent(code)}`, {
    method: 'DELETE',
    auth: true,
    validate: isEmptyPayload,
  })
}

/** Triggers a safe client-side UTF-8 JSON file download. */
export function downloadJsonFile(filename: string, jsonText: string): void {
  const blob = new Blob([jsonText], { type: 'application/json;charset=utf-8' })
  const url = URL.createObjectURL(blob)
  const link = document.createElement('a')
  link.href = url
  link.download = filename
  document.body.appendChild(link)
  link.click()
  link.remove()
  window.setTimeout(() => {
    URL.revokeObjectURL(url)
  }, 1000)
}
