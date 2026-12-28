import type { AttemptStatus } from '../types.ts'

export interface SelectableAttempt {
  readonly id: string
  readonly status: AttemptStatus
}

export interface AttemptSelectionSummary {
  /** Number of currently selected attempts across the active list. */
  readonly selectedCount: number
  /** True when every visible attempt is selected and at least one exists. */
  readonly allVisibleSelected: boolean
  /** True when some (but not all) visible attempts are selected — drives checkbox indeterminate state. */
  readonly indeterminate: boolean
  /** Selected attempts whose status is still in_progress (requires explicit confirmation). */
  readonly inProgressCount: number
  /** Ordered IDs of selected visible attempts ready for bulk API dispatch. */
  readonly selectedIds: readonly string[]
}

/** Toggles one attempt ID inside a selection map (id -> status). */
export function toggleAttemptSelection(
  selected: ReadonlyMap<string, AttemptStatus>,
  attempt: SelectableAttempt,
): Map<string, AttemptStatus> {
  const next = new Map(selected)
  if (next.has(attempt.id)) {
    next.delete(attempt.id)
  } else {
    next.set(attempt.id, attempt.status)
  }
  return next
}

/**
 * Toggles all currently visible attempts: if every visible attempt is already
 * selected, unselects all visible attempts; otherwise selects all visible ones.
 */
export function toggleAllVisibleAttempts(
  selected: ReadonlyMap<string, AttemptStatus>,
  visible: readonly SelectableAttempt[],
): Map<string, AttemptStatus> {
  const next = new Map(selected)
  if (visible.length === 0) {
    return next
  }
  const allSelected = visible.every((item) => next.has(item.id))
  if (allSelected) {
    for (const item of visible) {
      next.delete(item.id)
    }
  } else {
    for (const item of visible) {
      next.set(item.id, item.status)
    }
  }
  return next
}

/**
 * Synchronizes stored statuses with the latest server page and drops entries
 * that were deleted from the server when provided.
 */
export function syncSelectionStatuses(
  selected: ReadonlyMap<string, AttemptStatus>,
  visible: readonly SelectableAttempt[],
  removedIds?: readonly string[],
): Map<string, AttemptStatus> {
  const next = new Map(selected)
  if (removedIds !== undefined) {
    for (const id of removedIds) {
      next.delete(id)
    }
  }
  for (const item of visible) {
    if (next.has(item.id)) {
      next.set(item.id, item.status)
    }
  }
  return next
}

/** Derives select-all, indeterminate, and in-progress warning counts. */
export function summarizeAttemptSelection(
  selected: ReadonlyMap<string, AttemptStatus>,
  visible: readonly SelectableAttempt[],
): AttemptSelectionSummary {
  let visibleSelectedCount = 0
  for (const item of visible) {
    if (selected.has(item.id)) {
      visibleSelectedCount += 1
    }
  }
  let inProgressCount = 0
  const selectedIds: string[] = []
  for (const [id, status] of selected.entries()) {
    selectedIds.push(id)
    if (status === 'in_progress') {
      inProgressCount += 1
    }
  }
  const allVisibleSelected = visible.length > 0 && visibleSelectedCount === visible.length
  const indeterminate = visibleSelectedCount > 0 && visibleSelectedCount < visible.length
  return {
    selectedCount: selected.size,
    allVisibleSelected,
    indeterminate,
    inProgressCount,
    selectedIds,
  }
}
