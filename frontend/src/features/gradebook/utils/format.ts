import { parseDecimal } from '../../activities/utils/format.ts'
import type { GradeSourceType } from '../types.ts'

export { formatDateTime, formatScore, invalidField } from '../../activities/utils/format.ts'

/** The server's limits (gradebook/models.go). */
export const MAX_SCORE_LIMIT = 9999.99
export const MAX_ITEM_WEIGHT = 999.99
export const MAX_CATEGORY_WEIGHT = 100
export const MAX_NAME_LENGTH = 200
export const MAX_FEEDBACK_LENGTH = 20000

export const SOURCE_LABELS: Readonly<Record<GradeSourceType, string>> = {
  assignment: 'Tugas',
  quiz: 'Kuis',
  manual: 'Manual',
}

/** Final grades and percentages always show two decimals, so columns align. */
const PERCENT_FORMATTER = new Intl.NumberFormat('id-ID', {
  minimumFractionDigits: 2,
  maximumFractionDigits: 2,
})

/** Weights read best without trailing zeros: 60, 12,5. */
const WEIGHT_FORMATTER = new Intl.NumberFormat('id-ID', { maximumFractionDigits: 2 })

export function formatPercent(value: number): string {
  return PERCENT_FORMATTER.format(value)
}

export function formatWeight(value: number): string {
  return WEIGHT_FORMATTER.format(value)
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
