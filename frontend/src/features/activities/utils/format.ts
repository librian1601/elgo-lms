import { ApiError } from '../../../api/types.ts'
import type { Activity, Assignment, Submission, SubmissionType } from '../types.ts'

/** Server limit for any uploaded file. */
export const MAX_UPLOAD_BYTES = 25 * 1024 * 1024
export const BYTES_PER_MB = 1024 * 1024

export const SUBMISSION_TYPE_LABELS: Readonly<Record<SubmissionType, string>> = {
  text: 'Teks',
  file: 'File',
  both: 'Teks dan/atau file',
}

export function activityKindLabel(activity: Pick<Activity, 'kind' | 'resource'>): string {
  switch (activity.kind) {
    case 'page':
      return 'Halaman bacaan'
    case 'assignment':
      return 'Tugas'
    case 'resource':
      return activity.resource?.resource_type === 'url' ? 'Tautan' : 'File'
    case 'quiz':
      return 'Kuis'
  }
}

export function activityRoute(activity: Pick<Activity, 'course_id' | 'id'>): string {
  return `/courses/${encodeURIComponent(activity.course_id)}/activities/${encodeURIComponent(activity.id)}`
}

const NUMBER_FORMATTER = new Intl.NumberFormat('id-ID', { maximumFractionDigits: 2 })
const SIZE_FORMATTER = new Intl.NumberFormat('id-ID', { maximumFractionDigits: 1 })

export function formatScore(score: number): string {
  return NUMBER_FORMATTER.format(score)
}

export function formatBytes(bytes: number): string {
  if (bytes < 1024) {
    return `${bytes} B`
  }
  if (bytes < BYTES_PER_MB) {
    return `${SIZE_FORMATTER.format(bytes / 1024)} KB`
  }
  return `${SIZE_FORMATTER.format(bytes / BYTES_PER_MB)} MB`
}

const DATE_TIME_FORMATTER = new Intl.DateTimeFormat('id-ID', {
  day: 'numeric',
  month: 'short',
  year: 'numeric',
  hour: '2-digit',
  minute: '2-digit',
  timeZoneName: 'short',
})

export function formatDateTime(timestamp: string): string {
  const parsed = new Date(timestamp)
  return Number.isNaN(parsed.getTime()) ? timestamp : DATE_TIME_FORMATTER.format(parsed)
}

/** An ISO timestamp as the value of a `datetime-local` input. */
export function toLocalInput(timestamp: string | undefined): string {
  if (timestamp === undefined) {
    return ''
  }
  const date = new Date(timestamp)
  if (Number.isNaN(date.getTime())) {
    return ''
  }
  const shifted = new Date(date.getTime() - date.getTimezoneOffset() * 60_000)
  return shifted.toISOString().slice(0, 16)
}

/** Accepts a comma or a point before the decimals. */
export function parseDecimal(input: string): number | null {
  const normalized = input.trim().replace(',', '.')
  if (!/^\d+(\.\d+)?$/.test(normalized)) {
    return null
  }
  return Number(normalized)
}

/** A link is opened only if it is a web address, whatever the server sent. */
export function safeWebUrl(raw: string | undefined): URL | null {
  if (raw === undefined) {
    return null
  }
  try {
    const url = new URL(raw)
    return url.protocol === 'http:' || url.protocol === 'https:' ? url : null
  } catch {
    return null
  }
}

/** A form error found before sending, shaped like the server's. */
export function invalidField(field: string, message: string): ApiError {
  return new ApiError(400, 'validation_failed', message, { [field]: message })
}

export type DeadlineState = 'open' | 'late' | 'closed'

/** The server's rule, for display: it decides again when work arrives. */
export function deadlineState(
  assignment: Pick<Assignment, 'due_at' | 'late_cutoff_at' | 'allow_late'>,
  now: number,
): DeadlineState {
  const late = assignment.due_at !== undefined && now > Date.parse(assignment.due_at)
  const cutOff =
    assignment.late_cutoff_at !== undefined && now > Date.parse(assignment.late_cutoff_at)
  if (cutOff || (late && !assignment.allow_late)) {
    return 'closed'
  }
  return late ? 'late' : 'open'
}

export function participantName(submission: Submission): string {
  return submission.user?.full_name ?? 'Akun tidak tersedia'
}
