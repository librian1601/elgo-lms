import type { SiteLocale, SiteSettings } from '../../api/types.ts'

export const FALLBACK_LOCALE: SiteLocale = 'id'

export interface LocaleResolutionInput {
  /**
   * Forced language of the active course workspace (`'id' | 'en' | '' | null | undefined`).
   * Priority 1 when inside a course that forces a supported locale.
   */
  readonly courseForceLanguage?: string | null
  /**
   * Signed-in user's saved language preference from `/account/profile`.
   * Priority 2 when signed in and a supported locale was selected.
   */
  readonly userPreferredLanguage?: string | null
  /**
   * Site-wide language settings (`default_locale` and `supported_locales`).
   * Priority 3 fallback when neither course nor user overrides the locale.
   */
  readonly siteSettings: SiteSettings
}

function isSupportedLocale(
  candidate: string | null | undefined,
  supported: readonly SiteLocale[],
): candidate is SiteLocale {
  return (candidate === 'id' || candidate === 'en') && supported.includes(candidate)
}

/**
 * Resolves the site's fallback locale from `SiteSettings`: `default_locale` if
 * still listed in `supported_locales`, otherwise the first supported locale.
 */
export function resolveSiteLocale(settings: SiteSettings): SiteLocale {
  if (settings.supported_locales.includes(settings.default_locale)) {
    return settings.default_locale
  }
  return settings.supported_locales[0] ?? FALLBACK_LOCALE
}

/**
 * Deterministically resolves the active UI locale using the priority order:
 * 1. `course.force_language` (inside a course forcing `'id'` or `'en'`),
 * 2. `user.preferred_language` (signed-in user's profile preference),
 * 3. `site.default_locale` (site default language).
 */
export function resolveEffectiveLocale(input: LocaleResolutionInput): SiteLocale {
  const supported = input.siteSettings.supported_locales
  if (isSupportedLocale(input.courseForceLanguage, supported)) {
    return input.courseForceLanguage
  }
  if (isSupportedLocale(input.userPreferredLanguage, supported)) {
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
