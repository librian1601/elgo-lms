import { apiRequest } from '../../api/client.ts'
import { isLanguageBundle, isSiteSettings } from '../../api/types.ts'
import type {
  LanguageBundle,
  PatchAdminSiteSettingsRequest,
  SiteLocale,
  SiteSettings,
  UpdateSiteSettingsRequest,
} from '../../api/types.ts'

export const siteSettingsQueryKey = ['system', 'site-settings'] as const

export async function fetchSiteSettings(signal?: AbortSignal): Promise<SiteSettings> {
  return apiRequest<SiteSettings>('/api/v1/site', {
    method: 'GET',
    auth: false,
    signal,
    validate: isSiteSettings,
  })
}

export async function updateSiteSettings(body: UpdateSiteSettingsRequest): Promise<SiteSettings> {
  // Send only the contract's fields, whatever else the caller's object carries.
  const payload: UpdateSiteSettingsRequest = {
    default_locale: body.default_locale,
    ...(body.academic_term !== undefined ? { academic_term: body.academic_term } : {}),
  }
  return apiRequest<SiteSettings>('/api/v1/site', {
    method: 'PUT',
    auth: true,
    jsonBody: payload,
    validate: isSiteSettings,
  })
}

export async function patchAdminSiteSettings(
  body: PatchAdminSiteSettingsRequest,
): Promise<SiteSettings> {
  return apiRequest<SiteSettings>('/api/v1/admin/site', {
    method: 'PATCH',
    auth: true,
    jsonBody: body,
    validate: isSiteSettings,
  })
}

/**
 * Fetches a dynamic custom language pack bundle from the public ETag-cached
 * endpoint. When `authenticated` is true, sends the active Bearer token so
 * system:manage administrators can also export disabled packs.
 */
export async function fetchLanguageBundle(
  code: SiteLocale,
  options?: { readonly signal?: AbortSignal; readonly authenticated?: boolean },
): Promise<LanguageBundle> {
  return apiRequest<LanguageBundle>(
    `/api/v1/languages/${encodeURIComponent(code)}/bundle`,
    {
      method: 'GET',
      auth: options?.authenticated === true,
      signal: options?.signal,
      validate: isLanguageBundle,
    },
  )
}
