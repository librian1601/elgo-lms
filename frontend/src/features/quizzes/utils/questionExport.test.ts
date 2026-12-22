import assert from 'node:assert/strict'
import { describe, it } from 'node:test'
import { parseSkippedCount, questionExportOutcome } from './questionExport.ts'

describe('parseSkippedCount', () => {
  it('reads a whole number, trimmed', () => {
    assert.equal(parseSkippedCount('3'), 3)
    assert.equal(parseSkippedCount(' 12 '), 12)
    assert.equal(parseSkippedCount('0'), 0)
  })

  it('counts a missing header as none skipped', () => {
    assert.equal(parseSkippedCount(null), 0)
    assert.equal(parseSkippedCount(''), 0)
  })

  it('counts anything but a whole number as none skipped', () => {
    for (const value of ['-1', '2.5', 'abc', '1e3', '0x10', '3 4', '99999999999999999999']) {
      assert.equal(parseSkippedCount(value), 0, value)
    }
  })
})

describe('questionExportOutcome', () => {
  it('is empty for a 0-byte Aiken file whose questions were all skipped', () => {
    assert.deepEqual(questionExportOutcome(0, '3'), { kind: 'empty', skipped: 3 })
  })

  it('is empty without a skipped count when the scope has no questions', () => {
    assert.deepEqual(questionExportOutcome(0, '0'), { kind: 'empty', skipped: 0 })
    assert.deepEqual(questionExportOutcome(0, null), { kind: 'empty', skipped: 0 })
  })

  it('is partial when the file holds some questions and others were skipped', () => {
    assert.deepEqual(questionExportOutcome(128, '4'), { kind: 'partial', skipped: 4 })
  })

  it('is complete when nothing was skipped', () => {
    assert.deepEqual(questionExportOutcome(128, '0'), { kind: 'complete' })
    assert.deepEqual(questionExportOutcome(128, null), { kind: 'complete' })
  })

  it('never saves an empty file, whatever the header says', () => {
    assert.equal(questionExportOutcome(0, 'garbage').kind, 'empty')
  })
})
