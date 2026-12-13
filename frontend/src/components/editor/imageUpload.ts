export const MAX_INLINE_IMAGE_BYTES = 2 * 1024 * 1024

export const INLINE_IMAGE_ACCEPT = '.png,.jpg,.jpeg,.webp,image/png,image/jpeg,image/webp'

/** Matches permanent inline course media URLs accepted by the server sanitizer. */
export const COURSE_MEDIA_SRC_REGEX =
  /^\/api\/v1\/course-media\/[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}\.(png|jpg|webp)$/

const ALLOWED_IMAGE_MIMES: ReadonlySet<string> = new Set([
  'image/png',
  'image/jpeg',
  'image/webp',
])
const ALLOWED_IMAGE_EXT = /\.(png|jpe?g|webp)$/i
const SVG_FILE_EXT = /\.svgz?$/i

export type InlineImageError = 'svg_rejected' | 'type_rejected' | 'too_large'

/** Returns whether a URL is a valid server-hosted safe inline course media path. */
export function isSafeCourseMediaSrc(src: unknown): src is string {
  return typeof src === 'string' && COURSE_MEDIA_SRC_REGEX.test(src)
}

/** Caps inline image uploads to the smaller of 2 MiB and the course upload limit. */
export function effectiveInlineImageMaxBytes(courseMaxUploadBytes?: number): number {
  if (courseMaxUploadBytes !== undefined && courseMaxUploadBytes > 0) {
    return Math.min(MAX_INLINE_IMAGE_BYTES, courseMaxUploadBytes)
  }
  return MAX_INLINE_IMAGE_BYTES
}

/**
 * Validates a selected inline image before uploading to /api/v1/courses/{courseId}/media.
 * Strictly accepts PNG, JPEG, and WebP; explicitly rejects SVG/SVGZ.
 */
export function validateInlineImageFile(
  file: Pick<File, 'name' | 'type' | 'size'>,
  maxBytes: number = MAX_INLINE_IMAGE_BYTES,
): InlineImageError | null {
  if (SVG_FILE_EXT.test(file.name) || file.type === 'image/svg+xml') {
    return 'svg_rejected'
  }
  if (
    !ALLOWED_IMAGE_EXT.test(file.name) ||
    (file.type !== '' && !ALLOWED_IMAGE_MIMES.has(file.type))
  ) {
    return 'type_rejected'
  }
  if (file.size <= 0 || file.size > maxBytes) {
    return 'too_large'
  }
  return null
}
