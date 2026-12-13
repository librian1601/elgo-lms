/** Hard server limits for Folder resources (mirrors backend modules/activity/models.go). */
export const MAX_FOLDER_PER_FILE_BYTES = 25 * 1024 * 1024
export const MAX_FOLDER_FILES = 50
export const MAX_FOLDER_UPLOAD_BATCH = 20
export const MAX_FOLDER_TOTAL_BYTES = 100 * 1024 * 1024

export function effectiveFolderPerFileLimit(courseMaxUploadBytes?: number): number {
  if (courseMaxUploadBytes !== undefined && courseMaxUploadBytes > 0) {
    return Math.min(MAX_FOLDER_PER_FILE_BYTES, courseMaxUploadBytes)
  }
  return MAX_FOLDER_PER_FILE_BYTES
}

export type FolderValidationError =
  | { readonly kind: 'batch_limit'; readonly max: number }
  | { readonly kind: 'max_files'; readonly max: number }
  | { readonly kind: 'empty_file'; readonly name: string }
  | { readonly kind: 'too_large'; readonly name: string; readonly limit: number }
  | { readonly kind: 'max_total'; readonly limit: number }

export interface FolderValidationContext {
  readonly existingCount: number
  readonly existingBytes: number
  readonly perFileLimitBytes: number
}

/** Validates a batch of candidate files before uploading to a folder resource. */
export function validateFolderUploadBatch(
  candidates: readonly Pick<File, 'name' | 'size'>[],
  context: FolderValidationContext,
): FolderValidationError | null {
  if (candidates.length === 0) {
    return null
  }
  if (candidates.length > MAX_FOLDER_UPLOAD_BATCH) {
    return { kind: 'batch_limit', max: MAX_FOLDER_UPLOAD_BATCH }
  }
  if (context.existingCount + candidates.length > MAX_FOLDER_FILES) {
    return { kind: 'max_files', max: MAX_FOLDER_FILES }
  }
  let runningBytes = context.existingBytes
  for (const file of candidates) {
    if (file.size <= 0) {
      return { kind: 'empty_file', name: file.name }
    }
    if (file.size > context.perFileLimitBytes) {
      return { kind: 'too_large', name: file.name, limit: context.perFileLimitBytes }
    }
    runningBytes += file.size
    if (runningBytes > MAX_FOLDER_TOTAL_BYTES) {
      return { kind: 'max_total', limit: MAX_FOLDER_TOTAL_BYTES }
    }
  }
  return null
}

export type FileVisualKind =
  | 'pdf'
  | 'image'
  | 'spreadsheet'
  | 'archive'
  | 'code'
  | 'audio'
  | 'video'
  | 'document'
  | 'other'

const SPREADSHEET_EXT = /\.(csv|tsv|xlsx?|ods)$/i
const ARCHIVE_EXT = /\.(zip|tar|gz|tgz|7z|rar|bz2|xz)$/i
const CODE_EXT = /\.(js|ts|tsx|jsx|py|go|java|c|cpp|h|rs|rb|php|html?|css|json|ya?ml|xml|sql|sh|md)$/i
const IMAGE_EXT = /\.(png|jpe?g|webp|gif|bmp|avif)$/i
const AUDIO_EXT = /\.(mp3|wav|ogg|m4a|flac|aac)$/i
const VIDEO_EXT = /\.(mp4|webm|mov|mkv|avi)$/i
const DOC_EXT = /\.(docx?|odt|rtf|txt|pptx?|odp)$/i

/** Classifies a folder file into an icon category using MIME type and filename extension. */
export function classifyFileKind(filename: string, contentType: string): FileVisualKind {
  const mime = contentType.toLowerCase()
  if (mime === 'application/pdf' || /\.pdf$/i.test(filename)) {
    return 'pdf'
  }
  if (mime.startsWith('image/') || IMAGE_EXT.test(filename)) {
    return 'image'
  }
  if (mime.startsWith('audio/') || AUDIO_EXT.test(filename)) {
    return 'audio'
  }
  if (mime.startsWith('video/') || VIDEO_EXT.test(filename)) {
    return 'video'
  }
  if (
    mime.includes('spreadsheet') ||
    mime.includes('excel') ||
    mime === 'text/csv' ||
    SPREADSHEET_EXT.test(filename)
  ) {
    return 'spreadsheet'
  }
  if (
    mime.includes('zip') ||
    mime.includes('tar') ||
    mime.includes('compressed') ||
    ARCHIVE_EXT.test(filename)
  ) {
    return 'archive'
  }
  if (
    mime === 'application/json' ||
    mime === 'application/xml' ||
    mime === 'text/javascript' ||
    CODE_EXT.test(filename)
  ) {
    return 'code'
  }
  if (
    mime.startsWith('text/') ||
    mime.includes('wordprocessing') ||
    mime.includes('presentation') ||
    DOC_EXT.test(filename)
  ) {
    return 'document'
  }
  return 'other'
}
