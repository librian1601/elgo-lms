import type { SiteLocale } from '../../../core/i18n/index.ts'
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
  if (typeof document !== 'undefined' && document.documentElement.lang === 'en') {
    return 'en'
  }
  return 'id'
}

const SOURCE_LABELS_ID: Readonly<Record<GradeSourceType, string>> = {
  assignment: 'Tugas',
  quiz: 'Kuis',
  manual: 'Manual',
}

const SOURCE_LABELS_EN: Readonly<Record<GradeSourceType, string>> = {
  assignment: 'Assignment',
  quiz: 'Quiz',
  manual: 'Manual',
}

export const SOURCE_LABELS = SOURCE_LABELS_ID

export function getSourceLabel(source: GradeSourceType, locale?: SiteLocale): string {
  return resolveLocale(locale) === 'en' ? SOURCE_LABELS_EN[source] : SOURCE_LABELS_ID[source]
}

/** Final grades and percentages always show two decimals, so columns align. */
const PERCENT_FORMATTERS: Readonly<Record<SiteLocale, Intl.NumberFormat>> = {
  id: new Intl.NumberFormat('id-ID', {
    minimumFractionDigits: 2,
    maximumFractionDigits: 2,
  }),
  en: new Intl.NumberFormat('en-US', {
    minimumFractionDigits: 2,
    maximumFractionDigits: 2,
  }),
}

/** Weights read best without trailing zeros: 60, 12,5. */
const WEIGHT_FORMATTERS: Readonly<Record<SiteLocale, Intl.NumberFormat>> = {
  id: new Intl.NumberFormat('id-ID', { maximumFractionDigits: 2 }),
  en: new Intl.NumberFormat('en-US', { maximumFractionDigits: 2 }),
}

export function formatPercent(value: number, locale?: SiteLocale): string {
  return PERCENT_FORMATTERS[resolveLocale(locale)].format(value)
}

export function formatWeight(value: number, locale?: SiteLocale): string {
  return WEIGHT_FORMATTERS[resolveLocale(locale)].format(value)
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
  document.body.append(link)
  link.click()
  link.remove()
  // Kept a while: some browsers start reading the file after click() returns.
  window.setTimeout(() => URL.revokeObjectURL(url), 30_000)
}
