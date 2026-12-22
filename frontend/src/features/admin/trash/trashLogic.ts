import type { TrashTranslationKey } from '../../../core/i18n/locales/trash.id.ts'
import type { TrashCounts, TrashEntityType, TrashTypeFilter } from './types.ts'

// Pure helpers of the Trash & Storage page, tested by the node test runner.

export const TRASH_PAGE_SIZE = 20
/** The server's limits of the search box and the retention. */
export const MAX_TRASH_SEARCH_LENGTH = 200
export const MAX_RETENTION_DAYS = 3650

export const TRASH_FILTERS: readonly TrashTypeFilter[] = [
  'all',
  'course',
  'section',
  'activity',
  'category',
  'user',
]

export const TRASH_TYPE_LABEL_KEYS: Readonly<Record<TrashTypeFilter, TrashTranslationKey>> = {
  all: 'admin.trash.filterAll',
  course: 'admin.trash.typeCourse',
  section: 'admin.trash.typeSection',
  activity: 'admin.trash.typeActivity',
  category: 'admin.trash.typeCategory',
  user: 'admin.trash.typeUser',
}

/** 0 turns automatic purging off. */
export const RETENTION_PRESETS: readonly number[] = [0, 30, 60, 90, 180, 365]

const BYTE_UNITS = ['B', 'KB', 'MB', 'GB', 'TB'] as const

/**
 * Formats a size in binary units (1 KB = 1024 B) with at most one decimal, in
 * the number format of the locale: "1,5 MB" in Indonesian, "1.5 MB" in English.
 */
export function formatBytes(bytes: number, bcp47: string): string {
  if (!Number.isFinite(bytes) || bytes <= 0) {
    return '0 B'
  }
  let value = bytes
  let unit = 0
  while (value >= 1024 && unit < BYTE_UNITS.length - 1) {
    value /= 1024
    unit += 1
  }
  let formatter: Intl.NumberFormat
  try {
    formatter = new Intl.NumberFormat(bcp47, { maximumFractionDigits: unit === 0 ? 0 : 1 })
  } catch {
    formatter = new Intl.NumberFormat('en', { maximumFractionDigits: unit === 0 ? 0 : 1 })
  }
  return `${formatter.format(value)} ${BYTE_UNITS[unit]}`
}

const ERROR_KEYS: Readonly<Record<string, TrashTranslationKey>> = {
  parent_deleted: 'admin.trash.error.parentDeleted',
  code_conflict: 'admin.trash.error.codeConflict',
  slug_conflict: 'admin.trash.error.slugConflict',
  email_conflict: 'admin.trash.error.emailConflict',
  username_conflict: 'admin.trash.error.usernameConflict',
  entity_in_use: 'admin.trash.error.entityInUse',
  purge_failed: 'admin.trash.error.purgeFailed',
  storage_cleanup_unavailable: 'admin.trash.error.cleanupUnavailable',
}

/**
 * The message of a failed recycle bin request: the conflict codes of the API
 * first, then 404, then a generic message.
 */
export function trashErrorKey(code: string | undefined, status?: number): TrashTranslationKey {
  if (code !== undefined) {
    const known = ERROR_KEYS[code]
    if (known !== undefined) {
      return known
    }
  }
  if (status === 404) {
    return 'admin.trash.error.notFound'
  }
  return 'admin.trash.error.generic'
}

/** The number shown on the chip of a filter. */
export function countForFilter(counts: TrashCounts | undefined, filter: TrashTypeFilter): number {
  return counts === undefined ? 0 : counts[filter]
}

export function normalizeSearch(raw: string): string {
  return raw.trim().slice(0, MAX_TRASH_SEARCH_LENGTH)
}

export interface TrashQuery {
  readonly filter: TrashTypeFilter
  readonly search: string
  readonly page: number
  readonly pageSize?: number
}

/** The query string of GET /api/v1/admin/trash; "all" and an empty search are left out. */
export function trashQueryString(query: TrashQuery): string {
  const params = new URLSearchParams()
  if (query.filter !== 'all') {
    params.set('type', query.filter)
  }
  const search = normalizeSearch(query.search)
  if (search !== '') {
    params.set('q', search)
  }
  const pageSize = query.pageSize ?? TRASH_PAGE_SIZE
  params.set('limit', String(pageSize))
  const page = Math.max(0, Math.floor(query.page))
  if (page > 0) {
    params.set('offset', String(page * pageSize))
  }
  return params.toString()
}

export function pageCount(total: number, pageSize: number = TRASH_PAGE_SIZE): number {
  if (!Number.isFinite(total) || total <= 0 || pageSize <= 0) {
    return 1
  }
  return Math.ceil(total / pageSize)
}

/** The page to show after the total changed, such as after the last item of a page went. */
export function clampPage(page: number, total: number, pageSize: number = TRASH_PAGE_SIZE): number {
  return Math.min(Math.max(0, page), pageCount(total, pageSize) - 1)
}

export interface PageRange {
  readonly from: number
  readonly to: number
}

/** The 1-based positions of the items of a page, for "21–40 of 75". */
export function pageRange(page: number, itemCount: number, pageSize: number = TRASH_PAGE_SIZE): PageRange {
  if (itemCount <= 0) {
    return { from: 0, to: 0 }
  }
  const from = page * pageSize + 1
  return { from, to: from + itemCount - 1 }
}

export function isValidRetention(days: number): boolean {
  return Number.isInteger(days) && days >= 0 && days <= MAX_RETENTION_DAYS
}

/** The presets offered, with a value set elsewhere (through the API) kept as its own option. */
export function retentionOptions(current: number | undefined): readonly number[] {
  if (current === undefined || RETENTION_PRESETS.includes(current) || !isValidRetention(current)) {
    return RETENTION_PRESETS
  }
  return [...RETENTION_PRESETS, current].sort((a, b) => a - b)
}

/** Whether the button that empties the trash is shown. */
export function canEmptyTrash(total: number): boolean {
  return total > 0
}

/** The count an emptying with the current filter purges at most. */
export function emptyTargetCount(counts: TrashCounts | undefined, filter: TrashTypeFilter): number {
  return countForFilter(counts, filter)
}

/** The typed confirmation matches the word, ignoring case and outer spaces. */
export function confirmationMatches(typed: string, word: string): boolean {
  return typed.trim().toLocaleUpperCase() === word.trim().toLocaleUpperCase() && word.trim() !== ''
}

export function isEntityType(filter: TrashTypeFilter): filter is TrashEntityType {
  return filter !== 'all'
}

export interface CleanupSummary {
  readonly scanned: number
  readonly referenced: number
  readonly recent: number
  readonly deleted: number
  readonly failed: number
  readonly deletedBytes: number
}

function countIn(result: Readonly<Record<string, unknown>>, key: string): number {
  const value = result[key]
  return typeof value === 'number' && Number.isFinite(value) && value >= 0 ? value : 0
}

/** Reads the result of a storage.orphan_cleanup job; null until it has one. */
export function parseCleanupResult(
  result: Readonly<Record<string, unknown>> | undefined | null,
): CleanupSummary | null {
  if (result === undefined || result === null || typeof result['scanned_count'] !== 'number') {
    return null
  }
  return {
    scanned: countIn(result, 'scanned_count'),
    referenced: countIn(result, 'referenced_count'),
    recent: countIn(result, 'skipped_recent_count'),
    deleted: countIn(result, 'deleted_count'),
    failed: countIn(result, 'failed_delete_count'),
    deletedBytes: countIn(result, 'deleted_bytes'),
  }
}
