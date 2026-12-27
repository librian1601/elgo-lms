import assert from 'node:assert/strict'
import { describe, it } from 'node:test'
import {
  canEnterWorkshopPhase,
  computeDraftRubricPreview,
  eligibleManualReviewers,
  isWorkshopAssessmentDetail,
  isWorkshopDetail,
  isWorkshopGradeReport,
  parseAssessmentScoresDraft,
  parseCriterionDraft,
  parseOptionalGradeOverride,
  parseWorkshopPeers,
  parseWorkshopPositiveScore,
  WORKSHOP_PHASES,
  workshopPhaseIndex,
} from './guards.ts'
import type {
  WorkshopAllocation,
  WorkshopAssessmentDetail,
  WorkshopCriterion,
  WorkshopDetail,
  WorkshopGradeReport,
  WorkshopPerson,
  WorkshopSubmission,
} from './types.ts'

const NOW = '2026-12-27T10:00:00Z'

const CRITERIA: readonly WorkshopCriterion[] = [
  {
    id: 'crit-1',
    activity_id: 'act-1',
    position: 0,
    title: 'Originality',
    description: 'Depth of analysis',
    max_points: 10,
    weight: 2,
    locked: false,
    created_at: NOW,
    updated_at: NOW,
  },
  {
    id: 'crit-2',
    activity_id: 'act-1',
    position: 1,
    title: 'Clarity',
    description: 'Writing structure',
    max_points: 20,
    weight: 1,
    locked: true,
    created_at: NOW,
    updated_at: NOW,
  },
]

const ALICE: WorkshopPerson = { id: 'u-alice', full_name: 'Alice', email: 'alice@example.edu' }
const BOB: WorkshopPerson = { id: 'u-bob', full_name: 'Bob', email: 'bob@example.edu' }
const CHLOE: WorkshopPerson = { id: 'u-chloe', full_name: 'Chloe', email: 'chloe@example.edu' }

describe('workshop phases & prerequisites', () => {
  it('orders all five workshop phases deterministically', () => {
    assert.deepEqual(WORKSHOP_PHASES, ['setup', 'submission', 'assessment', 'grading', 'closed'])
    assert.equal(workshopPhaseIndex('setup'), 0)
    assert.equal(workshopPhaseIndex('closed'), 4)
  })

  it('blocks entering peer assessment phase without at least one rubric criterion', () => {
    assert.equal(canEnterWorkshopPhase('assessment', 0), false)
    assert.equal(canEnterWorkshopPhase('assessment', 1), true)
    assert.equal(canEnterWorkshopPhase('submission', 0), true)
    assert.equal(canEnterWorkshopPhase('grading', 0), true)
  })
})

describe('workshop numeric parsers & criterion validation', () => {
  it('validates positive scores, peers count, and optional overrides', () => {
    assert.deepEqual(parseWorkshopPositiveScore('80'), { ok: true, value: 80 })
    assert.deepEqual(parseWorkshopPositiveScore('19,75'), { ok: true, value: 19.75 })
    assert.equal(parseWorkshopPositiveScore('0').ok, false)
    assert.equal(parseWorkshopPositiveScore('-5').ok, false)
    assert.equal(parseWorkshopPositiveScore('10.123').ok, false)
    assert.equal(parseWorkshopPositiveScore('10000').ok, false)

    assert.deepEqual(parseWorkshopPeers('2'), { ok: true, value: 2 })
    assert.deepEqual(parseWorkshopPeers('20'), { ok: true, value: 20 })
    assert.equal(parseWorkshopPeers('0').ok, false)
    assert.equal(parseWorkshopPeers('21').ok, false)
    assert.equal(parseWorkshopPeers('2.5').ok, false)

    assert.deepEqual(parseOptionalGradeOverride('', 80), { ok: true, value: null })
    assert.deepEqual(parseOptionalGradeOverride('0', 80), { ok: true, value: 0 })
    assert.deepEqual(parseOptionalGradeOverride('75,5', 80), { ok: true, value: 75.5 })
    assert.equal(parseOptionalGradeOverride('80.01', 80).ok, false)
    assert.equal(parseOptionalGradeOverride('70.555', 80).ok, false)
  })

  it('validates rubric criterion drafts with field-specific errors', () => {
    const missingTitle = parseCriterionDraft({
      title: '   ',
      description: '',
      maxPoints: '10',
      weight: '1',
    })
    assert.deepEqual(missingTitle, { ok: false, problem: { field: 'title', kind: 'required' } })

    const badPoints = parseCriterionDraft({
      title: 'Depth',
      description: '',
      maxPoints: '0',
      weight: '1',
    })
    assert.deepEqual(badPoints, { ok: false, problem: { field: 'max_points', kind: 'invalid' } })

    const badWeight = parseCriterionDraft({
      title: 'Depth',
      description: '',
      maxPoints: '10',
      weight: '1000',
    })
    assert.deepEqual(badWeight, { ok: false, problem: { field: 'weight', kind: 'invalid' } })

    const valid = parseCriterionDraft({
      title: '  Methodology  ',
      description: '  Clear steps  ',
      maxPoints: '15,5',
      weight: '2',
    })
    assert.deepEqual(valid, {
      ok: true,
      value: {
        title: 'Methodology',
        description: 'Clear steps',
        max_points: 15.5,
        weight: 2,
      },
    })
  })
})

describe('workshop rubric scoring & preview math', () => {
  it('computes weighted score preview matching backend formula', () => {
    // crit-1: 8/10 (0.8) * weight 2 = 1.6
    // crit-2: 10/20 (0.5) * weight 1 = 0.5
    // weighted avg = 2.1 / 3 = 0.7 -> scaled to 80 => 56
    const preview = computeDraftRubricPreview(
      CRITERIA,
      {
        'crit-1': { points: '8', comment: 'Strong' },
        'crit-2': { points: '10', comment: '' },
      },
      80,
    )
    assert.equal(preview, 56)

    // Missing any criterion returns null instead of partial misleading score
    assert.equal(
      computeDraftRubricPreview(
        CRITERIA,
        {
          'crit-1': { points: '8', comment: '' },
          'crit-2': { points: '', comment: '' },
        },
        80,
      ),
      null,
    )

    // Out of range criterion returns null
    assert.equal(
      computeDraftRubricPreview(
        CRITERIA,
        {
          'crit-1': { points: '11', comment: '' },
          'crit-2': { points: '10', comment: '' },
        },
        80,
      ),
      null,
    )
  })

  it('validates assessment score drafts across all criteria', () => {
    const missing = parseAssessmentScoresDraft(CRITERIA, {
      'crit-1': { points: '9', comment: '' },
    })
    assert.deepEqual(missing, { ok: false, problem: { criterionId: 'crit-2', kind: 'missing' } })

    const outOfRange = parseAssessmentScoresDraft(CRITERIA, {
      'crit-1': { points: '10.5', comment: '' },
      'crit-2': { points: '15', comment: '' },
    })
    assert.deepEqual(outOfRange, {
      ok: false,
      problem: { criterionId: 'crit-1', kind: 'out_of_range', maxPoints: 10 },
    })

    const parsed = parseAssessmentScoresDraft(CRITERIA, {
      'crit-1': { points: '9,5', comment: '  Nice insight  ' },
      'crit-2': { points: '18', comment: '' },
    })
    assert.deepEqual(parsed, {
      ok: true,
      scores: [
        { criterion_id: 'crit-1', points: 9.5, comment: 'Nice insight' },
        { criterion_id: 'crit-2', points: 18, comment: '' },
      ],
    })
  })
})

describe('manual reviewer filtering & runtime type guards', () => {
  it('excludes self-review and already-assigned reviewers for manual allocation', () => {
    const aliceSub: WorkshopSubmission = {
      id: 'sub-alice',
      activity_id: 'act-1',
      author: ALICE,
      title: 'Alice Paper',
      content_html: '<p>Draft</p>',
      submitted_at: NOW,
      updated_at: NOW,
      reviews_received_count: 0,
      reviews_assigned_count: 1,
    }
    const existingAllocations: readonly WorkshopAllocation[] = [
      {
        id: 'alloc-1',
        submission_id: 'sub-alice',
        submission_title: 'Alice Paper',
        author: ALICE,
        reviewer: BOB,
        status: 'pending',
        created_at: NOW,
      },
    ]

    const eligible = eligibleManualReviewers(aliceSub, [ALICE, BOB, CHLOE], existingAllocations)
    assert.deepEqual(
      eligible.map((p) => p.id),
      ['u-chloe'],
    )
    assert.deepEqual(eligibleManualReviewers(undefined, [ALICE, BOB], existingAllocations), [])
  })

  it('validates WorkshopDetail, anonymous WorkshopAssessmentDetail, and WorkshopGradeReport', () => {
    const detail: WorkshopDetail = {
      activity: {
        id: 'act-1',
        course_id: 'c-1',
        section_id: 's-1',
        kind: 'workshop',
        title: 'Peer Essay',
        summary: '',
        position: 0,
        is_visible: true,
        created_at: NOW,
        updated_at: NOW,
      },
      settings: {
        activity_id: 'act-1',
        phase: 'assessment',
        submission_max_score: 80,
        assessment_max_score: 20,
        peers_per_submission: 2,
        allow_late_submissions: false,
        anonymous_peer_review: true,
        instructions_html: '<p>Write</p>',
        assessment_instructions_html: '<p>Review</p>',
        created_at: NOW,
        updated_at: NOW,
      },
      criteria: [...CRITERIA],
      can_manage: false,
      can_submit: false,
      can_assess: true,
      max_upload_bytes: 10 * 1024 * 1024,
      my_assessments: [],
      received_assessments: [],
      stats: {
        submissions_count: 3,
        allocations_count: 6,
        assessments_submitted_count: 2,
        criteria_count: 2,
        graded_submissions_count: 0,
      },
    }
    assert.equal(isWorkshopDetail(detail), true)
    assert.equal(
      isWorkshopDetail({ ...detail, settings: { ...detail.settings, phase: 'invalid' } }),
      false,
    )

    // Anonymous peer assessment omits submission.author and reviewer
    const anonymousAssessment: WorkshopAssessmentDetail = {
      id: 'ass-1',
      activity_id: 'act-1',
      phase: 'assessment',
      status: 'pending',
      overall_feedback: '',
      created_at: NOW,
      updated_at: NOW,
      submission: {
        id: 'sub-1',
        title: 'Blind Essay',
        content_html: '<p>Body</p>',
        submitted_at: NOW,
      },
      criteria: [...CRITERIA],
      scores: [],
      anonymous_peer_review: true,
      submission_max_score: 80,
      can_edit: true,
    }
    assert.equal(isWorkshopAssessmentDetail(anonymousAssessment), true)

    const report: WorkshopGradeReport = {
      submission_max_score: 80,
      assessment_max_score: 20,
      calculated_at: NOW,
      rows: [
        {
          user: ALICE,
          submission_id: 'sub-alice',
          submission_title: 'Alice Paper',
          reviews_received_count: 2,
          allocations_total: 2,
          allocations_completed: 2,
          computed_submission_grade: 72,
          effective_submission_grade: 72,
          computed_assessment_grade: 19,
          effective_assessment_grade: 19,
        },
      ],
    }
    assert.equal(isWorkshopGradeReport(report), true)
    assert.equal(isWorkshopGradeReport({ ...report, submission_max_score: '80' }), false)
  })
})
