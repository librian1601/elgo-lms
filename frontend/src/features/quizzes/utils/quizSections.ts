/*
 * The sub-tests of a quiz (such as TWK, TIU and TKP): grouping of questions,
 * totals and outcomes. Plain functions with type-only imports, so that Node
 * tests can load them.
 */
import type { TranslationKey } from '../../../core/i18n/locales/id.ts'
import type { AttemptSectionScore, QuizQuestion, QuizSection } from '../types.ts'

/** An item with its index in the whole list. */
export interface Indexed<T> {
  readonly item: T
  readonly index: number
}

/** The slots of one sub-test, or of none when `section` is null. */
export interface SlotBlock {
  readonly section: QuizSection | null
  readonly items: readonly Indexed<QuizQuestion>[]
}

export function orderedSections(sections: readonly QuizSection[]): readonly QuizSection[] {
  return [...sections].sort((a, b) => a.position - b.position)
}

/**
 * One block per sub-test in order, also for those still without questions,
 * then the slots outside any if there are some.
 */
export function groupSlotsBySection(
  slots: readonly QuizQuestion[],
  sections: readonly QuizSection[],
): readonly SlotBlock[] {
  const known = new Set(sections.map((section) => section.id))
  const indexed = slots.map((item, index) => ({ item, index }))
  const outside = indexed.filter(
    ({ item }) => typeof item.section_id !== 'string' || !known.has(item.section_id),
  )
  return [
    ...orderedSections(sections).map((section) => ({
      section,
      items: indexed.filter(({ item }) => item.section_id === section.id),
    })),
    ...(outside.length > 0 ? [{ section: null, items: outside }] : []),
  ]
}

const TITLE_BREAK = /\s+[–—-]\s+|:\s+|\s+\(/
const MAX_SHORT_TITLE = 16

/** "TWK" of "TWK — Tes Wawasan Kebangsaan"; a title without such a start stays whole. */
export function shortSectionTitle(title: string): string {
  const start = title.split(TITLE_BREAK)[0]?.trim() ?? ''
  return start !== '' && start.length <= MAX_SHORT_TITLE ? start : title
}

export interface MaxScoreTerm {
  /** Null for the questions outside any sub-test. */
  readonly sectionId: string | null
  readonly title: string
  readonly max: number
}

export interface MaxScoreSummary {
  readonly terms: readonly MaxScoreTerm[]
  readonly total: number
}

const round2 = (value: number): number => Math.round(value * 100) / 100

/** What the maximum score of a quiz with sub-tests adds up from. */
export function maxScoreSummary(
  sections: readonly QuizSection[],
  slots: readonly QuizQuestion[],
): MaxScoreSummary {
  const terms = groupSlotsBySection(slots, sections).map(({ section, items }) => ({
    sectionId: section?.id ?? null,
    title: section?.title ?? '',
    max:
      section?.effective_max_score ?? round2(items.reduce((sum, { item }) => sum + item.points, 0)),
  }))
  return { terms, total: round2(terms.reduce((sum, term) => sum + term.max, 0)) }
}

/** What the exam shows of a question's sub-test. */
export interface InSection {
  readonly section_id?: string | null
  readonly section_title?: string
}

/** The name of a question's sub-test; null outside any. */
export function sectionTitleOf(question: InSection): string | null {
  return typeof question.section_id === 'string' ? (question.section_title ?? '') : null
}

export interface NavigatorGroup<T> {
  readonly sectionId: string | null
  readonly title: string | null
  readonly items: readonly Indexed<T>[]
  readonly answered: number
}

/**
 * The numbers of the exam navigator under their sub-tests, in the order of the
 * exam. A quiz without sub-tests, or an attempt that mixes them (`mixed`),
 * gives a single group without a title.
 */
export function groupNavigatorItems<
  T extends { readonly sectionId: string | null; readonly sectionTitle: string | null; readonly mark: string },
>(items: readonly T[], mixed: boolean): readonly NavigatorGroup<T>[] {
  const groups: { sectionId: string | null; title: string | null; items: Indexed<T>[]; answered: number }[] = []
  items.forEach((item, index) => {
    const sectionId = mixed ? null : item.sectionId
    let group = groups.at(-1)
    if (group === undefined || group.sectionId !== sectionId) {
      group = { sectionId, title: mixed ? null : item.sectionTitle, items: [], answered: 0 }
      groups.push(group)
    }
    group.items.push({ item, index })
    if (item.mark !== 'unanswered') {
      group.answered += 1
    }
  })
  return groups
}

export interface PassOutcome {
  readonly label: TranslationKey
  readonly tone: 'success' | 'danger'
}

/** How a pass status reads; null when there is no passing score, or no result to show. */
export function passOutcome(passed: boolean | null | undefined): PassOutcome | null {
  if (passed === null || passed === undefined) {
    return null
  }
  return passed
    ? { label: 'quiz.sections.passed', tone: 'success' }
    : { label: 'quiz.sections.notPassed', tone: 'danger' }
}

/** "TWK 115/150", "TIU 140/175": every sub-test's score, short enough for a list. */
export function scoreSummary(
  scores: readonly AttemptSectionScore[],
  outsideLabel: string,
  format: (value: number) => string,
): readonly string[] {
  return scores.map((entry) => {
    const title = entry.section_id === null ? outsideLabel : shortSectionTitle(entry.title)
    return `${title} ${format(entry.score)}/${format(entry.max_score)}`
  })
}
