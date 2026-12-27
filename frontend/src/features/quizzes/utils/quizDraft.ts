import type { SiteLocale } from '../../../core/i18n/index.ts'
import {
  invalidField,
  localInputToIso,
  parseDecimal,
  toLocalInput,
} from '../../activities/utils/format.ts'
import type {
  CreateQuizRequest,
  ExamMode,
  QuizDetail,
  QuizGradingMethod,
  ShowResultsMode,
  UpdateQuizRequest,
} from '../types.ts'

function isEnLocale(locale?: SiteLocale): boolean {
  if (locale !== undefined) {
    return locale === 'en'
  }
  return typeof document !== 'undefined' && document.documentElement.lang === 'en'
}

/** The settings of a quiz as the form holds them. Inputs keep their text. */
export interface QuizSettingsDraft {
  readonly instructions: string
  /** Minutes; empty for no limit. */
  readonly timeLimitMinutes: string
  readonly openAt: string
  readonly closeAt: string
  readonly maxAttempts: string
  readonly gradingMethod: QuizGradingMethod
  readonly examMode: ExamMode
  readonly showResultsMode: ShowResultsMode
  readonly maxScore: string
  readonly shuffleQuestions: boolean
  readonly shuffleOptions: boolean
  /** Only matters to a quiz with sub-tests. */
  readonly mixSections: boolean
}

export const EMPTY_QUIZ_SETTINGS: QuizSettingsDraft = {
  instructions: '',
  timeLimitMinutes: '60',
  openAt: '',
  closeAt: '',
  maxAttempts: '1',
  gradingMethod: 'highest',
  examMode: 'standard',
  showResultsMode: 'immediately',
  maxScore: '100',
  shuffleQuestions: false,
  shuffleOptions: false,
  mixSections: false,
}

export function settingsFromQuiz(quiz: QuizDetail): QuizSettingsDraft {
  return {
    instructions: quiz.instructions,
    timeLimitMinutes:
      quiz.time_limit_seconds === undefined
        ? ''
        : String(Math.round((quiz.time_limit_seconds / 60) * 100) / 100),
    openAt: toLocalInput(quiz.open_at),
    closeAt: toLocalInput(quiz.close_at),
    maxAttempts: String(quiz.max_attempts),
    gradingMethod: quiz.grading_method,
    examMode: quiz.exam_mode,
    showResultsMode: quiz.show_results_mode,
    maxScore: String(quiz.max_score),
    shuffleQuestions: quiz.shuffle_questions,
    shuffleOptions: quiz.shuffle_options,
    mixSections: quiz.mix_sections,
  }
}

function parseTimeLimit(input: string, locale?: SiteLocale): number | null {
  if (input.trim() === '') {
    return null
  }
  const minutes = parseDecimal(input)
  const seconds = minutes === null ? 0 : Math.round(minutes * 60)
  if (seconds < 1 || seconds > 365 * 24 * 3600) {
    throw invalidField(
      'time_limit_seconds',
      isEnLocale(locale)
        ? 'Enter a positive duration in minutes, or leave blank.'
        : 'Isi durasi positif dalam menit, atau kosongkan.',
    )
  }
  return seconds
}

/** Max attempts the server accepts; 0 means unlimited. */
export const UNLIMITED_ATTEMPTS = 0
export const MAX_ATTEMPTS_LIMIT = 100

function parseMaxAttempts(input: string, locale?: SiteLocale): number {
  const value = Number(input.trim())
  if (!Number.isInteger(value) || value < UNLIMITED_ATTEMPTS || value > MAX_ATTEMPTS_LIMIT) {
    throw invalidField(
      'max_attempts',
      isEnLocale(locale)
        ? 'Choose unlimited, or a whole number from 1 to 100.'
        : 'Pilih tak terbatas, atau bilangan bulat dari 1 sampai 100.',
    )
  }
  return value
}

function parseMaxScore(input: string, locale?: SiteLocale): number {
  const value = parseDecimal(input)
  if (value === null || value <= 0 || value > 9999.99) {
    throw invalidField(
      'max_score',
      isEnLocale(locale)
        ? 'Enter a maximum score greater than 0.'
        : 'Isi nilai maksimal lebih dari 0.',
    )
  }
  return value
}

function checkWindow(draft: QuizSettingsDraft, locale?: SiteLocale): void {
  if (draft.openAt !== '' && draft.closeAt !== '' && draft.closeAt < draft.openAt) {
    throw invalidField(
      'close_at',
      isEnLocale(locale)
        ? 'Closing time cannot be earlier than opening time.'
        : 'Waktu tutup tidak boleh lebih awal daripada waktu buka.',
    )
  }
}

export interface QuizBase {
  readonly title: string
  readonly summary: string
  readonly is_visible: boolean
}

export function toCreateQuiz(
  base: QuizBase,
  draft: QuizSettingsDraft,
  locale?: SiteLocale,
): CreateQuizRequest {
  checkWindow(draft, locale)
  const timeLimit = parseTimeLimit(draft.timeLimitMinutes, locale)
  return {
    ...base,
    instructions: draft.instructions,
    max_attempts: parseMaxAttempts(draft.maxAttempts, locale),
    grading_method: draft.gradingMethod,
    exam_mode: draft.examMode,
    shuffle_questions: draft.shuffleQuestions,
    shuffle_options: draft.shuffleOptions,
    mix_sections: draft.mixSections,
    show_results_mode: draft.showResultsMode,
    max_score: parseMaxScore(draft.maxScore, locale),
    ...(timeLimit !== null ? { time_limit_seconds: timeLimit } : {}),
    ...(draft.openAt !== '' ? { open_at: localInputToIso(draft.openAt, 'open_at', locale) } : {}),
    ...(draft.closeAt !== '' ? { close_at: localInputToIso(draft.closeAt, 'close_at', locale) } : {}),
  }
}

/** Undefined leaves a time unchanged, so that its seconds survive an edit. */
function changedTime(
  next: string,
  original: string,
  field: string,
  locale?: SiteLocale,
): string | null | undefined {
  if (next === original) {
    return undefined
  }
  return next === '' ? null : localInputToIso(next, field, locale)
}

/**
 * Only what changed: the title, summary and visibility also need
 * activity:manage, so they are left out when untouched.
 */
export function toUpdateQuiz(
  base: QuizBase,
  draft: QuizSettingsDraft,
  originalBase: QuizBase,
  original: QuizSettingsDraft,
  locale?: SiteLocale,
): UpdateQuizRequest {
  checkWindow(draft, locale)
  const openAt = changedTime(draft.openAt, original.openAt, 'open_at', locale)
  const closeAt = changedTime(draft.closeAt, original.closeAt, 'close_at', locale)
  const timeLimit =
    draft.timeLimitMinutes === original.timeLimitMinutes
      ? undefined
      : parseTimeLimit(draft.timeLimitMinutes, locale)
  return {
    ...(base.title !== originalBase.title ? { title: base.title } : {}),
    ...(base.summary !== originalBase.summary ? { summary: base.summary } : {}),
    ...(base.is_visible !== originalBase.is_visible ? { is_visible: base.is_visible } : {}),
    instructions: draft.instructions,
    max_attempts: parseMaxAttempts(draft.maxAttempts, locale),
    grading_method: draft.gradingMethod,
    exam_mode: draft.examMode,
    shuffle_questions: draft.shuffleQuestions,
    shuffle_options: draft.shuffleOptions,
    mix_sections: draft.mixSections,
    show_results_mode: draft.showResultsMode,
    max_score: parseMaxScore(draft.maxScore, locale),
    ...(timeLimit !== undefined ? { time_limit_seconds: timeLimit } : {}),
    ...(openAt !== undefined ? { open_at: openAt } : {}),
    ...(closeAt !== undefined ? { close_at: closeAt } : {}),
  }
}
