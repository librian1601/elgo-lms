import { isSiteSettings } from '../../api/types.ts'
import type {
  BuiltinLocale,
  SiteLocale,
  SiteSettings,
  SupportedLocale,
  TextDirection,
} from '../../api/types.ts'
import { FALLBACK_LOCALE, findSupportedLocale, resolveSiteLocale } from './localeResolver.ts'

export { findSupportedLocale, resolveSiteLocale }
export type { TextDirection }

/**
 * Light, non-sensitive cache of the public GET /api/v1/site response, so the
 * first paint already uses the institution's language and locale metadata.
 */
export const SITE_SETTINGS_STORAGE_KEY = 'elgo-lms:site-settings:v1'

/**
 * Per-user locale override written by earlier releases in localStorage.
 * User language preference now comes from the authenticated profile
 * (`user.preferred_language`), so boot drops this stale browser key.
 */
const LEGACY_USER_LOCALE_STORAGE_KEY = 'elgo-lms:user-locale:v1'

export interface LocaleDescriptor {
  readonly code: SiteLocale
  readonly name: string
  readonly nativeName: string
  readonly shortCode: string
  readonly bcp47: string
  readonly dir: TextDirection
  readonly isBuiltin: boolean
  readonly version: number
}

export const DEFAULT_SUPPORTED_LOCALES: readonly SupportedLocale[] = [
  {
    code: 'id',
    name: 'Indonesian',
    native_name: 'Bahasa Indonesia',
    bcp47: 'id-ID',
    dir: 'ltr',
    is_builtin: true,
    version: 1,
  },
  {
    code: 'en',
    name: 'English',
    native_name: 'English',
    bcp47: 'en-US',
    dir: 'ltr',
    is_builtin: true,
    version: 1,
  },
]

export const DEFAULT_SITE_SETTINGS: SiteSettings = {
  default_locale: FALLBACK_LOCALE,
  supported_locales: [...DEFAULT_SUPPORTED_LOCALES],
}

export const LOCALE_DESCRIPTORS: Readonly<Record<BuiltinLocale, LocaleDescriptor>> = {
  id: {
    code: 'id',
    name: 'Indonesian',
    nativeName: 'Bahasa Indonesia',
    shortCode: 'ID',
    bcp47: 'id-ID',
    dir: 'ltr',
    isBuiltin: true,
    version: 1,
  },
  en: {
    code: 'en',
    name: 'English',
    nativeName: 'English',
    shortCode: 'EN',
    bcp47: 'en-US',
    dir: 'ltr',
    isBuiltin: true,
    version: 1,
  },
}

const RTL_PRIMARY_SUBTAGS: ReadonlySet<string> = new Set(['ar', 'he', 'fa', 'ur'])

function detectDirectionFromCode(code: string): TextDirection {
  const primary = code.trim().toLowerCase().split('-')[0] ?? ''
  return RTL_PRIMARY_SUBTAGS.has(primary) ? 'rtl' : 'ltr'
}

export function descriptorFromSupportedLocale(item: SupportedLocale): LocaleDescriptor {
  return {
    code: item.code,
    name: item.name,
    nativeName: item.native_name,
    shortCode: item.code.toUpperCase(),
    bcp47: item.bcp47,
    dir: item.dir,
    isBuiltin: item.is_builtin,
    version: item.version,
  }
}

/**
 * Resolves display metadata for any locale code (built-in or dynamic),
 * preferring live metadata from `siteSettings.supported_locales`.
 */
export function getLocaleDescriptor(
  locale: SiteLocale,
  siteSettings?: SiteSettings,
): LocaleDescriptor {
  const fromSite =
    siteSettings !== undefined ? findSupportedLocale(siteSettings, locale) : undefined
  if (fromSite !== undefined) {
    return descriptorFromSupportedLocale(fromSite)
  }
  if (locale === 'id' || locale === 'en') {
    return LOCALE_DESCRIPTORS[locale]
  }
  return {
    code: locale,
    name: locale.toUpperCase(),
    nativeName: locale.toUpperCase(),
    shortCode: locale.toUpperCase(),
    bcp47: locale,
    dir: detectDirectionFromCode(locale),
    isBuiltin: false,
    version: 1,
  }
}

export function getLocaleDirection(
  locale: SiteLocale,
  siteSettings?: SiteSettings,
): TextDirection {
  const fromSite =
    siteSettings !== undefined ? findSupportedLocale(siteSettings, locale) : undefined
  if (fromSite !== undefined) {
    return fromSite.dir
  }
  return detectDirectionFromCode(locale)
}

export function getLocaleBcp47(locale: SiteLocale, siteSettings?: SiteSettings): string {
  return getLocaleDescriptor(locale, siteSettings).bcp47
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
