import assert from 'node:assert/strict'
import { describe, it } from 'node:test'
import { activitiesEnMessages } from '../../../core/i18n/locales/activities.en.ts'
import { activitiesIdMessages } from '../../../core/i18n/locales/activities.id.ts'
import {
  afterStep,
  branchField,
  branchLimits,
  draftFromPage,
  emptyPageDraft,
  GRADING_METHODS,
  hasStepFeedback,
  initialBranches,
  isLesson,
  isLessonAttemptDetail,
  isLessonAttemptPage,
  isLessonPage,
  isLessonPageList,
  isLessonPlayState,
  isLessonStepResult,
  JUMP_TYPES,
  markCorrect,
  newBranch,
  PAGE_TYPES,
  pageType,
  parseMaxAttempts,
  parsePageDraft,
  parsePoints,
  playProgress,
  startBlocker,
  stepsWithPages,
  summarizeJump,
  toStepInput,
} from './guards.ts'
import type {
  Lesson,
  LessonAttempt,
  LessonBranch,
  LessonPage,
  LessonPageDraft,
  LessonPlayState,
  LessonStepResult,
} from './types.ts'

const NOW = Date.parse('2026-12-27T09:00:00Z')
const LABELS = { true: 'Benar', false: 'Salah' }

const ATTEMPT: LessonAttempt = {
  id: 'a1',
  attempt_number: 1,
  status: 'in_progress',
  step_count: 2,
  earned_points: 1,
  max_points: 2,
  score: null,
  started_at: '2026-12-27T08:00:00Z',
  completed_at: null,
}

const DONE: LessonAttempt = {
  ...ATTEMPT,
  status: 'completed',
  score: 50,
  completed_at: '2026-12-27T08:30:00Z',
}

const LESSON: Lesson = {
  activity: {
    id: 'l1',
    course_id: 'c1',
    section_id: 's1',
    kind: 'lesson',
    title: 'Pecahan',
    summary: '',
    position: 0,
    is_visible: true,
    created_at: '2026-12-01T00:00:00Z',
    updated_at: '2026-12-01T00:00:00Z',
  },
  max_score: 100,
  max_attempts: null,
  allow_review: true,
  grading_method: 'highest',
  open_at: null,
  close_at: null,
  page_count: 3,
  is_open: true,
  can_manage: false,
  can_start: true,
  attempts_left: null,
  final_score: null,
  attempts: [ATTEMPT],
}

const BRANCH: LessonBranch = {
  id: 'b1',
  position: 0,
  label: 'Jakarta',
  answer_text: null,
  response_html: '<p>Tepat</p>',
  is_correct: true,
  score: 2,
  jump_type: 'end_of_lesson',
  jump_target_page_id: null,
}

const PAGE: LessonPage = {
  id: 'p1',
  position: 0,
  kind: 'question',
  question_type: 'mcq',
  title: 'Ibu kota',
  body_html: '<p>Pilih</p>',
  branches: [
    BRANCH,
    { ...BRANCH, id: 'b2', label: 'Bandung', is_correct: false, score: 0, jump_type: 'this_page' },
  ],
  answer_count: 0,
  created_at: '2026-12-01T00:00:00Z',
  updated_at: '2026-12-01T00:00:00Z',
}

const STATE: LessonPlayState = {
  attempt: ATTEMPT,
  page_count: 4,
  pages_done: 1,
  page: {
    id: 'p1',
    kind: 'question',
    question_type: 'mcq',
    title: 'Ibu kota',
    body_html: '',
    choices: [
      { id: 'b1', label: 'Jakarta' },
      { id: 'b2', label: 'Bandung' },
    ],
  },
}

const FINISHED: LessonPlayState = { attempt: DONE, page_count: 4, pages_done: 3 }

const RESULT: LessonStepResult = {
  is_correct: false,
  points_awarded: 0,
  points_possible: 2,
  response_html: '',
  step_limit_reached: false,
  state: STATE,
}

function parsed(draft: LessonPageDraft) {
  const result = parsePageDraft(draft)
  assert.ok(result.ok, JSON.stringify(result))
  return result.input
}

function problemOf(draft: LessonPageDraft) {
  const result = parsePageDraft(draft)
  assert.ok(!result.ok, 'the draft was accepted')
  return result.problem
}

describe('lesson response guards', () => {
  it('accepts what the server sends', () => {
    assert.ok(isLesson(LESSON))
    assert.ok(isLesson({ ...LESSON, max_attempts: 3, attempts_left: 2, final_score: 80 }))
    assert.ok(isLessonPage(PAGE))
    assert.ok(isLessonPageList({ items: [PAGE] }))
    assert.ok(isLessonPlayState(STATE))
    assert.ok(isLessonPlayState(FINISHED))
    assert.ok(isLessonStepResult(RESULT))
  })

  it('refuses broken payloads', () => {
    assert.equal(isLesson({ ...LESSON, grading_method: 'median' }), false)
    assert.equal(isLesson({ ...LESSON, attempts: [{ ...ATTEMPT, status: 'paused' }] }), false)
    assert.equal(isLessonPage({ ...PAGE, question_type: undefined }), false)
    assert.equal(isLessonPage({ ...PAGE, kind: 'content' }), false)
    assert.equal(isLessonPage({ ...PAGE, branches: [{ ...BRANCH, jump_type: 'random' }] }), false)
    assert.equal(isLessonPlayState({ ...STATE, page: undefined }), false)
    assert.equal(isLessonPlayState({ ...STATE, attempt: DONE }), false)
    assert.equal(isLessonStepResult({ ...RESULT, is_correct: undefined }), false)
  })

  it('checks reports and reviews', () => {
    const step = {
      id: 's1',
      step_order: 1,
      page_id: 'p1',
      answer_text: 'Bandung',
      is_correct: false,
      points_awarded: 0,
      points_possible: 2,
      response_html: '',
      answered_at: '2026-12-27T08:10:00Z',
    }
    const detail = { attempt: DONE, pages: [PAGE], steps: [step] }
    assert.ok(isLessonAttemptDetail(detail))
    assert.equal(isLessonAttemptDetail({ ...detail, participant: { user_id: 'u1' } }), false)

    const report = {
      items: [{ attempt: DONE, participant: { user_id: 'u1', full_name: 'Sari' }, final_score: 50 }],
      total: 1,
      limit: 20,
      offset: 0,
      stats: {
        participant_count: 1,
        attempt_count: 1,
        completed_count: 1,
        average_score: 50,
        highest_score: 50,
      },
    }
    assert.ok(isLessonAttemptPage(report))
    assert.equal(
      isLessonAttemptPage({ ...report, stats: { ...report.stats, average_score: 'x' } }),
      false,
    )
  })
})

describe('lesson settings', () => {
  it('reads the number of attempts', () => {
    assert.deepEqual(parseMaxAttempts(' '), { ok: true, value: null })
    assert.deepEqual(parseMaxAttempts(' 3 '), { ok: true, value: 3 })
    assert.deepEqual(parseMaxAttempts('1000'), { ok: true, value: 1000 })
    for (const bad of ['0', '1001', '-1', '2.5', 'tiga']) {
      assert.deepEqual(parseMaxAttempts(bad), { ok: false }, bad)
    }
  })
})

describe('summarizeJump', () => {
  const pages = [
    { id: 'p1', title: 'Pengantar' },
    { id: 'p2', title: 'Soal' },
  ]
  const jump = (jump_type: LessonBranch['jump_type'], target: string | null = null) =>
    summarizeJump({ jump_type, jump_target_page_id: target }, pages)

  it('names every kind of jump', () => {
    assert.deepEqual(jump('next_page'), { kind: 'next' })
    assert.deepEqual(jump('previous_page'), { kind: 'previous' })
    assert.deepEqual(jump('this_page'), { kind: 'this' })
    assert.deepEqual(jump('end_of_lesson'), { kind: 'end' })
    assert.deepEqual(jump('specific_page', 'p2'), { kind: 'page', number: 2, title: 'Soal' })
  })

  it('tells when the target is gone', () => {
    assert.deepEqual(jump('specific_page'), { kind: 'missing' })
    assert.deepEqual(jump('specific_page', 'p9'), { kind: 'missing' })
  })
})

describe('page form', () => {
  it('starts every type of question with something that can be saved once filled in', () => {
    assert.deepEqual(initialBranches('content', LABELS), [])
    assert.deepEqual(
      initialBranches('true_false', LABELS).map((b) => [b.label, b.isCorrect, b.score, b.jumpType]),
      [
        ['Benar', true, '1', 'next_page'],
        ['Salah', false, '0', 'this_page'],
      ],
    )
    assert.deepEqual(
      initialBranches('short_text', LABELS).map((b) => b.anyOther),
      [false, true],
    )
    for (const type of PAGE_TYPES) {
      assert.ok(initialBranches(type, LABELS).length >= branchLimits(type).min, type)
    }
  })

  it('keeps a page as it was', () => {
    assert.equal(pageType(PAGE), 'mcq')
    assert.deepEqual(parsed(draftFromPage(PAGE)), {
      kind: 'question',
      question_type: 'mcq',
      title: 'Ibu kota',
      body_html: '<p>Pilih</p>',
      branches: [
        {
          id: 'b1',
          label: 'Jakarta',
          response_html: '<p>Tepat</p>',
          is_correct: true,
          score: 2,
          jump_type: 'end_of_lesson',
          jump_target_page_id: null,
        },
        {
          id: 'b2',
          label: 'Bandung',
          response_html: '<p>Tepat</p>',
          is_correct: false,
          score: 0,
          jump_type: 'this_page',
          jump_target_page_id: null,
        },
      ],
    })
  })

  it('sends the answers of a typed question, and null for any other', () => {
    const typed: LessonPage = {
      ...PAGE,
      question_type: 'short_text',
      branches: [
        { ...BRANCH, answer_text: 'Jakarta' },
        { ...BRANCH, id: 'b2', answer_text: null, is_correct: false },
      ],
    }
    const draft = draftFromPage(typed)
    assert.deepEqual(
      draft.branches.map((b) => b.anyOther),
      [false, true],
    )
    assert.deepEqual(
      parsed(draft).branches.map((b) => b.answer_text),
      ['Jakarta', null],
    )
  })

  it('sends no points and no right answers for a content page', () => {
    const draft: LessonPageDraft = {
      ...emptyPageDraft(),
      title: ' Pengantar ',
      branches: [{ ...newBranch('k', 'content'), label: 'Lanjut', isCorrect: true, score: 'abc' }],
    }
    const input = parsed(draft)
    assert.equal(input.kind, 'content')
    assert.equal(input.title, 'Pengantar')
    assert.equal('question_type' in input, false)
    assert.equal(input.branches[0]?.is_correct, false)
    assert.equal(input.branches[0]?.score, 0)
  })

  it('drops the target of a jump that needs none', () => {
    const draft: LessonPageDraft = {
      ...emptyPageDraft(),
      title: 'x',
      branches: [{ ...newBranch('k', 'content'), label: 'Lanjut', jumpTargetId: 'p2' }],
    }
    assert.equal(parsed(draft).branches[0]?.jump_target_page_id, null)
    const [branch] = draft.branches
    assert.ok(branch !== undefined)
    const jumping = { ...draft, branches: [{ ...branch, jumpType: 'specific_page' as const }] }
    assert.equal(parsed(jumping).branches[0]?.jump_target_page_id, 'p2')
  })

  it('points at what is missing', () => {
    const base = draftFromPage(PAGE)
    const [first, second] = base.branches
    assert.ok(first !== undefined && second !== undefined)
    const typed: LessonPageDraft = { ...base, type: 'short_text' }

    assert.deepEqual(problemOf({ ...base, title: '  ' }), { kind: 'title_required', field: 'title' })
    assert.deepEqual(problemOf({ ...base, branches: [first, { ...second, label: ' ' }] }), {
      kind: 'label_required',
      field: branchField(1, 'label'),
      number: 2,
    })
    assert.deepEqual(problemOf({ ...base, branches: [{ ...first, score: '1,234' }, second] }), {
      kind: 'invalid_score',
      field: branchField(0, 'score'),
      number: 1,
    })
    assert.deepEqual(
      problemOf({ ...base, branches: [{ ...first, jumpType: 'specific_page' }, second] }),
      { kind: 'target_required', field: branchField(0, 'target'), number: 1 },
    )
    assert.equal(problemOf({ ...base, branches: [first] }).kind, 'min_choices')
    assert.equal(
      problemOf({ ...base, branches: [{ ...first, isCorrect: false }, second] }).kind,
      'no_correct',
    )
    assert.equal(
      problemOf({
        ...base,
        type: 'true_false',
        branches: [first, { ...second, isCorrect: true }],
      }).kind,
      'one_correct',
    )
    assert.equal(problemOf({ ...typed, branches: [] }).kind, 'no_answers')
    assert.equal(problemOf(typed).kind, 'answer_required')
    assert.equal(
      problemOf({
        ...typed,
        branches: [
          { ...first, answerText: 'DKI Jakarta' },
          { ...second, answerText: ' dki  jakarta' },
        ],
      }).kind,
      'duplicate_answer',
    )
  })

  it('moves the points along with the right answer', () => {
    const start = initialBranches('true_false', LABELS)
    const [first, second] = start
    assert.ok(first !== undefined && second !== undefined)
    assert.deepEqual(
      markCorrect(start, second.key, true, true).map((b) => [b.isCorrect, b.score]),
      [
        [false, '0'],
        [true, '1'],
      ],
    )
    // An mcq can have several right answers, and chosen points stay.
    const custom = [{ ...first, score: '5' }, second]
    assert.deepEqual(
      markCorrect(custom, second.key, true, false).map((b) => [b.isCorrect, b.score]),
      [
        [true, '5'],
        [true, '1'],
      ],
    )
    assert.deepEqual(
      markCorrect(custom, first.key, false, false).map((b) => [b.isCorrect, b.score]),
      [
        [false, '5'],
        [false, '0'],
      ],
    )
  })

  it('reads points with a comma or a point', () => {
    assert.equal(parsePoints(''), 0)
    assert.equal(parsePoints(' 2,5 '), 2.5)
    assert.equal(parsePoints('0.25'), 0.25)
    assert.equal(parsePoints('1000'), 1000)
    for (const bad of ['-1', '1.234', '1000.01', 'x', '1e2']) {
      assert.equal(parsePoints(bad), null, bad)
    }
  })
})

describe('taking a lesson', () => {
  it('explains why it cannot start', () => {
    const blocked = { ...LESSON, can_start: false }
    assert.equal(startBlocker(LESSON, NOW), null)
    assert.equal(
      startBlocker({ ...blocked, is_open: false, open_at: '2026-12-28T00:00:00Z' }, NOW),
      'not_open',
    )
    assert.equal(
      startBlocker({ ...blocked, is_open: false, close_at: '2026-12-26T00:00:00Z' }, NOW),
      'closed',
    )
    assert.equal(startBlocker({ ...blocked, page_count: 0 }, NOW), 'no_pages')
    assert.equal(startBlocker({ ...blocked, max_attempts: 1, attempts_left: 0 }, NOW), 'exhausted')
    assert.equal(startBlocker(blocked, NOW), 'participants_only')
  })

  it('shows progress that only the end completes', () => {
    assert.equal(playProgress(STATE), 25)
    assert.equal(playProgress({ ...STATE, pages_done: 4 }), 99)
    assert.equal(playProgress({ ...STATE, page_count: 0 }), 0)
    // A jump to the end skips pages, and is still the end.
    assert.equal(playProgress(FINISHED), 100)
  })

  it('answers the page it is on, with the number of the next step', () => {
    assert.deepEqual(toStepInput(STATE, { kind: 'choice', branchId: 'b2' }), {
      page_id: 'p1',
      step: 3,
      branch_id: 'b2',
    })
    assert.equal(toStepInput(STATE, { kind: 'choice', branchId: '' }), null)
    assert.deepEqual(toStepInput(STATE, { kind: 'text', text: ' Jakarta ' }), {
      page_id: 'p1',
      step: 3,
      answer_text: 'Jakarta',
    })
    assert.equal(toStepInput(STATE, { kind: 'text', text: '  ' }), null)
    assert.deepEqual(toStepInput(STATE, { kind: 'continue' }), { page_id: 'p1', step: 3 })
    assert.equal(toStepInput(FINISHED, { kind: 'continue' }), null)
  })

  it('stops for feedback only when there is some', () => {
    const silent = { ...RESULT, is_correct: null }
    assert.equal(hasStepFeedback(RESULT), true)
    assert.equal(hasStepFeedback(silent), false)
    assert.equal(hasStepFeedback({ ...silent, response_html: '<p>Bagus</p>' }), true)
    assert.equal(hasStepFeedback({ ...silent, step_limit_reached: true }), true)
  })

  it('knows what comes after a step', () => {
    assert.equal(afterStep(RESULT, 'p1'), 'again')
    assert.equal(afterStep(RESULT, 'p0'), 'next')
    assert.equal(afterStep({ ...RESULT, state: FINISHED }, 'p1'), 'result')
  })

  it('joins the steps of an attempt with their pages', () => {
    const step = (id: string, page_id: string, step_order: number) => ({
      id,
      page_id,
      step_order,
      answer_text: null,
      is_correct: null,
      points_awarded: 0,
      points_possible: 0,
      response_html: '',
      answered_at: '2026-12-27T08:10:00Z',
    })
    const rows = stepsWithPages({
      pages: [PAGE],
      steps: [step('s1', 'p1', 1), step('s2', 'p1', 2), step('s3', 'gone', 3)],
    })
    assert.deepEqual(
      rows.map((row) => [row.page?.title, row.first]),
      [
        ['Ibu kota', true],
        ['Ibu kota', false],
        [undefined, true],
      ],
    )
  })
})

describe('lesson dictionary', () => {
  const lessonKeys = (messages: Readonly<Record<string, string>>) =>
    Object.keys(messages)
      .filter((key) => /lesson/i.test(key))
      .sort()

  it('has the same keys and placeholders in both languages', () => {
    const idMessages: Readonly<Record<string, string>> = activitiesIdMessages
    const enMessages: Readonly<Record<string, string>> = activitiesEnMessages
    const keys = lessonKeys(idMessages)
    assert.ok(keys.length > 100)
    assert.deepEqual(lessonKeys(enMessages), keys)
    const placeholders = (text = '') => [...text.matchAll(/\{\w+\}/g)].map(String).sort()
    for (const key of keys) {
      assert.deepEqual(placeholders(enMessages[key]), placeholders(idMessages[key]), key)
      assert.notEqual(enMessages[key]?.trim(), '', key)
    }
  })

  it('names every type of page, jump and grading method', () => {
    for (const messages of [activitiesIdMessages, activitiesEnMessages]) {
      const keys = new Set(Object.keys(messages))
      for (const type of PAGE_TYPES) {
        assert.ok(keys.has(`activity.lesson.type_${type}`), type)
        assert.ok(keys.has(`activity.lesson.typeHint_${type}`), type)
      }
      for (const jump of JUMP_TYPES) {
        assert.ok(keys.has(`activity.lesson.jump_${jump}`), jump)
      }
      for (const method of GRADING_METHODS) {
        assert.ok(keys.has(`activity.lesson.grading_${method}`), method)
      }
    }
  })
})
