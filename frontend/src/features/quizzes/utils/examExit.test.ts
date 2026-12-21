import assert from 'node:assert/strict'
import { describe, it } from 'node:test'
import type { AttemptStatus } from '../types.ts'
import { blocksExamExit, leavesExamPage } from './examExit.ts'
import type { ExamExitInput } from './examExit.ts'

const strictRunning: ExamExitInput = {
  examMode: 'strict',
  status: 'in_progress',
  isPreview: false,
  locked: false,
}

describe('blocksExamExit', () => {
  it('holds leaving a strict attempt in progress', () => {
    assert.equal(blocksExamExit(strictRunning), true)
  })

  it('never holds a standard exam', () => {
    assert.equal(blocksExamExit({ ...strictRunning, examMode: 'standard' }), false)
  })

  it('never holds a teacher preview of a strict exam', () => {
    assert.equal(blocksExamExit({ ...strictRunning, isPreview: true }), false)
  })

  it('lets go once the attempt is submitted or graded', () => {
    const finished: readonly AttemptStatus[] = ['submitted', 'auto_submitted', 'grading', 'graded']
    for (const status of finished) {
      assert.equal(blocksExamExit({ ...strictRunning, status }), false, status)
    }
  })

  it('lets go as soon as answering stops (time expired, force submitted, closed)', () => {
    // The server still says in_progress until it has closed the attempt.
    assert.equal(blocksExamExit({ ...strictRunning, locked: true }), false)
  })

  it('holds again when a time extension lifts the time-expired lock', () => {
    const expired = { ...strictRunning, locked: true }
    assert.equal(blocksExamExit(expired), false)
    assert.equal(blocksExamExit({ ...expired, locked: false }), true)
  })

  it('does not hold while nothing is loaded', () => {
    assert.equal(blocksExamExit({ ...strictRunning, examMode: undefined, status: undefined }), false)
  })

  it('reads an attempt without a mode (an older snapshot) as standard', () => {
    assert.equal(blocksExamExit({ ...strictRunning, examMode: undefined }), false)
  })
})

describe('leavesExamPage', () => {
  const exam = { pathname: '/courses/c-1/quizzes/q-1/attempts/a-1' }

  it('lets moving between questions through', () => {
    assert.equal(leavesExamPage(exam, { pathname: exam.pathname }), false)
  })

  it('catches Back to the quiz page, or any other page', () => {
    assert.equal(leavesExamPage(exam, { pathname: '/courses/c-1/activities/q-1' }), true)
    assert.equal(leavesExamPage(exam, { pathname: '/' }), true)
  })
})
