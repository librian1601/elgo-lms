import assert from 'node:assert/strict'
import { describe, it } from 'node:test'
import { ApiError } from '../../../api/types.ts'
import { activitiesEnMessages } from '../../../core/i18n/locales/activities.en.ts'
import { activitiesIdMessages } from '../../../core/i18n/locales/activities.id.ts'
import { describePackageProblem } from '../imscp/imscpLogic.ts'
import { isH5pDetail, isH5pLaunch, isH5pResultPage } from './guards.ts'
import {
  checkH5pFile,
  contentTypeName,
  h5pStartBlocker,
  nextWindowChange,
  progressOf,
  readStatement,
  summarizeScore,
} from './h5pLogic.ts'
import type { H5pDetail, H5pLaunch, H5pResult } from './types.ts'

const RESULT: H5pResult = {
  status: 'passed',
  completed: true,
  success: true,
  score_raw: 7,
  score_min: 0,
  score_max: 10,
  score_scaled: 0.7,
  duration_seconds: 72,
  statement_count: 3,
  last_verb: 'completed',
  first_interacted_at: '2026-12-27T01:00:00Z',
  completed_at: '2026-12-27T01:02:00Z',
  updated_at: '2026-12-27T01:02:00Z',
}

const DETAIL: H5pDetail = {
  activity: {
    id: 'a1',
    course_id: 'c1',
    section_id: 's1',
    kind: 'h5p',
    title: 'Kuis Sel',
    summary: '',
    position: 0,
    is_visible: true,
    created_at: '2026-12-27T00:00:00Z',
    updated_at: '2026-12-27T00:00:00Z',
  },
  package: {
    revision_id: 'r1',
    filename: 'kuis.h5p',
    size: 10,
    file_count: 8,
    total_extracted_bytes: 20,
    title: 'Kuis Sel',
    main_library: 'H5P.QuestionSet',
    main_library_version: '1.20.17',
    uploaded_at: '2026-12-27T00:00:00Z',
  },
  open_at: null,
  close_at: null,
  is_open: true,
  can_manage: false,
  can_start: true,
  result: null,
  max_upload_bytes: 100,
}

const LAUNCH: H5pLaunch = {
  token: 'T',
  base_path: '/pkg/T/',
  href: 'index.html',
  nonce: 'NONCE123',
  revision_id: 'r1',
  expires_at: '2026-12-27T03:00:00Z',
  mode: 'normal',
}

describe('H5P responses', () => {
  it('accepts what the server sends and nothing else', () => {
    assert.equal(isH5pDetail(DETAIL), true)
    assert.equal(isH5pDetail({ ...DETAIL, result: RESULT, result_count: 4 }), true)
    assert.equal(isH5pDetail({ ...DETAIL, result: { ...RESULT, status: 'won' } }), false)
    assert.equal(isH5pDetail({ ...DETAIL, package: { ...DETAIL.package, title: null } }), false)

    const page = {
      items: [{ result: RESULT, participant: { user_id: 'u1', full_name: 'Ani' } }],
      total: 1,
      limit: 20,
      offset: 0,
      stats: { participant_count: 1, completed_count: 1, passed_count: 1 },
    }
    assert.equal(isH5pResultPage(page), true)
    assert.equal(isH5pResultPage({ ...page, stats: {} }), false)
  })

  it('only frames addresses on the package route', () => {
    assert.equal(isH5pLaunch(LAUNCH), true)
    assert.equal(isH5pLaunch({ ...LAUNCH, base_path: 'https://evil.example/pkg/T/' }), false)
    assert.equal(isH5pLaunch({ ...LAUNCH, base_path: '/api/v1/' }), false)
    assert.equal(isH5pLaunch({ ...LAUNCH, nonce: '' }), false)
  })
})

describe('readStatement', () => {
  const frame = {}
  const answered = {
    sequence: 4,
    verb: 'answered',
    is_root: true,
    score: { raw: 2, min: 0, max: 3, scaled: 0.6667 },
    completion: true,
    success: false,
    duration: 'PT8.93S',
  }
  const message = (statement: unknown, changes: Record<string, unknown> = {}) => ({
    source: frame,
    origin: 'null',
    data: { type: 'statement', nonce: LAUNCH.nonce, statement, ...changes },
  })
  const read = (statement: unknown) => readStatement(message(statement), frame, LAUNCH)

  it('turns a message of the player into a statement for the server', () => {
    assert.deepEqual(read(answered), {
      sequence: 4,
      verb: 'answered',
      is_root: true,
      result: {
        score: { raw: 2, min: 0, max: 3, scaled: 0.6667 },
        completion: true,
        success: false,
        duration: 'PT8.93S',
      },
    })
    assert.deepEqual(read({ sequence: 1, verb: 'attempted', is_root: false, score: {} }), {
      sequence: 1,
      verb: 'attempted',
      is_root: false,
    })
  })

  it('ignores every message that is not from the frame of this launch', () => {
    const genuine = message(answered)
    assert.notEqual(readStatement(genuine, frame, LAUNCH), null)
    assert.equal(readStatement({ ...genuine, source: {} }, frame, LAUNCH), null)
    assert.equal(readStatement({ ...genuine, source: null }, null, LAUNCH), null)
    assert.equal(readStatement({ ...genuine, source: undefined }, undefined, LAUNCH), null)
    for (const origin of ['https://lms.example', 'http://localhost:5173', '']) {
      assert.equal(readStatement({ ...genuine, origin }, frame, LAUNCH), null)
    }
    for (const changes of [{ nonce: 'OTHER123' }, { nonce: undefined }, { type: 'commit' }]) {
      assert.equal(readStatement(message(answered, changes), frame, LAUNCH), null)
    }
    for (const data of [null, 'statement', 7, []]) {
      assert.equal(readStatement({ ...genuine, data }, frame, LAUNCH), null)
    }
  })

  it('ignores statements that the server does not record', () => {
    for (const change of [
      { verb: 'interacted' },
      { verb: 'http://adlnet.gov/expapi/verbs/answered' },
      { verb: 7 },
      { sequence: 0 },
      { sequence: 1.5 },
      { sequence: 2 ** 31 },
      { sequence: '4' },
      { is_root: 'yes' },
      { is_root: undefined },
    ]) {
      assert.equal(read({ ...answered, ...change }), null, JSON.stringify(change))
    }
    assert.equal(read(null), null)
  })

  it('leaves out what the server would refuse and keeps the rest', () => {
    const resultOf = (changes: Record<string, unknown>) =>
      read({ ...answered, ...changes })?.result
    for (const score of [
      { raw: Number.NaN, scaled: Number.NaN },
      { raw: 4, min: 0, max: 3 },
      { raw: -1, min: 0, max: 3 },
      { raw: 1, min: 3, max: 0 },
      { raw: 1e9 },
      { max: 3 },
      'full',
    ]) {
      const result = resultOf({ score })
      assert.equal(result?.score, undefined, JSON.stringify(score))
      assert.equal(result?.completion, true)
    }
    // A share out of range goes, the points stay.
    assert.deepEqual(resultOf({ score: { raw: 2, min: 0, max: 3, scaled: 66.7 } })?.score, {
      raw: 2,
      min: 0,
      max: 3,
    })
    for (const duration of ['PT', 'P1D', 'PT1.S', '8.9', 'PT-3S', 8.9, `PT${'1'.repeat(50)}S`]) {
      assert.equal(resultOf({ duration })?.duration, undefined, String(duration))
    }
    for (const duration of ['PT0S', 'PT1H2M3.5S', 'PT90M']) {
      assert.equal(resultOf({ duration })?.duration, duration)
    }
    assert.equal(resultOf({ success: 'true' })?.success, undefined)
  })
})

describe('results', () => {
  it('names the state of a participant', () => {
    assert.equal(progressOf(null), 'not_started')
    assert.equal(progressOf(RESULT), 'passed')
  })

  it('sums up the best score', () => {
    const score = (raw: number | null, min: number | null, max: number | null, scaled: number | null) =>
      summarizeScore({ score_raw: raw, score_min: min, score_max: max, score_scaled: scaled })
    assert.deepEqual(summarizeScore(RESULT), { points: { raw: 7, max: 10 }, percent: 70 })
    assert.deepEqual(score(1, null, 3, null), { points: { raw: 1, max: 3 }, percent: 33 })
    assert.deepEqual(score(4, 2, 6, null), { points: { raw: 4, max: 6 }, percent: 50 })
    assert.deepEqual(score(5, null, null, null), { points: { raw: 5, max: null }, percent: null })
    assert.deepEqual(score(0, 0, 0, null), { points: { raw: 0, max: 0 }, percent: null })
    assert.deepEqual(score(null, null, null, 0.5), { points: null, percent: 50 })
    assert.equal(score(null, 0, 10, null), null)
    assert.equal(summarizeScore(null), null)
  })
})

describe('time window', () => {
  const now = Date.parse('2026-12-27T10:00:00Z')
  const past = '2026-12-27T09:00:00Z'
  const soon = '2026-12-27T11:00:00Z'
  const later = '2026-12-27T12:00:00Z'

  it('says why the content cannot be opened', () => {
    const blocked = (changes: Partial<H5pDetail>) =>
      h5pStartBlocker({ ...DETAIL, can_start: false, ...changes }, now)
    assert.equal(h5pStartBlocker(DETAIL, now), null)
    assert.equal(blocked({ is_open: false, open_at: soon }), 'not_open')
    assert.equal(blocked({ is_open: false, open_at: past, close_at: past }), 'closed')
    assert.equal(blocked({}), 'participants_only')
  })

  it('knows when that changes next', () => {
    assert.equal(nextWindowChange({ open_at: soon, close_at: later }, now), soon)
    assert.equal(nextWindowChange({ open_at: past, close_at: later }, now), later)
    assert.equal(nextWindowChange({ open_at: past, close_at: null }, now), null)
    assert.equal(nextWindowChange({ open_at: null, close_at: null }, now), null)
  })
})

describe('package', () => {
  it('needs an .h5p file within the limit', () => {
    const file = (name: string, size = 5) => ({ name, size })
    assert.equal(checkH5pFile(file('kuis.h5p'), 5), null)
    assert.equal(checkH5pFile(file(' Kuis Sel.H5P '), 5), null)
    assert.equal(checkH5pFile(null, 5), 'missing')
    for (const name of ['kuis.zip', 'kuis.h5p.zip', 'kuish5p', 'h5p', 'kuis']) {
      assert.equal(checkH5pFile(file(name), 5), 'wrong_type', name)
    }
    assert.equal(checkH5pFile(file('kuis.h5p', 0), 5), 'empty')
    assert.equal(checkH5pFile(file('kuis.h5p', 6), 5), 'too_large')
  })

  it('writes the content type as words', () => {
    assert.equal(contentTypeName('H5P.InteractiveVideo'), 'Interactive Video')
    assert.equal(contentTypeName('H5P.Blanks'), 'Blanks')
    assert.equal(contentTypeName('Acme.WordSearch'), 'Acme.Word Search')
  })

  it('explains every refusal of H5P packages in both languages', () => {
    for (const code of [
      'package_not_h5p',
      'package_h5p_invalid',
      'package_library_missing',
      'package_library_cycle',
    ]) {
      const problem = describePackageProblem(
        new ApiError(400, code, 'invalid', { file: 'has a problem: H5P.Button 1.0' }),
      )
      assert.ok(problem !== null, code)
      assert.equal(problem.subject, 'H5P.Button 1.0')
      assert.notEqual(activitiesIdMessages[problem.key], activitiesEnMessages[problem.key])
    }
  })
})
