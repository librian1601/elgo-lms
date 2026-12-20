import { isSiteSettings } from '../../api/types.ts'
import type { SiteLocale, SiteSettings } from '../../api/types.ts'
import { FALLBACK_LOCALE, resolveSiteLocale } from './localeResolver.ts'

export { resolveSiteLocale }

/**
 * Light, non-sensitive cache of the public GET /api/v1/site response, so the
 * first paint already uses the institution's language.
 */
export const SITE_SETTINGS_STORAGE_KEY = 'elgo-lms:site-settings:v1'

/**
 * Per-user locale override written by earlier releases in localStorage.
 * User language preference now comes from the authenticated profile
 * (`user.preferred_language`), so boot drops this stale browser key.
 */
const LEGACY_USER_LOCALE_STORAGE_KEY = 'elgo-lms:user-locale:v1'

export type TextDirection = 'ltr' | 'rtl'

export interface LocaleDescriptor {
  readonly code: SiteLocale
  readonly nativeName: string
  readonly shortCode: string
  readonly bcp47: string
  readonly dir: TextDirection
}

export const DEFAULT_SITE_SETTINGS: SiteSettings = {
  default_locale: FALLBACK_LOCALE,
  supported_locales: ['id', 'en'],
}

export const LOCALE_DESCRIPTORS: Readonly<Record<SiteLocale, LocaleDescriptor>> = {
  id: {
    code: 'id',
    nativeName: 'Bahasa Indonesia',
    shortCode: 'ID',
    bcp47: 'id-ID',
    dir: 'ltr',
  },
  en: {
    code: 'en',
    nativeName: 'English',
    shortCode: 'EN',
    bcp47: 'en-US',
    dir: 'ltr',
  },
}

const RTL_LOCALE_CODES: ReadonlySet<string> = new Set(['ar', 'he', 'fa', 'ur'])

export function getLocaleDirection(locale: SiteLocale): TextDirection {
  return RTL_LOCALE_CODES.has(locale) ? 'rtl' : LOCALE_DESCRIPTORS[locale].dir
}

/** Keeps only the fields of the current contract, dropping keys an older payload carried. */
function pickSiteSettings(settings: SiteSettings): SiteSettings {
  return {
    default_locale: settings.default_locale,
    supported_locales: settings.supported_locales,
    ...(settings.updated_at !== undefined ? { updated_at: settings.updated_at } : {}),
  }
}

export function readCachedSiteSettings(): SiteSettings | null {
  if (typeof window === 'undefined') {
    return null
  }
  try {
    const raw = window.localStorage.getItem(SITE_SETTINGS_STORAGE_KEY)
    if (raw === null) {
      return null
    }
    const parsed: unknown = JSON.parse(raw)
    return isSiteSettings(parsed) ? pickSiteSettings(parsed) : null
  } catch {
    return null
  }
}

export function writeCachedSiteSettings(settings: SiteSettings): void {
  if (typeof window === 'undefined') {
    return
  }
  try {
    window.localStorage.setItem(SITE_SETTINGS_STORAGE_KEY, JSON.stringify(pickSiteSettings(settings)))
  } catch {
    // Ignore storage errors in restricted browsing contexts.
  }
}

/**
 * Forgets the cached settings, so that the next boot paints with the server's
 * answer only: after the web installer saved the first ones, say.
 */
export function clearCachedSiteSettings(): void {
  if (typeof window === 'undefined') {
    return
  }
  try {
    window.localStorage.removeItem(SITE_SETTINGS_STORAGE_KEY)
  } catch {
    // Ignore storage errors in restricted browsing contexts.
  }
}

export function clearLegacyUserLocalePreference(): void {
  if (typeof window === 'undefined') {
    return
  }
  try {
    window.localStorage.removeItem(LEGACY_USER_LOCALE_STORAGE_KEY)
  } catch {
    // Ignore storage errors in restricted browsing contexts.
  }
}
