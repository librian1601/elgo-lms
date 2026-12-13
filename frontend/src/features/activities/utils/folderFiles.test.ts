import assert from 'node:assert/strict'
import { describe, it } from 'node:test'
import {
  classifyFileKind,
  effectiveFolderPerFileLimit,
  MAX_FOLDER_FILES,
  MAX_FOLDER_PER_FILE_BYTES,
  MAX_FOLDER_TOTAL_BYTES,
  MAX_FOLDER_UPLOAD_BATCH,
  validateFolderUploadBatch,
} from './folderFiles.ts'

describe('effectiveFolderPerFileLimit', () => {
  it('clamps course upload limit to server maximum', () => {
    assert.equal(effectiveFolderPerFileLimit(undefined), MAX_FOLDER_PER_FILE_BYTES)
    assert.equal(effectiveFolderPerFileLimit(5 * 1024 * 1024), 5 * 1024 * 1024)
    assert.equal(effectiveFolderPerFileLimit(100 * 1024 * 1024), MAX_FOLDER_PER_FILE_BYTES)
  })
})

describe('validateFolderUploadBatch', () => {
  const baseContext = {
    existingCount: 0,
    existingBytes: 0,
    perFileLimitBytes: 5 * 1024 * 1024,
  }

  it('accepts valid multi-file batches within limits', () => {
    assert.equal(
      validateFolderUploadBatch(
        [
          { name: 'slides.pdf', size: 1024 * 1024 },
          { name: 'notes.txt', size: 2048 },
        ],
        baseContext,
      ),
      null,
    )
  })

  it('rejects empty files and files exceeding course per-file limit', () => {
    assert.deepEqual(
      validateFolderUploadBatch([{ name: 'empty.txt', size: 0 }], baseContext),
      { kind: 'empty_file', name: 'empty.txt' },
    )
    assert.deepEqual(
      validateFolderUploadBatch([{ name: 'huge.pdf', size: 6 * 1024 * 1024 }], baseContext),
      { kind: 'too_large', name: 'huge.pdf', limit: 5 * 1024 * 1024 },
    )
  })

  it('rejects batches exceeding batch cap, max folder file count, or 100 MiB total cap', () => {
    const tooManyBatch = Array.from({ length: MAX_FOLDER_UPLOAD_BATCH + 1 }, (_, i) => ({
      name: `f${i}.txt`,
      size: 100,
    }))
    assert.deepEqual(validateFolderUploadBatch(tooManyBatch, baseContext), {
      kind: 'batch_limit',
      max: MAX_FOLDER_UPLOAD_BATCH,
    })

    assert.deepEqual(
      validateFolderUploadBatch([{ name: 'one-more.pdf', size: 100 }], {
        ...baseContext,
        existingCount: MAX_FOLDER_FILES,
      }),
      { kind: 'max_files', max: MAX_FOLDER_FILES },
    )

    assert.deepEqual(
      validateFolderUploadBatch([{ name: 'overflow.bin', size: 2 * 1024 * 1024 }], {
        existingCount: 4,
        existingBytes: MAX_FOLDER_TOTAL_BYTES - 1024,
        perFileLimitBytes: MAX_FOLDER_PER_FILE_BYTES,
      }),
      { kind: 'max_total', limit: MAX_FOLDER_TOTAL_BYTES },
    )
  })
})

describe('classifyFileKind', () => {
  it('classifies common academic file formats accurately', () => {
    assert.equal(classifyFileKind('syllabus.pdf', 'application/pdf'), 'pdf')
    assert.equal(classifyFileKind('diagram.webp', 'image/webp'), 'image')
    assert.equal(classifyFileKind('grades.csv', 'text/csv'), 'spreadsheet')
    assert.equal(classifyFileKind('samples.zip', 'application/zip'), 'archive')
    assert.equal(classifyFileKind('main.go', 'text/plain'), 'code')
    assert.equal(classifyFileKind('lecture.mp4', 'video/mp4'), 'video')
    assert.equal(classifyFileKind('podcast.mp3', 'audio/mpeg'), 'audio')
    assert.equal(classifyFileKind('slides.pptx', 'application/octet-stream'), 'document')
    assert.equal(classifyFileKind('mystery.bin', 'application/octet-stream'), 'other')
  })
})
