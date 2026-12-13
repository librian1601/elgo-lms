import type { SiteLocale } from '../../../core/i18n/index.ts'
import { EMPTY_QUIZ_SETTINGS, toCreateQuiz } from '../../quizzes/utils/quizDraft.ts'
import type { QuizSettingsDraft } from '../../quizzes/utils/quizDraft.ts'
import type { ActivityChange, NewActivityInput } from '../hooks/useActivityQueries.ts'
import type { Forum, ForumType } from '../forum/types.ts'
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

const NO_STAGED_FILES: readonly File[] = Object.freeze([])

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

function parseMaxScore(input: string, locale?: SiteLocale): number {
  const value = parseDecimal(input)
  if (value === null) {
    const isEn = resolveLocale(locale) === 'en'
    throw invalidField(
      'max_score',
      isEn
        ? 'Enter a number for the maximum score, such as 100.'
        : 'Isi nilai maksimal dengan angka, misalnya 100.',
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

const toIso = (local: string): string => new Date(local).toISOString()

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
          ...(draft.dueAt !== '' ? { due_at: toIso(draft.dueAt) } : {}),
          ...(draft.allowLate && draft.lateCutoffAt !== ''
            ? { late_cutoff_at: toIso(draft.lateCutoffAt) }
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
  }
}

/** Undefined leaves a time as it is, so that its seconds survive an edit. */
function changedTime(next: string, original: string): string | null | undefined {
  if (next === original) {
    return undefined
  }
  return next === '' ? null : toIso(next)
}

export function toActivityChange(
  id: string,
  draft: ActivityDraft,
  original: ActivityDraft,
  locale?: SiteLocale,
): ActivityChange {
  const active = resolveLocale(locale)
  const base = { title: draft.title, summary: draft.summary, is_visible: draft.isVisible }

  if (draft.type === 'assignment') {
    const dueAt = changedTime(draft.dueAt, original.dueAt)
    const lateCutoffAt = changedTime(
      draft.allowLate ? draft.lateCutoffAt : '',
      original.lateCutoffAt,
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
