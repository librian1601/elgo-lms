import type { TranslationKey } from '../../../core/i18n/index.ts'
import type { CloneCourseRequest, Course, CourseStatus, CourseVisibility } from '../types.ts'

/** Maximum accepted .elgo backup archive size (100 MiB), matching backend MaxBackupBytes. */
export const MAX_BACKUP_BYTES = 100 * 1024 * 1024

export const MAX_TITLE_LENGTH = 200
export const MAX_SHORT_NAME_LENGTH = 100
export const MAX_CODE_LENGTH = 50

const ELGO_EXTENSION = /\.elgo$/i

export interface CloneCourseDraft {
  readonly title: string
  readonly shortName: string
  readonly code: string
  readonly categoryId: string
  readonly status: CourseStatus
  readonly visibility: CourseVisibility
}

export type CloneDraftErrorKey =
  | 'title_required'
  | 'title_too_long'
  | 'short_name_required'
  | 'short_name_too_long'
  | 'code_too_long'
  | 'category_required'

export type CloneDraftErrors = Partial<
  Record<'title' | 'short_name' | 'code' | 'category_id', CloneDraftErrorKey>
>

export interface RestoreFileLike {
  readonly name: string
  readonly size: number
}

export interface RestoreCourseDraft {
  readonly file: RestoreFileLike | null
  readonly categoryId: string
  readonly title: string
  readonly shortName: string
  readonly code: string
  readonly status: CourseStatus
  readonly visibility: CourseVisibility
}

export type RestoreDraftErrorKey =
  | 'file_required'
  | 'file_extension'
  | 'file_empty'
  | 'file_too_large'
  | 'category_required'
  | 'title_too_long'
  | 'short_name_too_long'
  | 'code_too_long'

export type RestoreDraftErrors = Partial<
  Record<'file' | 'category_id' | 'title' | 'short_name' | 'code', RestoreDraftErrorKey>
>

/** Suggests initial form values when opening the Clone Course dialog. */
export function suggestCloneDraft(
  source: Pick<Course, 'title' | 'short_name' | 'code' | 'category_id' | 'visibility'>,
  copySuffix: string,
  defaultCategoryId: string,
): CloneCourseDraft {
  const suffix = copySuffix.trim()
  const baseTitle = source.title.trim()
  const titleWithSuffix = suffix !== '' ? `${baseTitle} ${suffix}` : `${baseTitle} (Copy)`
  const baseShort = (source.short_name.trim() !== '' ? source.short_name : source.code).trim()
  const shortWithSuffix = `${baseShort}-copy`

  return {
    title: titleWithSuffix.slice(0, MAX_TITLE_LENGTH),
    shortName: shortWithSuffix.slice(0, MAX_SHORT_NAME_LENGTH),
    code: '',
    categoryId: defaultCategoryId,
    status: 'draft',
    visibility: source.visibility,
  }
}

/** Validates clone course draft fields on the client before submitting. */
export function validateCloneDraft(draft: CloneCourseDraft): CloneDraftErrors {
  const errors: CloneDraftErrors = {}
  const title = draft.title.trim()
  const shortName = draft.shortName.trim()
  const code = draft.code.trim()

  if (title === '') {
    errors.title = 'title_required'
  } else if (title.length > MAX_TITLE_LENGTH) {
    errors.title = 'title_too_long'
  }

  if (shortName === '') {
    errors.short_name = 'short_name_required'
  } else if (shortName.length > MAX_SHORT_NAME_LENGTH) {
    errors.short_name = 'short_name_too_long'
  }

  if (code.length > MAX_CODE_LENGTH) {
    errors.code = 'code_too_long'
  }

  if (draft.categoryId.trim() === '') {
    errors.category_id = 'category_required'
  }

  return errors
}

/** Builds a CloneCourseRequest payload from a validated CloneCourseDraft. */
export function buildCloneCourseRequest(draft: CloneCourseDraft): CloneCourseRequest {
  const code = draft.code.trim()
  return {
    title: draft.title.trim(),
    short_name: draft.shortName.trim(),
    ...(code !== '' ? { code } : {}),
    category_id: draft.categoryId.trim(),
    status: draft.status,
    visibility: draft.visibility,
  }
}

/** Validates a picked .elgo archive file independently (useful for instant picker feedback). */
export function validateBackupFile(
  file: RestoreFileLike | null,
): Extract<
  RestoreDraftErrorKey,
  'file_required' | 'file_extension' | 'file_empty' | 'file_too_large'
> | null {
  if (file === null) {
    return 'file_required'
  }
  if (!ELGO_EXTENSION.test(file.name.trim())) {
    return 'file_extension'
  }
  if (file.size <= 0) {
    return 'file_empty'
  }
  if (file.size > MAX_BACKUP_BYTES) {
    return 'file_too_large'
  }
  return null
}

/** Validates the full Restore .elgo form draft before uploading. */
export function validateRestoreDraft(draft: RestoreCourseDraft): RestoreDraftErrors {
  const errors: RestoreDraftErrors = {}
  const fileError = validateBackupFile(draft.file)
  if (fileError !== null) {
    errors.file = fileError
  }
  if (draft.categoryId.trim() === '') {
    errors.category_id = 'category_required'
  }
  if (draft.title.trim().length > MAX_TITLE_LENGTH) {
    errors.title = 'title_too_long'
  }
  if (draft.shortName.trim().length > MAX_SHORT_NAME_LENGTH) {
    errors.short_name = 'short_name_too_long'
  }
  if (draft.code.trim().length > MAX_CODE_LENGTH) {
    errors.code = 'code_too_long'
  }
  return errors
}

/** Formats a byte size cleanly for file selection feedback. */
export function formatBackupFileSize(bytes: number): string {
  if (bytes < 1024) {
    return `${bytes} B`
  }
  if (bytes < 1024 * 1024) {
    return `${(bytes / 1024).toFixed(1)} KB`
  }
  return `${(bytes / (1024 * 1024)).toFixed(2)} MB`
}

/** Maps backend .elgo security & conflict error codes to i18n translation keys. */
export const BACKUP_ERROR_CODE_KEYS: Readonly<Record<string, TranslationKey>> = {
  course_code_taken: 'course.transfer.cloneCodeTaken',
  backup_invalid_archive: 'course.transfer.errBackupInvalidArchive',
  backup_too_large: 'course.transfer.errBackupTooLarge',
  backup_too_many_files: 'course.transfer.errBackupTooManyFiles',
  backup_unsafe_path: 'course.transfer.errBackupUnsafePath',
  backup_unsafe_entry: 'course.transfer.errBackupUnsafeEntry',
  backup_expands_too_much: 'course.transfer.errBackupExpandsTooMuch',
  backup_invalid_manifest: 'course.transfer.errBackupInvalidManifest',
  backup_unsupported_schema: 'course.transfer.errBackupUnsupportedSchema',
  backup_invalid_schema: 'course.transfer.errBackupInvalidSchema',
  backup_missing_asset: 'course.transfer.errBackupMissingAsset',
  backup_invalid_media: 'course.transfer.errBackupInvalidMedia',
  // M7-03 package validator codes surfaced when an embedded imscp/scorm/h5p package is unsafe
  package_invalid_archive: 'course.transfer.errPackageUnsafe',
  package_too_large: 'course.transfer.errPackageUnsafe',
  package_too_many_files: 'course.transfer.errPackageUnsafe',
  package_unsafe_path: 'course.transfer.errPackageUnsafe',
  package_unsafe_entry: 'course.transfer.errPackageUnsafe',
  package_expands_too_much: 'course.transfer.errPackageUnsafe',
  package_unsafe_file_type: 'course.transfer.errPackageUnsafe',
  package_invalid_manifest: 'course.transfer.errPackageUnsafe',
}

export function mapBackupErrorCode(code: string): TranslationKey | undefined {
  return BACKUP_ERROR_CODE_KEYS[code]
}

/**
 * Delay before revoking blob: object URLs so Chrome download managers (e.g. Chrono),
 * Safari, and Firefox can finish reading large .elgo backups asynchronously.
 */
export const BLOB_REVOKE_DELAY_MS = 60_000

export interface DownloadAnchorLike {
  href: string
  download: string
  rel: string
  style: { display: string }
  click(): void
  remove(): void
}

export interface BlobDownloadEnv<TAnchor extends DownloadAnchorLike = DownloadAnchorLike> {
  readonly createObjectURL: (blob: Blob) => string
  readonly revokeObjectURL: (url: string) => void
  readonly createAnchor: () => TAnchor
  readonly appendToBody: (anchor: TAnchor) => void
  readonly scheduleRevoke: (callback: () => void, delayMs: number) => void
}

/**
 * Attaches a temporary hidden <a> element to document.body before calling .click()
 * and schedules URL.revokeObjectURL after BLOB_REVOKE_DELAY_MS (60s) instead of
 * revoking synchronously.
 */
export function triggerBlobDownloadWithEnv<TAnchor extends DownloadAnchorLike>(
  blob: Blob,
  filename: string,
  env: BlobDownloadEnv<TAnchor>,
): void {
  const objectUrl = env.createObjectURL(blob)
  const anchor = env.createAnchor()
  anchor.href = objectUrl
  anchor.download = filename
  anchor.rel = 'noopener'
  anchor.style.display = 'none'
  env.appendToBody(anchor)
  anchor.click()
  anchor.remove()
  env.scheduleRevoke(() => env.revokeObjectURL(objectUrl), BLOB_REVOKE_DELAY_MS)
}

/** Browser-backed wrapper for downloading a generated .elgo backup Blob. */
export function triggerBlobDownload(blob: Blob, filename: string): void {
  triggerBlobDownloadWithEnv(blob, filename, {
    createObjectURL: (value) => URL.createObjectURL(value),
    revokeObjectURL: (url) => URL.revokeObjectURL(url),
    createAnchor: () => document.createElement('a'),
    appendToBody: (anchor) => {
      document.body.append(anchor)
    },
    scheduleRevoke: (callback, delayMs) => {
      window.setTimeout(callback, delayMs)
    },
  })
}
