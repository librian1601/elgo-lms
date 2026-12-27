import { ApiError } from '../../../api/types.ts'
import type { SiteLocale } from '../../../api/types.ts'
import type { Activity, Assignment, Submission, SubmissionType } from '../types.ts'

/** Server limit for any uploaded file. */
export const MAX_UPLOAD_BYTES = 25 * 1024 * 1024
export const BYTES_PER_MB = 1024 * 1024

export const SUBMISSION_TYPE_LABELS: Readonly<Record<SubmissionType, string>> = {
  text: 'Teks',
  file: 'File',
  both: 'Teks dan/atau file',
}

export function getSubmissionTypeLabel(
  type: SubmissionType,
  locale: SiteLocale = 'id',
): string {
  if (locale === 'en') {
    const enLabels: Readonly<Record<SubmissionType, string>> = {
      text: 'Text',
      file: 'File',
      both: 'Text and/or file',
    }
    return enLabels[type]
  }
  return SUBMISSION_TYPE_LABELS[type]
}

export function activityKindLabel(
  activity: Pick<Activity, 'kind' | 'resource'>,
  locale: SiteLocale = 'id',
): string {
  if (locale === 'en') {
    switch (activity.kind) {
      case 'page':
        return 'Reading page'
      case 'assignment':
        return 'Assignment'
      case 'resource':
        return activity.resource?.resource_type === 'url' ? 'Link' : 'File'
      case 'quiz':
        return 'Quiz'
      case 'text_media':
        return 'Text and media area'
      case 'folder':
        return 'Folder'
      case 'book':
        return 'Book'
      case 'forum':
        return 'Forum'
      case 'choice':
        return 'Choice'
      case 'attendance':
        return 'Attendance'
      case 'feedback':
        return 'Feedback'
      case 'glossary':
        return 'Glossary'
      case 'sticky_notes':
        return 'Sticky Notes'
      case 'wiki':
        return 'Wiki'
      case 'lesson':
        return 'Lesson'
      case 'workshop':
        return 'Workshop'
      case 'database':
        return 'Database'
      case 'imscp':
        return 'IMS content package'
      case 'scorm':
        return 'SCORM package'
      case 'h5p':
        return 'H5P content'
    }
  }
  switch (activity.kind) {
    case 'page':
      return 'Halaman bacaan'
    case 'assignment':
      return 'Tugas'
    case 'resource':
      return activity.resource?.resource_type === 'url' ? 'Tautan' : 'File'
    case 'quiz':
      return 'Kuis'
    case 'text_media':
      return 'Area teks & media'
    case 'folder':
      return 'Folder'
    case 'book':
      return 'Buku'
    case 'forum':
      return 'Forum'
    case 'choice':
      return 'Pilihan'
    case 'attendance':
      return 'Presensi'
    case 'feedback':
      return 'Umpan balik'
    case 'glossary':
      return 'Glosarium'
    case 'sticky_notes':
      return 'Papan catatan'
    case 'wiki':
      return 'Wiki'
    case 'lesson':
      return 'Pelajaran'
    case 'workshop':
      return 'Lokakarya'
    case 'database':
      return 'Basis data'
    case 'imscp':
      return 'Paket konten IMS'
    case 'scorm':
      return 'Paket SCORM'
    case 'h5p':
      return 'Konten H5P'
  }
}

export function activityRoute(activity: Pick<Activity, 'course_id' | 'id'>): string {
  return `/courses/${encodeURIComponent(activity.course_id)}/activities/${encodeURIComponent(activity.id)}`
}

export function newActivityRoute(courseId: string, sectionId: string, moduleType?: string): string {
  const base = `/courses/${encodeURIComponent(courseId)}/sections/${encodeURIComponent(sectionId)}/activities/new`
  if (moduleType === undefined || moduleType === '') {
    return base
  }
  return `${base}?type=${encodeURIComponent(moduleType)}`
}

export function editActivityRoute(activity: Pick<Activity, 'course_id' | 'id'>): string {
  return `${activityRoute(activity)}/edit`
}

/** The grading page of one submission to an assignment. */
export function submissionRoute(
  assignment: Pick<Activity, 'course_id' | 'id'>,
  submissionId: string,
): string {
  return `${activityRoute(assignment)}/submissions/${encodeURIComponent(submissionId)}`
}

export function bookChapterRoute(
  book: Pick<Activity, 'course_id' | 'id'>,
  chapterId: string,
): string {
  return `${activityRoute(book)}?chapter=${encodeURIComponent(chapterId)}`
}

export function newBookChapterRoute(courseId: string, activityId: string): string {
  return `/courses/${encodeURIComponent(courseId)}/activities/${encodeURIComponent(activityId)}/chapters/new`
}

export function editBookChapterRoute(
  courseId: string,
  activityId: string,
  chapterId: string,
): string {
  return `/courses/${encodeURIComponent(courseId)}/activities/${encodeURIComponent(activityId)}/chapters/${encodeURIComponent(chapterId)}/edit`
}

export function forumThreadRoute(
  courseId: string,
  activityId: string,
  threadId: string,
): string {
  return `/courses/${encodeURIComponent(courseId)}/activities/${encodeURIComponent(activityId)}/threads/${encodeURIComponent(threadId)}`
}

export function newForumThreadRoute(courseId: string, activityId: string): string {
  return `/courses/${encodeURIComponent(courseId)}/activities/${encodeURIComponent(activityId)}/threads/new`
}

export function editForumThreadRoute(
  courseId: string,
  activityId: string,
  threadId: string,
): string {
  return `/courses/${encodeURIComponent(courseId)}/activities/${encodeURIComponent(activityId)}/threads/${encodeURIComponent(threadId)}/edit`
}

export function newAttendanceSessionRoute(courseId: string, activityId: string): string {
  return `/courses/${encodeURIComponent(courseId)}/activities/${encodeURIComponent(activityId)}/attendance/sessions/new`
}

export function editAttendanceSessionRoute(
  courseId: string,
  activityId: string,
  sessionId: string,
): string {
  return `/courses/${encodeURIComponent(courseId)}/activities/${encodeURIComponent(activityId)}/attendance/sessions/${encodeURIComponent(sessionId)}/edit`
}

export function takeAttendanceSessionRoute(
  courseId: string,
  activityId: string,
  sessionId: string,
): string {
  return `/courses/${encodeURIComponent(courseId)}/activities/${encodeURIComponent(activityId)}/attendance/sessions/${encodeURIComponent(sessionId)}/take`
}

export function newFeedbackQuestionRoute(courseId: string, activityId: string): string {
  return `/courses/${encodeURIComponent(courseId)}/activities/${encodeURIComponent(activityId)}/questions/new`
}

export function editFeedbackQuestionRoute(
  courseId: string,
  activityId: string,
  questionId: string,
): string {
  return `/courses/${encodeURIComponent(courseId)}/activities/${encodeURIComponent(activityId)}/questions/${encodeURIComponent(questionId)}/edit`
}

export function newGlossaryEntryRoute(courseId: string, activityId: string): string {
  return `/courses/${encodeURIComponent(courseId)}/activities/${encodeURIComponent(activityId)}/entries/new`
}

export function editGlossaryEntryRoute(
  courseId: string,
  activityId: string,
  entryId: string,
): string {
  return `/courses/${encodeURIComponent(courseId)}/activities/${encodeURIComponent(activityId)}/entries/${encodeURIComponent(entryId)}/edit`
}

export function wikiPageRoute(
  wiki: Pick<Activity, 'course_id' | 'id'>,
  pageId: string,
): string {
  return `${activityRoute(wiki)}?page=${encodeURIComponent(pageId)}`
}

export function newWikiPageRoute(courseId: string, activityId: string): string {
  return `/courses/${encodeURIComponent(courseId)}/activities/${encodeURIComponent(activityId)}/wiki/pages/new`
}

export function editWikiPageRoute(
  courseId: string,
  activityId: string,
  pageId: string,
): string {
  return `/courses/${encodeURIComponent(courseId)}/activities/${encodeURIComponent(activityId)}/wiki/pages/${encodeURIComponent(pageId)}/edit`
}

export function newLessonPageRoute(courseId: string, activityId: string): string {
  return `/courses/${encodeURIComponent(courseId)}/activities/${encodeURIComponent(activityId)}/lesson/pages/new`
}

export function editLessonPageRoute(
  courseId: string,
  activityId: string,
  pageId: string,
): string {
  return `/courses/${encodeURIComponent(courseId)}/activities/${encodeURIComponent(activityId)}/lesson/pages/${encodeURIComponent(pageId)}/edit`
}

/** An attempt of the viewer: the page they are on, or its result. */
export function lessonAttemptRoute(
  lesson: Pick<Activity, 'course_id' | 'id'>,
  attemptId: string,
  review = false,
): string {
  return `${activityRoute(lesson)}/lesson/attempts/${encodeURIComponent(attemptId)}${review ? '?review=1' : ''}`
}

export function workshopSubmissionRoute(courseId: string, activityId: string): string {
  return `/courses/${encodeURIComponent(courseId)}/activities/${encodeURIComponent(activityId)}/workshop/submission`
}

export function workshopAssessmentRoute(
  courseId: string,
  activityId: string,
  assessmentId: string,
): string {
  return `/courses/${encodeURIComponent(courseId)}/activities/${encodeURIComponent(activityId)}/workshop/assessments/${encodeURIComponent(assessmentId)}`
}

export function newDatabaseEntryRoute(courseId: string, activityId: string): string {
  return `/courses/${encodeURIComponent(courseId)}/activities/${encodeURIComponent(activityId)}/database/entries/new`
}

export function databaseEntryRoute(courseId: string, activityId: string, entryId: string): string {
  return `/courses/${encodeURIComponent(courseId)}/activities/${encodeURIComponent(activityId)}/database/entries/${encodeURIComponent(entryId)}`
}

export function editDatabaseEntryRoute(
  courseId: string,
  activityId: string,
  entryId: string,
): string {
  return `/courses/${encodeURIComponent(courseId)}/activities/${encodeURIComponent(activityId)}/database/entries/${encodeURIComponent(entryId)}/edit`
}

const NUMBER_FORMATTERS = new Map<string, Intl.NumberFormat>()
const SIZE_FORMATTERS = new Map<string, Intl.NumberFormat>()
const DATE_TIME_FORMATTERS = new Map<string, Intl.DateTimeFormat>()

function toIntlLocale(locale: SiteLocale): string {
  if (locale === 'id') {
    return 'id-ID'
  }
  if (locale === 'en') {
    return 'en-US'
  }
  return locale
}

function getNumberFormatter(locale: SiteLocale): Intl.NumberFormat {
  const tag = toIntlLocale(locale)
  let formatter = NUMBER_FORMATTERS.get(tag)
  if (formatter === undefined) {
    try {
      formatter = new Intl.NumberFormat(tag, { maximumFractionDigits: 2 })
    } catch {
      formatter = new Intl.NumberFormat('id-ID', { maximumFractionDigits: 2 })
    }
    NUMBER_FORMATTERS.set(tag, formatter)
  }
  return formatter
}

function getSizeFormatter(locale: SiteLocale): Intl.NumberFormat {
  const tag = toIntlLocale(locale)
  let formatter = SIZE_FORMATTERS.get(tag)
  if (formatter === undefined) {
    try {
      formatter = new Intl.NumberFormat(tag, { maximumFractionDigits: 1 })
    } catch {
      formatter = new Intl.NumberFormat('id-ID', { maximumFractionDigits: 1 })
    }
    SIZE_FORMATTERS.set(tag, formatter)
  }
  return formatter
}

function getDateTimeFormatter(locale: SiteLocale): Intl.DateTimeFormat {
  const tag = toIntlLocale(locale)
  let formatter = DATE_TIME_FORMATTERS.get(tag)
  if (formatter === undefined) {
    const options: Intl.DateTimeFormatOptions = {
      day: 'numeric',
      month: 'short',
      year: 'numeric',
      hour: '2-digit',
      minute: '2-digit',
      timeZoneName: 'short',
    }
    try {
      formatter = new Intl.DateTimeFormat(tag, options)
    } catch {
      formatter = new Intl.DateTimeFormat('id-ID', options)
    }
    DATE_TIME_FORMATTERS.set(tag, formatter)
  }
  return formatter
}

function activeDocumentLocale(): SiteLocale {
  if (typeof document !== 'undefined' && document.documentElement.lang.trim() !== '') {
    return document.documentElement.lang.trim()
  }
  return 'id'
}

export function formatScore(score: number, locale: SiteLocale = activeDocumentLocale()): string {
  return getNumberFormatter(locale).format(score)
}

export function formatBytes(bytes: number, locale: SiteLocale = activeDocumentLocale()): string {
  if (bytes < 1024) {
    return `${bytes}\u00A0B`
  }
  if (bytes < BYTES_PER_MB) {
    return `${getSizeFormatter(locale).format(bytes / 1024)}\u00A0KB`
  }
  return `${getSizeFormatter(locale).format(bytes / BYTES_PER_MB)}\u00A0MB`
}

export function formatDateTime(
  timestamp: string,
  locale: SiteLocale = activeDocumentLocale(),
): string {
  const parsed = new Date(timestamp)
  return Number.isNaN(parsed.getTime()) ? timestamp : getDateTimeFormatter(locale).format(parsed)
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

/**
 * The value of a filled `datetime-local` input as an ISO timestamp. Callers
 * handle a blank one. Browsers let people type years that `Date` cannot read,
 * so those are reported on the field.
 */
export function localInputToIso(
  local: string,
  field: string,
  locale: SiteLocale = activeDocumentLocale(),
): string {
  const date = new Date(local)
  if (Number.isNaN(date.getTime())) {
    throw invalidField(
      field,
      locale === 'en'
        ? 'Enter a valid date and time, or leave blank.'
        : 'Isi tanggal dan waktu yang valid, atau kosongkan.',
    )
  }
  return date.toISOString()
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

export function participantName(
  submission: Submission,
  locale: SiteLocale = activeDocumentLocale(),
): string {
  return (
    submission.user?.full_name ?? (locale === 'en' ? 'Account unavailable' : 'Akun tidak tersedia')
  )
}
