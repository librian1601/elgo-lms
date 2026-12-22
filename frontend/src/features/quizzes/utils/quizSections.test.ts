import assert from 'node:assert/strict'
import { describe, it } from 'node:test'
import type { AttemptSectionScore, QuizQuestion, QuizSection } from '../types.ts'
import {
  groupNavigatorItems,
  groupSlotsBySection,
  maxScoreSummary,
  passOutcome,
  scoreSummary,
  sectionTitleOf,
  shortSectionTitle,
} from './quizSections.ts'

function section(id: string, position: number, overrides: Partial<QuizSection> = {}): QuizSection {
  return {
    id,
    quiz_id: 'quiz',
    title: id.toUpperCase(),
    position,
    max_score: null,
    effective_max_score: 0,
    passing_score: null,
    shuffle_questions: false,
    question_count: 0,
    total_points: 0,
    ...overrides,
  }
}

function slot(position: number, sectionId: string | null, points = 5): QuizQuestion {
  return {
    slot_type: 'fixed',
    question_id: `q${position}`,
    position,
    page_number: 1,
    points,
    random_include_subcategories: false,
    section_id: sectionId,
  }
}

function score(
  sectionId: string | null,
  title: string,
  points: number,
  max: number,
): AttemptSectionScore {
  return {
    section_id: sectionId,
    title,
    raw_points: points,
    raw_max_points: max,
    score: points,
    max_score: max,
    passing_score: null,
    passed: null,
  }
}

function mark(sectionId: string | null, state: string) {
  return { sectionId, sectionTitle: sectionId === null ? null : sectionId.toUpperCase(), mark: state }
}

describe('quiz sub-test helpers', () => {
  it('groups slots under their sub-tests, with empty ones and the rest last', () => {
    const blocks = groupSlotsBySection(
      [slot(0, 'twk'), slot(1, 'twk'), slot(2, 'tkp'), slot(3, null), slot(4, 'gone')],
      [section('tkp', 2), section('twk', 0), section('tiu', 1)],
    )
    assert.deepEqual(
      blocks.map((block) => [block.section?.id ?? null, block.items.map(({ index }) => index)]),
      [
        ['twk', [0, 1]],
        ['tiu', []],
        ['tkp', [2]],
        [null, [3, 4]],
      ],
    )
    // Without questions outside a sub-test there is no block for them.
    assert.equal(groupSlotsBySection([slot(0, 'twk')], [section('twk', 0)]).length, 1)
  })

  it('adds up the maximum score of the sub-tests', () => {
    const skd = [
      section('twk', 0, { effective_max_score: 150 }),
      section('tiu', 1, { effective_max_score: 175 }),
      section('tkp', 2, { effective_max_score: 225 }),
    ]
    const summary = maxScoreSummary(skd, [slot(0, 'twk')])
    assert.equal(summary.total, 550)
    assert.deepEqual(
      summary.terms.map((term) => [term.title, term.max]),
      [
        ['TWK', 150],
        ['TIU', 175],
        ['TKP', 225],
      ],
    )
  })

  it('counts the points of questions outside any sub-test, without float noise', () => {
    const summary = maxScoreSummary(
      [section('twk', 0, { effective_max_score: 0.1 })],
      [slot(0, 'twk', 99), slot(1, null, 0.1), slot(2, null, 0.1)],
    )
    assert.deepEqual(summary.terms.at(-1), { sectionId: null, title: '', max: 0.2 })
    assert.equal(summary.total, 0.3)
    assert.deepEqual(maxScoreSummary([], []), { terms: [], total: 0 })
  })

  it('groups the navigator by sub-test and counts the answered questions', () => {
    const groups = groupNavigatorItems(
      [
        mark('twk', 'answered'),
        mark('twk', 'unanswered'),
        mark('tiu', 'unsynced'),
        mark('tiu', 'rejected'),
        mark(null, 'unanswered'),
      ],
      false,
    )
    assert.deepEqual(
      groups.map((group) => ({
        title: group.title,
        indexes: group.items.map(({ index }) => index),
        answered: group.answered,
      })),
      [
        { title: 'TWK', indexes: [0, 1], answered: 1 },
        { title: 'TIU', indexes: [2, 3], answered: 2 },
        { title: null, indexes: [4], answered: 0 },
      ],
    )
  })

  it('numbers a mixed exam in one flat group, whatever its sub-tests', () => {
    const items = [
      mark('b', 'answered'),
      mark('a', 'unanswered'),
      mark(null, 'unsynced'),
      mark('b', 'rejected'),
      mark('a', 'unanswered'),
    ]
    const groups = groupNavigatorItems(items, true)
    assert.equal(groups.length, 1)
    assert.equal(groups[0]?.sectionId, null)
    assert.equal(groups[0]?.title, null)
    assert.equal(groups[0]?.answered, 3)
    assert.deepEqual(
      groups[0]?.items.map(({ item, index }) => ({ item, index })),
      items.map((item, index) => ({ item, index })),
    )
    // The same questions apart start a group at every change of sub-test.
    assert.deepEqual(
      groupNavigatorItems(items, false).map((group) => group.title),
      ['B', 'A', null, 'B', 'A'],
    )
    assert.deepEqual(groupNavigatorItems([], true), [])
  })

  it('numbers a mixed exam alike when the server left the sub-tests out', () => {
    const hidden = [mark(null, 'answered'), mark(null, 'unanswered')]
    assert.deepEqual(groupNavigatorItems(hidden, true), groupNavigatorItems(hidden, false))
  })

  it('keeps one untitled navigator group without sub-tests', () => {
    const groups = groupNavigatorItems([mark(null, 'answered'), mark(null, 'unanswered')], false)
    assert.equal(groups.length, 1)
    assert.equal(groups[0]?.sectionId, null)
    assert.equal(groups[0]?.title, null)
    assert.deepEqual(groupNavigatorItems([], false), [])
  })

  it('maps a pass status to its label and tone', () => {
    assert.deepEqual(passOutcome(true), { label: 'quiz.sections.passed', tone: 'success' })
    assert.deepEqual(passOutcome(false), { label: 'quiz.sections.notPassed', tone: 'danger' })
    // No passing score, or a result the participant may not see.
    assert.equal(passOutcome(null), null)
    assert.equal(passOutcome(undefined), null)
  })

  it('shortens a title to the abbreviation it starts with', () => {
    assert.equal(shortSectionTitle('TWK — Tes Wawasan Kebangsaan'), 'TWK')
    assert.equal(shortSectionTitle('TIU - Tes Intelegensia Umum'), 'TIU')
    assert.equal(shortSectionTitle('TKP: Tes Karakteristik Pribadi'), 'TKP')
    assert.equal(shortSectionTitle('TKP (Karakteristik Pribadi)'), 'TKP')
    assert.equal(shortSectionTitle('Pre-test'), 'Pre-test')
    assert.equal(shortSectionTitle('Tes Wawasan Kebangsaan — Bagian 1'), 'Tes Wawasan Kebangsaan — Bagian 1')
  })

  it('sums up the scores of an attempt', () => {
    assert.deepEqual(
      scoreSummary(
        [
          score('twk', 'TWK — Tes Wawasan Kebangsaan', 115, 150),
          score('tiu', 'TIU', 140, 175),
          score(null, '', 2, 5),
        ],
        'Soal lain',
        String,
      ),
      ['TWK 115/150', 'TIU 140/175', 'Soal lain 2/5'],
    )
  })

  it('names the sub-test of an exam question', () => {
    assert.equal(sectionTitleOf({ section_id: 'twk', section_title: 'TWK' }), 'TWK')
    assert.equal(sectionTitleOf({ section_id: null }), null)
    assert.equal(sectionTitleOf({}), null)
  })
})
