import { isSiteLocale, isSiteSettings } from '../../api/types.ts'
import type { SiteLocale, SiteSettings } from '../../api/types.ts'

export const SITE_SETTINGS_STORAGE_KEY = 'elgo-lms:site-settings:v1'
export const USER_LOCALE_STORAGE_KEY = 'elgo-lms:user-locale:v1'

export type TextDirection = 'ltr' | 'rtl'

export interface LocaleDescriptor {
  readonly code: SiteLocale
  readonly nativeName: string
  readonly shortCode: string
  readonly bcp47: string
  readonly dir: TextDirection
}

export const DEFAULT_SITE_SETTINGS: SiteSettings = {
  default_locale: 'id',
  allow_user_locale_override: true,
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

export function resolveEffectiveLocale(
  settings: SiteSettings,
  userPreference: SiteLocale | null,
): SiteLocale {
  if (
    settings.allow_user_locale_override &&
    userPreference !== null &&
    settings.supported_locales.includes(userPreference)
  ) {
    return userPreference
  }
  if (settings.supported_locales.includes(settings.default_locale)) {
    return settings.default_locale
  }
  return settings.supported_locales[0] ?? 'id'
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
    return isSiteSettings(parsed) ? parsed : null
  } catch {
    return null
  }
}

export function writeCachedSiteSettings(settings: SiteSettings): void {
  if (typeof window === 'undefined') {
    return
  }
  try {
    window.localStorage.setItem(SITE_SETTINGS_STORAGE_KEY, JSON.stringify(settings))
  } catch {
    // Ignore storage errors in restricted browsing contexts.
  }
}

export function readUserLocalePreference(): SiteLocale | null {
  if (typeof window === 'undefined') {
    return null
  }
  try {
    const raw = window.localStorage.getItem(USER_LOCALE_STORAGE_KEY)
    return isSiteLocale(raw) ? raw : null
  } catch {
    return null
  }
}

export function writeUserLocalePreference(locale: SiteLocale): void {
  if (typeof window === 'undefined') {
    return
  }
  try {
    window.localStorage.setItem(USER_LOCALE_STORAGE_KEY, locale)
  } catch {
    // Ignore storage errors in restricted browsing contexts.
  }
}
