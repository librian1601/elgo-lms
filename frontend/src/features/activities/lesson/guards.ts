import type {
  Lesson,
  LessonAttempt,
  LessonAttemptDetail,
  LessonAttemptPage,
  LessonAttemptRow,
  LessonAttemptStep,
  LessonBranch,
  LessonBranchDraft,
  LessonBranchInput,
  LessonGradingMethod,
  LessonJumpType,
  LessonPage,
  LessonPageDraft,
  LessonPageInput,
  LessonPageList,
  LessonPageType,
  LessonPlayPage,
  LessonPlayState,
  LessonQuestionType,
  LessonReviewPage,
  LessonStepInput,
  LessonStepResult,
  TrueFalseLabels,
} from './types.ts'

export const GRADING_METHODS: readonly LessonGradingMethod[] = ['highest', 'latest', 'average']
export const PAGE_TYPES: readonly LessonPageType[] = ['content', 'mcq', 'true_false', 'short_text']
export const JUMP_TYPES: readonly LessonJumpType[] = [
  'next_page',
  'previous_page',
  'this_page',
  'end_of_lesson',
  'specific_page',
]

export const MAX_ATTEMPTS_LIMIT = 1000
export const MAX_PAGES = 200
export const MAX_PAGE_TITLE = 200
export const MAX_BRANCH_LABEL = 500
export const MAX_ANSWER_LENGTH = 500
export const MAX_BRANCH_SCORE = 1000
const MIN_CHOICES = 2
const MAX_CHOICES = 10
const MAX_BRANCHES = 20

const QUESTION_TYPES: readonly LessonQuestionType[] = ['mcq', 'true_false', 'short_text']

function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === 'object' && value !== null && !Array.isArray(value)
}

function isListOf<T>(value: unknown, isItem: (item: unknown) => item is T): value is T[] {
  return Array.isArray(value) && value.every(isItem)
}

const isString = (value: unknown): value is string => typeof value === 'string'
const isNumber = (value: unknown): value is number => typeof value === 'number'
const isBoolean = (value: unknown): value is boolean => typeof value === 'boolean'

function isNullable<T>(
  value: unknown,
  check: (item: unknown) => item is T,
): value is T | null {
  return value === null || check(value)
}

function isGradingMethod(value: unknown): value is LessonGradingMethod {
  return GRADING_METHODS.some((method) => method === value)
}

function isJumpType(value: unknown): value is LessonJumpType {
  return JUMP_TYPES.some((jump) => jump === value)
}

/** Whether `kind` and `question_type` belong together. */
function hasPageKind(value: Record<string, unknown>): boolean {
  return value['kind'] === 'content'
    ? value['question_type'] === undefined
    : value['kind'] === 'question' &&
        QUESTION_TYPES.some((type) => type === value['question_type'])
}

function isLessonAttempt(value: unknown): value is LessonAttempt {
  return (
    isRecord(value) &&
    isString(value['id']) &&
    isNumber(value['attempt_number']) &&
    (value['status'] === 'in_progress' || value['status'] === 'completed') &&
    isNumber(value['step_count']) &&
    isNumber(value['earned_points']) &&
    isNumber(value['max_points']) &&
    isNullable(value['score'], isNumber) &&
    isString(value['started_at']) &&
    isNullable(value['completed_at'], isString)
  )
}

export function isLesson(value: unknown): value is Lesson {
  return (
    isRecord(value) &&
    isRecord(value['activity']) &&
    isString(value['activity']['id']) &&
    isNumber(value['max_score']) &&
    isNullable(value['max_attempts'], isNumber) &&
    isBoolean(value['allow_review']) &&
    isGradingMethod(value['grading_method']) &&
    isNullable(value['open_at'], isString) &&
    isNullable(value['close_at'], isString) &&
    isNumber(value['page_count']) &&
    isBoolean(value['is_open']) &&
    isBoolean(value['can_manage']) &&
    isBoolean(value['can_start']) &&
    isNullable(value['attempts_left'], isNumber) &&
    isNullable(value['final_score'], isNumber) &&
    isListOf(value['attempts'], isLessonAttempt)
  )
}

function isLessonBranch(value: unknown): value is LessonBranch {
  return (
    isRecord(value) &&
    isString(value['id']) &&
    isString(value['label']) &&
    isNullable(value['answer_text'], isString) &&
    isString(value['response_html']) &&
    isBoolean(value['is_correct']) &&
    isNumber(value['score']) &&
    isJumpType(value['jump_type']) &&
    isNullable(value['jump_target_page_id'], isString)
  )
}

export function isLessonPage(value: unknown): value is LessonPage {
  return (
    isRecord(value) &&
    isString(value['id']) &&
    isNumber(value['position']) &&
    hasPageKind(value) &&
    isString(value['title']) &&
    isString(value['body_html']) &&
    isListOf(value['branches'], isLessonBranch) &&
    isNumber(value['answer_count'])
  )
}

export function isLessonPageList(value: unknown): value is LessonPageList {
  return isRecord(value) && isListOf(value['items'], isLessonPage)
}

function isPlayChoice(value: unknown): value is LessonPlayPage['choices'][number] {
  return isRecord(value) && isString(value['id']) && isString(value['label'])
}

function isPlayPage(value: unknown): value is LessonPlayPage {
  return (
    isRecord(value) &&
    isString(value['id']) &&
    hasPageKind(value) &&
    isString(value['title']) &&
    isString(value['body_html']) &&
    isListOf(value['choices'], isPlayChoice)
  )
}

export function isLessonPlayState(value: unknown): value is LessonPlayState {
  return (
    isRecord(value) &&
    isLessonAttempt(value['attempt']) &&
    isNumber(value['page_count']) &&
    isNumber(value['pages_done']) &&
    // An attempt under way is always on a page, and a completed one never is.
    (value['attempt'].status === 'completed'
      ? value['page'] === undefined
      : isPlayPage(value['page']))
  )
}

export function isLessonStepResult(value: unknown): value is LessonStepResult {
  return (
    isRecord(value) &&
    isNullable(value['is_correct'], isBoolean) &&
    isNumber(value['points_awarded']) &&
    isNumber(value['points_possible']) &&
    isString(value['response_html']) &&
    isBoolean(value['step_limit_reached']) &&
    isLessonPlayState(value['state'])
  )
}

function isParticipant(value: unknown): value is LessonAttemptRow['participant'] {
  return (
    isRecord(value) &&
    isString(value['user_id']) &&
    isString(value['full_name']) &&
    (value['email'] === undefined || isString(value['email']))
  )
}

function isReviewPage(value: unknown): value is LessonReviewPage {
  return (
    isRecord(value) &&
    isString(value['id']) &&
    isNumber(value['position']) &&
    hasPageKind(value) &&
    isString(value['title']) &&
    isString(value['body_html'])
  )
}

function isAttemptStep(value: unknown): value is LessonAttemptStep {
  return (
    isRecord(value) &&
    isString(value['id']) &&
    isNumber(value['step_order']) &&
    isString(value['page_id']) &&
    isNullable(value['answer_text'], isString) &&
    isNullable(value['is_correct'], isBoolean) &&
    isNumber(value['points_awarded']) &&
    isNumber(value['points_possible']) &&
    isString(value['response_html'])
  )
}

export function isLessonAttemptDetail(value: unknown): value is LessonAttemptDetail {
  return (
    isRecord(value) &&
    isLessonAttempt(value['attempt']) &&
    (value['participant'] === undefined || isParticipant(value['participant'])) &&
    isListOf(value['pages'], isReviewPage) &&
    isListOf(value['steps'], isAttemptStep)
  )
}

function isAttemptRow(value: unknown): value is LessonAttemptRow {
  return (
    isRecord(value) &&
    isLessonAttempt(value['attempt']) &&
    isParticipant(value['participant']) &&
    isNullable(value['final_score'], isNumber)
  )
}

export function isLessonAttemptPage(value: unknown): value is LessonAttemptPage {
  return (
    isRecord(value) &&
    isListOf(value['items'], isAttemptRow) &&
    isNumber(value['total']) &&
    isNumber(value['limit']) &&
    isNumber(value['offset']) &&
    isRecord(value['stats']) &&
    isNumber(value['stats']['participant_count']) &&
    isNumber(value['stats']['attempt_count']) &&
    isNumber(value['stats']['completed_count']) &&
    isNullable(value['stats']['average_score'], isNumber) &&
    isNullable(value['stats']['highest_score'], isNumber)
  )
}

// ---- settings ----

/** Blank allows any number of attempts, which is null. */
export function parseMaxAttempts(
  raw: string,
): { readonly ok: true; readonly value: number | null } | { readonly ok: false } {
  const text = raw.trim()
  if (text === '') {
    return { ok: true, value: null }
  }
  const value = /^\d{1,4}$/.test(text) ? Number.parseInt(text, 10) : 0
  return value >= 1 && value <= MAX_ATTEMPTS_LIMIT ? { ok: true, value } : { ok: false }
}

// ---- pages ----

export function pageType(page: Pick<LessonPage, 'kind' | 'question_type'>): LessonPageType {
  return page.question_type ?? 'content'
}

/** How many branches the form of a page type takes. */
export function branchLimits(type: LessonPageType): { readonly min: number; readonly max: number } {
  switch (type) {
    case 'content':
      return { min: 0, max: MAX_BRANCHES }
    case 'mcq':
      return { min: MIN_CHOICES, max: MAX_CHOICES }
    case 'true_false':
      return { min: 2, max: 2 }
    case 'short_text':
      return { min: 1, max: MAX_BRANCHES }
  }
}

export type JumpSummary =
  | { readonly kind: 'next' | 'previous' | 'this' | 'end' | 'missing' }
  | { readonly kind: 'page'; readonly number: number; readonly title: string }

/** Where a branch leads, in the terms of the page list. */
export function summarizeJump(
  branch: Pick<LessonBranch, 'jump_type' | 'jump_target_page_id'>,
  pages: readonly Pick<LessonPage, 'id' | 'title'>[],
): JumpSummary {
  switch (branch.jump_type) {
    case 'next_page':
      return { kind: 'next' }
    case 'previous_page':
      return { kind: 'previous' }
    case 'this_page':
      return { kind: 'this' }
    case 'end_of_lesson':
      return { kind: 'end' }
    case 'specific_page': {
      const index = pages.findIndex((page) => page.id === branch.jump_target_page_id)
      const target = pages[index]
      return target === undefined
        ? { kind: 'missing' }
        : { kind: 'page', number: index + 1, title: target.title }
    }
  }
}

// ---- page form ----

const NEW_BRANCH: Omit<LessonBranchDraft, 'key'> = {
  label: '',
  answerText: '',
  anyOther: false,
  responseHtml: '',
  isCorrect: false,
  score: '0',
  jumpType: 'next_page',
  jumpTargetId: '',
}

/** A blank branch. A wrong answer asks the question again unless told otherwise. */
export function newBranch(key: string, type: LessonPageType): LessonBranchDraft {
  return { ...NEW_BRANCH, key, jumpType: type === 'content' ? 'next_page' : 'this_page' }
}

/** The branches a page of the type starts with. */
export function initialBranches(
  type: LessonPageType,
  labels: TrueFalseLabels,
): readonly LessonBranchDraft[] {
  const right: LessonBranchDraft = {
    ...NEW_BRANCH,
    key: `${type}-1`,
    isCorrect: true,
    score: '1',
  }
  switch (type) {
    case 'content':
      return []
    case 'mcq':
      return [right, newBranch('mcq-2', type)]
    case 'true_false':
      return [
        { ...right, label: labels.true },
        { ...newBranch('true_false-2', type), label: labels.false },
      ]
    case 'short_text':
      return [right, { ...newBranch('short_text-2', type), anyOther: true }]
  }
}

export function emptyPageDraft(): LessonPageDraft {
  return { type: 'content', title: '', bodyHtml: '', branches: [] }
}

export function draftFromPage(page: LessonPage): LessonPageDraft {
  const type = pageType(page)
  return {
    type,
    title: page.title,
    bodyHtml: page.body_html,
    branches: page.branches.map((branch) => ({
      key: branch.id,
      id: branch.id,
      label: branch.label,
      answerText: branch.answer_text ?? '',
      anyOther: type === 'short_text' && branch.answer_text === null,
      responseHtml: branch.response_html,
      isCorrect: branch.is_correct,
      score: String(branch.score),
      jumpType: branch.jump_type,
      jumpTargetId: branch.jump_target_page_id ?? '',
    })),
  }
}

/**
 * Marks a branch right or wrong. Its points follow, unless the teacher chose
 * other ones; a true/false question has exactly one right answer.
 */
export function markCorrect(
  branches: readonly LessonBranchDraft[],
  key: string,
  correct: boolean,
  exclusive: boolean,
): readonly LessonBranchDraft[] {
  return branches.map((branch) => {
    const next = branch.key === key ? correct : exclusive && correct ? false : branch.isCorrect
    if (next === branch.isCorrect) {
      return branch
    }
    const untouched = branch.score.trim() === '' || branch.score.trim() === (next ? '0' : '1')
    return { ...branch, isCorrect: next, score: untouched ? (next ? '1' : '0') : branch.score }
  })
}

/** Points as typed, with a comma or a point before at most two decimals. */
export function parsePoints(raw: string): number | null {
  const text = raw.trim().replace(',', '.')
  if (text === '') {
    return 0
  }
  if (!/^\d{1,4}(\.\d{1,2})?$/.test(text)) {
    return null
  }
  const value = Number(text)
  return value <= MAX_BRANCH_SCORE ? value : null
}

export type PageDraftProblem =
  | {
      readonly kind:
        | 'title_required'
        | 'min_choices'
        | 'no_answers'
        | 'no_correct'
        | 'one_correct'
        | 'duplicate_answer'
      readonly field: string
    }
  | {
      readonly kind: 'label_required' | 'answer_required' | 'invalid_score' | 'target_required'
      readonly field: string
      /** The position of the branch, from 1. */
      readonly number: number
    }

/** The name of a field of the branch at `index`, in the page form. */
export function branchField(index: number, field: 'label' | 'answer' | 'score' | 'target'): string {
  return `branches[${index}].${field}`
}

const foldAnswer = (answer: string): string => answer.trim().replace(/\s+/g, ' ').toLowerCase()

function branchProblem(
  branch: LessonBranchDraft,
  index: number,
  type: LessonPageType,
): PageDraftProblem | null {
  const number = index + 1
  if (type === 'short_text') {
    if (!branch.anyOther && branch.answerText.trim() === '') {
      return { kind: 'answer_required', field: branchField(index, 'answer'), number }
    }
  } else if (branch.label.trim() === '') {
    return { kind: 'label_required', field: branchField(index, 'label'), number }
  }
  if (type !== 'content' && parsePoints(branch.score) === null) {
    return { kind: 'invalid_score', field: branchField(index, 'score'), number }
  }
  if (branch.jumpType === 'specific_page' && branch.jumpTargetId === '') {
    return { kind: 'target_required', field: branchField(index, 'target'), number }
  }
  return null
}

function groupProblem(draft: LessonPageDraft): PageDraftProblem | null {
  const { type, branches } = draft
  if (branches.length < branchLimits(type).min) {
    return { kind: type === 'short_text' ? 'no_answers' : 'min_choices', field: 'branches' }
  }
  const correct = branches.filter((branch) => branch.isCorrect).length
  if (type === 'mcq' && correct === 0) {
    return { kind: 'no_correct', field: 'branches' }
  }
  if (type === 'true_false' && correct !== 1) {
    return { kind: 'one_correct', field: 'branches' }
  }
  if (type === 'short_text') {
    const answers = branches.map((b) => (b.anyOther ? '' : foldAnswer(b.answerText)))
    if (new Set(answers).size !== answers.length) {
      return { kind: 'duplicate_answer', field: 'branches' }
    }
  }
  return null
}

function toBranchInput(branch: LessonBranchDraft, type: LessonPageType): LessonBranchInput {
  const question = type !== 'content'
  return {
    ...(branch.id !== undefined ? { id: branch.id } : {}),
    label: branch.label.trim(),
    ...(type === 'short_text'
      ? { answer_text: branch.anyOther ? null : branch.answerText.trim() }
      : {}),
    response_html: branch.responseHtml,
    is_correct: question && branch.isCorrect,
    score: question ? (parsePoints(branch.score) ?? 0) : 0,
    jump_type: branch.jumpType,
    jump_target_page_id: branch.jumpType === 'specific_page' ? branch.jumpTargetId : null,
  }
}

/** Checks the page form and keeps only what its type uses. */
export function parsePageDraft(
  draft: LessonPageDraft,
):
  | { readonly ok: true; readonly input: LessonPageInput }
  | { readonly ok: false; readonly problem: PageDraftProblem } {
  const title = draft.title.trim()
  if (title === '') {
    return { ok: false, problem: { kind: 'title_required', field: 'title' } }
  }
  for (const [index, branch] of draft.branches.entries()) {
    const problem = branchProblem(branch, index, draft.type)
    if (problem !== null) {
      return { ok: false, problem }
    }
  }
  const problem = groupProblem(draft)
  if (problem !== null) {
    return { ok: false, problem }
  }
  return {
    ok: true,
    input: {
      ...(draft.type === 'content'
        ? { kind: 'content' as const }
        : { kind: 'question' as const, question_type: draft.type }),
      title,
      body_html: draft.bodyHtml,
      branches: draft.branches.map((branch) => toBranchInput(branch, draft.type)),
    },
  }
}

// ---- taking a lesson ----

export type StartBlocker = 'not_open' | 'closed' | 'no_pages' | 'exhausted' | 'participants_only'

/** Why the caller cannot start or resume; the server decides, this only explains. */
export function startBlocker(lesson: Lesson, nowMs: number): StartBlocker | null {
  if (lesson.can_start) {
    return null
  }
  if (!lesson.is_open) {
    return lesson.open_at !== null && Date.parse(lesson.open_at) > nowMs ? 'not_open' : 'closed'
  }
  if (lesson.page_count === 0) {
    return 'no_pages'
  }
  return lesson.attempts_left === 0 ? 'exhausted' : 'participants_only'
}

/** Pages been through, as a percentage. Jumps may skip some, so only the end is 100. */
export function playProgress(state: LessonPlayState): number {
  if (state.attempt.status === 'completed') {
    return 100
  }
  if (state.page_count <= 0) {
    return 0
  }
  return Math.min(99, Math.round((state.pages_done / state.page_count) * 100))
}

/** What the participant gives for a page: a choice, a typed answer, or neither. */
export type LessonAnswerDraft =
  | { readonly kind: 'choice'; readonly branchId: string }
  | { readonly kind: 'text'; readonly text: string }
  | { readonly kind: 'continue' }

/** The request for the current page, or null while the answer is missing. */
export function toStepInput(
  state: LessonPlayState,
  answer: LessonAnswerDraft,
): LessonStepInput | null {
  const { page } = state
  if (page === undefined) {
    return null
  }
  const base = { page_id: page.id, step: state.attempt.step_count + 1 }
  switch (answer.kind) {
    case 'choice':
      return page.choices.some((choice) => choice.id === answer.branchId)
        ? { ...base, branch_id: answer.branchId }
        : null
    case 'text': {
      const text = answer.text.trim()
      return text === '' ? null : { ...base, answer_text: text }
    }
    case 'continue':
      return base
  }
}

/** Whether a step has something to show before the next page. */
export function hasStepFeedback(result: LessonStepResult): boolean {
  return result.is_correct !== null || result.response_html.trim() !== '' || result.step_limit_reached
}

export type AfterStep = 'next' | 'again' | 'result'

/** What follows the step taken on `pageId`. */
export function afterStep(result: LessonStepResult, pageId: string): AfterStep {
  if (result.state.page === undefined) {
    return 'result'
  }
  return result.state.page.id === pageId ? 'again' : 'next'
}

/** Joins the steps of an attempt with their pages; `first` marks the first visit. */
export function stepsWithPages(
  detail: Pick<LessonAttemptDetail, 'pages' | 'steps'>,
): readonly {
  readonly step: LessonAttemptStep
  readonly page: LessonReviewPage | undefined
  readonly first: boolean
}[] {
  const pages = new Map(detail.pages.map((page) => [page.id, page]))
  const seen = new Set<string>()
  return detail.steps.map((step) => {
    const first = !seen.has(step.page_id)
    seen.add(step.page_id)
    return { step, page: pages.get(step.page_id), first }
  })
}
