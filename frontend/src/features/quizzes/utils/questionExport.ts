/**
 * The response header in which the question bank export counts the questions its
 * format could not hold, such as every non-MCQ question of an Aiken export.
 */
export const EXPORT_SKIPPED_HEADER = 'X-Export-Skipped-Count'

/**
 * What the page does with a finished export:
 * - `empty`: the file has no content, so nothing is saved; `skipped` questions of
 *   the scope were left out because the format cannot hold their type.
 * - `partial`: the file is saved, but `skipped` questions are not in it.
 * - `complete`: the file is saved with every question of the scope.
 */
export type QuestionExportOutcome =
  | { readonly kind: 'empty'; readonly skipped: number }
  | { readonly kind: 'partial'; readonly skipped: number }
  | { readonly kind: 'complete' }

const COUNT = /^\d+$/

/**
 * Reads the skipped count. A missing header, as when an older server or a proxy
 * leaves it out, or one that is not a whole number counts as none skipped.
 */
export function parseSkippedCount(value: string | null): number {
  const trimmed = value?.trim() ?? ''
  if (!COUNT.test(trimmed)) {
    return 0
  }
  const count = Number(trimmed)
  return Number.isSafeInteger(count) ? count : 0
}

/** Classifies an export by the size of its file and its skipped count header. */
export function questionExportOutcome(
  fileSize: number,
  skippedHeader: string | null,
): QuestionExportOutcome {
  const skipped = parseSkippedCount(skippedHeader)
  if (fileSize <= 0) {
    return { kind: 'empty', skipped }
  }
  return skipped > 0 ? { kind: 'partial', skipped } : { kind: 'complete' }
}
