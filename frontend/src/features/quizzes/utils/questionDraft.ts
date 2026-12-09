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

export interface OptionDraft {
  /** Stable within the question: answers refer to it. */
  readonly id: string
  readonly text: string
}

/** What the question form holds, for every kind. Inputs keep their text. */
export interface QuestionDraft {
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
}

export function draftFromQuestion(question: Question): QuestionDraft {
  const payload = question.payload
  return {
    ...EMPTY_QUESTION_DRAFT,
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
  }
}

function pointsOf(input: string): number {
  const value = parsePoints(input)
  if (value === null) {
    throw invalidField('default_points', 'Isi poin di atas 0, paling besar 9999,99, dengan dua desimal.')
  }
  return value
}

function parseTags(input: string): string[] {
  return input
    .split(',')
    .map((tag) => tag.trim())
    .filter((tag) => tag !== '')
}

/** The options that have a text; blank rows of the form are dropped. */
function filledOptions(draft: QuestionDraft): OptionDraft[] {
  return draft.options.filter((option) => option.text.trim() !== '')
}

function toPayload(draft: QuestionDraft): QuestionPayload {
  switch (draft.kind) {
    case 'mcq': {
      const options = filledOptions(draft)
      if (options.length < 2) {
        throw invalidField('payload.options', 'Tulis paling sedikit dua opsi jawaban.')
      }
      const correct = draft.correctOptionId
      if (correct === null || !options.some((option) => option.id === correct)) {
        throw invalidField('payload.correct_option_id', 'Tandai satu opsi yang benar.')
      }
      return { options, correct_option_id: correct }
    }
    case 'multi_select': {
      const options = filledOptions(draft)
      if (options.length < 2) {
        throw invalidField('payload.options', 'Tulis paling sedikit dua opsi jawaban.')
      }
      const correct = draft.correctOptionIds.filter((id) =>
        options.some((option) => option.id === id),
      )
      if (correct.length === 0) {
        throw invalidField('payload.correct_option_ids', 'Tandai paling sedikit satu opsi yang benar.')
      }
      return { options, correct_option_ids: correct, scoring: draft.scoring }
    }
    case 'true_false':
      if (draft.correctAnswer === null) {
        throw invalidField('payload.correct_answer', 'Pilih apakah pernyataan ini benar atau salah.')
      }
      return { correct_answer: draft.correctAnswer }
    case 'short_answer': {
      const accepted = draft.acceptedAnswers
        .split('\n')
        .map((answer) => answer.trim())
        .filter((answer) => answer !== '')
      if (accepted.length === 0) {
        throw invalidField('payload.accepted_answers', 'Tulis paling sedikit satu jawaban yang diterima.')
      }
      return { accepted_answers: accepted, case_sensitive: draft.caseSensitive }
    }
    case 'essay':
      return {
        ...(draft.guidance.trim() !== '' ? { guidance: draft.guidance } : {}),
        ...(draft.rubric.trim() !== '' ? { rubric: draft.rubric } : {}),
      }
  }
}

function checkPrompt(draft: QuestionDraft): void {
  if (draft.prompt.trim() === '') {
    throw invalidField('prompt', 'Tulis pertanyaannya.')
  }
}

export function toCreateQuestion(draft: QuestionDraft): CreateQuestionRequest {
  checkPrompt(draft)
  return {
    kind: draft.kind,
    prompt: draft.prompt,
    payload: toPayload(draft),
    default_points: pointsOf(draft.points),
    tags: parseTags(draft.tags),
  }
}

/** The whole question: a new payload replaces the old one. */
export function toUpdateQuestion(draft: QuestionDraft): UpdateQuestionRequest {
  checkPrompt(draft)
  return {
    prompt: draft.prompt,
    payload: toPayload(draft),
    default_points: pointsOf(draft.points),
    tags: parseTags(draft.tags),
  }
}
