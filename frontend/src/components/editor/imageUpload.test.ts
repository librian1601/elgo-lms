import assert from 'node:assert/strict'
import { describe, it } from 'node:test'
import {
  effectiveInlineImageMaxBytes,
  isSafeCourseMediaSrc,
  MAX_INLINE_IMAGE_BYTES,
  validateInlineImageFile,
} from './imageUpload.ts'

describe('validateInlineImageFile', () => {
  it('accepts valid PNG, JPEG, and WebP files within limit', () => {
    assert.equal(validateInlineImageFile({ name: 'diagram.png', type: 'image/png', size: 1024 }), null)
    assert.equal(validateInlineImageFile({ name: 'photo.JPG', type: 'image/jpeg', size: 4096 }), null)
    assert.equal(validateInlineImageFile({ name: 'banner.webp', type: 'image/webp', size: 2048 }), null)
    // Some browsers omit MIME type on drag-and-drop; extension still validates.
    assert.equal(validateInlineImageFile({ name: 'chart.jpeg', type: '', size: 512 }), null)
  })

  it('explicitly rejects SVG and SVGZ files by extension or MIME type', () => {
    assert.equal(
      validateInlineImageFile({ name: 'icon.svg', type: 'image/svg+xml', size: 256 }),
      'svg_rejected',
    )
    assert.equal(
      validateInlineImageFile({ name: 'vector.SVGZ', type: '', size: 256 }),
      'svg_rejected',
    )
    assert.equal(
      validateInlineImageFile({ name: 'disguised.png', type: 'image/svg+xml', size: 256 }),
      'svg_rejected',
    )
  })

  it('rejects unsupported formats such as GIF or PDF', () => {
    assert.equal(
      validateInlineImageFile({ name: 'anim.gif', type: 'image/gif', size: 1024 }),
      'type_rejected',
    )
    assert.equal(
      validateInlineImageFile({ name: 'doc.pdf', type: 'application/pdf', size: 1024 }),
      'type_rejected',
    )
    assert.equal(
      validateInlineImageFile({ name: 'fake.png', type: 'text/html', size: 1024 }),
      'type_rejected',
    )
  })

  it('enforces size cap clamped by course upload limit', () => {
    assert.equal(effectiveInlineImageMaxBytes(undefined), MAX_INLINE_IMAGE_BYTES)
    assert.equal(effectiveInlineImageMaxBytes(25 * 1024 * 1024), MAX_INLINE_IMAGE_BYTES)
    assert.equal(effectiveInlineImageMaxBytes(512 * 1024), 512 * 1024)

    assert.equal(
      validateInlineImageFile({ name: 'big.png', type: 'image/png', size: MAX_INLINE_IMAGE_BYTES + 1 }),
      'too_large',
    )
    assert.equal(
      validateInlineImageFile({ name: 'empty.png', type: 'image/png', size: 0 }),
      'too_large',
    )
    assert.equal(
      validateInlineImageFile({ name: 'over-course.png', type: 'image/png', size: 600 * 1024 }, 512 * 1024),
      'too_large',
    )
  })
})

describe('isSafeCourseMediaSrc', () => {
  it('accepts permanent UUID-based PNG, JPG, and WebP course media URLs', () => {
    assert.equal(
      isSafeCourseMediaSrc('/api/v1/course-media/0195f1a2-b3c4-7d8e-9f01-23456789abcd.png'),
      true,
    )
    assert.equal(
      isSafeCourseMediaSrc('/api/v1/course-media/0195f1a2-b3c4-7d8e-9f01-23456789abcd.jpg'),
      true,
    )
    assert.equal(
      isSafeCourseMediaSrc('/api/v1/course-media/0195f1a2-b3c4-7d8e-9f01-23456789abcd.webp'),
      true,
    )
  })

  it('rejects external URLs, SVG, data URIs, and path traversal', () => {
    assert.equal(isSafeCourseMediaSrc('https://evil.example/img.png'), false)
    assert.equal(isSafeCourseMediaSrc('data:image/png;base64,AAAA'), false)
    assert.equal(isSafeCourseMediaSrc('javascript:alert(1)'), false)
    assert.equal(
      isSafeCourseMediaSrc('/api/v1/course-media/0195f1a2-b3c4-7d8e-9f01-23456789abcd.svg'),
      false,
    )
    assert.equal(
      isSafeCourseMediaSrc('/api/v1/course-media/../avatars/0195f1a2-b3c4-7d8e-9f01-23456789abcd.png'),
      false,
    )
    assert.equal(isSafeCourseMediaSrc(null), false)
  })
})
