import type { AttemptQuestion, QuestionCategory, QuizQuestion, QuizSlotInput } from '../types.ts'
import { collectDescendantIds } from './questionCategories.ts'

/** Choices of the repaginate dialog; 0 puts every question on page 1. */
export const QUESTIONS_PER_PAGE_CHOICES: readonly number[] = [1, 2, 3, 5, 10, 0]

/** The server's limit on the slots of one quiz. */
export const MAX_QUIZ_SLOTS = 500

/** The quiz's slots in their listed order. */
export function orderedSlots(questions: readonly QuizQuestion[]): readonly QuizQuestion[] {
  return [...questions].sort((a, b) => a.position - b.position)
}

/** What PUT /quizzes/{id}/questions takes to keep a slot as it is, in its sub-test. */
export function toSlotInput(slot: QuizQuestion): QuizSlotInput {
  const section = typeof slot.section_id === 'string' ? { section_id: slot.section_id } : {}
  if (slot.slot_type === 'random') {
    return {
      slot_type: 'random',
      ...(slot.random_category_id !== undefined
        ? { random_category_id: slot.random_category_id }
        : {}),
      random_include_subcategories: slot.random_include_subcategories,
      points: slot.points,
      page_number: slot.page_number,
      ...section,
    }
  }
  return {
    slot_type: 'fixed',
    ...(slot.question_id !== undefined ? { question_id: slot.question_id } : {}),
    random_include_subcategories: false,
    points: slot.points,
    page_number: slot.page_number,
    ...section,
  }
}

/** A slot that asks one bank question. */
export function fixedSlotInput(questionId: string, points: number): QuizSlotInput {
  return { slot_type: 'fixed', question_id: questionId, random_include_subcategories: false, points }
}

export function toSlotInputs(slots: readonly QuizQuestion[]): QuizSlotInput[] {
  return slots.map(toSlotInput)
}

export interface PageGroup<T> {
  readonly page: number
  readonly items: readonly { readonly item: T; readonly index: number }[]
}

/** Consecutive items of one page, with each item's index in the whole list. */
export function groupByPage<T>(
  items: readonly T[],
  pageOf: (item: T) => number,
): readonly PageGroup<T>[] {
  const groups: { page: number; items: { item: T; index: number }[] }[] = []
  items.forEach((item, index) => {
    const page = Math.max(1, pageOf(item))
    const last = groups.at(-1)
    if (last !== undefined && last.page === page) {
      last.items.push({ item, index })
    } else {
      groups.push({ page, items: [{ item, index }] })
    }
  })
  return groups
}

function pageOfInput(slot: QuizSlotInput): number {
  return Math.max(1, slot.page_number ?? 1)
}

/** Numbers pages 1, 2, 3… in order, closing gaps and keeping them non-decreasing. */
export function compactPages(slots: readonly QuizSlotInput[]): QuizSlotInput[] {
  let page = 0
  let previous = 0
  return slots.map((slot) => {
    const own = Math.max(pageOfInput(slot), previous)
    if (own !== previous) {
      page += 1
      previous = own
    }
    return { ...slot, page_number: page }
  })
}

/** The sub-test of a slot; null outside any. */
function sectionOf(slot: Pick<QuizSlotInput, 'section_id'>): string | null {
  return slot.section_id ?? null
}

/** Whether a slot has a neighbour to move past: the arrows stay within a sub-test. */
export function canMoveSlot(
  slots: readonly Pick<QuizSlotInput, 'section_id'>[],
  index: number,
  step: -1 | 1,
): boolean {
  const current = slots[index]
  const neighbour = slots[index + step]
  return (
    current !== undefined && neighbour !== undefined && sectionOf(current) === sectionOf(neighbour)
  )
}

/**
 * Moves a slot one step up (-1) or down (+1) within its sub-test. At the edge
 * of a page the slot crosses into the neighbouring page instead of trading
 * places, so pages stay in order.
 */
export function moveSlot(
  slots: readonly QuizSlotInput[],
  index: number,
  step: -1 | 1,
): QuizSlotInput[] {
  const current = slots[index]
  const neighbour = slots[index + step]
  if (current === undefined || neighbour === undefined || !canMoveSlot(slots, index, step)) {
    return [...slots]
  }
  const next = [...slots]
  if (pageOfInput(neighbour) !== pageOfInput(current)) {
    next[index] = { ...current, page_number: pageOfInput(neighbour) }
    return compactPages(next)
  }
  next[index] = neighbour
  next[index + step] = current
  return next
}

/** The slots without the ones at the given indexes. */
export function removeSlots(
  slots: readonly QuizSlotInput[],
  indexes: ReadonlySet<number>,
): QuizSlotInput[] {
  return compactPages(slots.filter((_, index) => !indexes.has(index)))
}

/** Where slots go: a sub-test (null for none) among those of the quiz, in order. */
export interface SectionTarget {
  readonly sectionId: string | null
  /** Every sub-test of the quiz, in order; slots outside any come after them. */
  readonly order: readonly string[]
}

const NO_SECTIONS: SectionTarget = { sectionId: null, order: [] }

/**
 * New slots go last in their sub-test, on the page of the slot before them. In
 * a quiz without sub-tests that is the end of the last page. A sub-test that is
 * no longer there leaves them outside any.
 */
export function appendSlots(
  slots: readonly QuizSlotInput[],
  added: readonly QuizSlotInput[],
  { sectionId, order }: SectionTarget = NO_SECTIONS,
): QuizSlotInput[] {
  const target = sectionId !== null && order.includes(sectionId) ? sectionId : null
  const rankOf = (id: string | null) => {
    const at = id === null ? -1 : order.indexOf(id)
    return at < 0 ? order.length : at
  }
  const limit = rankOf(target)
  const end = slots.findLastIndex((slot) => rankOf(sectionOf(slot)) <= limit) + 1
  const beside = slots[end - 1] ?? slots[end]
  const page = beside === undefined ? 1 : pageOfInput(beside)
  return [
    ...slots.slice(0, end),
    ...added.map((slot) => ({
      ...slot,
      ...(order.length > 0 ? { section_id: target } : {}),
      page_number: page,
    })),
    ...slots.slice(end),
  ]
}

/** Puts the slots at the given indexes last in another sub-test, in their order. */
export function moveSlotsToSection(
  slots: readonly QuizSlotInput[],
  indexes: ReadonlySet<number>,
  target: SectionTarget,
): QuizSlotInput[] {
  const moving = (slot: QuizSlotInput, index: number) =>
    indexes.has(index) && sectionOf(slot) !== target.sectionId
  return compactPages(
    appendSlots(
      slots.filter((slot, index) => !moving(slot, index)),
      slots.filter(moving),
      target,
    ),
  )
}

/** The points to offer for random slots: what every question of the pool is worth, else 1. */
export function suggestedPoints(pool: readonly { readonly default_points: number }[]): number {
  const first = pool[0]?.default_points
  return first !== undefined && pool.every((question) => question.default_points === first)
    ? first
    : 1
}

export function totalPoints(slots: readonly { readonly points: number }[]): number {
  return Math.round(slots.reduce((sum, slot) => sum + slot.points, 0) * 100) / 100
}

/** The page of an attempt's question; attempts from before pages are on page 1. */
export function attemptPage(question: Pick<AttemptQuestion, 'page_number'>): number {
  return Math.max(1, question.page_number ?? 1)
}

/** The distinct pages of an attempt, in order. */
export function attemptPages(questions: readonly Pick<AttemptQuestion, 'page_number'>[]): number[] {
  return [...new Set(questions.map(attemptPage))].sort((a, b) => a - b)
}

/** The categories a random slot of `categoryId` draws from. */
export function poolCategoryIds(
  categories: readonly QuestionCategory[],
  categoryId: string,
  includeSubcategories: boolean,
): ReadonlySet<string> {
  return includeSubcategories ? collectDescendantIds(categories, categoryId) : new Set([categoryId])
}

/**
 * How many more random slots a pool can serve, as a hint: the bank's questions
 * in the pool, less the quiz's fixed questions from it and the random slots
 * already drawing from within it. The server checks the exact rule on save.
 */
export function remainingInPool(
  bankCount: number,
  slots: readonly QuizQuestion[],
  categories: readonly QuestionCategory[],
  categoryId: string,
  includeSubcategories: boolean,
): number {
  const pool = poolCategoryIds(categories, categoryId, includeSubcategories)
  let taken = 0
  for (const slot of slots) {
    if (slot.slot_type === 'fixed') {
      const category = slot.question?.category_id
      if (category !== undefined && pool.has(category)) {
        taken += 1
      }
    } else if (slot.random_category_id !== undefined) {
      const inner = poolCategoryIds(categories, slot.random_category_id, slot.random_include_subcategories)
      if ([...inner].every((id) => pool.has(id))) {
        taken += 1
      }
    }
  }
  return Math.max(0, bankCount - taken)
}
