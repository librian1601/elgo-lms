import type {
  Feedback,
  FeedbackAnswer,
  FeedbackAnswerDraft,
  FeedbackAnswersDraft,
  FeedbackOptionDraft,
  FeedbackQuestion,
  FeedbackQuestionDraft,
  FeedbackQuestionInput,
  FeedbackQuestionKind,
  FeedbackQuestionList,
  FeedbackQuestionSummary,
  FeedbackSubmission,
  FeedbackSubmissionPage,
  FeedbackSummary,
} from './types.ts'

export const QUESTION_KINDS: readonly FeedbackQuestionKind[] = [
  'single_choice',
  'multi_choice',
  'rating',
  'short_text',
  'long_text',
  'label',
]

export const MIN_OPTIONS = 2
export const MAX_OPTIONS = 50
export const MIN_RATING_MAX = 2
export const MAX_RATING_MAX = 10
export const DEFAULT_RATING_MAX = 5
export const MAX_PROMPT_LENGTH = 2000
export const MAX_OPTION_LENGTH = 200
export const MAX_SHORT_TEXT_LENGTH = 500
export const MAX_LONG_TEXT_LENGTH = 10_000

function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === 'object' && value !== null && !Array.isArray(value)
}

function isListOf<T>(value: unknown, isItem: (item: unknown) => item is T): value is T[] {
  return Array.isArray(value) && value.every(isItem)
}

const isString = (value: unknown): value is string => typeof value === 'string'

export function isFeedbackQuestionKind(value: unknown): value is FeedbackQuestionKind {
  return QUESTION_KINDS.some((kind) => kind === value)
}

function isFeedbackOption(value: unknown): value is FeedbackQuestion['options'][number] {
  return isRecord(value) && isString(value['id']) && isString(value['label'])
}

export function isFeedbackQuestion(value: unknown): value is FeedbackQuestion {
  return (
    isRecord(value) &&
    isString(value['id']) &&
    typeof value['position'] === 'number' &&
    isFeedbackQuestionKind(value['kind']) &&
    isString(value['prompt']) &&
    typeof value['required'] === 'boolean' &&
    isListOf(value['options'], isFeedbackOption) &&
    (value['rating_max'] === undefined || typeof value['rating_max'] === 'number')
  )
}

export function isFeedbackQuestionList(value: unknown): value is FeedbackQuestionList {
  return isRecord(value) && isListOf(value['items'], isFeedbackQuestion)
}

export function isFeedback(value: unknown): value is Feedback {
  return (
    isRecord(value) &&
    isRecord(value['activity']) &&
    isString(value['activity']['id']) &&
    typeof value['anonymous'] === 'boolean' &&
    typeof value['allow_multiple'] === 'boolean' &&
    typeof value['show_summary_to_students'] === 'boolean' &&
    isListOf(value['questions'], isFeedbackQuestion) &&
    typeof value['is_open'] === 'boolean' &&
    typeof value['has_responded'] === 'boolean' &&
    typeof value['can_respond'] === 'boolean' &&
    typeof value['can_view_summary'] === 'boolean' &&
    typeof value['can_manage'] === 'boolean'
  )
}

function isFeedbackAnswer(value: unknown): value is FeedbackAnswer {
  return (
    isRecord(value) &&
    isString(value['question_id']) &&
    (value['option_ids'] === undefined || isListOf(value['option_ids'], isString)) &&
    (value['rating'] === undefined || typeof value['rating'] === 'number') &&
    (value['text'] === undefined || isString(value['text']))
  )
}

function isFeedbackSubmission(value: unknown): value is FeedbackSubmission {
  return (
    isRecord(value) &&
    isString(value['id']) &&
    (value['respondent'] === null ||
      (isRecord(value['respondent']) &&
        isString(value['respondent']['user_id']) &&
        isString(value['respondent']['full_name']))) &&
    (value['submitted_at'] === null || isString(value['submitted_at'])) &&
    isListOf(value['answers'], isFeedbackAnswer)
  )
}

export function isFeedbackSubmissionPage(value: unknown): value is FeedbackSubmissionPage {
  return (
    isRecord(value) &&
    isListOf(value['items'], isFeedbackSubmission) &&
    typeof value['total'] === 'number' &&
    typeof value['limit'] === 'number' &&
    typeof value['offset'] === 'number' &&
    typeof value['anonymous'] === 'boolean'
  )
}

function isOptionCount(
  value: unknown,
): value is NonNullable<FeedbackQuestionSummary['options']>[number] {
  return (
    isRecord(value) &&
    isString(value['option_id']) &&
    isString(value['label']) &&
    typeof value['count'] === 'number'
  )
}

function isRatingCount(
  value: unknown,
): value is NonNullable<FeedbackQuestionSummary['ratings']>[number] {
  return (
    isRecord(value) && typeof value['rating'] === 'number' && typeof value['count'] === 'number'
  )
}

function isQuestionSummary(value: unknown): value is FeedbackQuestionSummary {
  return (
    isRecord(value) &&
    isString(value['question_id']) &&
    isFeedbackQuestionKind(value['kind']) &&
    isString(value['prompt']) &&
    typeof value['answer_count'] === 'number' &&
    (value['options'] === undefined || isListOf(value['options'], isOptionCount)) &&
    (value['ratings'] === undefined || isListOf(value['ratings'], isRatingCount)) &&
    (value['average_rating'] === undefined || typeof value['average_rating'] === 'number') &&
    (value['texts'] === undefined || isListOf(value['texts'], isString))
  )
}

export function isFeedbackSummary(value: unknown): value is FeedbackSummary {
  return (
    isRecord(value) &&
    typeof value['anonymous'] === 'boolean' &&
    typeof value['response_count'] === 'number' &&
    isListOf(value['questions'], isQuestionSummary)
  )
}

export function hasOptions(kind: FeedbackQuestionKind): boolean {
  return kind === 'single_choice' || kind === 'multi_choice'
}

/** Numbers the questions; a label asks nothing, so it has no number. */
export function questionNumbers(
  questions: readonly Pick<FeedbackQuestion, 'id' | 'kind'>[],
): ReadonlyMap<string, number> {
  const numbers = new Map<string, number>()
  for (const question of questions) {
    if (question.kind !== 'label') {
      numbers.set(question.id, numbers.size + 1)
    }
  }
  return numbers
}

export type FeedbackWindowState = 'open' | 'not_open' | 'closed'

/** The server decides whether a survey is open; the clock only says why not. */
export function feedbackWindowState(
  feedback: Pick<Feedback, 'is_open' | 'open_at'>,
  nowMs: number,
): FeedbackWindowState {
  if (feedback.is_open) {
    return 'open'
  }
  return feedback.open_at !== null && Date.parse(feedback.open_at) > nowMs ? 'not_open' : 'closed'
}

/** Whether two `datetime-local` values leave no time to respond; blank is open-ended. */
export function closesBeforeOpening(openAt: string, closeAt: string): boolean {
  return openAt !== '' && closeAt !== '' && Date.parse(closeAt) <= Date.parse(openAt)
}

function isBlankAnswer(answer: FeedbackAnswerDraft | undefined): boolean {
  return (
    answer === undefined ||
    ((answer.optionIds ?? []).length === 0 &&
      answer.rating === undefined &&
      (answer.text ?? '').trim() === '')
  )
}

/** Whether leaving now would lose anything the participant filled in. */
export function hasAnswers(answers: FeedbackAnswersDraft): boolean {
  return Object.values(answers).some((answer) => !isBlankAnswer(answer))
}

export type ParsedAnswers =
  | { readonly ok: true; readonly answers: FeedbackAnswer[] }
  | { readonly ok: false; readonly missing: readonly string[] }

/**
 * Turns the form into a request body. Fails with the ids of the required
 * questions left blank, or with none when nothing at all was answered.
 */
export function parseAnswers(
  questions: readonly FeedbackQuestion[],
  drafts: FeedbackAnswersDraft,
): ParsedAnswers {
  const answers: FeedbackAnswer[] = []
  const missing: string[] = []
  for (const question of questions) {
    if (question.kind === 'label') {
      continue
    }
    const draft = drafts[question.id]
    if (draft === undefined || isBlankAnswer(draft)) {
      if (question.required) {
        missing.push(question.id)
      }
      continue
    }
    if (hasOptions(question.kind)) {
      answers.push({ question_id: question.id, option_ids: [...(draft.optionIds ?? [])] })
    } else if (question.kind === 'rating') {
      answers.push({ question_id: question.id, rating: draft.rating })
    } else {
      answers.push({ question_id: question.id, text: (draft.text ?? '').trim() })
    }
  }
  return missing.length > 0 || answers.length === 0 ? { ok: false, missing } : { ok: true, answers }
}

/** The bars of one question: its options, or its scores from 1 up. */
export function summaryBars(
  summary: FeedbackQuestionSummary,
): readonly { readonly key: string; readonly label: string; readonly count: number }[] {
  if (summary.options !== undefined) {
    return summary.options.map((option) => ({
      key: option.option_id,
      label: option.label,
      count: option.count,
    }))
  }
  return (summary.ratings ?? []).map((item) => ({
    key: String(item.rating),
    label: String(item.rating),
    count: item.count,
  }))
}

/** One answer as text, or null when the question was left blank. */
export function answerText(
  question: FeedbackQuestion,
  answers: readonly FeedbackAnswer[],
): string | null {
  const answer = answers.find((item) => item.question_id === question.id)
  if (answer === undefined) {
    return null
  }
  if (hasOptions(question.kind)) {
    const picked = new Set(answer.option_ids)
    const labels = question.options.filter((o) => picked.has(o.id)).map((o) => o.label)
    return labels.length > 0 ? labels.join(', ') : null
  }
  if (question.kind === 'rating') {
    return answer.rating !== undefined
      ? `${answer.rating}/${question.rating_max ?? DEFAULT_RATING_MAX}`
      : null
  }
  return answer.text !== undefined && answer.text !== '' ? answer.text : null
}

const BLANK_OPTIONS: readonly FeedbackOptionDraft[] = Object.freeze([
  { key: 'opt-default-1', label: '' },
  { key: 'opt-default-2', label: '' },
])

export const EMPTY_QUESTION_DRAFT: FeedbackQuestionDraft = Object.freeze({
  kind: 'single_choice',
  prompt: '',
  required: false,
  options: BLANK_OPTIONS,
  ratingMax: String(DEFAULT_RATING_MAX),
})

export function draftFromQuestion(question: FeedbackQuestion): FeedbackQuestionDraft {
  return {
    kind: question.kind,
    prompt: question.prompt,
    required: question.required,
    options:
      question.options.length > 0
        ? question.options.map((o) => ({ key: o.id, id: o.id, label: o.label }))
        : BLANK_OPTIONS,
    ratingMax: String(question.rating_max ?? DEFAULT_RATING_MAX),
  }
}

export type QuestionDraftProblem =
  | { readonly kind: 'prompt_required'; readonly field: 'prompt' }
  | { readonly kind: 'min_options'; readonly field: 'options' }
  | { readonly kind: 'empty_label'; readonly field: string; readonly number: number }

/** Checks the question form and keeps only what its kind uses. */
export function parseQuestionDraft(
  draft: FeedbackQuestionDraft,
):
  | { readonly ok: true; readonly input: FeedbackQuestionInput }
  | { readonly ok: false; readonly problem: QuestionDraftProblem } {
  const prompt = draft.prompt.trim()
  if (prompt === '') {
    return { ok: false, problem: { kind: 'prompt_required', field: 'prompt' } }
  }
  const base = {
    kind: draft.kind,
    prompt,
    required: draft.kind !== 'label' && draft.required,
  }
  if (draft.kind === 'rating') {
    return { ok: true, input: { ...base, rating_max: Number.parseInt(draft.ratingMax, 10) } }
  }
  if (!hasOptions(draft.kind)) {
    return { ok: true, input: base }
  }
  if (draft.options.length < MIN_OPTIONS) {
    return { ok: false, problem: { kind: 'min_options', field: 'options' } }
  }
  const blank = draft.options.findIndex((option) => option.label.trim() === '')
  if (blank !== -1) {
    return {
      ok: false,
      problem: { kind: 'empty_label', field: `options[${blank}].label`, number: blank + 1 },
    }
  }
  return {
    ok: true,
    input: {
      ...base,
      options: draft.options.map((option) => ({
        ...(option.id !== undefined ? { id: option.id } : {}),
        label: option.label.trim(),
      })),
    },
  }
}

/** Swaps an item with its neighbour; null when it is already at that end. */
export function moveItem<T>(items: readonly T[], index: number, offset: -1 | 1): readonly T[] | null {
  const next = [...items]
  const current = next[index]
  const target = next[index + offset]
  if (current === undefined || target === undefined) {
    return null
  }
  next[index] = target
  next[index + offset] = current
  return next
}
