import assert from 'node:assert/strict'
import { describe, it } from 'node:test'
import { computeChoicePercent } from '../choice/guards.ts'
import {
  answerText,
  closesBeforeOpening,
  draftFromQuestion,
  EMPTY_QUESTION_DRAFT,
  feedbackWindowState,
  hasAnswers,
  isFeedback,
  isFeedbackQuestionList,
  isFeedbackSubmissionPage,
  isFeedbackSummary,
  moveItem,
  parseAnswers,
  parseQuestionDraft,
  questionNumbers,
  summaryBars,
} from './guards.ts'
import type {
  Feedback,
  FeedbackQuestion,
  FeedbackQuestionKind,
  FeedbackSubmissionPage,
  FeedbackSummary,
} from './types.ts'

const CREATED = '2026-12-26T00:00:00Z'

function question(
  id: string,
  kind: FeedbackQuestionKind,
  changes: Partial<FeedbackQuestion> = {},
): FeedbackQuestion {
  return {
    id,
    position: 0,
    kind,
    prompt: `Pertanyaan ${id}`,
    required: false,
    options: [],
    created_at: CREATED,
    updated_at: CREATED,
    ...changes,
  }
}

const OPTIONS = [
  { id: 'o1', label: 'Ya' },
  { id: 'o2', label: 'Tidak' },
  { id: 'o3', label: 'Ragu' },
]

const QUESTIONS: readonly FeedbackQuestion[] = [
  question('intro', 'label'),
  question('single', 'single_choice', { required: true, options: OPTIONS }),
  question('multi', 'multi_choice', { options: OPTIONS }),
  question('score', 'rating', { required: true, rating_max: 5 }),
  question('short', 'short_text'),
  question('long', 'long_text'),
]

const FEEDBACK: Feedback = {
  activity: {
    id: 'act-1',
    course_id: 'course-1',
    section_id: 'sec-1',
    kind: 'feedback',
    title: 'Evaluasi pekan 1',
    summary: '',
    position: 0,
    is_visible: true,
    created_at: CREATED,
    updated_at: CREATED,
  },
  anonymous: true,
  allow_multiple: false,
  show_summary_to_students: false,
  open_at: null,
  close_at: null,
  questions: [...QUESTIONS],
  is_open: true,
  has_responded: false,
  can_respond: true,
  can_view_summary: false,
  can_manage: false,
}

describe('feedback runtime guards', () => {
  it('accepts a feedback and refuses broken ones', () => {
    assert.equal(isFeedback(FEEDBACK), true)
    assert.equal(isFeedback({ ...FEEDBACK, anonymous: 'yes' }), false)
    assert.equal(isFeedback({ ...FEEDBACK, questions: [{ id: 'x' }] }), false)
    assert.equal(isFeedback({ ...FEEDBACK, activity: undefined }), false)
    assert.equal(isFeedback(null), false)
    assert.equal(isFeedbackQuestionList({ items: [...QUESTIONS] }), true)
    assert.equal(isFeedbackQuestionList({ items: [{ ...QUESTIONS[0], kind: 'essay' }] }), false)
  })

  it('accepts submissions with and without a respondent', () => {
    const page: FeedbackSubmissionPage = {
      items: [
        { id: 's1', respondent: null, submitted_at: null, answers: [] },
        {
          id: 's2',
          respondent: { user_id: 'u1', full_name: 'Sari' },
          submitted_at: CREATED,
          answers: [{ question_id: 'short', text: 'Baik' }],
        },
      ],
      total: 2,
      limit: 20,
      offset: 0,
      anonymous: false,
    }
    assert.equal(isFeedbackSubmissionPage(page), true)
    assert.equal(isFeedbackSubmissionPage({ ...page, items: [{ id: 's1' }] }), false)
    assert.equal(isFeedbackSubmissionPage({ ...page, anonymous: undefined }), false)
  })

  it('accepts a summary and refuses broken counts', () => {
    const summary: FeedbackSummary = {
      anonymous: true,
      response_count: 1,
      questions: [
        {
          question_id: 'score',
          kind: 'rating',
          prompt: 'Nilai',
          answer_count: 1,
          ratings: [{ rating: 1, count: 1 }],
          average_rating: 1,
        },
      ],
    }
    assert.equal(isFeedbackSummary(summary), true)
    assert.equal(isFeedbackSummary({ ...summary, response_count: '1' }), false)
    assert.equal(
      isFeedbackSummary({ ...summary, questions: [{ ...summary.questions[0], texts: [1] }] }),
      false,
    )
  })
})

describe('feedback window and numbering', () => {
  it('tells a survey that has not opened from one that closed', () => {
    const now = Date.parse('2026-12-26T12:00:00Z')
    const later = '2026-12-27T00:00:00Z'
    const earlier = '2026-12-25T00:00:00Z'
    assert.equal(feedbackWindowState({ is_open: true, open_at: later }, now), 'open')
    assert.equal(feedbackWindowState({ is_open: false, open_at: later }, now), 'not_open')
    assert.equal(feedbackWindowState({ is_open: false, open_at: earlier }, now), 'closed')
    assert.equal(feedbackWindowState({ is_open: false, open_at: null }, now), 'closed')
  })

  it('needs the closing time to come after the opening time', () => {
    assert.equal(closesBeforeOpening('2026-12-26T10:00', '2026-12-26T10:00'), true)
    assert.equal(closesBeforeOpening('2026-12-26T10:00', '2026-12-26T09:59'), true)
    assert.equal(closesBeforeOpening('2026-12-26T10:00', '2026-12-26T10:01'), false)
    assert.equal(closesBeforeOpening('', '2026-12-26T10:00'), false)
    assert.equal(closesBeforeOpening('2026-12-26T10:00', ''), false)
  })

  it('skips labels when numbering', () => {
    const numbers = questionNumbers(QUESTIONS)
    assert.equal(numbers.has('intro'), false)
    assert.equal(numbers.get('single'), 1)
    assert.equal(numbers.get('long'), 5)
  })
})

describe('parseAnswers', () => {
  it('sends each answer in the shape of its kind and leaves blanks out', () => {
    assert.deepEqual(
      parseAnswers(QUESTIONS, {
        single: { optionIds: ['o1'] },
        multi: { optionIds: ['o1', 'o3'] },
        score: { rating: 4 },
        short: { text: '  Baik  ' },
        long: { text: '   ' },
      }),
      {
        ok: true,
        answers: [
          { question_id: 'single', option_ids: ['o1'] },
          { question_id: 'multi', option_ids: ['o1', 'o3'] },
          { question_id: 'score', rating: 4 },
          { question_id: 'short', text: 'Baik' },
        ],
      },
    )
  })

  it('lists every required question left blank, in order', () => {
    assert.deepEqual(parseAnswers(QUESTIONS, { single: { optionIds: [] }, short: { text: 'x' } }), {
      ok: false,
      missing: ['single', 'score'],
    })
  })

  it('refuses a form without a single answer', () => {
    assert.deepEqual(parseAnswers([question('a', 'short_text')], {}), { ok: false, missing: [] })
  })

  it('ignores answers to questions that were removed meanwhile', () => {
    assert.deepEqual(
      parseAnswers([question('a', 'short_text')], { a: { text: 'x' }, gone: { rating: 3 } }),
      { ok: true, answers: [{ question_id: 'a', text: 'x' }] },
    )
  })

  it('knows whether leaving would lose something', () => {
    assert.equal(hasAnswers({}), false)
    assert.equal(hasAnswers({ a: { text: '  ' }, b: { optionIds: [] }, c: {} }), false)
    assert.equal(hasAnswers({ a: { rating: 1 } }), true)
  })
})

describe('feedback summary and responses', () => {
  it('builds bars from options and from scores', () => {
    const options = summaryBars({
      question_id: 'single',
      kind: 'single_choice',
      prompt: '?',
      answer_count: 4,
      options: [
        { option_id: 'o1', label: 'Ya', count: 3 },
        { option_id: 'o2', label: 'Tidak', count: 1 },
      ],
    })
    assert.deepEqual(
      options.map((bar) => [bar.label, computeChoicePercent(bar.count, 4)]),
      [
        ['Ya', 75],
        ['Tidak', 25],
      ],
    )
    const scores = summaryBars({
      question_id: 'score',
      kind: 'rating',
      prompt: '?',
      answer_count: 1,
      ratings: [
        { rating: 1, count: 0 },
        { rating: 2, count: 1 },
      ],
    })
    assert.deepEqual(scores, [
      { key: '1', label: '1', count: 0 },
      { key: '2', label: '2', count: 1 },
    ])
  })

  it('writes one answer as text, and null for a blank one', () => {
    const [, single, multi, score, short, long] = QUESTIONS
    assert.ok(single && multi && score && short && long)
    const answers = [
      { question_id: 'single', option_ids: ['o2'] },
      { question_id: 'multi', option_ids: ['o3', 'o1'] },
      { question_id: 'score', rating: 4 },
      { question_id: 'short', text: 'Baik' },
    ]
    assert.equal(answerText(single, answers), 'Tidak')
    assert.equal(answerText(multi, answers), 'Ya, Ragu')
    assert.equal(answerText(score, answers), '4/5')
    assert.equal(answerText(short, answers), 'Baik')
    assert.equal(answerText(long, answers), null)
  })
})

describe('question form', () => {
  const draft = { ...EMPTY_QUESTION_DRAFT, prompt: '  Jelas?  ' }

  it('reports the first problem with the field it belongs to', () => {
    assert.deepEqual(parseQuestionDraft(EMPTY_QUESTION_DRAFT), {
      ok: false,
      problem: { kind: 'prompt_required', field: 'prompt' },
    })
    assert.deepEqual(parseQuestionDraft({ ...draft, options: [{ key: 'a', label: 'Ya' }] }), {
      ok: false,
      problem: { kind: 'min_options', field: 'options' },
    })
    assert.deepEqual(
      parseQuestionDraft({
        ...draft,
        options: [
          { key: 'a', label: 'Ya' },
          { key: 'b', label: ' ' },
        ],
      }),
      { ok: false, problem: { kind: 'empty_label', field: 'options[1].label', number: 2 } },
    )
  })

  it('keeps only what the kind uses', () => {
    assert.deepEqual(parseQuestionDraft({ ...draft, kind: 'rating', ratingMax: '10' }), {
      ok: true,
      input: { kind: 'rating', prompt: 'Jelas?', required: false, rating_max: 10 },
    })
    assert.deepEqual(parseQuestionDraft({ ...draft, kind: 'long_text', required: true }), {
      ok: true,
      input: { kind: 'long_text', prompt: 'Jelas?', required: true },
    })
    assert.deepEqual(parseQuestionDraft({ ...draft, kind: 'label', required: true }), {
      ok: true,
      input: { kind: 'label', prompt: 'Jelas?', required: false },
    })
  })

  it('keeps the ids of existing options across an edit', () => {
    const existing = question('single', 'single_choice', { options: OPTIONS.slice(0, 2) })
    const edited = draftFromQuestion(existing)
    const parsed = parseQuestionDraft({
      ...edited,
      options: [...edited.options, { key: 'opt-new-1', label: ' Ragu ' }],
    })
    assert.deepEqual(parsed, {
      ok: true,
      input: {
        kind: 'single_choice',
        prompt: 'Pertanyaan single',
        required: false,
        options: [{ id: 'o1', label: 'Ya' }, { id: 'o2', label: 'Tidak' }, { label: 'Ragu' }],
      },
    })
  })

  it('moves an item one place, and nowhere past the ends', () => {
    assert.deepEqual(moveItem(['a', 'b', 'c'], 0, 1), ['b', 'a', 'c'])
    assert.deepEqual(moveItem(['a', 'b', 'c'], 2, -1), ['a', 'c', 'b'])
    assert.equal(moveItem(['a', 'b'], 0, -1), null)
    assert.equal(moveItem(['a', 'b'], 1, 1), null)
  })
})
