import assert from 'node:assert/strict'
import { describe, it } from 'node:test'
import {
  summarizeAttemptSelection,
  syncSelectionStatuses,
  toggleAllVisibleAttempts,
  toggleAttemptSelection,
} from './attemptSelection.ts'
import type { SelectableAttempt } from './attemptSelection.ts'

const PAGE_ITEMS: readonly SelectableAttempt[] = [
  { id: 'att-1', status: 'graded' },
  { id: 'att-2', status: 'in_progress' },
  { id: 'att-3', status: 'grading' },
]

describe('attemptSelection', () => {
  it('starts empty with allVisibleSelected=false and indeterminate=false', () => {
    const summary = summarizeAttemptSelection(new Map(), PAGE_ITEMS)
    assert.equal(summary.selectedCount, 0)
    assert.equal(summary.allVisibleSelected, false)
    assert.equal(summary.indeterminate, false)
    assert.equal(summary.inProgressCount, 0)
    assert.deepEqual(summary.selectedIds, [])
  })

  it('sets indeterminate=true when partially selected and tracks in_progress count', () => {
    let selected = toggleAttemptSelection(new Map(), PAGE_ITEMS[0]!)
    let summary = summarizeAttemptSelection(selected, PAGE_ITEMS)
    assert.equal(summary.selectedCount, 1)
    assert.equal(summary.allVisibleSelected, false)
    assert.equal(summary.indeterminate, true)
    assert.equal(summary.inProgressCount, 0)

    selected = toggleAttemptSelection(selected, PAGE_ITEMS[1]!)
    summary = summarizeAttemptSelection(selected, PAGE_ITEMS)
    assert.equal(summary.selectedCount, 2)
    assert.equal(summary.allVisibleSelected, false)
    assert.equal(summary.indeterminate, true)
    assert.equal(summary.inProgressCount, 1)
  })

  it('toggles select-all on and off cleanly', () => {
    const allSelected = toggleAllVisibleAttempts(new Map(), PAGE_ITEMS)
    const fullSummary = summarizeAttemptSelection(allSelected, PAGE_ITEMS)
    assert.equal(fullSummary.selectedCount, 3)
    assert.equal(fullSummary.allVisibleSelected, true)
    assert.equal(fullSummary.indeterminate, false)
    assert.equal(fullSummary.inProgressCount, 1)

    const cleared = toggleAllVisibleAttempts(allSelected, PAGE_ITEMS)
    const emptySummary = summarizeAttemptSelection(cleared, PAGE_ITEMS)
    assert.equal(emptySummary.selectedCount, 0)
    assert.equal(emptySummary.allVisibleSelected, false)
    assert.equal(emptySummary.indeterminate, false)
    assert.equal(emptySummary.inProgressCount, 0)
  })

  it('selects remaining visible rows when triggered from indeterminate state', () => {
    const partial = toggleAttemptSelection(new Map(), PAGE_ITEMS[2]!)
    const allSelected = toggleAllVisibleAttempts(partial, PAGE_ITEMS)
    const summary = summarizeAttemptSelection(allSelected, PAGE_ITEMS)
    assert.equal(summary.allVisibleSelected, true)
    assert.equal(summary.indeterminate, false)
    assert.equal(summary.selectedCount, 3)
  })

  it('updates statuses and drops deleted IDs via syncSelectionStatuses', () => {
    const initial = toggleAllVisibleAttempts(new Map(), PAGE_ITEMS)
    const synced = syncSelectionStatuses(
      initial,
      [{ id: 'att-2', status: 'graded' }],
      ['att-1', 'att-3'],
    )
    const summary = summarizeAttemptSelection(synced, [{ id: 'att-2', status: 'graded' }])
    assert.equal(summary.selectedCount, 1)
    assert.equal(summary.inProgressCount, 0)
    assert.deepEqual(summary.selectedIds, ['att-2'])
  })

  it('handles empty visible list safely', () => {
    const next = toggleAllVisibleAttempts(new Map(), [])
    const summary = summarizeAttemptSelection(next, [])
    assert.equal(summary.allVisibleSelected, false)
    assert.equal(summary.indeterminate, false)
    assert.equal(summary.selectedCount, 0)
  })
})
