import assert from 'node:assert/strict'
import { describe, it } from 'node:test'
import { ApiError } from '../../../api/types.ts'
import type { DatabaseDetail } from '../database/types.ts'
import type { Lesson } from '../lesson/types.ts'
import type { Activity } from '../types.ts'
import type { WorkshopDetail } from '../workshop/types.ts'
import {
  draftFromDatabase,
  draftFromLesson,
  draftFromWorkshop,
  EMPTY_DRAFT,
  toActivityChange,
  toNewActivity,
} from './draft.ts'
import type { ActivityDraft, DraftType } from './draft.ts'
import { toLocalInput } from './format.ts'

// With seconds, which a `datetime-local` input does not show.
const OPEN = '2027-01-04T01:00:30.000Z'
const CLOSE = '2027-01-11T01:00:30.000Z'
const LATER = '2027-02-01T03:15:00.000Z'
/** Browsers accept such a year while it is typed; `Date` does not. */
const UNREADABLE = '20270-01-04T08:00'

const TYPES = Object.keys({
  file: true,
  url: true,
  page: true,
  assignment: true,
  quiz: true,
  text_media: true,
  folder: true,
  book: true,
  forum: true,
  choice: true,
  attendance: true,
  feedback: true,
  glossary: true,
  sticky_notes: true,
  wiki: true,
  lesson: true,
  workshop: true,
  database: true,
  imscp: true,
  scorm: true,
  h5p: true,
} satisfies Record<DraftType, true>) as readonly DraftType[]

/** A draft with only what its type requires; every optional field is blank. */
function blankDraft(type: DraftType, changes: Partial<ActivityDraft> = {}): ActivityDraft {
  return {
    ...EMPTY_DRAFT,
    type,
    title: 'Pecahan',
    ...(type === 'file' ? { file: new File(['isi'], 'materi.txt') } : {}),
    ...(type === 'imscp' || type === 'scorm' ? { file: new File(['isi'], 'paket.zip') } : {}),
    ...(type === 'h5p' ? { file: new File(['isi'], 'kuis.h5p') } : {}),
    ...(type === 'choice'
      ? {
          choiceOptions: [
            { key: 'a', label: 'Ya', maxAnswers: '' },
            { key: 'b', label: 'Tidak', maxAnswers: '' },
          ],
        }
      : {}),
    ...changes,
  }
}

function newBody(draft: ActivityDraft): Record<string, unknown> {
  return { ...toNewActivity(draft, 'id').body }
}

function changeBody(draft: ActivityDraft, original: ActivityDraft): Record<string, unknown> {
  return { ...toActivityChange('a1', draft, original, 'id').body }
}

function rejectsField(field: string, message?: RegExp): (error: unknown) => boolean {
  return (error) => {
    assert.ok(error instanceof ApiError, `expected a field error, got ${String(error)}`)
    assert.deepEqual(Object.keys(error.details ?? {}), [field])
    if (message !== undefined) {
      assert.match(error.details?.[field] ?? '', message)
    }
    return true
  }
}

function activity(kind: Activity['kind']): Activity {
  return {
    id: 'a1',
    course_id: 'c1',
    section_id: 's1',
    kind,
    title: 'Pecahan',
    summary: '',
    position: 0,
    is_visible: true,
    created_at: '2026-12-01T00:00:00Z',
    updated_at: '2026-12-01T00:00:00Z',
  }
}

const LESSON: Lesson = {
  activity: activity('lesson'),
  max_score: 100,
  max_attempts: 3,
  allow_review: true,
  grading_method: 'highest',
  open_at: OPEN,
  close_at: CLOSE,
  page_count: 0,
  is_open: true,
  can_manage: true,
  can_start: false,
  attempts_left: null,
  final_score: null,
  attempts: [],
}

const WORKSHOP: Pick<WorkshopDetail, 'activity' | 'settings'> = {
  activity: activity('workshop'),
  settings: {
    activity_id: 'a1',
    phase: 'setup',
    submission_max_score: 80,
    assessment_max_score: 20,
    peers_per_submission: 2,
    allow_late_submissions: false,
    anonymous_peer_review: true,
    submission_start_at: OPEN,
    submission_end_at: CLOSE,
    assessment_start_at: OPEN,
    assessment_end_at: CLOSE,
    instructions_html: '',
    assessment_instructions_html: '',
    created_at: '2026-12-01T00:00:00Z',
    updated_at: '2026-12-01T00:00:00Z',
  },
}

const DATABASE: Pick<DatabaseDetail, 'activity' | 'settings'> = {
  activity: activity('database'),
  settings: {
    activity_id: 'a1',
    require_approval: false,
    allow_student_entries: true,
    max_entries_per_user: 5,
    open_at: OPEN,
    close_at: CLOSE,
    created_at: '2026-12-01T00:00:00Z',
    updated_at: '2026-12-01T00:00:00Z',
  },
}

/** The dated modules of Wave 3: their saved draft and which inputs hold which times. */
const DATED: readonly {
  readonly type: 'lesson' | 'workshop' | 'database'
  readonly saved: ActivityDraft
  readonly times: readonly (readonly [keyof ActivityDraft, string])[]
}[] = [
  {
    type: 'lesson',
    saved: draftFromLesson(LESSON),
    times: [
      ['lessonOpenAt', 'open_at'],
      ['lessonCloseAt', 'close_at'],
    ],
  },
  {
    type: 'workshop',
    saved: draftFromWorkshop(WORKSHOP as WorkshopDetail),
    times: [
      ['workshopSubmissionStartAt', 'submission_start_at'],
      ['workshopSubmissionEndAt', 'submission_end_at'],
      ['workshopAssessmentStartAt', 'assessment_start_at'],
      ['workshopAssessmentEndAt', 'assessment_end_at'],
    ],
  },
  {
    type: 'database',
    saved: draftFromDatabase(DATABASE as DatabaseDetail),
    times: [
      ['databaseOpenAt', 'open_at'],
      ['databaseCloseAt', 'close_at'],
    ],
  },
]

describe('blank optional fields', () => {
  for (const type of TYPES) {
    it(`creates and updates ${type}`, () => {
      const draft = blankDraft(type)
      assert.doesNotThrow(() => toNewActivity(draft, 'id'))
      assert.doesNotThrow(() => toActivityChange('a1', { ...draft, title: 'Baru' }, draft, 'id'))
    })
  }

  it('sends a new lesson without times or an attempt limit', () => {
    assert.deepEqual(toNewActivity(blankDraft('lesson'), 'id'), {
      type: 'lesson',
      body: {
        title: 'Pecahan',
        summary: '',
        is_visible: true,
        max_score: 100,
        max_attempts: null,
        grading_method: 'highest',
        allow_review: true,
        open_at: null,
        close_at: null,
      },
    })
  })

  // Unlike a lesson, these two do not accept null when they are created.
  it('leaves the times out of a new workshop and database', () => {
    for (const { type, times } of DATED.filter((item) => item.type !== 'lesson')) {
      const body = newBody(blankDraft(type))
      for (const [, field] of times) {
        assert.equal(field in body, false, `${type}.${field}`)
      }
    }
    assert.equal(newBody(blankDraft('database'))['max_entries_per_user'], null)
  })
})

describe('times of lesson, workshop and database', () => {
  for (const { type, saved, times } of DATED) {
    it(`sends the filled times of a new ${type}`, () => {
      const filled = Object.fromEntries(
        times.map(([input], index) => [input, toLocalInput(index % 2 === 0 ? OPEN : CLOSE)]),
      )
      const body = newBody(blankDraft(type, filled))
      times.forEach(([, field], index) => {
        const expected = index % 2 === 0 ? OPEN : CLOSE
        assert.equal(body[field], expected.replace(':30.000Z', ':00.000Z'), field)
      })
    })

    it(`leaves unchanged times out of a ${type} update, keeping their seconds`, () => {
      const body = changeBody({ ...saved, title: 'Baru' }, saved)
      for (const [, field] of times) {
        assert.equal(field in body, false, field)
      }
    })

    it(`clears each time of a ${type} with null, without touching the others`, () => {
      for (const [input, cleared] of times) {
        const body = changeBody({ ...saved, [input]: '' }, saved)
        for (const [, field] of times) {
          assert.equal(body[field], field === cleared ? null : undefined, `${cleared}: ${field}`)
        }
      }
    })

    it(`adds, moves and removes the times of a ${type} across edits`, () => {
      const [input, field] = times[times.length - 1] ?? assert.fail('no times')
      const blank: ActivityDraft = { ...saved, ...Object.fromEntries(times.map(([key]) => [key, ''])) }
      const dated: ActivityDraft = { ...blank, [input]: toLocalInput(LATER) }
      assert.equal(changeBody(dated, blank)[field], LATER)
      assert.equal(changeBody(blank, dated)[field], null)
      // Filled and emptied again before saving: nothing to send.
      assert.equal(field in changeBody({ ...dated, [input]: '' }, blank), false)
    })

    it(`reports an unreadable time of a ${type} on its field`, () => {
      for (const [input, field] of times) {
        const draft = blankDraft(type, { [input]: UNREADABLE })
        assert.throws(() => toNewActivity(draft, 'id'), rejectsField(field, /tanggal dan waktu/))
        assert.throws(() => toNewActivity(draft, 'en'), rejectsField(field, /valid date and time/))
        assert.throws(
          () => toActivityChange('a1', { ...saved, [input]: UNREADABLE }, saved, 'id'),
          rejectsField(field),
        )
      }
    })
  }

  it('clears the limits with null', () => {
    const lesson = draftFromLesson(LESSON)
    assert.equal(changeBody({ ...lesson, lessonMaxAttempts: '' }, lesson)['max_attempts'], null)
    const database = draftFromDatabase(DATABASE as DatabaseDetail)
    assert.equal(
      changeBody({ ...database, databaseMaxEntriesPerUser: '' }, database)['max_entries_per_user'],
      null,
    )
  })

  it('still rejects a lesson that closes before it opens', () => {
    const draft = blankDraft('lesson', {
      lessonOpenAt: toLocalInput(CLOSE),
      lessonCloseAt: toLocalInput(OPEN),
    })
    assert.throws(() => toNewActivity(draft, 'id'), rejectsField('close_at'))
  })
})

describe('unreadable times of the other dated modules', () => {
  const cases: readonly (readonly [DraftType, Partial<ActivityDraft>, string])[] = [
    ['assignment', { dueAt: UNREADABLE }, 'due_at'],
    ['assignment', { lateCutoffAt: UNREADABLE }, 'late_cutoff_at'],
    ['choice', { choiceOpenAt: UNREADABLE }, 'open_at'],
    ['choice', { choiceCloseAt: UNREADABLE }, 'close_at'],
    ['feedback', { feedbackOpenAt: UNREADABLE }, 'open_at'],
    ['feedback', { feedbackCloseAt: UNREADABLE }, 'close_at'],
    ['quiz', { quiz: { ...EMPTY_DRAFT.quiz, openAt: UNREADABLE } }, 'open_at'],
    ['quiz', { quiz: { ...EMPTY_DRAFT.quiz, closeAt: UNREADABLE } }, 'close_at'],
  ]
  for (const [type, changes, field] of cases) {
    it(`reports ${type}.${field} on its field`, () => {
      assert.throws(() => toNewActivity(blankDraft(type, changes), 'id'), rejectsField(field))
    })
  }
})

describe('IMS content package', () => {
  const zip = new File(['isi'], 'paket.zip')

  it('needs a .zip file within the course limit to be created', () => {
    const create = (file: File | null, limit?: number) => () =>
      toNewActivity(blankDraft('imscp', { file }), 'id', limit)
    assert.throws(create(null), rejectsField('file', /Pilih paket/))
    assert.throws(create(new File(['isi'], 'paket.rar')), rejectsField('file', /\.zip/))
    assert.throws(create(new File([], 'paket.zip')), rejectsField('file', /kosong/))
    assert.throws(create(zip, 2), rejectsField('file', /maksimal/))
    assert.doesNotThrow(create(zip, 3))
  })

  it('keeps the current package unless another file is chosen', () => {
    const original = blankDraft('imscp', { file: null })
    assert.deepEqual(changeBody({ ...original, title: 'Baru' }, original), {
      title: 'Baru',
      summary: '',
      is_visible: true,
    })
    assert.equal(changeBody({ ...original, file: zip }, original)['file'], zip)
    assert.throws(
      () => toActivityChange('a1', { ...original, file: zip }, original, 'id', 2),
      rejectsField('file', /maksimal/),
    )
  })
})

describe('SCORM package', () => {
  const zip = new File(['isi'], 'paket.zip')

  it('sends its settings, with null for what is left blank', () => {
    const body = newBody(
      blankDraft('scorm', {
        scormMaxScore: '50',
        scormMaxAttempts: '3',
        scormGradingMethod: 'average',
        scormPassingScore: '37,5',
        file: zip,
      }),
    )
    assert.deepEqual(body, {
      title: 'Pecahan',
      summary: '',
      is_visible: true,
      max_score: 50,
      max_attempts: 3,
      grading_method: 'average',
      passing_score: 37.5,
      open_at: null,
      close_at: null,
      file: zip,
    })
    const blank = newBody(blankDraft('scorm'))
    assert.equal(blank['max_attempts'], null)
    assert.equal(blank['passing_score'], null)
  })

  it('rejects each wrong setting at its own field', () => {
    const create = (changes: Partial<ActivityDraft>) => () =>
      toNewActivity(blankDraft('scorm', changes), 'id')
    assert.throws(create({ scormMaxScore: 'banyak' }), rejectsField('max_score'))
    assert.throws(create({ scormMaxAttempts: '0' }), rejectsField('max_attempts'))
    assert.throws(create({ scormPassingScore: '101' }), rejectsField('passing_score'))
    assert.throws(
      create({ scormOpenAt: '2026-12-27T10:00', scormCloseAt: '2026-12-27T09:00' }),
      rejectsField('close_at', /lebih lambat/),
    )
    assert.throws(create({ file: null }), rejectsField('file', /Pilih paket/))
    assert.throws(create({ file: new File(['isi'], 'paket.rar') }), rejectsField('file', /\.zip/))
  })

  it('leaves the package and unchanged times alone when editing', () => {
    const original = blankDraft('scorm', { file: null, scormOpenAt: '2026-12-27T10:00' })
    const unchanged = changeBody({ ...original, title: 'Baru' }, original)
    assert.equal('file' in unchanged, false)
    assert.equal('open_at' in unchanged, false)
    const cleared = changeBody({ ...original, scormOpenAt: '', file: zip }, original)
    assert.equal(cleared['open_at'], null)
    assert.equal(cleared['file'], zip)
  })
})

describe('H5P content', () => {
  const h5p = new File(['isi'], 'Kuis.H5P')

  it('sends the package with its window, null where that is open-ended', () => {
    const closeAt = '2026-12-28T10:00'
    assert.deepEqual(newBody(blankDraft('h5p', { file: h5p, h5pCloseAt: closeAt })), {
      title: 'Pecahan',
      summary: '',
      is_visible: true,
      open_at: null,
      close_at: new Date(closeAt).toISOString(),
      file: h5p,
    })
  })

  it('rejects another file, an empty one, and a window that ends before it starts', () => {
    const create = (changes: Partial<ActivityDraft>, limit?: number) => () =>
      toNewActivity(blankDraft('h5p', changes), 'id', limit)
    assert.throws(create({ file: null }), rejectsField('file', /Pilih paket/))
    assert.throws(create({ file: new File(['isi'], 'kuis.zip') }), rejectsField('file', /\.h5p/))
    assert.throws(create({ file: new File([], 'kuis.h5p') }), rejectsField('file', /kosong/))
    assert.throws(create({ file: h5p }, 2), rejectsField('file', /maksimal/))
    assert.throws(
      create({ h5pOpenAt: '2026-12-27T10:00', h5pCloseAt: '2026-12-27T10:00' }),
      rejectsField('close_at', /lebih lambat/),
    )
  })

  it('leaves the package and unchanged times alone when editing', () => {
    const original = blankDraft('h5p', { file: null, h5pOpenAt: '2026-12-27T10:00' })
    assert.deepEqual(changeBody({ ...original, title: 'Baru' }, original), {
      title: 'Baru',
      summary: '',
      is_visible: true,
    })
    const changed = changeBody({ ...original, h5pOpenAt: '', file: h5p }, original)
    assert.equal(changed['open_at'], null)
    assert.equal(changed['file'], h5p)
    assert.throws(
      () => changeBody({ ...original, file: new File(['isi'], 'kuis.zip') }, original),
      rejectsField('file', /\.h5p/),
    )
  })
})
