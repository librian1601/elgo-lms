import assert from 'node:assert/strict'
import { describe, it } from 'node:test'
import {
  BLOB_REVOKE_DELAY_MS,
  buildCloneCourseRequest,
  formatBackupFileSize,
  mapBackupErrorCode,
  MAX_BACKUP_BYTES,
  suggestCloneDraft,
  triggerBlobDownloadWithEnv,
  validateBackupFile,
  validateCloneDraft,
  validateRestoreDraft,
} from './courseTransfer.ts'

describe('courseTransfer utils', () => {
  it('suggestCloneDraft derives draft defaults and respects title/short_name bounds', () => {
    const draft = suggestCloneDraft(
      {
        title: 'Algoritma & Struktur Data',
        short_name: 'ASD-101',
        code: 'ASD-101',
        category_id: 'cat-1',
        visibility: 'private',
      },
      '(Salinan)',
      'cat-2',
    )
    assert.equal(draft.title, 'Algoritma & Struktur Data (Salinan)')
    assert.equal(draft.shortName, 'ASD-101-copy')
    assert.equal(draft.code, '')
    assert.equal(draft.categoryId, 'cat-2')
    assert.equal(draft.status, 'draft')
    assert.equal(draft.visibility, 'private')
  })

  it('validateCloneDraft catches missing and overlong fields and builds clean payload', () => {
    assert.deepEqual(
      validateCloneDraft({
        title: '   ',
        shortName: '',
        code: 'x'.repeat(51),
        categoryId: '',
        status: 'draft',
        visibility: 'private',
      }),
      {
        title: 'title_required',
        short_name: 'short_name_required',
        code: 'code_too_long',
        category_id: 'category_required',
      },
    )

    assert.deepEqual(
      validateCloneDraft({
        title: 'a'.repeat(201),
        shortName: 'b'.repeat(101),
        code: 'OK-CODE',
        categoryId: 'cat-1',
        status: 'published',
        visibility: 'public',
      }),
      {
        title: 'title_too_long',
        short_name: 'short_name_too_long',
      },
    )

    const valid = {
      title: '  Basis Data Lanjut  ',
      shortName: '  BDL-2026  ',
      code: '   ',
      categoryId: 'cat-1',
      status: 'draft' as const,
      visibility: 'private' as const,
    }
    assert.deepEqual(validateCloneDraft(valid), {})
    assert.deepEqual(buildCloneCourseRequest(valid), {
      title: 'Basis Data Lanjut',
      short_name: 'BDL-2026',
      category_id: 'cat-1',
      status: 'draft',
      visibility: 'private',
    })
  })

  it('validateBackupFile enforces .elgo extension, non-empty size, and 100 MiB cap', () => {
    assert.equal(validateBackupFile(null), 'file_required')
    assert.equal(validateBackupFile({ name: 'course.zip', size: 1024 }), 'file_extension')
    assert.equal(validateBackupFile({ name: 'course.elgo.zip', size: 1024 }), 'file_extension')
    assert.equal(validateBackupFile({ name: 'course.elgo', size: 0 }), 'file_empty')
    assert.equal(
      validateBackupFile({ name: 'huge.elgo', size: MAX_BACKUP_BYTES + 1 }),
      'file_too_large',
    )
    assert.equal(validateBackupFile({ name: 'Course-2026.ELGO', size: MAX_BACKUP_BYTES }), null)
  })

  it('validateRestoreDraft validates file, category, and optional overrides', () => {
    assert.deepEqual(
      validateRestoreDraft({
        file: { name: 'evil.svg', size: 400 },
        categoryId: '',
        title: 't'.repeat(201),
        shortName: 's'.repeat(101),
        code: 'c'.repeat(51),
        status: 'draft',
        visibility: 'private',
      }),
      {
        file: 'file_extension',
        category_id: 'category_required',
        title: 'title_too_long',
        short_name: 'short_name_too_long',
        code: 'code_too_long',
      },
    )

    assert.deepEqual(
      validateRestoreDraft({
        file: { name: 'math-backup.elgo', size: 2048 },
        categoryId: 'cat-9',
        title: '',
        shortName: '',
        code: '',
        status: 'draft',
        visibility: 'private',
      }),
      {},
    )
  })

  it('mapBackupErrorCode maps security & conflict error codes to i18n keys', () => {
    assert.equal(mapBackupErrorCode('backup_unsafe_path'), 'course.transfer.errBackupUnsafePath')
    assert.equal(mapBackupErrorCode('backup_invalid_media'), 'course.transfer.errBackupInvalidMedia')
    assert.equal(mapBackupErrorCode('backup_expands_too_much'), 'course.transfer.errBackupExpandsTooMuch')
    assert.equal(mapBackupErrorCode('course_code_taken'), 'course.transfer.cloneCodeTaken')
    assert.equal(mapBackupErrorCode('package_unsafe_path'), 'course.transfer.errPackageUnsafe')
    assert.equal(mapBackupErrorCode('unknown_code'), undefined)
  })

  it('formatBackupFileSize formats bytes, kilobytes, and megabytes cleanly', () => {
    assert.equal(formatBackupFileSize(512), '512 B')
    assert.equal(formatBackupFileSize(2048), '2.0 KB')
    assert.equal(formatBackupFileSize(5 * 1024 * 1024), '5.00 MB')
  })

  it('triggerBlobDownloadWithEnv appends anchor before click and defers URL.revokeObjectURL by 60s', () => {
    const events: string[] = []
    let scheduledCallback: (() => void) | null = null
    let scheduledDelay = -1
    const anchor = {
      href: '',
      download: '',
      rel: '',
      style: { display: '' },
      click() {
        events.push('click')
      },
      remove() {
        events.push('remove')
      },
    }

    const blob = new Blob(['backup-bytes'], { type: 'application/zip' })
    triggerBlobDownloadWithEnv(blob, 'math-backup.elgo', {
      createObjectURL: () => {
        events.push('createObjectURL')
        return 'blob:https://elgo.local/fake-id'
      },
      revokeObjectURL: (url) => {
        events.push(`revoke:${url}`)
      },
      createAnchor: () => anchor,
      appendToBody: (el) => {
        assert.equal(el, anchor)
        assert.equal(el.href, 'blob:https://elgo.local/fake-id')
        assert.equal(el.download, 'math-backup.elgo')
        assert.equal(el.rel, 'noopener')
        assert.equal(el.style.display, 'none')
        events.push('appendToBody')
      },
      scheduleRevoke: (cb, delayMs) => {
        events.push(`schedule:${delayMs}`)
        scheduledCallback = cb
        scheduledDelay = delayMs
      },
    })

    // Revocation must NOT happen synchronously after click().
    assert.deepEqual(events, [
      'createObjectURL',
      'appendToBody',
      'click',
      'remove',
      `schedule:${BLOB_REVOKE_DELAY_MS}`,
    ])
    assert.equal(scheduledDelay, 60_000)
    assert.ok(scheduledCallback !== null)

    ;(scheduledCallback as () => void)()
    assert.deepEqual(events.at(-1), 'revoke:blob:https://elgo.local/fake-id')
  })
})
