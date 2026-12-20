import assert from 'node:assert/strict'
import { describe, it } from 'node:test'
import type { Question } from '../types.ts'
import { evaluatePreviewAnswer, toPreviewAttemptQuestion } from './questionPreview.ts'

function baseQuestion(overrides: Partial<Question>): Question {
  return {
    id: 'q-1',
    course_id: 'c-1',
    kind: 'mcq',
    prompt: '<p>2 + 2 = ?</p>',
    payload: {
      options: [
        { id: 'a', text: '3' },
        { id: 'b', text: '4' },
      ],
      correct_option_id: 'b',
    },
    default_points: 4,
    tags: [],
    created_by: 'u-1',
    created_at: '2026-12-20T00:00:00Z',
    updated_at: '2026-12-20T00:00:00Z',
    ...overrides,
  }
}

describe('questionPreview helpers', () => {
  it('projects a bank question into AttemptQuestion for AnswerControls', () => {
    const q = baseQuestion({
      kind: 'essay',
      payload: { guidance: '<p>Tulis 2 paragraf.</p>', rubric: '<p>Skor 4</p>' },
    })
    const projected = toPreviewAttemptQuestion(q)
    assert.equal(projected.question_id, 'q-1')
    assert.equal(projected.points, 4)
    assert.equal(projected.guidance, '<p>Tulis 2 paragraf.</p>')
    assert.equal(projected.page_number, 1)
    assert.deepEqual(projected.answer_key, q.payload)
  })

  it('evaluates mcq, true_false, short_answer, multi_select, and essay locally', () => {
    const mcq = baseQuestion({})
    assert.deepEqual(evaluatePreviewAnswer(mcq, undefined), {
      status: 'unanswered',
      earnedPoints: 0,
      maxPoints: 4,
    })
    assert.deepEqual(evaluatePreviewAnswer(mcq, { option_id: 'b' }), {
      status: 'correct',
      earnedPoints: 4,
      maxPoints: 4,
    })
    assert.deepEqual(evaluatePreviewAnswer(mcq, { option_id: 'a' }), {
      status: 'incorrect',
      earnedPoints: 0,
      maxPoints: 4,
    })

    const multiPartial = baseQuestion({
      kind: 'multi_select',
      payload: {
        options: [
          { id: 'a', text: 'A' },
          { id: 'b', text: 'B' },
          { id: 'c', text: 'C' },
        ],
        correct_option_ids: ['a', 'b'],
        scoring: 'partial',
      },
      default_points: 10,
    })
    assert.deepEqual(evaluatePreviewAnswer(multiPartial, { option_ids: ['a'] }), {
      status: 'partial',
      earnedPoints: 5,
      maxPoints: 10,
    })
    assert.deepEqual(evaluatePreviewAnswer(multiPartial, { option_ids: ['a', 'b'] }), {
      status: 'correct',
      earnedPoints: 10,
      maxPoints: 10,
    })

    const tf = baseQuestion({
      kind: 'true_false',
      payload: { correct_answer: true },
      default_points: 2,
    })
    assert.equal(evaluatePreviewAnswer(tf, { value: true }).status, 'correct')
    assert.equal(evaluatePreviewAnswer(tf, { value: false }).status, 'incorrect')

    const shortAns = baseQuestion({
      kind: 'short_answer',
      payload: { accepted_answers: ['New York'], case_sensitive: false },
      default_points: 3,
    })
    assert.equal(evaluatePreviewAnswer(shortAns, { text: '  new   york ' }).status, 'correct')
    assert.equal(evaluatePreviewAnswer(shortAns, { text: 'Boston' }).status, 'incorrect')

    const essay = baseQuestion({ kind: 'essay', payload: {}, default_points: 5 })
    assert.equal(evaluatePreviewAnswer(essay, { text: 'Jawaban panjang' }).status, 'manual')
    assert.equal(evaluatePreviewAnswer(essay, { text: '   ' }).status, 'unanswered')
  })
})
