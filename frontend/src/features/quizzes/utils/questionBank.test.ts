import assert from 'node:assert/strict'
import { describe, it } from 'node:test'
import type { BulkDeleteQuestionsResponse } from '../types.ts'
import {
  bankRange,
  bankScopeKey,
  bankViewReducer,
  canToggleShowAll,
  initialBankView,
  isShowAllCapped,
  lastBankPage,
  summarizeBulkDelete,
  visibleSelection,
} from './questionBank.ts'
import type { BankFilters, BankView } from './questionBank.ts'

const filters: BankFilters = {
  courseId: 'course',
  categoryId: 'category',
  includeSubcategories: false,
  kind: '',
  search: '',
  tag: '',
}

function viewWith(overrides: Partial<BankView>): BankView {
  return { ...initialBankView(bankScopeKey(filters)), ...overrides }
}

function deletion(
  deleted: readonly string[],
  skipped: BulkDeleteQuestionsResponse['skipped'] = [],
): BulkDeleteQuestionsResponse {
  return {
    deleted_count: deleted.length,
    deleted_ids: [...deleted],
    skipped_count: skipped.length,
    skipped,
  }
}

describe('show all', () => {
  it('asks for pages of 20, or for up to 500 at once', () => {
    assert.deepEqual(bankRange({ page: 3, showAll: false }), { limit: 20, offset: 40 })
    assert.deepEqual(bankRange({ page: 3, showAll: true }), { limit: 500, offset: 0 })
  })

  it('is offered once there is more than one page, and can always be left', () => {
    assert.equal(canToggleShowAll(false, 20), false)
    assert.equal(canToggleShowAll(false, 21), true)
    assert.equal(canToggleShowAll(true, 3), true)
  })

  it('notes the questions it leaves out beyond 500', () => {
    assert.equal(isShowAllCapped(true, 500), false)
    assert.equal(isShowAllCapped(true, 940), true)
    assert.equal(isShowAllCapped(false, 940), false)
  })

  it('starts over at page 1 and keeps the selection', () => {
    const view = viewWith({ page: 4, selected: new Set(['a']) })
    const shown = bankViewReducer(view, { type: 'showAllToggled' })
    assert.equal(shown.showAll, true)
    assert.equal(shown.page, 1)
    assert.deepEqual([...shown.selected], ['a'])
    assert.equal(bankViewReducer(shown, { type: 'showAllToggled' }).showAll, false)
  })

  it('knows the last page left after a delete', () => {
    assert.equal(lastBankPage(0), 1)
    assert.equal(lastBankPage(40), 2)
    assert.equal(lastBankPage(41), 3)
  })
})

describe('selection', () => {
  it('is cleared by every change of category or filter', () => {
    const view = viewWith({
      page: 2,
      showAll: true,
      selected: new Set(['a', 'b']),
      skipped: new Map([['a', 'question_in_use']]),
      notice: { type: 'moved', count: 1, category: 'Category' },
    })
    const changes: readonly Partial<BankFilters>[] = [
      { courseId: 'other' },
      { categoryId: 'other' },
      { categoryId: '' },
      { includeSubcategories: true },
      { kind: 'essay' },
      { search: 'text' },
      { tag: 'tag' },
    ]
    for (const change of changes) {
      const scope = bankScopeKey({ ...filters, ...change })
      const next = bankViewReducer(view, { type: 'scopeChanged', scope })
      assert.deepEqual(next, { ...initialBankView(scope), showAll: true }, JSON.stringify(change))
    }
  })

  it('survives when the filters list the same questions', () => {
    const view = viewWith({ selected: new Set(['a']) })
    assert.equal(bankViewReducer(view, { type: 'scopeChanged', scope: view.scope }), view)
    assert.equal(
      bankScopeKey({ ...filters, categoryId: '', includeSubcategories: true }),
      bankScopeKey({ ...filters, categoryId: '' }),
    )
  })

  it('tells all, some and none of the visible questions apart', () => {
    assert.deepEqual(visibleSelection(['a', 'b'], new Set(['a', 'b', 'z'])), { all: true, some: false })
    assert.deepEqual(visibleSelection(['a', 'b'], new Set(['a'])), { all: false, some: true })
    assert.deepEqual(visibleSelection(['a', 'b'], new Set(['z'])), { all: false, some: false })
    assert.deepEqual(visibleSelection([], new Set(['z'])), { all: false, some: false })
  })

  it('toggles what is visible and leaves other pages alone', () => {
    const visibleIds = ['a', 'b']
    const some = viewWith({ selected: new Set(['a', 'z']) })
    const all = bankViewReducer(some, { type: 'visibleToggled', visibleIds })
    assert.deepEqual([...all.selected].sort(), ['a', 'b', 'z'])
    assert.deepEqual([...bankViewReducer(all, { type: 'visibleToggled', visibleIds }).selected], ['z'])
  })

  it('toggles one question', () => {
    const on = bankViewReducer(viewWith({}), { type: 'questionToggled', id: 'a' })
    assert.deepEqual([...on.selected], ['a'])
    assert.equal(bankViewReducer(on, { type: 'questionToggled', id: 'a' }).selected.size, 0)
  })
})

describe('bulk delete', () => {
  it('reports a batch that was deleted completely', () => {
    assert.deepEqual(summarizeBulkDelete(deletion(['a', 'b'])), {
      tone: 'success',
      messageKey: 'quiz.bank.bulkDeleted',
      deleted: 2,
      skipped: 0,
      inUse: 0,
      randomPool: 0,
    })
  })

  it('reports a partial batch with the reasons', () => {
    const summary = summarizeBulkDelete(
      deletion(
        ['a'],
        [
          { question_id: 'b', reason: 'question_in_use' },
          { question_id: 'c', reason: 'random_pool_shortage' },
          { question_id: 'd', reason: 'random_pool_shortage' },
        ],
      ),
    )
    assert.deepEqual(summary, {
      tone: 'warning',
      messageKey: 'quiz.bank.bulkDeletedPartly',
      deleted: 1,
      skipped: 3,
      inUse: 1,
      randomPool: 2,
    })
  })

  it('does not claim a success when everything was skipped', () => {
    const summary = summarizeBulkDelete(
      deletion([], [{ question_id: 'a', reason: 'question_in_use' }]),
    )
    assert.equal(summary.tone, 'warning')
    assert.equal(summary.messageKey, 'quiz.bank.bulkDeletedNone')
  })

  it('deselects what was deleted and marks what was skipped', () => {
    const view = viewWith({ selected: new Set(['a', 'b', 'c']) })
    const next = bankViewReducer(view, {
      type: 'bulkDeleted',
      result: deletion(['a', 'c'], [{ question_id: 'b', reason: 'question_in_use' }]),
    })
    assert.deepEqual([...next.selected], ['b'])
    assert.deepEqual([...next.skipped], [['b', 'question_in_use']])
    assert.equal(next.notice?.type, 'deleted')
  })
})
