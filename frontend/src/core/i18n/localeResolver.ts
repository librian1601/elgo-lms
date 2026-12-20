import type { SiteLocale, SiteSettings, SupportedLocale } from '../../api/types.ts'

export const FALLBACK_LOCALE: SiteLocale = 'id'

export interface LocaleResolutionInput {
  /**
   * Forced language of the active course workspace (active BCP-47 locale code, `''`, `null`, or `undefined`).
   * Priority 1 when inside a course that forces an enabled locale.
   */
  readonly courseForceLanguage?: string | null
  /**
   * Signed-in user's saved language preference from `/account/profile`.
   * Priority 2 when signed in and an enabled locale was selected.
   */
  readonly userPreferredLanguage?: string | null
  /**
   * Site-wide language settings (`default_locale` and active `supported_locales`).
   * Priority 3 fallback when neither course nor user overrides the locale.
   */
  readonly siteSettings: SiteSettings
}

function isSupportedLocaleCode(
  candidate: string | null | undefined,
  supported: readonly SupportedLocale[],
): candidate is SiteLocale {
  if (candidate === undefined || candidate === null || candidate === '') {
    return false
  }
  return supported.some((item) => item.code === candidate)
}

/** Finds the active locale descriptor matching `code` inside `settings.supported_locales`. */
export function findSupportedLocale(
  settings: SiteSettings,
  code: string,
): SupportedLocale | undefined {
  return settings.supported_locales.find((item) => item.code === code)
}

/**
 * Resolves the site's fallback locale from `SiteSettings`: `default_locale` if
 * still listed in active `supported_locales`, otherwise the first supported locale.
 */
export function resolveSiteLocale(settings: SiteSettings): SiteLocale {
  if (isSupportedLocaleCode(settings.default_locale, settings.supported_locales)) {
    return settings.default_locale
  }
  return settings.supported_locales[0]?.code ?? FALLBACK_LOCALE
}

/**
 * Deterministically resolves the active UI locale using the priority order:
 * 1. `course.force_language` (inside a course forcing an active locale),
 * 2. `user.preferred_language` (signed-in user's profile preference if still active),
 * 3. `site.default_locale` (site default language).
 */
export function resolveEffectiveLocale(input: LocaleResolutionInput): SiteLocale {
  const supported = input.siteSettings.supported_locales
  if (isSupportedLocaleCode(input.courseForceLanguage, supported)) {
    return input.courseForceLanguage
  }
  if (isSupportedLocaleCode(input.userPreferredLanguage, supported)) {
    return input.userPreferredLanguage
  }
  return resolveSiteLocale(input.siteSettings)
}

const COURSE_ROUTE_PATTERN = /^\/courses\/([^/]+)(?:\/|$)/

/**
 * Extracts the active course ID when `pathname` is inside a course workspace
 * (`/courses/:id` or `/courses/:courseId/...`), excluding `/courses` and
 * `/courses/new`.
 */
export function extractCourseIdFromPathname(pathname: string): string | null {
  const match = COURSE_ROUTE_PATTERN.exec(pathname)
  const rawId = match?.[1]
  if (rawId === undefined || rawId === '' || rawId === 'new') {
    return null
  }
  try {
    return decodeURIComponent(rawId)
  } catch {
    return rawId
  }
}
