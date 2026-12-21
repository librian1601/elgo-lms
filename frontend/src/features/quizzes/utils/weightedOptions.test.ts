import assert from 'node:assert/strict'
import { describe, it } from 'node:test'
import type { Question } from '../types.ts'
import { importPreviewOptions } from './questionImport.ts'
import { evaluatePreviewAnswer, toPreviewAttemptQuestion } from './questionPreview.ts'
import {
  checkWeightedOptions,
  hasWeightedQuestion,
  maxOptionWeight,
  parseWeight,
  pointsFollowPreset,
  presetWeightInputs,
  presetWeights,
  weightedKindChanges,
  weightedOptionViews,
  weightInputsOf,
} from './weightedOptions.ts'

const FIVE = ['o1', 'o2', 'o3', 'o4', 'o5'].map((id) => ({ id, text: `<p>${id}</p>` }))

describe('weight presets', () => {
  it('weighs options N…1 descending and 1…N ascending, following the real N', () => {
    assert.deepEqual(presetWeights(5, 'desc'), [5, 4, 3, 2, 1])
    assert.deepEqual(presetWeights(5, 'asc'), [1, 2, 3, 4, 5])
    assert.deepEqual(presetWeights(3, 'desc'), [3, 2, 1])
    assert.deepEqual(presetWeights(0, 'asc'), [])
  })

  it('keys the preset inputs by option id in option order', () => {
    assert.deepEqual(presetWeightInputs(FIVE, 'desc'), { o1: '5', o2: '4', o3: '3', o4: '2', o5: '1' })
    assert.deepEqual(presetWeightInputs(FIVE.slice(0, 2), 'asc'), { o1: '1', o2: '2' })
  })

  it('raises points still at 1 to N and keeps any other points', () => {
    assert.equal(pointsFollowPreset('1', 5), '5')
    assert.equal(pointsFollowPreset(' 1 ', 4), '4')
    assert.equal(pointsFollowPreset('2', 5), null)
    assert.equal(pointsFollowPreset('1', 0), null)
  })

  it('weighs a draft switched to weighted_mcq once, descending', () => {
    const draft = { options: FIVE, weights: {}, points: '1' }
    assert.deepEqual(weightedKindChanges(draft, 'weighted_mcq'), {
      weights: { o1: '5', o2: '4', o3: '3', o4: '2', o5: '1' },
      points: '5',
    })
    assert.deepEqual(weightedKindChanges({ ...draft, points: '10' }, 'weighted_mcq'), {
      weights: { o1: '5', o2: '4', o3: '3', o4: '2', o5: '1' },
    })
    // Weights already typed are kept when switching back and forth.
    assert.deepEqual(weightedKindChanges({ ...draft, weights: { o1: '2' } }, 'weighted_mcq'), {})
    assert.deepEqual(weightedKindChanges(draft, 'mcq'), {})
  })
})

describe('weighted draft validation', () => {
  it('parses weights from 0 to 1000 with a dot or comma decimal', () => {
    assert.equal(parseWeight('5'), 5)
    assert.equal(parseWeight(' 2,5 '), 2.5)
    assert.equal(parseWeight('0.0625'), 0.0625)
    assert.equal(parseWeight('0'), 0)
    assert.equal(parseWeight('1000'), 1000)
    for (const bad of ['', '-1', '1000.5', '1e3', 'lima', '1.23456', '2,5,1']) {
      assert.equal(parseWeight(bad), null, bad)
    }
  })

  it('accepts weighted options and drops blank rows', () => {
    const options = [...FIVE, { id: 'o6', text: '<p></p>' }]
    const result = checkWeightedOptions(options, { o1: '5', o2: '4', o3: '3', o4: '2', o5: '1' })
    assert.equal(result.ok, true)
    if (result.ok) {
      assert.equal(result.maxWeight, 5)
      assert.deepEqual(
        result.options.map((option) => [option.id, option.weight]),
        [
          ['o1', 5],
          ['o2', 4],
          ['o3', 3],
          ['o4', 2],
          ['o5', 1],
        ],
      )
      assert.equal(result.options[0]?.text, '<p>o1</p>')
    }
  })

  it('keeps options made only of an image', () => {
    const result = checkWeightedOptions(
      [
        { id: 'a', text: '<p><img src="/api/v1/course-media/x.png" alt=""></p>' },
        { id: 'b', text: 'B' },
      ],
      { a: '1', b: '0' },
    )
    assert.equal(result.ok, true)
  })

  it('names what is wrong', () => {
    const problem = (weights: Record<string, string>, options = FIVE.slice(0, 2)) => {
      const result = checkWeightedOptions(options, weights)
      return result.ok ? 'ok' : result.problem
    }
    assert.equal(problem({ o1: '1' }, FIVE.slice(0, 1)), 'too_few')
    assert.equal(problem({ o1: '1' }), 'missing_weight')
    assert.equal(problem({ o1: '1', o2: '  ' }), 'missing_weight')
    assert.equal(problem({ o1: '1', o2: '-2' }), 'invalid_weight')
    assert.equal(problem({ o1: '1', o2: '1001' }), 'invalid_weight')
    assert.equal(problem({ o1: '0', o2: '0' }), 'all_zero')
    assert.equal(problem({ o1: '0', o2: '0,5' }), 'ok')
  })

  it('reads the inputs back from a stored question', () => {
    assert.deepEqual(
      weightInputsOf([
        { id: 'a', text: 'A', weight: 5 },
        { id: 'b', text: 'B', weight: 0.25 },
        { id: 'c', text: 'C' },
      ]),
      { a: '5', b: '0.25' },
    )
    assert.deepEqual(weightInputsOf(undefined), {})
    assert.equal(maxOptionWeight([{ weight: 2 }, {}, { weight: 7 }]), 7)
    assert.equal(maxOptionWeight([]), 0)
  })
})

describe('weighted result display', () => {
  const shown = [
    { id: 'o3', text: 'C' },
    { id: 'o1', text: 'A' },
    { id: 'o2', text: 'B' },
  ]
  const key = {
    options: [
      { id: 'o1', text: 'A', weight: 5 },
      { id: 'o2', text: 'B', weight: 3 },
      { id: 'o3', text: 'C', weight: 1 },
    ],
  }

  it('keeps the order shown and marks the chosen and the highest-weight option', () => {
    assert.deepEqual(weightedOptionViews(shown, key, 'o2'), [
      { id: 'o3', text: 'C', index: 0, weight: 1, best: false, chosen: false },
      { id: 'o1', text: 'A', index: 1, weight: 5, best: true, chosen: false },
      { id: 'o2', text: 'B', index: 2, weight: 3, best: false, chosen: true },
    ])
  })

  it('marks every tied highest option, and the chosen one may be best', () => {
    const tied = { options: [...key.options.slice(0, 2), { id: 'o3', text: 'C', weight: 5 }] }
    const views = weightedOptionViews(shown, tied, 'o1')
    assert.deepEqual(
      views.map((view) => [view.id, view.best, view.chosen]),
      [
        ['o3', true, false],
        ['o1', true, true],
        ['o2', false, false],
      ],
    )
  })

  it('marks nothing best without revealed weights', () => {
    const views = weightedOptionViews(shown, undefined, undefined)
    assert.ok(views.every((view) => view.weight === null && !view.best && !view.chosen))
  })

  it('pairs import preview options with their weights', () => {
    const weighted = importPreviewOptions(
      { item_number: 2, options_preview: ['A', 'B'], option_weights: [2, 1] },
      'prev',
    )
    assert.deepEqual(weighted.options, [
      { id: 'prev-2-0', text: 'A' },
      { id: 'prev-2-1', text: 'B' },
    ])
    assert.deepEqual([...(weighted.weights ?? new Map()).entries()], [
      ['prev-2-0', 2],
      ['prev-2-1', 1],
    ])
    const plain = importPreviewOptions({ item_number: 3, options_preview: ['A', 'B'] }, 'res')
    assert.equal(plain.weights, undefined)
    // Mismatched lengths are not trusted.
    assert.equal(
      importPreviewOptions({ item_number: 4, options_preview: ['A', 'B'], option_weights: [1] }, 'res')
        .weights,
      undefined,
    )
  })

  it('finds weighted questions among quiz slots', () => {
    assert.equal(hasWeightedQuestion([{ question: { kind: 'mcq' } }, {}]), false)
    assert.equal(hasWeightedQuestion([{}, { question: { kind: 'weighted_mcq' } }]), true)
  })
})

describe('weighted question preview', () => {
  const question: Question = {
    id: 'q-w',
    course_id: 'c-1',
    kind: 'weighted_mcq',
    prompt: '<p>Sikap Anda?</p>',
    payload: {
      options: [
        { id: 'o1', text: 'A', weight: 5 },
        { id: 'o2', text: 'B', weight: 4 },
        { id: 'o3', text: 'C', weight: 3 },
        { id: 'o4', text: 'D', weight: 2 },
        { id: 'o5', text: 'E', weight: 1 },
      ],
      lock_option_order: false,
    },
    default_points: 5,
    tags: [],
    created_by: 'u-1',
    created_at: '2026-12-21T00:00:00Z',
    updated_at: '2026-12-21T00:00:00Z',
  }

  it('scores points × weight ÷ highest weight, like the server', () => {
    const scores = ['o1', 'o2', 'o3', 'o4', 'o5'].map((id) => evaluatePreviewAnswer(question, { option_id: id }))
    assert.deepEqual(
      scores.map((score) => [score.status, score.earnedPoints]),
      [
        ['correct', 5],
        ['partial', 4],
        ['partial', 3],
        ['partial', 2],
        ['partial', 1],
      ],
    )
    assert.equal(evaluatePreviewAnswer(question, undefined).status, 'unanswered')
    assert.deepEqual(evaluatePreviewAnswer(question, { option_id: 'zz' }), {
      status: 'incorrect',
      earnedPoints: 0,
      maxPoints: 5,
    })
    const zero = { ...question, payload: { options: [{ id: 'a', text: 'A', weight: 0 }, { id: 'b', text: 'B', weight: 3 }] }, default_points: 2 }
    assert.equal(evaluatePreviewAnswer(zero, { option_id: 'a' }).status, 'incorrect')
    // 2 × 1/3 rounds to the cent.
    const third = { ...question, payload: { options: [{ id: 'a', text: 'A', weight: 1 }, { id: 'b', text: 'B', weight: 3 }] }, default_points: 2 }
    assert.equal(evaluatePreviewAnswer(third, { option_id: 'a' }).earnedPoints, 0.67)
  })

  it('gives the exam controls options without weights', () => {
    const projected = toPreviewAttemptQuestion(question)
    assert.ok(projected.options?.every((option) => !('weight' in option)))
    assert.equal(projected.options?.length, 5)
  })
})
