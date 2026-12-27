import type { SiteLocale } from '../../../core/i18n/index.ts'
import { EMPTY_QUIZ_SETTINGS, toCreateQuiz } from '../../quizzes/utils/quizDraft.ts'
import type { QuizSettingsDraft } from '../../quizzes/utils/quizDraft.ts'
import type { ActivityChange, NewActivityInput } from '../hooks/useActivityQueries.ts'
import { parseChoiceOptionsDraft } from '../choice/guards.ts'
import type { Choice, ChoiceOptionDraft, ChoiceShowResults } from '../choice/types.ts'
import { closesBeforeOpening } from '../feedback/guards.ts'
import type { Feedback } from '../feedback/types.ts'
import type { Forum, ForumType } from '../forum/types.ts'
import type { Glossary } from '../glossary/types.ts'
import { parseMaxAttempts } from '../lesson/guards.ts'
import type { Lesson, LessonGradingMethod } from '../lesson/types.ts'
import { parseMaxNotesInput } from '../stickynotes/guards.ts'
import type { StickyNotesBoard } from '../stickynotes/types.ts'
import type { Wiki } from '../wiki/types.ts'
import { parseWorkshopPeers, parseWorkshopPositiveScore } from '../workshop/guards.ts'
import type { WorkshopDetail } from '../workshop/types.ts'
import { parseMaxEntriesPerUser } from '../database/guards.ts'
import type { DatabaseDetail } from '../database/types.ts'
import type { H5pDetail, H5pPackage } from '../h5p/types.ts'
import { checkPackageFile } from '../imscp/imscpLogic.ts'
import type { PackageExtension } from '../imscp/imscpLogic.ts'
import type { ImscpDetail, ImscpPackage } from '../imscp/types.ts'
import { parsePassingScore } from '../scorm/scormLogic.ts'
import type { ScormDetail, ScormGradingMethod, ScormPackage } from '../scorm/types.ts'
import type {
  ActivityDetail,
  AssignmentDetail,
  ContentFormat,
  SubmissionType,
} from '../types.ts'
import {
  BYTES_PER_MB,
  formatBytes,
  invalidField,
  localInputToIso,
  MAX_UPLOAD_BYTES,
  parseDecimal,
  toLocalInput,
} from './format.ts'
import { effectiveFolderPerFileLimit } from './folderFiles.ts'

function resolveLocale(locale?: SiteLocale): SiteLocale {
  if (locale !== undefined) {
    return locale
  }
  if (typeof document !== 'undefined' && document.documentElement.lang === 'en') {
    return 'en'
  }
  return 'id'
}

export type DraftType =
  | 'file'
  | 'url'
  | 'page'
  | 'assignment'
  | 'quiz'
  | 'text_media'
  | 'folder'
  | 'book'
  | 'forum'
  | 'choice'
  | 'attendance'
  | 'feedback'
  | 'glossary'
  | 'sticky_notes'
  | 'wiki'
  | 'lesson'
  | 'workshop'
  | 'database'
  | 'imscp'
  | 'scorm'
  | 'h5p'

const NO_STAGED_FILES: readonly File[] = Object.freeze([])

const DEFAULT_CHOICE_OPTIONS: readonly ChoiceOptionDraft[] = Object.freeze([
  { key: 'opt-default-1', label: '', maxAnswers: '' },
  { key: 'opt-default-2', label: '', maxAnswers: '' },
])

/** What the activity form holds, for every type. Inputs keep their text. */
export interface ActivityDraft {
  readonly type: DraftType
  readonly title: string
  readonly summary: string
  readonly isVisible: boolean
  readonly url: string
  readonly file: File | null
  /** Initial files staged while creating a Folder resource. */
  readonly folderFiles: readonly File[]
  readonly contentFormat: ContentFormat
  readonly body: string
  readonly instructions: string
  readonly submissionType: SubmissionType
  readonly maxScore: string
  readonly dueAt: string
  readonly allowLate: boolean
  readonly lateCutoffAt: string
  readonly maxFileMb: string
  /** Forum settings (general discussion vs. course announcements). */
  readonly forumType: ForumType
  readonly allowStudentThreads: boolean
  /** Choice settings and editable options list. */
  readonly choiceOptions: readonly ChoiceOptionDraft[]
  readonly choiceAllowUpdate: boolean
  readonly choiceAllowMultiple: boolean
  readonly choiceShowResults: ChoiceShowResults
  readonly choiceShowNames: boolean
  readonly choiceOpenAt: string
  readonly choiceCloseAt: string
  /** Feedback settings. Questions are managed on the activity's own page. */
  readonly feedbackAnonymous: boolean
  readonly feedbackAllowMultiple: boolean
  readonly feedbackShowSummary: boolean
  readonly feedbackOpenAt: string
  readonly feedbackCloseAt: string
  /** Glossary settings. Entries are managed on the activity's own page. */
  readonly glossaryRequireApproval: boolean
  readonly glossaryAllowStudentEntries: boolean
  readonly glossaryAllowDuplicates: boolean
  /** Sticky Notes board settings. Columns & notes live on the board view. */
  readonly stickyNotesAllowVotes: boolean
  readonly stickyNotesAnonymousAuthors: boolean
  readonly stickyNotesMaxNotesPerUser: string
  readonly stickyNotesLocked: boolean
  /** Wiki settings. Pages & revisions live on the wiki view. */
  readonly wikiFirstPageTitle: string
  readonly wikiLocked: boolean
  /** Lesson settings, numbers as typed. Pages live on the lesson view. */
  readonly lessonMaxScore: string
  readonly lessonMaxAttempts: string
  readonly lessonGradingMethod: LessonGradingMethod
  readonly lessonAllowReview: boolean
  readonly lessonOpenAt: string
  readonly lessonCloseAt: string
  /** Workshop settings. Rubric criteria, allocations, and grades live on the workshop view. */
  readonly workshopSubmissionMaxScore: string
  readonly workshopAssessmentMaxScore: string
  readonly workshopPeersPerSubmission: string
  readonly workshopAllowLateSubmissions: boolean
  readonly workshopAnonymousPeerReview: boolean
  readonly workshopSubmissionStartAt: string
  readonly workshopSubmissionEndAt: string
  readonly workshopAssessmentStartAt: string
  readonly workshopAssessmentEndAt: string
  readonly workshopInstructionsHtml: string
  readonly workshopAssessmentInstructionsHtml: string
  /** Database settings. Dynamic fields and entries live on the database view. */
  readonly databaseRequireApproval: boolean
  readonly databaseAllowStudentEntries: boolean
  readonly databaseMaxEntriesPerUser: string
  readonly databaseOpenAt: string
  readonly databaseCloseAt: string
  /** The package in use, shown while editing. A chosen `file` replaces it. */
  readonly imscpPackage: ImscpPackage | null
  readonly scormPackage: ScormPackage | null
  /** SCORM settings, numbers as typed. */
  readonly scormMaxScore: string
  readonly scormMaxAttempts: string
  readonly scormGradingMethod: ScormGradingMethod
  readonly scormPassingScore: string
  readonly scormOpenAt: string
  readonly scormCloseAt: string
  readonly h5pPackage: H5pPackage | null
  readonly h5pOpenAt: string
  readonly h5pCloseAt: string
  /** Edited later on the quiz's settings page (QuizEditPage). */
  readonly quiz: QuizSettingsDraft
}

export const EMPTY_DRAFT: ActivityDraft = {
  type: 'file',
  title: '',
  summary: '',
  isVisible: true,
  url: '',
  file: null,
  folderFiles: NO_STAGED_FILES,
  // New pages are written in the rich text editor; Markdown is kept for
  // pages written before it.
  contentFormat: 'html',
  body: '',
  instructions: '',
  submissionType: 'both',
  maxScore: '100',
  dueAt: '',
  allowLate: true,
  lateCutoffAt: '',
  maxFileMb: '10',
  forumType: 'general',
  allowStudentThreads: true,
  choiceOptions: DEFAULT_CHOICE_OPTIONS,
  choiceAllowUpdate: true,
  choiceAllowMultiple: false,
  choiceShowResults: 'after_answer',
  choiceShowNames: false,
  choiceOpenAt: '',
  choiceCloseAt: '',
  feedbackAnonymous: true,
  feedbackAllowMultiple: false,
  feedbackShowSummary: false,
  feedbackOpenAt: '',
  feedbackCloseAt: '',
  glossaryRequireApproval: true,
  glossaryAllowStudentEntries: true,
  glossaryAllowDuplicates: false,
  stickyNotesAllowVotes: true,
  stickyNotesAnonymousAuthors: false,
  stickyNotesMaxNotesPerUser: '',
  stickyNotesLocked: false,
  wikiFirstPageTitle: '',
  wikiLocked: false,
  lessonMaxScore: '100',
  lessonMaxAttempts: '',
  lessonGradingMethod: 'highest',
  lessonAllowReview: true,
  lessonOpenAt: '',
  lessonCloseAt: '',
  workshopSubmissionMaxScore: '80',
  workshopAssessmentMaxScore: '20',
  workshopPeersPerSubmission: '2',
  workshopAllowLateSubmissions: false,
  workshopAnonymousPeerReview: true,
  workshopSubmissionStartAt: '',
  workshopSubmissionEndAt: '',
  workshopAssessmentStartAt: '',
  workshopAssessmentEndAt: '',
  workshopInstructionsHtml: '',
  workshopAssessmentInstructionsHtml: '',
  databaseRequireApproval: false,
  databaseAllowStudentEntries: true,
  databaseMaxEntriesPerUser: '',
  databaseOpenAt: '',
  databaseCloseAt: '',
  imscpPackage: null,
  scormPackage: null,
  scormMaxScore: '100',
  scormMaxAttempts: '',
  scormGradingMethod: 'highest',
  scormPassingScore: '',
  scormOpenAt: '',
  scormCloseAt: '',
  h5pPackage: null,
  h5pOpenAt: '',
  h5pCloseAt: '',
  quiz: EMPTY_QUIZ_SETTINGS,
}

const toMbInput = (bytes: number): string => String(Math.round((bytes / BYTES_PER_MB) * 100) / 100)

export function draftFromActivity(activity: ActivityDetail): ActivityDraft {
  const type: DraftType =
    activity.kind === 'page'
      ? 'page'
      : activity.kind === 'text_media'
        ? 'text_media'
        : activity.kind === 'folder'
          ? 'folder'
          : activity.kind === 'book'
            ? 'book'
            : activity.kind === 'attendance'
              ? 'attendance'
              : activity.resource?.resource_type === 'url'
                ? 'url'
                : 'file'
  return {
    ...EMPTY_DRAFT,
    type,
    title: activity.title,
    summary: activity.summary,
    isVisible: activity.is_visible,
    url: activity.resource?.external_url ?? '',
    contentFormat:
      activity.kind === 'text_media' ? 'html' : (activity.page?.content_format ?? 'markdown'),
    body:
      activity.kind === 'text_media'
        ? (activity.text_media?.content_html ?? '')
        : (activity.page?.body ?? ''),
  }
}

export function draftFromAssignment(assignment: AssignmentDetail): ActivityDraft {
  return {
    ...EMPTY_DRAFT,
    type: 'assignment',
    title: assignment.title,
    summary: assignment.summary,
    isVisible: assignment.is_visible,
    instructions: assignment.instructions,
    submissionType: assignment.submission_type,
    maxScore: String(assignment.max_score),
    dueAt: toLocalInput(assignment.due_at),
    allowLate: assignment.allow_late,
    lateCutoffAt: toLocalInput(assignment.late_cutoff_at),
    maxFileMb: toMbInput(assignment.max_file_size_bytes),
  }
}

export function draftFromForum(forum: Forum): ActivityDraft {
  return {
    ...EMPTY_DRAFT,
    type: 'forum',
    title: forum.activity.title,
    summary: forum.activity.summary,
    isVisible: forum.activity.is_visible,
    forumType: forum.forum_type,
    allowStudentThreads: forum.allow_student_threads,
  }
}

export function draftFromChoice(choice: Choice): ActivityDraft {
  return {
    ...EMPTY_DRAFT,
    type: 'choice',
    title: choice.activity.title,
    summary: choice.activity.summary,
    isVisible: choice.activity.is_visible,
    choiceAllowUpdate: choice.allow_update,
    choiceAllowMultiple: choice.allow_multiple,
    choiceShowResults: choice.show_results,
    choiceShowNames: choice.show_names,
    choiceOpenAt: toLocalInput(choice.open_at ?? undefined),
    choiceCloseAt: toLocalInput(choice.close_at ?? undefined),
    choiceOptions:
      choice.options.length >= 2
        ? choice.options.map((opt) => ({
            key: opt.id,
            id: opt.id,
            label: opt.label,
            maxAnswers:
              opt.max_answers !== null && opt.max_answers !== undefined
                ? String(opt.max_answers)
                : '',
          }))
        : DEFAULT_CHOICE_OPTIONS,
  }
}

export function draftFromFeedback(feedback: Feedback): ActivityDraft {
  return {
    ...EMPTY_DRAFT,
    type: 'feedback',
    title: feedback.activity.title,
    summary: feedback.activity.summary,
    isVisible: feedback.activity.is_visible,
    feedbackAnonymous: feedback.anonymous,
    feedbackAllowMultiple: feedback.allow_multiple,
    feedbackShowSummary: feedback.show_summary_to_students,
    feedbackOpenAt: toLocalInput(feedback.open_at ?? undefined),
    feedbackCloseAt: toLocalInput(feedback.close_at ?? undefined),
  }
}

export function draftFromGlossary(glossary: Glossary): ActivityDraft {
  return {
    ...EMPTY_DRAFT,
    type: 'glossary',
    title: glossary.activity.title,
    summary: glossary.activity.summary,
    isVisible: glossary.activity.is_visible,
    glossaryRequireApproval: glossary.require_approval,
    glossaryAllowStudentEntries: glossary.allow_student_entries,
    glossaryAllowDuplicates: glossary.allow_duplicate_concepts,
  }
}

export function draftFromStickyNotes(board: StickyNotesBoard): ActivityDraft {
  return {
    ...EMPTY_DRAFT,
    type: 'sticky_notes',
    title: board.activity.title,
    summary: board.activity.summary,
    isVisible: board.activity.is_visible,
    stickyNotesAllowVotes: board.allow_votes,
    stickyNotesAnonymousAuthors: board.anonymous_authors,
    stickyNotesMaxNotesPerUser:
      board.max_notes_per_user !== null && board.max_notes_per_user !== undefined
        ? String(board.max_notes_per_user)
        : '',
    stickyNotesLocked: board.locked,
  }
}

export function draftFromWiki(wiki: Wiki): ActivityDraft {
  return {
    ...EMPTY_DRAFT,
    type: 'wiki',
    title: wiki.activity.title,
    summary: wiki.activity.summary,
    isVisible: wiki.activity.is_visible,
    wikiFirstPageTitle: wiki.first_page_title,
    wikiLocked: wiki.locked,
  }
}

export function draftFromLesson(lesson: Lesson): ActivityDraft {
  return {
    ...EMPTY_DRAFT,
    type: 'lesson',
    title: lesson.activity.title,
    summary: lesson.activity.summary,
    isVisible: lesson.activity.is_visible,
    lessonMaxScore: String(lesson.max_score),
    lessonMaxAttempts: lesson.max_attempts !== null ? String(lesson.max_attempts) : '',
    lessonGradingMethod: lesson.grading_method,
    lessonAllowReview: lesson.allow_review,
    lessonOpenAt: lesson.open_at !== null ? toLocalInput(lesson.open_at) : '',
    lessonCloseAt: lesson.close_at !== null ? toLocalInput(lesson.close_at) : '',
  }
}

export function draftFromWorkshop(detail: WorkshopDetail): ActivityDraft {
  const { activity, settings } = detail
  return {
    ...EMPTY_DRAFT,
    type: 'workshop',
    title: activity.title,
    summary: activity.summary,
    isVisible: activity.is_visible,
    workshopSubmissionMaxScore: String(settings.submission_max_score),
    workshopAssessmentMaxScore: String(settings.assessment_max_score),
    workshopPeersPerSubmission: String(settings.peers_per_submission),
    workshopAllowLateSubmissions: settings.allow_late_submissions,
    workshopAnonymousPeerReview: settings.anonymous_peer_review,
    workshopSubmissionStartAt: toLocalInput(settings.submission_start_at),
    workshopSubmissionEndAt: toLocalInput(settings.submission_end_at),
    workshopAssessmentStartAt: toLocalInput(settings.assessment_start_at),
    workshopAssessmentEndAt: toLocalInput(settings.assessment_end_at),
    workshopInstructionsHtml: settings.instructions_html,
    workshopAssessmentInstructionsHtml: settings.assessment_instructions_html,
  }
}

export function draftFromDatabase(detail: DatabaseDetail): ActivityDraft {
  const { activity, settings } = detail
  return {
    ...EMPTY_DRAFT,
    type: 'database',
    title: activity.title,
    summary: activity.summary,
    isVisible: activity.is_visible,
    databaseRequireApproval: settings.require_approval,
    databaseAllowStudentEntries: settings.allow_student_entries,
    databaseMaxEntriesPerUser:
      settings.max_entries_per_user !== null && settings.max_entries_per_user !== undefined
        ? String(settings.max_entries_per_user)
        : '',
    databaseOpenAt: toLocalInput(settings.open_at),
    databaseCloseAt: toLocalInput(settings.close_at),
  }
}

export function draftFromImscp(detail: ImscpDetail): ActivityDraft {
  const { activity } = detail
  return {
    ...EMPTY_DRAFT,
    type: 'imscp',
    title: activity.title,
    summary: activity.summary,
    isVisible: activity.is_visible,
    imscpPackage: detail.package,
  }
}

export function draftFromScorm(detail: ScormDetail): ActivityDraft {
  const { activity, settings } = detail
  return {
    ...EMPTY_DRAFT,
    type: 'scorm',
    title: activity.title,
    summary: activity.summary,
    isVisible: activity.is_visible,
    scormPackage: detail.package,
    scormMaxScore: String(settings.max_score),
    scormMaxAttempts: settings.max_attempts !== null ? String(settings.max_attempts) : '',
    scormGradingMethod: settings.grading_method,
    scormPassingScore: settings.passing_score !== null ? String(settings.passing_score) : '',
    scormOpenAt: toLocalInput(settings.open_at ?? undefined),
    scormCloseAt: toLocalInput(settings.close_at ?? undefined),
  }
}

export function draftFromH5p(detail: H5pDetail): ActivityDraft {
  const { activity } = detail
  return {
    ...EMPTY_DRAFT,
    type: 'h5p',
    title: activity.title,
    summary: activity.summary,
    isVisible: activity.is_visible,
    h5pPackage: detail.package,
    h5pOpenAt: toLocalInput(detail.open_at ?? undefined),
    h5pCloseAt: toLocalInput(detail.close_at ?? undefined),
  }
}

function validatePackageFile(
  file: File | null,
  courseMaxUploadBytes: number | undefined,
  locale: SiteLocale,
  extension: PackageExtension = 'zip',
): File {
  const isEn = locale === 'en'
  const limit = effectiveFolderPerFileLimit(courseMaxUploadBytes)
  const problem = checkPackageFile(file, limit, extension)
  if (file === null || problem === 'missing') {
    throw invalidField(
      'file',
      isEn ? 'Choose the package to upload.' : 'Pilih paket yang akan diunggah.',
    )
  }
  if (problem === 'wrong_type') {
    throw invalidField(
      'file',
      isEn
        ? `Choose a package with the .${extension} extension.`
        : `Pilih paket berekstensi .${extension}.`,
    )
  }
  if (problem === 'empty') {
    throw invalidField('file', isEn ? 'This file is empty.' : 'Berkas ini kosong.')
  }
  if (problem === 'too_large') {
    const formatted = formatBytes(limit, locale)
    throw invalidField(
      'file',
      isEn ? `Maximum package size is ${formatted}.` : `Ukuran paket maksimal ${formatted}.`,
    )
  }
  return file
}

function validateWindow(openAt: string, closeAt: string, locale: SiteLocale): void {
  if (closesBeforeOpening(openAt, closeAt)) {
    throw invalidField(
      'close_at',
      locale === 'en'
        ? 'Closing time must be later than opening time.'
        : 'Waktu tutup harus lebih lambat daripada waktu buka.',
    )
  }
}

const feedbackSettings = (draft: ActivityDraft) => ({
  anonymous: draft.feedbackAnonymous,
  allow_multiple: draft.feedbackAllowMultiple,
  show_summary_to_students: draft.feedbackShowSummary,
})

const glossarySettings = (draft: ActivityDraft) => ({
  require_approval: draft.glossaryRequireApproval,
  allow_student_entries: draft.glossaryAllowStudentEntries,
  allow_duplicate_concepts: draft.glossaryAllowDuplicates,
})

function validateStickyNotesMax(raw: string, locale: SiteLocale): number | null {
  const parsed = parseMaxNotesInput(raw)
  if (!parsed.ok) {
    throw invalidField(
      'max_notes_per_user',
      locale === 'en'
        ? 'Enter a whole number between 1 and 200, or leave blank.'
        : 'Isi bilangan bulat antara 1 sampai 200, atau kosongkan.',
    )
  }
  return parsed.value
}

function validateMaxAttempts(raw: string, locale: SiteLocale): number | null {
  const maxAttempts = parseMaxAttempts(raw)
  if (!maxAttempts.ok) {
    throw invalidField(
      'max_attempts',
      locale === 'en'
        ? 'Enter a whole number between 1 and 1000, or leave blank.'
        : 'Isi bilangan bulat antara 1 sampai 1000, atau kosongkan.',
    )
  }
  return maxAttempts.value
}

function lessonSettings(draft: ActivityDraft, locale: SiteLocale) {
  const maxScore = parseMaxScore(draft.lessonMaxScore, locale)
  const maxAttempts = validateMaxAttempts(draft.lessonMaxAttempts, locale)
  validateWindow(draft.lessonOpenAt, draft.lessonCloseAt, locale)
  return {
    max_score: maxScore,
    max_attempts: maxAttempts,
    grading_method: draft.lessonGradingMethod,
    allow_review: draft.lessonAllowReview,
  }
}

function scormSettings(draft: ActivityDraft, locale: SiteLocale) {
  const maxScore = parseMaxScore(draft.scormMaxScore, locale)
  const maxAttempts = validateMaxAttempts(draft.scormMaxAttempts, locale)
  const passingScore = parsePassingScore(draft.scormPassingScore, maxScore)
  if (!passingScore.ok) {
    throw invalidField(
      'passing_score',
      locale === 'en'
        ? 'Enter a number from 0 to the maximum score with at most two decimals, or leave blank.'
        : 'Isi angka dari 0 sampai nilai maksimal, maksimal dua desimal, atau kosongkan.',
    )
  }
  validateWindow(draft.scormOpenAt, draft.scormCloseAt, locale)
  return {
    max_score: maxScore,
    max_attempts: maxAttempts,
    grading_method: draft.scormGradingMethod,
    passing_score: passingScore.value,
  }
}

function validateWorkshopBase(draft: ActivityDraft, locale: SiteLocale) {
  const isEn = locale === 'en'
  const subMax = parseWorkshopPositiveScore(draft.workshopSubmissionMaxScore)
  if (!subMax.ok) {
    throw invalidField(
      'submission_max_score',
      isEn
        ? 'Enter a number above 0 up to 9999.99, with at most two decimals.'
        : 'Isi angka di atas 0 sampai 9999,99, maksimal dua desimal.',
    )
  }
  const assMax = parseWorkshopPositiveScore(draft.workshopAssessmentMaxScore)
  if (!assMax.ok) {
    throw invalidField(
      'assessment_max_score',
      isEn
        ? 'Enter a number above 0 up to 9999.99, with at most two decimals.'
        : 'Isi angka di atas 0 sampai 9999,99, maksimal dua desimal.',
    )
  }
  const peers = parseWorkshopPeers(draft.workshopPeersPerSubmission)
  if (!peers.ok) {
    throw invalidField(
      'peers_per_submission',
      isEn
        ? 'Enter a whole number between 1 and 20.'
        : 'Isi bilangan bulat antara 1 sampai 20.',
    )
  }
  if (closesBeforeOpening(draft.workshopSubmissionStartAt, draft.workshopSubmissionEndAt)) {
    throw invalidField(
      'submission_end_at',
      isEn
        ? 'Submission deadline must be later than the opening time.'
        : 'Batas akhir pengumpulan harus lebih lambat daripada waktu mulai.',
    )
  }
  if (closesBeforeOpening(draft.workshopAssessmentStartAt, draft.workshopAssessmentEndAt)) {
    throw invalidField(
      'assessment_end_at',
      isEn
        ? 'Assessment deadline must be later than the opening time.'
        : 'Batas akhir penilaian harus lebih lambat daripada waktu mulai.',
    )
  }
  return {
    submission_max_score: subMax.value,
    assessment_max_score: assMax.value,
    peers_per_submission: peers.value,
    allow_late_submissions: draft.workshopAllowLateSubmissions,
    anonymous_peer_review: draft.workshopAnonymousPeerReview,
    instructions_html: draft.workshopInstructionsHtml,
    assessment_instructions_html: draft.workshopAssessmentInstructionsHtml,
  }
}

function validateDatabaseBase(draft: ActivityDraft, locale: SiteLocale) {
  const maxEntries = parseMaxEntriesPerUser(draft.databaseMaxEntriesPerUser)
  if (!maxEntries.ok) {
    throw invalidField(
      'max_entries_per_user',
      locale === 'en'
        ? 'Enter a whole number between 1 and 1000, or leave blank.'
        : 'Isi bilangan bulat antara 1 sampai 1000, atau kosongkan.',
    )
  }
  validateWindow(draft.databaseOpenAt, draft.databaseCloseAt, locale)
  return {
    require_approval: draft.databaseRequireApproval,
    allow_student_entries: draft.databaseAllowStudentEntries,
    max_entries_per_user: maxEntries.value,
  }
}

function validateChoiceFields(draft: ActivityDraft, locale: SiteLocale) {
  const isEn = locale === 'en'
  const parsed = parseChoiceOptionsDraft(draft.choiceOptions)
  if (!parsed.ok) {
    if (parsed.problem.kind === 'min_options') {
      throw invalidField(
        'options',
        isEn ? 'Provide at least 2 choice options.' : 'Sediakan minimal 2 opsi pilihan.',
      )
    }
    const number = parsed.problem.index + 1
    if (parsed.problem.kind === 'empty_label') {
      throw invalidField(
        `options[${parsed.problem.index}].label`,
        isEn
          ? `Label for option #${number} is required.`
          : `Label opsi ke-${number} wajib diisi.`,
      )
    }
    throw invalidField(
      `options[${parsed.problem.index}].max_answers`,
      isEn
        ? `Capacity limit for option #${number} must be a whole number of at least 1.`
        : `Kuota opsi ke-${number} harus berupa bilangan bulat minimal 1.`,
    )
  }
  validateWindow(draft.choiceOpenAt, draft.choiceCloseAt, locale)
  return parsed.items
}

function parseMaxScore(input: string, locale?: SiteLocale): number {
  const value = parseDecimal(input)
  if (value === null) {
    const isEn = resolveLocale(locale) === 'en'
    throw invalidField(
      'max_score',
      isEn
        ? 'Enter a valid number for the maximum score.'
        : 'Isi nilai maksimal dengan angka yang valid.',
    )
  }
  return value
}

function parseMaxFileBytes(input: string, locale?: SiteLocale): number {
  const value = parseDecimal(input)
  const bytes = value === null ? 0 : Math.round(value * BYTES_PER_MB)
  if (bytes < 1 || bytes > MAX_UPLOAD_BYTES) {
    const isEn = resolveLocale(locale) === 'en'
    throw invalidField(
      'max_file_size_bytes',
      isEn ? 'Enter a size limit between 0 and 25 MB.' : 'Isi batas ukuran antara 0 dan 25 MB.',
    )
  }
  return bytes
}

/** Null when the input is blank: the activity has no such time. */
function optionalTime(local: string, field: string, locale: SiteLocale): string | null {
  return local === '' ? null : localInputToIso(local, field, locale)
}

export function toNewActivity(
  draft: ActivityDraft,
  locale?: SiteLocale,
  courseMaxUploadBytes?: number,
): NewActivityInput {
  const active = resolveLocale(locale)
  const isEn = active === 'en'
  const base = { title: draft.title, summary: draft.summary, is_visible: draft.isVisible }

  switch (draft.type) {
    case 'file': {
      if (draft.file === null) {
        throw invalidField(
          'file',
          isEn ? 'Select a file to upload.' : 'Pilih file yang akan diunggah.',
        )
      }
      const limit = effectiveFolderPerFileLimit(courseMaxUploadBytes)
      if (draft.file.size > limit) {
        const formatted = formatBytes(limit, active)
        throw invalidField(
          'file',
          isEn
            ? `Maximum file size is ${formatted}.`
            : `Ukuran file maksimal ${formatted}.`,
        )
      }
      return { type: 'file', body: { ...base, file: draft.file } }
    }
    case 'url':
      return { type: 'json', body: { ...base, kind: 'resource', external_url: draft.url.trim() } }
    case 'page':
      return {
        type: 'json',
        body: { ...base, kind: 'page', content_format: draft.contentFormat, body: draft.body },
      }
    case 'text_media':
      return {
        type: 'json',
        body: { ...base, kind: 'text_media', body: draft.body },
      }
    case 'folder':
      return {
        type: 'json',
        body: { ...base, kind: 'folder' },
      }
    case 'book':
      return {
        type: 'json',
        body: { ...base, kind: 'book' },
      }
    case 'assignment':
      return {
        type: 'assignment',
        body: {
          ...base,
          instructions: draft.instructions,
          submission_type: draft.submissionType,
          max_score: parseMaxScore(draft.maxScore, active),
          allow_late: draft.allowLate,
          ...(draft.dueAt !== '' ? { due_at: localInputToIso(draft.dueAt, 'due_at', active) } : {}),
          ...(draft.allowLate && draft.lateCutoffAt !== ''
            ? { late_cutoff_at: localInputToIso(draft.lateCutoffAt, 'late_cutoff_at', active) }
            : {}),
          ...(draft.submissionType !== 'text'
            ? { max_file_size_bytes: parseMaxFileBytes(draft.maxFileMb, active) }
            : {}),
        },
      }
    case 'quiz':
      return { type: 'quiz', body: toCreateQuiz(base, draft.quiz) }
    case 'forum':
      return {
        type: 'forum',
        body: {
          ...base,
          forum_type: draft.forumType,
          allow_student_threads:
            draft.forumType === 'announcements' ? false : draft.allowStudentThreads,
        },
      }
    case 'choice': {
      const options = validateChoiceFields(draft, active)
      return {
        type: 'choice',
        body: {
          ...base,
          allow_update: draft.choiceAllowUpdate,
          allow_multiple: draft.choiceAllowMultiple,
          show_results: draft.choiceShowResults,
          show_names: draft.choiceShowNames,
          open_at: optionalTime(draft.choiceOpenAt, 'open_at', active),
          close_at: optionalTime(draft.choiceCloseAt, 'close_at', active),
          options: options.map(({ label, max_answers }) => ({ label, max_answers })),
        },
      }
    }
    case 'attendance':
      return {
        type: 'attendance',
        body: base,
      }
    case 'feedback':
      validateWindow(draft.feedbackOpenAt, draft.feedbackCloseAt, active)
      return {
        type: 'feedback',
        body: {
          ...base,
          ...feedbackSettings(draft),
          open_at: optionalTime(draft.feedbackOpenAt, 'open_at', active),
          close_at: optionalTime(draft.feedbackCloseAt, 'close_at', active),
        },
      }
    case 'glossary':
      return { type: 'glossary', body: { ...base, ...glossarySettings(draft) } }
    case 'sticky_notes':
      return {
        type: 'sticky_notes',
        body: {
          ...base,
          allow_votes: draft.stickyNotesAllowVotes,
          anonymous_authors: draft.stickyNotesAnonymousAuthors,
          max_notes_per_user: validateStickyNotesMax(draft.stickyNotesMaxNotesPerUser, active),
          locked: draft.stickyNotesLocked,
        },
      }
    case 'wiki': {
      const firstTitle = draft.wikiFirstPageTitle.trim()
      return {
        type: 'wiki',
        body: {
          ...base,
          first_page_title: firstTitle !== '' ? firstTitle : active === 'en' ? 'Home' : 'Beranda',
          locked: draft.wikiLocked,
        },
      }
    }
    case 'lesson':
      return {
        type: 'lesson',
        body: {
          ...base,
          ...lessonSettings(draft, active),
          open_at: optionalTime(draft.lessonOpenAt, 'open_at', active),
          close_at: optionalTime(draft.lessonCloseAt, 'close_at', active),
        },
      }
    case 'workshop': {
      const ws = validateWorkshopBase(draft, active)
      return {
        type: 'workshop',
        body: {
          ...base,
          ...ws,
          ...(draft.workshopSubmissionStartAt !== ''
            ? {
                submission_start_at: localInputToIso(
                  draft.workshopSubmissionStartAt,
                  'submission_start_at',
                  active,
                ),
              }
            : {}),
          ...(draft.workshopSubmissionEndAt !== ''
            ? {
                submission_end_at: localInputToIso(
                  draft.workshopSubmissionEndAt,
                  'submission_end_at',
                  active,
                ),
              }
            : {}),
          ...(draft.workshopAssessmentStartAt !== ''
            ? {
                assessment_start_at: localInputToIso(
                  draft.workshopAssessmentStartAt,
                  'assessment_start_at',
                  active,
                ),
              }
            : {}),
          ...(draft.workshopAssessmentEndAt !== ''
            ? {
                assessment_end_at: localInputToIso(
                  draft.workshopAssessmentEndAt,
                  'assessment_end_at',
                  active,
                ),
              }
            : {}),
        },
      }
    }
    case 'database': {
      const db = validateDatabaseBase(draft, active)
      return {
        type: 'database',
        body: {
          ...base,
          ...db,
          ...(draft.databaseOpenAt !== ''
            ? { open_at: localInputToIso(draft.databaseOpenAt, 'open_at', active) }
            : {}),
          ...(draft.databaseCloseAt !== ''
            ? { close_at: localInputToIso(draft.databaseCloseAt, 'close_at', active) }
            : {}),
        },
      }
    }
    case 'imscp':
      return {
        type: 'imscp',
        body: { ...base, file: validatePackageFile(draft.file, courseMaxUploadBytes, active) },
      }
    case 'scorm':
      return {
        type: 'scorm',
        body: {
          ...base,
          ...scormSettings(draft, active),
          open_at: optionalTime(draft.scormOpenAt, 'open_at', active),
          close_at: optionalTime(draft.scormCloseAt, 'close_at', active),
          file: validatePackageFile(draft.file, courseMaxUploadBytes, active),
        },
      }
    case 'h5p':
      validateWindow(draft.h5pOpenAt, draft.h5pCloseAt, active)
      return {
        type: 'h5p',
        body: {
          ...base,
          open_at: optionalTime(draft.h5pOpenAt, 'open_at', active),
          close_at: optionalTime(draft.h5pCloseAt, 'close_at', active),
          file: validatePackageFile(draft.file, courseMaxUploadBytes, active, 'h5p'),
        },
      }
  }
}

/** Undefined leaves a time as it is, so that its seconds survive an edit. */
function changedTime(
  next: string,
  original: string,
  field: string,
  locale: SiteLocale,
): string | null | undefined {
  return next === original ? undefined : optionalTime(next, field, locale)
}

export function toActivityChange(
  id: string,
  draft: ActivityDraft,
  original: ActivityDraft,
  locale?: SiteLocale,
  courseMaxUploadBytes?: number,
): ActivityChange {
  const active = resolveLocale(locale)
  const base = { title: draft.title, summary: draft.summary, is_visible: draft.isVisible }

  if (draft.type === 'assignment') {
    const dueAt = changedTime(draft.dueAt, original.dueAt, 'due_at', active)
    const lateCutoffAt = changedTime(
      draft.allowLate ? draft.lateCutoffAt : '',
      original.lateCutoffAt,
      'late_cutoff_at',
      active,
    )
    return {
      type: 'assignment',
      id,
      body: {
        ...base,
        instructions: draft.instructions,
        submission_type: draft.submissionType,
        max_score: parseMaxScore(draft.maxScore, active),
        allow_late: draft.allowLate,
        ...(dueAt !== undefined ? { due_at: dueAt } : {}),
        ...(lateCutoffAt !== undefined ? { late_cutoff_at: lateCutoffAt } : {}),
        ...(draft.submissionType !== 'text' && draft.maxFileMb !== original.maxFileMb
          ? { max_file_size_bytes: parseMaxFileBytes(draft.maxFileMb, active) }
          : {}),
      },
    }
  }

  if (draft.type === 'forum') {
    return {
      type: 'forum',
      id,
      body: {
        ...base,
        forum_type: draft.forumType,
        allow_student_threads:
          draft.forumType === 'announcements' ? false : draft.allowStudentThreads,
      },
    }
  }

  if (draft.type === 'choice') {
    const options = validateChoiceFields(draft, active)
    const openAt = changedTime(draft.choiceOpenAt, original.choiceOpenAt, 'open_at', active)
    const closeAt = changedTime(draft.choiceCloseAt, original.choiceCloseAt, 'close_at', active)
    return {
      type: 'choice',
      id,
      body: {
        ...base,
        allow_update: draft.choiceAllowUpdate,
        allow_multiple: draft.choiceAllowMultiple,
        show_results: draft.choiceShowResults,
        show_names: draft.choiceShowNames,
        ...(openAt !== undefined ? { open_at: openAt } : {}),
        ...(closeAt !== undefined ? { close_at: closeAt } : {}),
        options: options.map((opt) => ({
          ...(opt.id !== undefined ? { id: opt.id } : {}),
          label: opt.label,
          max_answers: opt.max_answers,
        })),
      },
    }
  }

  if (draft.type === 'attendance') {
    return {
      type: 'attendance',
      id,
      body: base,
    }
  }

  if (draft.type === 'feedback') {
    validateWindow(draft.feedbackOpenAt, draft.feedbackCloseAt, active)
    const openAt = changedTime(draft.feedbackOpenAt, original.feedbackOpenAt, 'open_at', active)
    const closeAt = changedTime(draft.feedbackCloseAt, original.feedbackCloseAt, 'close_at', active)
    return {
      type: 'feedback',
      id,
      body: {
        ...base,
        ...feedbackSettings(draft),
        ...(openAt !== undefined ? { open_at: openAt } : {}),
        ...(closeAt !== undefined ? { close_at: closeAt } : {}),
      },
    }
  }

  if (draft.type === 'glossary') {
    return { type: 'glossary', id, body: { ...base, ...glossarySettings(draft) } }
  }

  if (draft.type === 'sticky_notes') {
    return {
      type: 'sticky_notes',
      id,
      body: {
        ...base,
        allow_votes: draft.stickyNotesAllowVotes,
        anonymous_authors: draft.stickyNotesAnonymousAuthors,
        max_notes_per_user: validateStickyNotesMax(draft.stickyNotesMaxNotesPerUser, active),
        locked: draft.stickyNotesLocked,
      },
    }
  }

  if (draft.type === 'wiki') {
    const firstTitle = draft.wikiFirstPageTitle.trim()
    return {
      type: 'wiki',
      id,
      body: {
        ...base,
        ...(firstTitle !== '' ? { first_page_title: firstTitle } : {}),
        locked: draft.wikiLocked,
      },
    }
  }

  if (draft.type === 'lesson') {
    const openAt = changedTime(draft.lessonOpenAt, original.lessonOpenAt, 'open_at', active)
    const closeAt = changedTime(draft.lessonCloseAt, original.lessonCloseAt, 'close_at', active)
    return {
      type: 'lesson',
      id,
      body: {
        ...base,
        ...lessonSettings(draft, active),
        ...(openAt !== undefined ? { open_at: openAt } : {}),
        ...(closeAt !== undefined ? { close_at: closeAt } : {}),
      },
    }
  }

  if (draft.type === 'workshop') {
    const ws = validateWorkshopBase(draft, active)
    const submissionStartAt = changedTime(
      draft.workshopSubmissionStartAt,
      original.workshopSubmissionStartAt,
      'submission_start_at',
      active,
    )
    const submissionEndAt = changedTime(
      draft.workshopSubmissionEndAt,
      original.workshopSubmissionEndAt,
      'submission_end_at',
      active,
    )
    const assessmentStartAt = changedTime(
      draft.workshopAssessmentStartAt,
      original.workshopAssessmentStartAt,
      'assessment_start_at',
      active,
    )
    const assessmentEndAt = changedTime(
      draft.workshopAssessmentEndAt,
      original.workshopAssessmentEndAt,
      'assessment_end_at',
      active,
    )
    return {
      type: 'workshop',
      id,
      body: {
        ...base,
        ...ws,
        ...(submissionStartAt !== undefined ? { submission_start_at: submissionStartAt } : {}),
        ...(submissionEndAt !== undefined ? { submission_end_at: submissionEndAt } : {}),
        ...(assessmentStartAt !== undefined ? { assessment_start_at: assessmentStartAt } : {}),
        ...(assessmentEndAt !== undefined ? { assessment_end_at: assessmentEndAt } : {}),
      },
    }
  }

  if (draft.type === 'database') {
    const db = validateDatabaseBase(draft, active)
    const openAt = changedTime(draft.databaseOpenAt, original.databaseOpenAt, 'open_at', active)
    const closeAt = changedTime(draft.databaseCloseAt, original.databaseCloseAt, 'close_at', active)
    return {
      type: 'database',
      id,
      body: {
        ...base,
        ...db,
        ...(openAt !== undefined ? { open_at: openAt } : {}),
        ...(closeAt !== undefined ? { close_at: closeAt } : {}),
      },
    }
  }

  if (draft.type === 'scorm') {
    const openAt = changedTime(draft.scormOpenAt, original.scormOpenAt, 'open_at', active)
    const closeAt = changedTime(draft.scormCloseAt, original.scormCloseAt, 'close_at', active)
    return {
      type: 'scorm',
      id,
      body: {
        ...base,
        ...scormSettings(draft, active),
        ...(openAt !== undefined ? { open_at: openAt } : {}),
        ...(closeAt !== undefined ? { close_at: closeAt } : {}),
        ...(draft.file !== null
          ? { file: validatePackageFile(draft.file, courseMaxUploadBytes, active) }
          : {}),
      },
    }
  }
  if (draft.type === 'h5p') {
    validateWindow(draft.h5pOpenAt, draft.h5pCloseAt, active)
    const openAt = changedTime(draft.h5pOpenAt, original.h5pOpenAt, 'open_at', active)
    const closeAt = changedTime(draft.h5pCloseAt, original.h5pCloseAt, 'close_at', active)
    return {
      type: 'h5p',
      id,
      body: {
        ...base,
        ...(openAt !== undefined ? { open_at: openAt } : {}),
        ...(closeAt !== undefined ? { close_at: closeAt } : {}),
        ...(draft.file !== null
          ? { file: validatePackageFile(draft.file, courseMaxUploadBytes, active, 'h5p') }
          : {}),
      },
    }
  }
  if (draft.type === 'imscp') {
    return {
      type: 'imscp',
      id,
      body: {
        ...base,
        ...(draft.file !== null
          ? { file: validatePackageFile(draft.file, courseMaxUploadBytes, active) }
          : {}),
      },
    }
  }

  return {
    type: 'activity',
    id,
    body: {
      ...base,
      ...(draft.type === 'url' ? { external_url: draft.url.trim() } : {}),
      ...(draft.type === 'page'
        ? { content_format: draft.contentFormat, body: draft.body }
        : {}),
      ...(draft.type === 'text_media' ? { body: draft.body } : {}),
    },
  }
}
