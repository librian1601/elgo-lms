import assert from 'node:assert/strict'
import { describe, it } from 'node:test'
import {
  choiceBarDenominator,
  computeChoicePercent,
  isChoice,
  parseChoiceOptionsDraft,
  sameSelection,
  toggleOptionSelection,
} from './guards.ts'
import type { Choice } from './types.ts'

const SAMPLE_CHOICE: Choice = {
  activity: {
    id: 'act-1',
    course_id: 'course-1',
    section_id: 'sec-1',
    kind: 'choice',
    title: 'Pilih Kelompok',
    summary: 'Pilih satu kelompok',
    position: 0,
    is_visible: true,
    created_at: '2026-12-13T00:00:00Z',
    updated_at: '2026-12-13T00:00:00Z',
  },
  allow_update: true,
  allow_multiple: false,
  show_results: 'after_answer',
  show_names: false,
  open_at: null,
  close_at: null,
  options: [
    {
      id: 'opt-1',
      label: 'Kelompok A',
      max_answers: 3,
      position: 0,
      is_full: false,
      remaining_slots: 1,
      response_count: 2,
    },
    {
      id: 'opt-2',
      label: 'Kelompok B',
      max_answers: null,
      position: 1,
      is_full: false,
      remaining_slots: null,
      response_count: 1,
    },
  ],
  my_option_ids: ['opt-1'],
  total_responses: 3,
  results_visible: true,
  is_open: true,
  can_respond: true,
  can_manage: false,
}

describe('choice guards and pure logic', () => {
  it('validates Choice payloads', () => {
    assert.equal(isChoice(SAMPLE_CHOICE), true)
    assert.equal(isChoice({ ...SAMPLE_CHOICE, show_results: 'unknown' }), false)
    assert.equal(isChoice({ ...SAMPLE_CHOICE, options: 'bad' }), false)
  })

  it('computes bar percentages safely', () => {
    const denom = choiceBarDenominator(SAMPLE_CHOICE.options, SAMPLE_CHOICE.total_responses)
    assert.equal(denom, 3)
    assert.equal(computeChoicePercent(2, denom), 67)
    assert.equal(computeChoicePercent(0, 0), 0)
  })

  it('toggles selections in single and multi-select modes', () => {
    assert.deepEqual(toggleOptionSelection(['opt-1'], 'opt-2', false), ['opt-2'])
    assert.deepEqual(toggleOptionSelection(['opt-1'], 'opt-2', true), ['opt-1', 'opt-2'])
    assert.deepEqual(toggleOptionSelection(['opt-1', 'opt-2'], 'opt-1', true), ['opt-2'])
    assert.equal(sameSelection(['opt-1', 'opt-2'], ['opt-2', 'opt-1']), true)
    assert.equal(sameSelection(['opt-1'], ['opt-2']), false)
  })

  it('validates option draft rows cleanly', () => {
    const tooFew = parseChoiceOptionsDraft([{ key: '1', label: 'A', maxAnswers: '' }])
    assert.equal(tooFew.ok, false)
    if (!tooFew.ok) {
      assert.equal(tooFew.problem.kind, 'min_options')
    }

    const empty = parseChoiceOptionsDraft([
      { key: '1', label: 'A', maxAnswers: '' },
      { key: '2', label: '   ', maxAnswers: '' },
    ])
    assert.equal(empty.ok, false)
    if (!empty.ok) {
      assert.equal(empty.problem.kind, 'empty_label')
    }

    const badQuota = parseChoiceOptionsDraft([
      { key: '1', label: 'A', maxAnswers: '0' },
      { key: '2', label: 'B', maxAnswers: '' },
    ])
    assert.equal(badQuota.ok, false)
    if (!badQuota.ok) {
      assert.equal(badQuota.problem.kind, 'invalid_quota')
    }

    const valid = parseChoiceOptionsDraft([
      { key: '1', id: 'opt-1', label: '  Kelompok A ', maxAnswers: '5' },
      { key: '2', label: 'Kelompok B', maxAnswers: '' },
    ])
    assert.equal(valid.ok, true)
    if (valid.ok) {
      assert.deepEqual(valid.items, [
        { id: 'opt-1', label: 'Kelompok A', max_answers: 5 },
        { label: 'Kelompok B', max_answers: null },
      ])
    }
  })
})
