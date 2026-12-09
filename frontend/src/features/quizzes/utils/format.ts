import type { StatusTone } from '../../../components/ui/index.ts'
import { parseDecimal } from '../../activities/utils/format.ts'
import type {
  AnswerPayload,
  AttemptStatus,
  AttemptSummary,
  QuestionKind,
  ShowResultsMode,
  SubmitReason,
} from '../types.ts'

export const QUESTION_KIND_LABELS: Readonly<Record<QuestionKind, string>> = {
  mcq: 'Pilihan ganda',
  multi_select: 'Pilihan ganda kompleks',
  true_false: 'Benar atau salah',
  short_answer: 'Isian singkat',
  essay: 'Esai',
}

export const QUESTION_KIND_HINTS: Readonly<Record<QuestionKind, string>> = {
  mcq: 'Satu jawaban benar dari beberapa opsi.',
  multi_select: 'Beberapa jawaban benar sekaligus.',
  true_false: 'Pernyataan yang benar atau salah.',
  short_answer: 'Jawaban pendek, dicocokkan otomatis.',
  essay: 'Jawaban panjang, dinilai pengajar.',
}

export const ATTEMPT_STATUS: Readonly<
  Record<AttemptStatus, { readonly label: string; readonly tone: StatusTone }>
> = {
  in_progress: { label: 'Sedang dikerjakan', tone: 'warning' },
  submitted: { label: 'Dikumpulkan', tone: 'neutral' },
  auto_submitted: { label: 'Dikumpulkan otomatis', tone: 'neutral' },
  grading: { label: 'Menunggu penilaian esai', tone: 'warning' },
  graded: { label: 'Sudah dinilai', tone: 'success' },
}

export const SUBMIT_REASON_LABELS: Readonly<Record<SubmitReason, string>> = {
  student: 'Dikumpulkan peserta',
  time_expired: 'Waktu habis',
  instructor: 'Diakhiri pengajar',
}

export const RESULTS_MODE_LABELS: Readonly<Record<ShowResultsMode, string>> = {
  immediately: 'Segera setelah dikumpulkan',
  after_close: 'Setelah kuis ditutup',
  never: 'Tidak ditampilkan kepada peserta',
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

/** "1 jam 30 menit"; seconds show only below a minute. */
export function formatDuration(totalSeconds: number): string {
  if (totalSeconds < 60) {
    return `${Math.max(0, Math.round(totalSeconds))} detik`
  }
  const minutes = Math.round(totalSeconds / 60)
  const hours = Math.floor(minutes / 60)
  const rest = minutes % 60
  if (hours === 0) {
    return `${minutes} menit`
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

/** A countdown read aloud: "12 menit 5 detik". */
export function spokenCountdown(milliseconds: number): string {
  const totalSeconds = Math.max(0, Math.ceil(milliseconds / 1000))
  const hours = Math.floor(totalSeconds / 3600)
  const minutes = Math.floor((totalSeconds % 3600) / 60)
  const seconds = totalSeconds % 60
  const parts = [
    hours > 0 ? `${hours} jam` : '',
    minutes > 0 ? `${minutes} menit` : '',
    hours === 0 && seconds > 0 ? `${seconds} detik` : '',
  ].filter((part) => part !== '')
  return parts.length === 0 ? 'habis' : parts.join(' ')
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

export function participantLabel(attempt: Pick<AttemptSummary, 'user'>): string {
  return attempt.user?.full_name ?? 'Akun tidak tersedia'
}
