import type {
  Course,
  CourseForceLanguage,
  CourseFormat,
  CourseGroupMode,
  CourseHiddenSections,
  CourseLayout,
  CourseVisibility,
  CreateCourseRequest,
  UpdateCourseRequest,
} from '../types.ts'
import type { CategoryNode } from './categoryTree.ts'

export const SITE_MAX_UPLOAD_BYTES = 25 * 1024 * 1024
export const MAX_COURSE_IMAGE_BYTES = 2 * 1024 * 1024
export const MAX_COURSE_TAGS = 30
export const MAX_COURSE_TAG_LENGTH = 50
export const DEFAULT_ANNOUNCEMENTS_COUNT = 5

export const UPLOAD_SIZE_PRESETS: readonly number[] = [
  25 * 1024 * 1024,
  20 * 1024 * 1024,
  10 * 1024 * 1024,
  5 * 1024 * 1024,
  2 * 1024 * 1024,
  1 * 1024 * 1024,
  512 * 1024,
]

const IMAGE_MIME_TYPES: ReadonlySet<string> = new Set(['image/png', 'image/jpeg', 'image/webp'])
const IMAGE_EXTENSION = /\.(png|jpe?g|webp)$/i
const SVG_FILE = /\.svgz?$/i

export type CourseImageFileError = 'svg_rejected' | 'type_rejected' | 'too_large'

/**
 * Validates a picked course cover image before staging/upload.
 * Strictly accepts PNG, JPEG, and WebP up to 2 MiB; refuses SVG/SVGZ explicitly.
 */
export function validateCourseImageFile(
  file: Pick<File, 'name' | 'type' | 'size'>,
): CourseImageFileError | null {
  if (SVG_FILE.test(file.name) || file.type === 'image/svg+xml') {
    return 'svg_rejected'
  }
  if (!IMAGE_EXTENSION.test(file.name) || (file.type !== '' && !IMAGE_MIME_TYPES.has(file.type))) {
    return 'type_rejected'
  }
  if (file.size > MAX_COURSE_IMAGE_BYTES) {
    return 'too_large'
  }
  return null
}

export interface DateTimeParts {
  /** Local calendar date in YYYY-MM-DD format, or empty when unset. */
  readonly date: string
  /** Local 24-hour clock hour ("00".."23"). */
  readonly hour: string
  /** Local minute ("00".."59"). */
  readonly minute: string
}

export const EMPTY_DATE_TIME: DateTimeParts = { date: '', hour: '00', minute: '00' }

function pad2(n: number): string {
  return String(n).padStart(2, '0')
}

/** Formats a local Date into YYYY-MM-DD + HH + MM parts in the user's timezone. */
export function dateTimePartsFromDate(d: Date): DateTimeParts {
  return {
    date: `${d.getFullYear()}-${pad2(d.getMonth() + 1)}-${pad2(d.getDate())}`,
    hour: pad2(d.getHours()),
    minute: pad2(d.getMinutes()),
  }
}

/** Parses a UTC ISO-8601 timestamp into local DateTimeParts for form editing. */
export function dateTimePartsFromIso(iso: string | undefined): DateTimeParts {
  if (iso === undefined || iso === '') {
    return EMPTY_DATE_TIME
  }
  const parsed = new Date(iso)
  if (Number.isNaN(parsed.getTime())) {
    return EMPTY_DATE_TIME
  }
  return dateTimePartsFromDate(parsed)
}

/** Converts local DateTimeParts to a UTC ISO-8601 string, or null when blank/invalid. */
export function isoFromDateTimeParts(parts: DateTimeParts): string | null {
  const trimmed = parts.date.trim()
  if (trimmed === '') {
    return null
  }
  const match = /^(\d{4})-(\d{2})-(\d{2})$/.exec(trimmed)
  if (match === null) {
    return null
  }
  const year = Number(match[1])
  const month = Number(match[2])
  const day = Number(match[3])
  const hour = Number(parts.hour)
  const minute = Number(parts.minute)
  if (
    !Number.isInteger(year) ||
    !Number.isInteger(month) ||
    !Number.isInteger(day) ||
    !Number.isInteger(hour) ||
    !Number.isInteger(minute) ||
    month < 1 ||
    month > 12 ||
    day < 1 ||
    day > 31 ||
    hour < 0 ||
    hour > 23 ||
    minute < 0 ||
    minute > 59
  ) {
    return null
  }
  const local = new Date(year, month - 1, day, hour, minute, 0, 0)
  // Guard against calendar rollovers like Feb 31 -> Mar 3.
  if (
    local.getFullYear() !== year ||
    local.getMonth() !== month - 1 ||
    local.getDate() !== day
  ) {
    return null
  }
  return local.toISOString()
}

export function todayLocalDateString(now: Date = new Date()): string {
  return dateTimePartsFromDate(now).date
}

/**
 * Picks the default category for /courses/new: prefers a category named
 * "Pembelajaran" (case-insensitive), otherwise the first top-level category,
 * otherwise the first available category.
 */
export function pickDefaultCategoryId(categories: readonly CategoryNode[]): string {
  if (categories.length === 0) {
    return ''
  }
  const preferred = categories.find(
    (node) => node.category.name.trim().toLowerCase() === 'pembelajaran',
  )
  if (preferred !== undefined) {
    return preferred.category.id
  }
  const topLevel = categories.find((node) => node.category.parent_id === undefined)
  return (topLevel ?? categories[0])?.category.id ?? ''
}

export interface CourseFormDraft {
  // General
  readonly title: string
  readonly shortName: string
  readonly code: string
  readonly categoryId: string
  readonly visible: boolean
  readonly startDate: DateTimeParts
  readonly endDateEnabled: boolean
  readonly endDate: DateTimeParts
  readonly idNumber: string
  // Description
  readonly summary: string
  readonly imageFile: File | null
  readonly deleteImage: boolean
  // 1. Course format
  readonly courseFormat: CourseFormat
  readonly hiddenSections: CourseHiddenSections
  readonly courseLayout: CourseLayout
  // 2. Appearance
  readonly forceLanguage: CourseForceLanguage
  readonly announcementsCount: number
  readonly showGrades: boolean
  readonly showActivityDates: boolean
  // 3. Files and uploads
  readonly maxUploadBytes: number
  // 4. Completion tracking
  readonly completionEnabled: boolean
  readonly showCompletionConditions: boolean
  // 5. Groups
  readonly groupMode: CourseGroupMode
  readonly forceGroupMode: boolean
  // 6. Tags
  readonly tags: readonly string[]
  // Enrolment & catalog access
  readonly visibility: CourseVisibility
  readonly maxStudents: string
  readonly selfEnrolEnabled: boolean
  readonly enrollmentKey: string
  readonly removeEnrollmentKey: boolean
}

export function createInitialCourseDraft(
  defaultCategoryId: string,
  now: Date = new Date(),
): CourseFormDraft {
  const startDate: DateTimeParts = { date: todayLocalDateString(now), hour: '00', minute: '00' }
  const nextYear = new Date(now.getFullYear() + 1, now.getMonth(), now.getDate(), 0, 0, 0, 0)
  return {
    title: '',
    shortName: '',
    code: '',
    categoryId: defaultCategoryId,
    visible: true,
    startDate,
    endDateEnabled: false,
    endDate: dateTimePartsFromDate(nextYear),
    idNumber: '',
    summary: '',
    imageFile: null,
    deleteImage: false,
    courseFormat: 'topics',
    hiddenSections: 'collapsed',
    courseLayout: 'all_sections',
    forceLanguage: '',
    announcementsCount: DEFAULT_ANNOUNCEMENTS_COUNT,
    showGrades: true,
    showActivityDates: true,
    maxUploadBytes: SITE_MAX_UPLOAD_BYTES,
    completionEnabled: false,
    showCompletionConditions: true,
    groupMode: 'none',
    forceGroupMode: false,
    tags: [],
    visibility: 'public',
    maxStudents: '',
    selfEnrolEnabled: false,
    enrollmentKey: '',
    removeEnrollmentKey: false,
  }
}

export function draftFromCourse(course: Course, now: Date = new Date()): CourseFormDraft {
  const startParts = dateTimePartsFromIso(course.start_date)
  const hasEnd = course.end_date !== undefined && course.end_date !== ''
  const defaultEnd = new Date(now.getFullYear() + 1, now.getMonth(), now.getDate(), 0, 0, 0, 0)
  return {
    title: course.title,
    shortName: course.short_name,
    code: course.code,
    categoryId: course.category_id,
    visible: course.visible,
    startDate: startParts,
    endDateEnabled: hasEnd,
    endDate: hasEnd ? dateTimePartsFromIso(course.end_date) : dateTimePartsFromDate(defaultEnd),
    idNumber: course.id_number ?? '',
    summary: course.summary,
    imageFile: null,
    deleteImage: false,
    courseFormat: course.course_format,
    hiddenSections: course.hidden_sections,
    courseLayout: course.course_layout,
    forceLanguage: course.force_language,
    announcementsCount: course.announcements_count,
    showGrades: course.show_grades,
    showActivityDates: course.show_activity_dates,
    maxUploadBytes: course.max_upload_bytes,
    completionEnabled: course.completion_enabled,
    showCompletionConditions: course.show_completion_conditions,
    groupMode: course.group_mode,
    forceGroupMode: course.force_group_mode,
    tags: [...course.tags],
    visibility: course.visibility,
    maxStudents: course.max_students === undefined ? '' : String(course.max_students),
    selfEnrolEnabled: course.self_enrol_enabled,
    enrollmentKey: '',
    removeEnrollmentKey: false,
  }
}

function sameDateTime(a: DateTimeParts, b: DateTimeParts): boolean {
  return a.date === b.date && a.hour === b.hour && a.minute === b.minute
}

function sameStringList(a: readonly string[], b: readonly string[]): boolean {
  return a.length === b.length && a.every((item, idx) => item === b[idx])
}

export function isCourseDraftDirty(draft: CourseFormDraft, initial: CourseFormDraft): boolean {
  return (
    draft.title !== initial.title ||
    draft.shortName !== initial.shortName ||
    draft.code !== initial.code ||
    draft.categoryId !== initial.categoryId ||
    draft.visible !== initial.visible ||
    !sameDateTime(draft.startDate, initial.startDate) ||
    draft.endDateEnabled !== initial.endDateEnabled ||
    (draft.endDateEnabled && !sameDateTime(draft.endDate, initial.endDate)) ||
    draft.idNumber !== initial.idNumber ||
    draft.summary !== initial.summary ||
    draft.imageFile !== null ||
    draft.deleteImage !== initial.deleteImage ||
    draft.courseFormat !== initial.courseFormat ||
    draft.hiddenSections !== initial.hiddenSections ||
    draft.courseLayout !== initial.courseLayout ||
    draft.forceLanguage !== initial.forceLanguage ||
    draft.announcementsCount !== initial.announcementsCount ||
    draft.showGrades !== initial.showGrades ||
    draft.showActivityDates !== initial.showActivityDates ||
    draft.maxUploadBytes !== initial.maxUploadBytes ||
    draft.completionEnabled !== initial.completionEnabled ||
    draft.showCompletionConditions !== initial.showCompletionConditions ||
    draft.groupMode !== initial.groupMode ||
    draft.forceGroupMode !== initial.forceGroupMode ||
    !sameStringList(draft.tags, initial.tags) ||
    draft.visibility !== initial.visibility ||
    draft.maxStudents !== initial.maxStudents ||
    draft.selfEnrolEnabled !== initial.selfEnrolEnabled ||
    draft.enrollmentKey !== initial.enrollmentKey ||
    draft.removeEnrollmentKey !== initial.removeEnrollmentKey
  )
}

export type CourseDraftErrorKey =
  | 'title_required'
  | 'short_name_required'
  | 'code_required'
  | 'category_required'
  | 'end_date_required'
  | 'end_date_before_start'
  | 'max_students_invalid'

export type CourseDraftErrorField =
  | 'title'
  | 'short_name'
  | 'code'
  | 'category_id'
  | 'end_date'
  | 'max_students'

export function validateCourseDraft(
  draft: CourseFormDraft,
): Readonly<Partial<Record<CourseDraftErrorField, CourseDraftErrorKey>>> {
  const errors: Partial<Record<CourseDraftErrorField, CourseDraftErrorKey>> = {}
  if (draft.title.trim() === '') {
    errors.title = 'title_required'
  }
  if (draft.shortName.trim() === '') {
    errors.short_name = 'short_name_required'
  }
  if (draft.code.trim() === '') {
    errors.code = 'code_required'
  }
  if (draft.categoryId.trim() === '') {
    errors.category_id = 'category_required'
  }
  const startIso = isoFromDateTimeParts(draft.startDate)
  if (draft.endDateEnabled) {
    const endIso = isoFromDateTimeParts(draft.endDate)
    if (endIso === null) {
      errors.end_date = 'end_date_required'
    } else if (startIso !== null && new Date(endIso).getTime() <= new Date(startIso).getTime()) {
      errors.end_date = 'end_date_before_start'
    }
  }
  const maxSeats = draft.maxStudents.trim()
  if (maxSeats !== '') {
    const parsed = Number(maxSeats)
    if (!/^\d+$/.test(maxSeats) || !Number.isSafeInteger(parsed) || parsed < 1 || parsed > 2_147_483_647) {
      errors.max_students = 'max_students_invalid'
    }
  }
  return errors
}

function parsedMaxStudents(raw: string): number | null {
  const trimmed = raw.trim()
  if (trimmed === '') {
    return null
  }
  return Number(trimmed)
}

export function buildCreateCourseRequest(draft: CourseFormDraft): CreateCourseRequest {
  const idNumber = draft.idNumber.trim()
  const startIso = isoFromDateTimeParts(draft.startDate)
  const endIso = draft.endDateEnabled ? isoFromDateTimeParts(draft.endDate) : null
  const maxStudents = parsedMaxStudents(draft.maxStudents)
  const enrolKey = draft.enrollmentKey.trim()

  return {
    category_id: draft.categoryId,
    code: draft.code.trim(),
    ...(idNumber !== '' ? { id_number: idNumber } : {}),
    title: draft.title.trim(),
    short_name: draft.shortName.trim(),
    summary: draft.summary,
    visibility: draft.visibility,
    visible: draft.visible,
    ...(startIso !== null ? { start_date: startIso } : {}),
    ...(endIso !== null ? { end_date: endIso } : {}),
    course_format: draft.courseFormat,
    hidden_sections: draft.hiddenSections,
    course_layout: draft.courseLayout,
    force_language: draft.forceLanguage,
    announcements_count: draft.announcementsCount,
    show_grades: draft.showGrades,
    show_activity_dates: draft.showActivityDates,
    max_upload_bytes: draft.maxUploadBytes,
    completion_enabled: draft.completionEnabled,
    show_completion_conditions: draft.showCompletionConditions,
    group_mode: draft.groupMode,
    force_group_mode: draft.forceGroupMode,
    ...(draft.tags.length > 0 ? { tags: [...draft.tags] } : {}),
    self_enrol_enabled: draft.selfEnrolEnabled,
    ...(draft.selfEnrolEnabled && enrolKey !== '' ? { enrollment_key: enrolKey } : {}),
    ...(maxStudents !== null ? { max_students: maxStudents } : {}),
  }
}

function sameIsoTimestamp(a: string | null, b: string | undefined): boolean {
  if (a === null) {
    return b === undefined || b === ''
  }
  if (b === undefined || b === '') {
    return false
  }
  return new Date(a).getTime() === new Date(b).getTime()
}

export function buildUpdateCourseRequest(
  draft: CourseFormDraft,
  original: Course,
): UpdateCourseRequest {
  const body: UpdateCourseRequest = {}
  const title = draft.title.trim()
  const shortName = draft.shortName.trim()
  const code = draft.code.trim()
  const idNumber = draft.idNumber.trim()
  const originalIdNumber = original.id_number ?? ''
  const nextStartIso = isoFromDateTimeParts(draft.startDate)
  const nextEndIso = draft.endDateEnabled ? isoFromDateTimeParts(draft.endDate) : null
  const nextMaxStudents = parsedMaxStudents(draft.maxStudents)

  if (draft.categoryId !== original.category_id) {
    body.category_id = draft.categoryId
  }
  if (code !== original.code) {
    body.code = code
  }
  if (idNumber !== originalIdNumber) {
    body.id_number = idNumber === '' ? null : idNumber
  }
  if (title !== original.title) {
    body.title = title
  }
  if (shortName !== original.short_name) {
    body.short_name = shortName
  }
  if (draft.summary !== original.summary) {
    body.summary = draft.summary
  }
  if (draft.visibility !== original.visibility) {
    body.visibility = draft.visibility
  }
  if (draft.visible !== original.visible) {
    body.visible = draft.visible
  }
  if (!sameIsoTimestamp(nextStartIso, original.start_date)) {
    body.start_date = nextStartIso
  }
  if (!sameIsoTimestamp(nextEndIso, original.end_date)) {
    body.end_date = nextEndIso
  }
  if (draft.courseFormat !== original.course_format) {
    body.course_format = draft.courseFormat
  }
  if (draft.hiddenSections !== original.hidden_sections) {
    body.hidden_sections = draft.hiddenSections
  }
  if (draft.courseLayout !== original.course_layout) {
    body.course_layout = draft.courseLayout
  }
  if (draft.forceLanguage !== original.force_language) {
    body.force_language = draft.forceLanguage
  }
  if (draft.announcementsCount !== original.announcements_count) {
    body.announcements_count = draft.announcementsCount
  }
  if (draft.showGrades !== original.show_grades) {
    body.show_grades = draft.showGrades
  }
  if (draft.showActivityDates !== original.show_activity_dates) {
    body.show_activity_dates = draft.showActivityDates
  }
  if (draft.maxUploadBytes !== original.max_upload_bytes) {
    body.max_upload_bytes = draft.maxUploadBytes
  }
  if (draft.completionEnabled !== original.completion_enabled) {
    body.completion_enabled = draft.completionEnabled
  }
  if (draft.showCompletionConditions !== original.show_completion_conditions) {
    body.show_completion_conditions = draft.showCompletionConditions
  }
  if (draft.groupMode !== original.group_mode) {
    body.group_mode = draft.groupMode
  }
  if (draft.forceGroupMode !== original.force_group_mode) {
    body.force_group_mode = draft.forceGroupMode
  }
  if (!sameStringList(draft.tags, original.tags)) {
    body.tags = [...draft.tags]
  }
  if (draft.selfEnrolEnabled !== original.self_enrol_enabled) {
    body.self_enrol_enabled = draft.selfEnrolEnabled
  }
  if (nextMaxStudents !== (original.max_students ?? null)) {
    body.max_students = nextMaxStudents
  }
  if (draft.removeEnrollmentKey) {
    body.enrollment_key = null
  } else if (draft.enrollmentKey.trim() !== '') {
    body.enrollment_key = draft.enrollmentKey.trim()
  }
  return body
}

/** Formats a byte count into a human-friendly size label (e.g., "25 MiB", "512 KiB"). */
export function formatUploadLimit(bytes: number): string {
  const mib = 1024 * 1024
  if (bytes >= mib && bytes % mib === 0) {
    return `${bytes / mib} MiB`
  }
  const kib = 1024
  if (bytes >= kib && bytes % kib === 0) {
    return `${bytes / kib} KiB`
  }
  return `${bytes} B`
}

const HTML_TAG_PATTERN = /<\/?[a-z][a-z0-9]*(?:\s[^>]*)?>/i

/** Reports whether content looks like authored HTML rather than plain/Markdown text. */
export function looksLikeHtml(content: string): boolean {
  return HTML_TAG_PATTERN.test(content)
}

/**
 * Extracts a clean single-paragraph plain-text excerpt from a course summary
 * (HTML or Markdown) for compact course cards and registers.
 */
export function plainTextSummary(raw: string): string {
  if (raw.trim() === '') {
    return ''
  }
  const withoutTags = raw
    .replace(/<br\s*\/?>/gi, ' ')
    .replace(/<\/(p|div|li|h[1-6]|blockquote|tr)>/gi, ' ')
    .replace(/<[^>]+>/g, ' ')
  return withoutTags
    .replace(/&nbsp;/gi, ' ')
    .replace(/&amp;/gi, '&')
    .replace(/&lt;/gi, '<')
    .replace(/&gt;/gi, '>')
    .replace(/&quot;/gi, '"')
    .replace(/&#39;/gi, "'")
    .replace(/\s+/g, ' ')
    .trim()
}
