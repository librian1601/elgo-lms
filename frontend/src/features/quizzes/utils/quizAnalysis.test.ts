import assert from 'node:assert/strict'
import { describe, it } from 'node:test'
import type { QuizItemAnalysis } from '../types.ts'
import {
  classifyDiscrimination,
  classifyFacility,
  countReviewItems,
  filterAnalysisItems,
  formatReportDuration,
  needsItemReview,
  UNSECTIONED_FILTER,
} from './quizAnalysis.ts'

function sampleItem(overrides: Partial<QuizItemAnalysis> = {}): QuizItemAnalysis {
  return {
    question_id: 'q-1',
    position: 1,
    section_id: 'sec-1',
    section_title: 'Part A',
    category_id: 'cat-1',
    category_name: 'Foundations',
    kind: 'mcq',
    prompt_preview: 'Which data structure uses LIFO order?',
    max_points: 10,
    shown_count: 20,
    answered_count: 20,
    unanswered_count: 0,
    graded_count: 20,
    correct_count: 12,
    facility_index: 60,
    discrimination_r: 0.42,
    discrimination_d27: 0.5,
    options: [],
    short_answer_stats: null,
    essay_stats: null,
    ...overrides,
  }
}

describe('quizAnalysis psychometric classifiers & filters', () => {
  it('classifyFacility maps boundary percentages into academic difficulty tiers', () => {
    assert.equal(classifyFacility(null), 'none')
    assert.equal(classifyFacility(95), 'very_easy')
    assert.equal(classifyFacility(85), 'very_easy')
    assert.equal(classifyFacility(75), 'easy')
    assert.equal(classifyFacility(70), 'easy')
    assert.equal(classifyFacility(55), 'moderate')
    assert.equal(classifyFacility(40), 'moderate')
    assert.equal(classifyFacility(25), 'hard')
    assert.equal(classifyFacility(20), 'hard')
    assert.equal(classifyFacility(19.9), 'very_hard')
    assert.equal(classifyFacility(0), 'very_hard')
  })

  it('classifyDiscrimination maps correlation bands and negative values cleanly', () => {
    assert.equal(classifyDiscrimination(null), 'none')
    assert.equal(classifyDiscrimination(0.65), 'excellent')
    assert.equal(classifyDiscrimination(0.4), 'excellent')
    assert.equal(classifyDiscrimination(0.3), 'good')
    assert.equal(classifyDiscrimination(0.25), 'good')
    assert.equal(classifyDiscrimination(0.18), 'fair')
    assert.equal(classifyDiscrimination(0.15), 'fair')
    assert.equal(classifyDiscrimination(0.05), 'weak')
    assert.equal(classifyDiscrimination(0), 'weak')
    assert.equal(classifyDiscrimination(-0.12), 'review')
  })

  it('needsItemReview flags negative/low discrimination or extreme difficulty, ignoring ungraded items', () => {
    assert.equal(needsItemReview({ graded_count: 0, facility_index: 5, discrimination_r: -0.5 }), false)
    assert.equal(needsItemReview({ graded_count: 10, facility_index: 55, discrimination_r: 0.35 }), false)
    assert.equal(needsItemReview({ graded_count: 10, facility_index: 55, discrimination_r: -0.1 }), true)
    assert.equal(needsItemReview({ graded_count: 10, facility_index: 55, discrimination_r: 0.14 }), true)
    assert.equal(needsItemReview({ graded_count: 10, facility_index: 15, discrimination_r: 0.4 }), true)
    assert.equal(needsItemReview({ graded_count: 10, facility_index: 95, discrimination_r: 0.4 }), true)
    assert.equal(needsItemReview({ graded_count: 2, facility_index: 50, discrimination_r: null }), false)
  })

  it('filterAnalysisItems filters by sub-test, kind, quality flag, and search query', () => {
    const items = [
      sampleItem({
        question_id: 'q-1',
        position: 1,
        section_id: 'sec-1',
        section_title: 'Part A',
        kind: 'mcq',
        prompt_preview: 'Stack uses LIFO order',
        facility_index: 60,
        discrimination_r: 0.45,
      }),
      sampleItem({
        question_id: 'q-2',
        position: 2,
        section_id: 'sec-2',
        section_title: 'Part B',
        kind: 'weighted_mcq',
        prompt_preview: 'Collaborative conflict handling',
        facility_index: 95,
        discrimination_r: 0.08,
      }),
      sampleItem({
        question_id: 'q-3',
        position: 3,
        section_id: null,
        section_title: null,
        kind: 'essay',
        prompt_preview: 'Explain relational normalization',
        graded_count: 0,
        facility_index: null,
        discrimination_r: null,
      }),
    ]

    assert.equal(countReviewItems(items), 1)

    const reviewOnly = filterAnalysisItems(items, {
      search: '',
      sectionId: '',
      kind: '',
      quality: 'review',
    })
    assert.deepEqual(reviewOnly.map((i) => i.question_id), ['q-2'])

    const goodOnly = filterAnalysisItems(items, {
      search: '',
      sectionId: '',
      kind: '',
      quality: 'good',
    })
    assert.deepEqual(goodOnly.map((i) => i.question_id), ['q-1'])

    const unsectioned = filterAnalysisItems(items, {
      search: '',
      sectionId: UNSECTIONED_FILTER,
      kind: '',
      quality: 'all',
    })
    assert.deepEqual(unsectioned.map((i) => i.question_id), ['q-3'])

    const weightedSearch = filterAnalysisItems(items, {
      search: 'conflict',
      sectionId: 'sec-2',
      kind: 'weighted_mcq',
      quality: 'all',
    })
    assert.deepEqual(weightedSearch.map((i) => i.question_id), ['q-2'])
  })

  it('formatReportDuration formats mm:ss, hh:mm:ss, and null safely', () => {
    assert.equal(formatReportDuration(null), '–')
    assert.equal(formatReportDuration(0), '00:00')
    assert.equal(formatReportDuration(125), '02:05')
    assert.equal(formatReportDuration(3661), '01:01:01')
  })
})
