import type { I18nContextValue, SiteLocale, TranslationKey } from '../../../core/i18n/index.ts'
import { parseDecimal } from '../../activities/utils/format.ts'
import type { GradeSourceType } from '../types.ts'

export { formatDateTime, formatScore, invalidField } from '../../activities/utils/format.ts'

/** The server's limits (gradebook/models.go). */
export const MAX_SCORE_LIMIT = 9999.99
export const MAX_ITEM_WEIGHT = 999.99
export const MAX_CATEGORY_WEIGHT = 100
export const MAX_NAME_LENGTH = 200
export const MAX_FEEDBACK_LENGTH = 20000

function resolveLocale(locale?: SiteLocale): SiteLocale {
  if (locale !== undefined) {
    return locale
  }
  if (typeof document !== 'undefined' && document.documentElement.lang.trim() !== '') {
    return document.documentElement.lang.trim()
  }
  return 'id'
}

const SOURCE_KEYS: Readonly<Record<GradeSourceType, TranslationKey>> = {
  assignment: 'gradebook.source.assignment',
  quiz: 'gradebook.source.quiz',
  lesson: 'gradebook.source.lesson',
  workshop_submission: 'gradebook.source.workshop_submission',
  workshop_assessment: 'gradebook.source.workshop_assessment',
  scorm: 'gradebook.source.scorm',
  manual: 'gradebook.source.manual',
}

/** Where a grade item's scores come from: an assignment, quiz, lesson, workshop, SCORM package, or the teacher. */
export function getSourceLabel(source: GradeSourceType, t: I18nContextValue['t']): string {
  return t(SOURCE_KEYS[source])
}

/** Final grades and percentages always show two decimals, so columns align. */
const PERCENT_FORMATTERS = new Map<string, Intl.NumberFormat>()

/** Weights read best without trailing zeros: 60, 12,5. */
const WEIGHT_FORMATTERS = new Map<string, Intl.NumberFormat>()

function toIntlLocale(locale: SiteLocale): string {
  if (locale === 'id') {
    return 'id-ID'
  }
  if (locale === 'en') {
    return 'en-US'
  }
  return locale
}

function getPercentFormatter(locale: SiteLocale): Intl.NumberFormat {
  const tag = toIntlLocale(locale)
  let formatter = PERCENT_FORMATTERS.get(tag)
  if (formatter === undefined) {
    const options: Intl.NumberFormatOptions = {
      minimumFractionDigits: 2,
      maximumFractionDigits: 2,
    }
    try {
      formatter = new Intl.NumberFormat(tag, options)
    } catch {
      formatter = new Intl.NumberFormat('id-ID', options)
    }
    PERCENT_FORMATTERS.set(tag, formatter)
  }
  return formatter
}

function getWeightFormatter(locale: SiteLocale): Intl.NumberFormat {
  const tag = toIntlLocale(locale)
  let formatter = WEIGHT_FORMATTERS.get(tag)
  if (formatter === undefined) {
    try {
      formatter = new Intl.NumberFormat(tag, { maximumFractionDigits: 2 })
    } catch {
      formatter = new Intl.NumberFormat('id-ID', { maximumFractionDigits: 2 })
    }
    WEIGHT_FORMATTERS.set(tag, formatter)
  }
  return formatter
}

export function formatPercent(value: number, locale?: SiteLocale): string {
  return getPercentFormatter(resolveLocale(locale)).format(value)
}

export function formatWeight(value: number, locale?: SiteLocale): string {
  return getWeightFormatter(resolveLocale(locale)).format(value)
}

/** A number with at most two decimals, as the server stores them. */
export function parseHundredths(input: string): number | null {
  const value = parseDecimal(input)
  if (value === null || !Number.isFinite(value)) {
    return null
  }
  return Math.abs(value * 100 - Math.round(value * 100)) < 1e-6 ? value : null
}

/** Hands a downloaded file to the browser without ever exposing its URL. */
export function saveFile(blob: Blob, filename: string): void {
  const url = URL.createObjectURL(blob)
  const link = document.createElement('a')
  link.href = url
  link.download = filename
  link.rel = 'noopener'
  link.style.display = 'none'
  document.body.append(link)
  link.click()
  link.remove()
  // Kept 60s: download managers (e.g. Chrono) and Safari/Firefox may read the blob: URL asynchronously after click() returns.
  window.setTimeout(() => URL.revokeObjectURL(url), 60_000)
}
