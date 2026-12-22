import assert from 'node:assert/strict'
import { describe, it } from 'node:test'
import type { QuestionCategory, QuizQuestion, QuizSlotInput } from '../types.ts'
import {
  appendSlots,
  attemptPage,
  attemptPages,
  canMoveSlot,
  compactPages,
  fixedSlotInput,
  groupByPage,
  moveSlot,
  moveSlotsToSection,
  remainingInPool,
  removeSlots,
  suggestedPoints,
  toSlotInput,
  totalPoints,
} from './quizSlots.ts'

function fixed(id: string, page: number): QuizSlotInput {
  return { ...fixedSlotInput(id, 1), page_number: page }
}

function inSection(id: string, page: number, sectionId: string | null): QuizSlotInput {
  return { ...fixed(id, page), section_id: sectionId }
}

const ids = (slots: readonly QuizSlotInput[]) => slots.map((slot) => slot.question_id)
const sectionIds = (slots: readonly QuizSlotInput[]) => slots.map((slot) => slot.section_id ?? null)
const pages = (slots: readonly QuizSlotInput[]) => slots.map((slot) => slot.page_number)

function category(id: string, parent?: string): QuestionCategory {
  return {
    id,
    course_id: 'c',
    name: id,
    description: '',
    position: 0,
    is_default: false,
    question_count: 0,
    created_at: '2026-01-01T00:00:00Z',
    updated_at: '2026-01-01T00:00:00Z',
    ...(parent !== undefined ? { parent_id: parent } : {}),
  }
}

function slot(overrides: Partial<QuizQuestion>): QuizQuestion {
  return {
    slot_type: 'fixed',
    position: 0,
    page_number: 1,
    points: 1,
    random_include_subcategories: false,
    ...overrides,
  }
}

describe('quiz slot helpers', () => {
  it('keeps a slot as the server listed it', () => {
    assert.deepEqual(
      toSlotInput(slot({ slot_type: 'random', random_category_id: 'alg', random_include_subcategories: true, points: 2, page_number: 3 })),
      { slot_type: 'random', random_category_id: 'alg', random_include_subcategories: true, points: 2, page_number: 3 },
    )
    assert.deepEqual(toSlotInput(slot({ question_id: 'q1', points: 1.5 })), {
      slot_type: 'fixed',
      question_id: 'q1',
      random_include_subcategories: false,
      points: 1.5,
      page_number: 1,
    })
  })

  it('groups consecutive items by page', () => {
    const groups = groupByPage([fixed('a', 1), fixed('b', 1), fixed('c', 3)], (item) => item.page_number ?? 1)
    assert.deepEqual(
      groups.map((group) => ({ page: group.page, indexes: group.items.map((entry) => entry.index) })),
      [
        { page: 1, indexes: [0, 1] },
        { page: 3, indexes: [2] },
      ],
    )
  })

  it('closes page gaps and keeps pages in order', () => {
    assert.deepEqual(pages(compactPages([fixed('a', 2), fixed('b', 5), fixed('c', 3), fixed('d', 9)])), [1, 2, 2, 3])
  })

  it('moves within a page by trading places, and across a page edge by changing page', () => {
    const list = [fixed('a', 1), fixed('b', 1), fixed('c', 2), fixed('d', 2)]
    const swapped = moveSlot(list, 0, 1)
    assert.deepEqual(ids(swapped), ['b', 'a', 'c', 'd'])
    assert.deepEqual(pages(swapped), [1, 1, 2, 2])

    const up = moveSlot(list, 2, -1)
    assert.deepEqual(ids(up), ['a', 'b', 'c', 'd'])
    assert.deepEqual(pages(up), [1, 1, 1, 2])

    const down = moveSlot(list, 1, 1)
    assert.deepEqual(pages(down), [1, 2, 2, 2])

    // A page left empty closes.
    assert.deepEqual(pages(moveSlot([fixed('a', 1), fixed('b', 2), fixed('c', 3)], 1, -1)), [1, 1, 2])
    // The ends stay put.
    assert.deepEqual(moveSlot(list, 0, -1), list)
    assert.deepEqual(moveSlot(list, 3, 1), list)
  })

  it('removes slots and appends new ones on the last page', () => {
    const list = [fixed('a', 1), fixed('b', 2), fixed('c', 3)]
    const removed = removeSlots(list, new Set([1]))
    assert.deepEqual(ids(removed), ['a', 'c'])
    assert.deepEqual(pages(removed), [1, 2])
    assert.deepEqual(pages(appendSlots(list, [fixed('d', 1)])), [1, 2, 3, 3])
    assert.deepEqual(pages(appendSlots([], [fixed('d', 4)])), [1])
  })

  it('keeps a slot in its sub-test when the list is saved', () => {
    assert.equal(toSlotInput(slot({ question_id: 'q1', section_id: 'twk' })).section_id, 'twk')
    assert.equal(
      toSlotInput(slot({ slot_type: 'random', random_category_id: 'alg', section_id: 'tiu' })).section_id,
      'tiu',
    )
    assert.equal('section_id' in toSlotInput(slot({ question_id: 'q1', section_id: null })), false)
  })

  it('adds slots last in their sub-test, without breaking the page order', () => {
    const order = ['twk', 'tiu', 'tkp']
    const list = [inSection('a', 1, 'twk'), inSection('b', 2, 'twk'), inSection('c', 3, 'tkp'), inSection('d', 4, null)]
    const added = [fixed('x', 9), fixed('y', 9)]

    const twk = appendSlots(list, added, { sectionId: 'twk', order })
    assert.deepEqual(ids(twk), ['a', 'b', 'x', 'y', 'c', 'd'])
    assert.deepEqual(pages(twk), [1, 2, 2, 2, 3, 4])
    assert.deepEqual(sectionIds(twk), ['twk', 'twk', 'twk', 'twk', 'tkp', null])

    // A sub-test without questions takes its place among the others.
    assert.deepEqual(ids(appendSlots(list, added, { sectionId: 'tiu', order })), ['a', 'b', 'x', 'y', 'c', 'd'])
    assert.deepEqual(ids(appendSlots([inSection('c', 1, 'tkp')], added, { sectionId: 'twk', order })), ['x', 'y', 'c'])

    const outside = appendSlots(list, added, { sectionId: null, order })
    assert.deepEqual(ids(outside), ['a', 'b', 'c', 'd', 'x', 'y'])
    // A sub-test deleted in the meantime.
    assert.deepEqual(sectionIds(appendSlots(list, added, { sectionId: 'gone', order })).slice(-2), [null, null])
  })

  it('moves slots within their sub-test only', () => {
    const list = [inSection('a', 1, 'twk'), inSection('b', 1, 'twk'), inSection('c', 1, 'tiu')]
    assert.equal(canMoveSlot(list, 0, 1), true)
    assert.equal(canMoveSlot(list, 1, 1), false)
    assert.equal(canMoveSlot(list, 2, -1), false)
    assert.equal(canMoveSlot(list, 0, -1), false)
    assert.deepEqual(moveSlot(list, 1, 1), list)
    assert.deepEqual(ids(moveSlot(list, 0, 1)), ['b', 'a', 'c'])
  })

  it('moves slots to another sub-test in their order', () => {
    const order = ['twk', 'tiu']
    const list = [inSection('a', 1, 'twk'), inSection('b', 2, 'twk'), inSection('c', 3, 'tiu'), inSection('d', 4, null)]
    const moved = moveSlotsToSection(list, new Set([0, 2, 3]), { sectionId: 'tiu', order })
    // "c" was there already and stays before the newcomers.
    assert.deepEqual(ids(moved), ['b', 'c', 'a', 'd'])
    assert.deepEqual(sectionIds(moved), ['twk', 'tiu', 'tiu', 'tiu'])
    assert.deepEqual(pages(moved), [1, 2, 2, 2])

    const out = moveSlotsToSection(list, new Set([0]), { sectionId: null, order })
    assert.deepEqual(ids(out), ['b', 'c', 'd', 'a'])
    assert.equal(out.at(-1)?.section_id, null)
  })

  it('offers what the questions of a pool are worth for random slots', () => {
    assert.equal(suggestedPoints([{ default_points: 5 }, { default_points: 5 }]), 5)
    assert.equal(suggestedPoints([{ default_points: 5 }, { default_points: 2 }]), 1)
    assert.equal(suggestedPoints([]), 1)
  })

  it('sums points without float noise', () => {
    assert.equal(totalPoints([{ points: 0.1 }, { points: 0.2 }]), 0.3)
  })

  it('puts attempt questions without a page on page 1', () => {
    assert.equal(attemptPage({}), 1)
    assert.equal(attemptPage({ page_number: 0 }), 1)
    assert.deepEqual(attemptPages([{ page_number: 2 }, {}, { page_number: 2 }, { page_number: 3 }]), [1, 2, 3])
  })

  it('estimates what a pool has left for more random slots', () => {
    const categories = [category('alg'), category('mat', 'alg'), category('geo')]
    const slots = [
      slot({ question_id: 'q1', question: { category_id: 'mat' } as QuizQuestion['question'] }),
      slot({ slot_type: 'random', random_category_id: 'mat' }),
      slot({ slot_type: 'random', random_category_id: 'geo' }),
    ]
    // Algebra with Matrices: the fixed question and the Matrices slot count.
    assert.equal(remainingInPool(5, slots, categories, 'alg', true), 3)
    // Algebra alone holds neither.
    assert.equal(remainingInPool(5, slots, categories, 'alg', false), 5)
    assert.equal(remainingInPool(1, slots, categories, 'mat', false), 0)
  })
})
