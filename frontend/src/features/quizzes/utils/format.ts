import type { StatusTone } from '../../../components/ui/index.ts'
import type { I18nContextValue, SiteLocale } from '../../../core/i18n/index.ts'
import { parseDecimal } from '../../activities/utils/format.ts'
import type {
  AnswerPayload,
  AttemptStatus,
  AttemptSummary,
  QuestionKind,
  ShowResultsMode,
  SubmitReason,
} from '../types.ts'

function resolveLocale(locale?: SiteLocale): SiteLocale {
  if (locale !== undefined) {
    return locale
  }
  if (typeof document !== 'undefined' && document.documentElement.lang === 'en') {
    return 'en'
  }
  return 'id'
}

const QUESTION_KIND_LABELS_ID: Readonly<Record<QuestionKind, string>> = {
  mcq: 'Pilihan ganda',
  multi_select: 'Pilihan ganda kompleks',
  true_false: 'Benar atau salah',
  short_answer: 'Isian singkat',
  essay: 'Esai',
  weighted_mcq: 'Pilihan ganda berbobot (TKP)',
}

const QUESTION_KIND_LABELS_EN: Readonly<Record<QuestionKind, string>> = {
  mcq: 'Multiple choice',
  multi_select: 'Multiple select',
  true_false: 'True or false',
  short_answer: 'Short answer',
  essay: 'Essay',
  weighted_mcq: 'Weighted multiple choice',
}

export const QUESTION_KIND_LABELS = QUESTION_KIND_LABELS_ID

export function getQuestionKindLabel(kind: QuestionKind, locale?: SiteLocale): string {
  return resolveLocale(locale) === 'en'
    ? QUESTION_KIND_LABELS_EN[kind]
    : QUESTION_KIND_LABELS_ID[kind]
}

const QUESTION_KIND_HINTS_ID: Readonly<Record<QuestionKind, string>> = {
  mcq: 'Satu jawaban benar dari beberapa opsi.',
  multi_select: 'Beberapa jawaban benar sekaligus.',
  true_false: 'Pernyataan yang benar atau salah.',
  short_answer: 'Jawaban pendek, dicocokkan otomatis.',
  essay: 'Jawaban panjang, dinilai pengajar.',
  weighted_mcq: 'Setiap opsi punya bobot; skor sesuai bobot pilihan.',
}

const QUESTION_KIND_HINTS_EN: Readonly<Record<QuestionKind, string>> = {
  mcq: 'One correct answer from several options.',
  multi_select: 'Multiple correct answers at once.',
  true_false: 'A statement that is either true or false.',
  short_answer: 'Short text response, automatically matched.',
  essay: 'Long written response, graded by instructor.',
  weighted_mcq: 'Every option has a weight; the score follows the chosen one.',
}

export const QUESTION_KIND_HINTS = QUESTION_KIND_HINTS_ID

export function getQuestionKindHint(kind: QuestionKind, locale?: SiteLocale): string {
  return resolveLocale(locale) === 'en'
    ? QUESTION_KIND_HINTS_EN[kind]
    : QUESTION_KIND_HINTS_ID[kind]
}

const ATTEMPT_STATUS_ID: Readonly<
  Record<AttemptStatus, { readonly label: string; readonly tone: StatusTone }>
> = {
  in_progress: { label: 'Sedang dikerjakan', tone: 'warning' },
  submitted: { label: 'Dikumpulkan', tone: 'neutral' },
  auto_submitted: { label: 'Dikumpulkan otomatis', tone: 'neutral' },
  grading: { label: 'Menunggu penilaian esai', tone: 'warning' },
  graded: { label: 'Sudah dinilai', tone: 'success' },
}

const ATTEMPT_STATUS_EN: Readonly<
  Record<AttemptStatus, { readonly label: string; readonly tone: StatusTone }>
> = {
  in_progress: { label: 'In progress', tone: 'warning' },
  submitted: { label: 'Submitted', tone: 'neutral' },
  auto_submitted: { label: 'Auto-submitted', tone: 'neutral' },
  grading: { label: 'Awaiting essay grading', tone: 'warning' },
  graded: { label: 'Graded', tone: 'success' },
}

export const ATTEMPT_STATUS = ATTEMPT_STATUS_ID

export function getAttemptStatusMeta(
  status: AttemptStatus,
  locale?: SiteLocale,
): { readonly label: string; readonly tone: StatusTone } {
  return resolveLocale(locale) === 'en' ? ATTEMPT_STATUS_EN[status] : ATTEMPT_STATUS_ID[status]
}

const SUBMIT_REASON_LABELS_ID: Readonly<Record<SubmitReason, string>> = {
  student: 'Dikumpulkan peserta',
  time_expired: 'Waktu habis',
  instructor: 'Diakhiri pengajar',
}

const SUBMIT_REASON_LABELS_EN: Readonly<Record<SubmitReason, string>> = {
  student: 'Submitted by student',
  time_expired: 'Time expired',
  instructor: 'Ended by instructor',
}

export const SUBMIT_REASON_LABELS = SUBMIT_REASON_LABELS_ID

export function getSubmitReasonLabel(reason: SubmitReason, locale?: SiteLocale): string {
  return resolveLocale(locale) === 'en'
    ? SUBMIT_REASON_LABELS_EN[reason]
    : SUBMIT_REASON_LABELS_ID[reason]
}

const RESULTS_MODE_LABELS_ID: Readonly<Record<ShowResultsMode, string>> = {
  immediately: 'Segera setelah dikumpulkan',
  after_close: 'Setelah kuis ditutup',
  never: 'Tidak ditampilkan kepada peserta',
}

const RESULTS_MODE_LABELS_EN: Readonly<Record<ShowResultsMode, string>> = {
  immediately: 'Immediately after submission',
  after_close: 'After the quiz closes',
  never: 'Do not show to students',
}

export const RESULTS_MODE_LABELS = RESULTS_MODE_LABELS_ID

export function getResultsModeLabel(mode: ShowResultsMode, locale?: SiteLocale): string {
  return resolveLocale(locale) === 'en'
    ? RESULTS_MODE_LABELS_EN[mode]
    : RESULTS_MODE_LABELS_ID[mode]
}

const FINAL_STATUSES: ReadonlySet<AttemptStatus> = new Set<AttemptStatus>([
  'submitted',
  'auto_submitted',
  'grading',
  'graded',
])

/** Whether the attempt no longer takes answers. */
export function isFinalStatus(status: AttemptStatus): boolean {
  return FINAL_STATUSES.has(status)
}

/** Whether an answer holds anything: an empty object clears a question. */
export function isAnswered(answer: AnswerPayload | undefined): boolean {
  if (answer === undefined) {
    return false
  }
  return (
    answer.option_id !== undefined ||
    (answer.option_ids !== undefined && answer.option_ids.length > 0) ||
    answer.value !== undefined ||
    (answer.text !== undefined && answer.text.trim() !== '')
  )
}

/** "1 jam 30 menit" / "1 hr 30 min"; seconds show only below a minute. */
export function formatDuration(totalSeconds: number, locale?: SiteLocale): string {
  const isEn = resolveLocale(locale) === 'en'
  if (totalSeconds < 60) {
    const secs = Math.max(0, Math.round(totalSeconds))
    return isEn ? `${secs} sec` : `${secs} detik`
  }
  const minutes = Math.round(totalSeconds / 60)
  const hours = Math.floor(minutes / 60)
  const rest = minutes % 60
  if (hours === 0) {
    return isEn ? `${minutes} min` : `${minutes} menit`
  }
  if (isEn) {
    return rest === 0 ? `${hours} hr` : `${hours} hr ${rest} min`
  }
  return rest === 0 ? `${hours} jam` : `${hours} jam ${rest} menit`
}

const pad = (value: number): string => String(value).padStart(2, '0')

/** A countdown as 1:04:09 or 04:09, rounded up so that zero means over. */
export function formatCountdown(milliseconds: number): string {
  const totalSeconds = Math.max(0, Math.ceil(milliseconds / 1000))
  const hours = Math.floor(totalSeconds / 3600)
  const minutes = Math.floor((totalSeconds % 3600) / 60)
  const seconds = totalSeconds % 60
  return hours > 0 ? `${hours}:${pad(minutes)}:${pad(seconds)}` : `${pad(minutes)}:${pad(seconds)}`
}

/** A countdown read aloud: "12 menit 5 detik" / "12 minutes 5 seconds". */
export function spokenCountdown(milliseconds: number, locale?: SiteLocale): string {
  const isEn = resolveLocale(locale) === 'en'
  const totalSeconds = Math.max(0, Math.ceil(milliseconds / 1000))
  const hours = Math.floor(totalSeconds / 3600)
  const minutes = Math.floor((totalSeconds % 3600) / 60)
  const seconds = totalSeconds % 60
  const parts = isEn
    ? [
        hours > 0 ? `${hours} ${hours === 1 ? 'hour' : 'hours'}` : '',
        minutes > 0 ? `${minutes} ${minutes === 1 ? 'minute' : 'minutes'}` : '',
        hours === 0 && seconds > 0 ? `${seconds} ${seconds === 1 ? 'second' : 'seconds'}` : '',
      ]
    : [
        hours > 0 ? `${hours} jam` : '',
        minutes > 0 ? `${minutes} menit` : '',
        hours === 0 && seconds > 0 ? `${seconds} detik` : '',
      ]
  const filtered = parts.filter((part) => part !== '')
  return filtered.length === 0 ? (isEn ? 'time expired' : 'habis') : filtered.join(' ')
}

/** Option letters for display: A, B, … Z, AA, AB, … */
export function optionLetter(index: number): string {
  let label = ''
  let rest = index
  do {
    label = String.fromCharCode(65 + (rest % 26)) + label
    rest = Math.floor(rest / 26) - 1
  } while (rest >= 0)
  return label
}

/** The page that runs an attempt, or shows its result once it is closed. */
export function attemptRoute(courseId: string, quizId: string, attemptId: string): string {
  return `/courses/${encodeURIComponent(courseId)}/quizzes/${encodeURIComponent(quizId)}/attempts/${encodeURIComponent(attemptId)}`
}

export const MAX_POINTS = 9999.99

/** Points as the server takes them: above 0, at most 9999.99, two decimals. */
export function parsePoints(input: string): number | null {
  if (!/^\d+(?:[.,]\d{1,2})?$/.test(input.trim())) {
    return null
  }
  const value = parseDecimal(input)
  return value === null || value <= 0 || value > MAX_POINTS ? null : value
}

/** The student behind an attempt; a deleted account still needs a name. */
export function participantLabel(
  attempt: Pick<AttemptSummary, 'user'>,
  t: I18nContextValue['t'],
): string {
  return attempt.user?.full_name ?? t('quiz.accountUnavailable')
}
