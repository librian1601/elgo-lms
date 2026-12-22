import type { TranslationKey } from '../../../core/i18n/locales/id.ts'
import type { BulkDeleteQuestionsResponse, QuestionSkipReason } from '../types.ts'

export const BANK_PAGE_SIZE = 20
/** The most questions the API lists, moves or deletes in one request. */
export const BANK_BATCH_LIMIT = 500

/** What the bank's list is narrowed to. */
export interface BankFilters {
  readonly courseId: string
  readonly categoryId: string
  readonly includeSubcategories: boolean
  readonly kind: string
  readonly search: string
  readonly tag: string
}

/** Two filter sets with the same key list the same questions. */
export function bankScopeKey(filters: BankFilters): string {
  return JSON.stringify([
    filters.courseId,
    filters.categoryId,
    // Subcategories only mean something below a category.
    filters.categoryId !== '' && filters.includeSubcategories,
    filters.kind,
    filters.search,
    filters.tag,
  ])
}

export interface BulkDeleteSummary {
  readonly tone: 'success' | 'warning'
  readonly messageKey: TranslationKey
  readonly deleted: number
  readonly skipped: number
  /** Skipped because an active quiz lists them. */
  readonly inUse: number
  /** Skipped because the random slots of an active quiz need them. */
  readonly randomPool: number
}

export function summarizeBulkDelete(result: BulkDeleteQuestionsResponse): BulkDeleteSummary {
  const inUse = result.skipped.filter((item) => item.reason === 'question_in_use').length
  const counts = {
    deleted: result.deleted_count,
    skipped: result.skipped_count,
    inUse,
    randomPool: result.skipped.length - inUse,
  }
  if (result.skipped_count === 0) {
    return { tone: 'success', messageKey: 'quiz.bank.bulkDeleted', ...counts }
  }
  return {
    tone: 'warning',
    messageKey:
      result.deleted_count === 0 ? 'quiz.bank.bulkDeletedNone' : 'quiz.bank.bulkDeletedPartly',
    ...counts,
  }
}

export type BankNotice =
  | { readonly type: 'moved'; readonly count: number; readonly category: string }
  | { readonly type: 'deleted'; readonly summary: BulkDeleteSummary }

export interface BankView {
  /** The bankScopeKey this view belongs to. */
  readonly scope: string
  readonly page: number
  readonly showAll: boolean
  readonly selected: ReadonlySet<string>
  /** Why questions of the last bulk delete are still here. */
  readonly skipped: ReadonlyMap<string, QuestionSkipReason>
  readonly notice: BankNotice | null
}

export type BankViewAction =
  | { readonly type: 'scopeChanged'; readonly scope: string }
  | { readonly type: 'pageChanged'; readonly page: number }
  | { readonly type: 'showAllToggled' }
  | { readonly type: 'questionToggled'; readonly id: string }
  | { readonly type: 'visibleToggled'; readonly visibleIds: readonly string[] }
  | { readonly type: 'selectionCleared' }
  | { readonly type: 'questionDeleted'; readonly id: string }
  | { readonly type: 'bulkMoved'; readonly count: number; readonly category: string }
  | { readonly type: 'bulkDeleted'; readonly result: BulkDeleteQuestionsResponse }

const NO_SELECTION: ReadonlySet<string> = new Set()
const NO_SKIPPED: ReadonlyMap<string, QuestionSkipReason> = new Map()

export function initialBankView(scope: string): BankView {
  return {
    scope,
    page: 1,
    showAll: false,
    selected: NO_SELECTION,
    skipped: NO_SKIPPED,
    notice: null,
  }
}

function without(ids: ReadonlySet<string>, gone: readonly string[]): ReadonlySet<string> {
  const next = new Set(ids)
  for (const id of gone) {
    next.delete(id)
  }
  return next
}

export function bankViewReducer(view: BankView, action: BankViewAction): BankView {
  switch (action.type) {
    case 'scopeChanged':
      // Bulk actions must never reach questions that left the list with the old
      // filters. Whether all questions are shown is a preference, and stays.
      return action.scope === view.scope
        ? view
        : { ...initialBankView(action.scope), showAll: view.showAll }
    case 'pageChanged':
      return { ...view, page: action.page }
    case 'showAllToggled':
      return { ...view, showAll: !view.showAll, page: 1 }
    case 'questionToggled': {
      const selected = new Set(view.selected)
      if (!selected.delete(action.id)) {
        selected.add(action.id)
      }
      return { ...view, selected, notice: null }
    }
    case 'visibleToggled': {
      const { all } = visibleSelection(action.visibleIds, view.selected)
      return {
        ...view,
        selected: all
          ? without(view.selected, action.visibleIds)
          : new Set([...view.selected, ...action.visibleIds]),
        notice: null,
      }
    }
    case 'selectionCleared':
      return { ...view, selected: NO_SELECTION }
    case 'questionDeleted':
      return { ...view, selected: without(view.selected, [action.id]), notice: null }
    case 'bulkMoved':
      return {
        ...view,
        selected: NO_SELECTION,
        notice: { type: 'moved', count: action.count, category: action.category },
      }
    case 'bulkDeleted':
      return {
        ...view,
        selected: without(view.selected, action.result.deleted_ids),
        skipped: new Map(action.result.skipped.map((item) => [item.question_id, item.reason])),
        notice: { type: 'deleted', summary: summarizeBulkDelete(action.result) },
      }
  }
}

/** Whether all, or only some, of the questions on screen are selected. */
export function visibleSelection(
  visibleIds: readonly string[],
  selected: ReadonlySet<string>,
): { readonly all: boolean; readonly some: boolean } {
  const count = visibleIds.filter((id) => selected.has(id)).length
  return {
    all: visibleIds.length > 0 && count === visibleIds.length,
    some: count > 0 && count < visibleIds.length,
  }
}

/** The slice of the bank to request. */
export function bankRange(view: Pick<BankView, 'page' | 'showAll'>): {
  readonly limit: number
  readonly offset: number
} {
  return view.showAll
    ? { limit: BANK_BATCH_LIMIT, offset: 0 }
    : { limit: BANK_PAGE_SIZE, offset: (view.page - 1) * BANK_PAGE_SIZE }
}

/** The way back to pages stays, however few questions the filters leave. */
export function canToggleShowAll(showAll: boolean, total: number): boolean {
  return showAll || total > BANK_PAGE_SIZE
}

/** Whether "show all" leaves questions out. */
export function isShowAllCapped(showAll: boolean, total: number): boolean {
  return showAll && total > BANK_BATCH_LIMIT
}

/** Deleting may empty the last page, so the page shown is held to this one. */
export function lastBankPage(total: number): number {
  return Math.max(1, Math.ceil(total / BANK_PAGE_SIZE))
}
