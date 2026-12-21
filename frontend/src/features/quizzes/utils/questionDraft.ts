import type { SiteLocale } from '../../../core/i18n/index.ts'
import { invalidField } from '../../activities/utils/format.ts'
import type {
  CreateQuestionRequest,
  MultiSelectScoring,
  Question,
  QuestionKind,
  QuestionPayload,
  UpdateQuestionRequest,
} from '../types.ts'
import { parsePoints } from './format.ts'
import { hasRichTextContent } from './questionCategories.ts'
import { checkWeightedOptions, weightInputsOf } from './weightedOptions.ts'
import type { WeightedOptionsProblem } from './weightedOptions.ts'

function isEnLocale(locale?: SiteLocale): boolean {
  if (locale !== undefined) {
    return locale === 'en'
  }
  return typeof document !== 'undefined' && document.documentElement.lang === 'en'
}

export interface OptionDraft {
  /** Stable within the question: answers refer to it. */
  readonly id: string
  readonly text: string
}

/** What the question form holds, for every kind. Inputs keep their text. */
export interface QuestionDraft {
  readonly categoryId: string
  readonly kind: QuestionKind
  readonly prompt: string
  readonly points: string
  readonly tags: string
  readonly options: readonly OptionDraft[]
  readonly correctOptionId: string | null
  readonly correctOptionIds: readonly string[]
  readonly scoring: MultiSelectScoring
  readonly correctAnswer: boolean | null
  /** One accepted answer per line. */
  readonly acceptedAnswers: string
  readonly caseSensitive: boolean
  readonly guidance: string
  readonly rubric: string
  readonly explanation: string
  /** weighted_mcq: the weight typed for each option, by option id. */
  readonly weights: Readonly<Record<string, string>>
  /** weighted_mcq: keep the authored order even when the quiz shuffles options. */
  readonly lockOptionOrder: boolean
}

export const MAX_OPTIONS = 50
const OPTION_ID = /^o(\d+)$/

/** An id unused by the given options: o1, o2, … */
export function nextOptionId(options: readonly OptionDraft[]): string {
  let highest = 0
  for (const option of options) {
    const match = OPTION_ID.exec(option.id)
    if (match?.[1] !== undefined) {
      highest = Math.max(highest, Number(match[1]))
    }
  }
  let candidate = highest + 1
  while (options.some((option) => option.id === `o${candidate}`)) {
    candidate += 1
  }
  return `o${candidate}`
}

export const EMPTY_QUESTION_DRAFT: QuestionDraft = {
  categoryId: '',
  kind: 'mcq',
  prompt: '',
  points: '1',
  tags: '',
  options: [
    { id: 'o1', text: '' },
    { id: 'o2', text: '' },
    { id: 'o3', text: '' },
    { id: 'o4', text: '' },
  ],
  correctOptionId: null,
  correctOptionIds: [],
  scoring: 'all_or_nothing',
  correctAnswer: null,
  acceptedAnswers: '',
  caseSensitive: false,
  guidance: '',
  rubric: '',
  explanation: '',
  weights: {},
  lockOptionOrder: false,
}

export function draftFromQuestion(question: Question): QuestionDraft {
  const payload = question.payload
  return {
    ...EMPTY_QUESTION_DRAFT,
    categoryId: question.category_id ?? '',
    kind: question.kind,
    prompt: question.prompt,
    points: String(question.default_points),
    tags: question.tags.join(', '),
    options: payload.options?.map((option) => ({ id: option.id, text: option.text })) ?? [
      ...EMPTY_QUESTION_DRAFT.options,
    ],
    correctOptionId: payload.correct_option_id ?? null,
    correctOptionIds: payload.correct_option_ids ?? [],
    scoring: payload.scoring ?? 'all_or_nothing',
    correctAnswer: payload.correct_answer ?? null,
    acceptedAnswers: (payload.accepted_answers ?? []).join('\n'),
    caseSensitive: payload.case_sensitive ?? false,
    guidance: payload.guidance ?? '',
    rubric: payload.rubric ?? '',
    explanation: payload.explanation ?? '',
    weights: weightInputsOf(payload.options),
    lockOptionOrder: payload.lock_option_order ?? false,
  }
}

function pointsOf(input: string, locale?: SiteLocale): number {
  const value = parsePoints(input)
  if (value === null) {
    throw invalidField(
      'default_points',
      isEnLocale(locale)
        ? 'Enter points above 0, up to 9999.99, with at most two decimal places.'
        : 'Isi poin di atas 0, paling besar 9999,99, dengan dua desimal.',
    )
  }
  return value
}

function parseTags(input: string): string[] {
  return input
    .split(',')
    .map((tag) => tag.trim())
    .filter((tag) => tag !== '')
}

/** The options that carry visible text or an inline image; blank HTML rows are dropped. */
function filledOptions(draft: QuestionDraft): OptionDraft[] {
  return draft.options.filter((option) => hasRichTextContent(option.text))
}

const WEIGHT_PROBLEM_MESSAGES: Readonly<
  Record<WeightedOptionsProblem, { readonly en: string; readonly id: string }>
> = {
  too_few: { en: 'Enter at least two answer options.', id: 'Tulis paling sedikit dua opsi jawaban.' },
  missing_weight: { en: 'Give every option a weight.', id: 'Isi bobot setiap opsi.' },
  invalid_weight: {
    en: 'Weights are numbers from 0 to 1000, with at most four decimal places.',
    id: 'Bobot berupa angka 0 sampai 1000, paling banyak empat desimal.',
  },
  all_zero: {
    en: 'At least one option needs a weight above 0.',
    id: 'Paling sedikit satu opsi harus berbobot di atas 0.',
  },
}

function toPayload(draft: QuestionDraft, locale?: SiteLocale): QuestionPayload {
  const isEn = isEnLocale(locale)
  const explanationField = hasRichTextContent(draft.explanation)
    ? { explanation: draft.explanation }
    : {}
  switch (draft.kind) {
    case 'mcq': {
      const options = filledOptions(draft)
      if (options.length < 2) {
        throw invalidField(
          'payload.options',
          isEn ? 'Enter at least two answer options.' : 'Tulis paling sedikit dua opsi jawaban.',
        )
      }
      const correct = draft.correctOptionId
      if (correct === null || !options.some((option) => option.id === correct)) {
        throw invalidField(
          'payload.correct_option_id',
          isEn ? 'Mark one correct option.' : 'Tandai satu opsi yang benar.',
        )
      }
      return { options, correct_option_id: correct, ...explanationField }
    }
    case 'multi_select': {
      const options = filledOptions(draft)
      if (options.length < 2) {
        throw invalidField(
          'payload.options',
          isEn ? 'Enter at least two answer options.' : 'Tulis paling sedikit dua opsi jawaban.',
        )
      }
      const correct = draft.correctOptionIds.filter((id) =>
        options.some((option) => option.id === id),
      )
      if (correct.length === 0) {
        throw invalidField(
          'payload.correct_option_ids',
          isEn ? 'Mark at least one correct option.' : 'Tandai paling sedikit satu opsi yang benar.',
        )
      }
      return { options, correct_option_ids: correct, scoring: draft.scoring, ...explanationField }
    }
    case 'weighted_mcq': {
      const checked = checkWeightedOptions(draft.options, draft.weights)
      if (!checked.ok) {
        const message = WEIGHT_PROBLEM_MESSAGES[checked.problem]
        throw invalidField('payload.options', isEn ? message.en : message.id)
      }
      return {
        options: checked.options,
        lock_option_order: draft.lockOptionOrder,
        ...explanationField,
      }
    }
    case 'true_false':
      if (draft.correctAnswer === null) {
        throw invalidField(
          'payload.correct_answer',
          isEn
            ? 'Choose whether this statement is true or false.'
            : 'Pilih apakah pernyataan ini benar atau salah.',
        )
      }
      return { correct_answer: draft.correctAnswer, ...explanationField }
    case 'short_answer': {
      const accepted = draft.acceptedAnswers
        .split('\n')
        .map((answer) => answer.trim())
        .filter((answer) => answer !== '')
      if (accepted.length === 0) {
        throw invalidField(
          'payload.accepted_answers',
          isEn
            ? 'Enter at least one accepted answer.'
            : 'Tulis paling sedikit satu jawaban yang diterima.',
        )
      }
      return { accepted_answers: accepted, case_sensitive: draft.caseSensitive, ...explanationField }
    }
    case 'essay':
      return {
        ...(hasRichTextContent(draft.guidance) ? { guidance: draft.guidance } : {}),
        ...(hasRichTextContent(draft.rubric) ? { rubric: draft.rubric } : {}),
        ...explanationField,
      }
  }
}

function checkPrompt(draft: QuestionDraft, locale?: SiteLocale): void {
  if (!hasRichTextContent(draft.prompt)) {
    throw invalidField('prompt', isEnLocale(locale) ? 'Enter the question prompt.' : 'Tulis pertanyaannya.')
  }
}

export function toCreateQuestion(draft: QuestionDraft, locale?: SiteLocale): CreateQuestionRequest {
  checkPrompt(draft, locale)
  return {
    ...(draft.categoryId !== '' ? { category_id: draft.categoryId } : {}),
    kind: draft.kind,
    prompt: draft.prompt,
    payload: toPayload(draft, locale),
    default_points: pointsOf(draft.points, locale),
    tags: parseTags(draft.tags),
  }
}

/** The whole question: a new payload replaces the old one. */
export function toUpdateQuestion(draft: QuestionDraft, locale?: SiteLocale): UpdateQuestionRequest {
  checkPrompt(draft, locale)
  return {
    ...(draft.categoryId !== '' ? { category_id: draft.categoryId } : {}),
    prompt: draft.prompt,
    payload: toPayload(draft, locale),
    default_points: pointsOf(draft.points, locale),
    tags: parseTags(draft.tags),
  }
}
