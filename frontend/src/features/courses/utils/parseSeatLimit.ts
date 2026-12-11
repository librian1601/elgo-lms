import { ApiError } from '../../../api/types.ts'
import type { SiteLocale } from '../../../core/i18n/index.ts'

function resolveLocale(locale?: SiteLocale): SiteLocale {
  if (locale !== undefined) {
    return locale
  }
  if (typeof document !== 'undefined' && document.documentElement.lang === 'en') {
    return 'en'
  }
  return 'id'
}

/** Reads the optional seat limit; null means unlimited. */
export function parseSeatLimit(input: string, locale?: SiteLocale): number | null {
  if (input.trim() === '') {
    return null
  }
  const value = Number(input)
  if (!Number.isInteger(value) || value < 1) {
    const active = resolveLocale(locale)
    throw new ApiError(
      400,
      'validation_failed',
      active === 'en' ? 'Check the highlighted fields.' : 'Periksa isian yang ditandai.',
      {
        max_students:
          active === 'en'
            ? 'Enter a whole number of at least 1, or leave blank.'
            : 'Isi dengan bilangan bulat minimal 1, atau kosongkan.',
      },
    )
  }
  return value
}
