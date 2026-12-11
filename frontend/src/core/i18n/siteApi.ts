import { apiRequest } from '../../api/client.ts'
import { isSiteSettings } from '../../api/types.ts'
import type { SiteSettings, UpdateSiteSettingsRequest } from '../../api/types.ts'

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
  const payload: UpdateSiteSettingsRequest = { default_locale: body.default_locale }
  return apiRequest<SiteSettings>('/api/v1/site', {
    method: 'PUT',
    auth: true,
    jsonBody: payload,
    validate: isSiteSettings,
  })
}
