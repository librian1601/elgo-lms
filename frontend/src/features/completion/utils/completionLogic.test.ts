import assert from 'node:assert/strict'
import { describe, it } from 'node:test'
import {
  EMPTY_COMPLETION_DRAFT,
  activityCanBePrerequisite,
  activitySupportsGrade,
  activitySupportsSubmit,
  hasCompletionDraftChanges,
  isTerminalJobStatus,
  parsePrerequisiteBlock,
  toCompletionRuleRequest,
  validateCompletionDraft,
} from './completionLogic.ts'

describe('completionLogic', () => {
  it('identifies submit, grade, and prerequisite capabilities per activity kind', () => {
    assert.equal(activitySupportsSubmit('assignment'), true)
    assert.equal(activitySupportsSubmit('quiz'), true)
    assert.equal(activitySupportsSubmit('choice'), true)
    assert.equal(activitySupportsSubmit('forum'), true)
    assert.equal(activitySupportsSubmit('feedback'), true)
    assert.equal(activitySupportsSubmit('glossary'), true)
    assert.equal(activitySupportsSubmit('sticky_notes'), true)
    assert.equal(activitySupportsSubmit('wiki'), true)
    assert.equal(activitySupportsSubmit('lesson'), true)
    assert.equal(activitySupportsSubmit('workshop'), true)
    assert.equal(activitySupportsSubmit('database'), true)
    assert.equal(activitySupportsSubmit('imscp'), true)
    assert.equal(activitySupportsSubmit('scorm'), true)
    assert.equal(activitySupportsSubmit('h5p'), true)
    assert.equal(activitySupportsSubmit('page'), false)

    assert.equal(activitySupportsGrade('assignment'), true)
    assert.equal(activitySupportsGrade('quiz'), true)
    assert.equal(activitySupportsGrade('lesson'), true)
    assert.equal(activitySupportsGrade('workshop'), true)
    assert.equal(activitySupportsGrade('scorm'), true)
    assert.equal(activitySupportsGrade('database'), false)
    assert.equal(activitySupportsGrade('imscp'), false)
    assert.equal(activitySupportsGrade('h5p'), false)
    assert.equal(activitySupportsGrade('forum'), false)

    assert.equal(activityCanBePrerequisite('page'), true)
    assert.equal(activityCanBePrerequisite('text_media'), false)
  })

  it('validates auto mode conditions and min grade bounds', () => {
    assert.equal(validateCompletionDraft(EMPTY_COMPLETION_DRAFT), null)
    assert.equal(
      validateCompletionDraft({ ...EMPTY_COMPLETION_DRAFT, mode: 'auto' }),
      'auto_condition_required',
    )
    assert.equal(
      validateCompletionDraft({
        ...EMPTY_COMPLETION_DRAFT,
        mode: 'auto',
        requireGrade: true,
        minGradePercent: '120',
      }),
      'min_grade_range',
    )
    assert.equal(
      validateCompletionDraft({
        ...EMPTY_COMPLETION_DRAFT,
        mode: 'auto',
        requireGrade: true,
        minGradePercent: '70',
      }),
      null,
    )
  })

  it('normalizes rule payloads and tracks dirty changes cleanly', () => {
    const req = toCompletionRuleRequest({
      mode: 'auto',
      requireView: false,
      requireSubmit: true,
      requireGrade: false,
      minGradePercent: '75.5',
      prerequisiteIds: ['a1'],
    })
    assert.deepEqual(req, {
      mode: 'auto',
      require_view: false,
      require_submit: true,
      require_grade: true,
      min_grade_percent: 75.5,
    })

    const manualReq = toCompletionRuleRequest({
      mode: 'manual',
      requireView: true,
      requireSubmit: true,
      requireGrade: true,
      minGradePercent: '80',
      prerequisiteIds: [],
    })
    assert.deepEqual(manualReq, {
      mode: 'manual',
      require_view: false,
      require_submit: false,
      require_grade: false,
      min_grade_percent: null,
    })

    assert.equal(hasCompletionDraftChanges(EMPTY_COMPLETION_DRAFT, EMPTY_COMPLETION_DRAFT), false)
    assert.equal(
      hasCompletionDraftChanges(
        { ...EMPTY_COMPLETION_DRAFT, prerequisiteIds: ['a1', 'a2'] },
        { ...EMPTY_COMPLETION_DRAFT, prerequisiteIds: ['a2', 'a1'] },
      ),
      false,
    )
    assert.equal(
      hasCompletionDraftChanges(
        { ...EMPTY_COMPLETION_DRAFT, prerequisiteIds: ['a1'] },
        EMPTY_COMPLETION_DRAFT,
      ),
      true,
    )
  })

  it('parses prerequisite_not_met API errors and job terminal states', () => {
    const blocked = parsePrerequisiteBlock({
      status: 403,
      code: 'prerequisite_not_met',
      message: 'locked',
      details: {
        unmet_prerequisites: 'id-1,id-2',
        unmet_titles: 'Pengantar, Kuis 1',
      },
    })
    assert.deepEqual(blocked, {
      ids: ['id-1', 'id-2'],
      titles: ['Pengantar', 'Kuis 1'],
    })
    assert.equal(parsePrerequisiteBlock({ status: 403, code: 'forbidden', message: 'denied' }), null)

    assert.equal(isTerminalJobStatus('queued'), false)
    assert.equal(isTerminalJobStatus('running'), false)
    assert.equal(isTerminalJobStatus('completed'), true)
    assert.equal(isTerminalJobStatus('failed'), true)
  })
})
