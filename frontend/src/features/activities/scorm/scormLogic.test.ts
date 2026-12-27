import assert from 'node:assert/strict'
import { describe, it } from 'node:test'
import { ApiError } from '../../../api/types.ts'
import { activitiesEnMessages } from '../../../core/i18n/locales/activities.en.ts'
import { activitiesIdMessages } from '../../../core/i18n/locales/activities.id.ts'
import { checkPackageFile, describePackageProblem } from '../imscp/imscpLogic.ts'
import { toScormForm } from './api.ts'
import { isScormAttemptPage, isScormDetail, isScormLaunch } from './guards.ts'
import {
  delayUntil,
  flattenItems,
  formatDuration,
  nextItem,
  parsePassingScore,
  progressOf,
  readRuntimeMessage,
  scormStartBlocker,
} from './scormLogic.ts'
import type { ScormAttempt, ScormDetail, ScormItem, ScormLaunch } from './types.ts'

const NOW = Date.parse('2026-12-27T08:00:00Z')

const ATTEMPT: ScormAttempt = {
  id: 'a1',
  attempt_number: 1,
  status: 'in_progress',
  completion_status: 'incomplete',
  success_status: 'unknown',
  score: null,
  score_raw: null,
  score_min: null,
  score_max: null,
  score_scaled: null,
  total_time_seconds: 0,
  started_at: '2026-12-27T08:00:00Z',
  last_accessed_at: '2026-12-27T08:00:00Z',
  completed_at: null,
}

const LAUNCH: ScormLaunch = {
  token: 'tok',
  base_path: '/pkg/tok/',
  href: 'index.html',
  nonce: 'secret-nonce',
  revision_id: 'r1',
  expires_at: '2026-12-27T10:00:00Z',
  sco_id: 'sco-1',
  mode: 'normal',
  attempt: ATTEMPT,
}

const ITEMS: ScormItem[] = [
  {
    id: 'unit',
    title: 'Unit',
    launchable: false,
    is_sco: false,
    items: [
      { id: 'sco-1', title: 'Satu', launchable: true, is_sco: true, items: [] },
      { id: 'heading', title: 'Jeda', launchable: false, is_sco: false, items: [] },
      { id: 'read', title: 'Bacaan', launchable: true, is_sco: false, items: [] },
    ],
  },
]

const DETAIL: ScormDetail = {
  activity: {
    id: 'act',
    course_id: 'c1',
    section_id: 's1',
    kind: 'scorm',
    title: 'Paket',
    summary: '',
    position: 0,
    is_visible: true,
    created_at: '2026-12-27T08:00:00Z',
    updated_at: '2026-12-27T08:00:00Z',
  },
  package: {
    revision_id: 'r1',
    version: '1.2',
    filename: 'paket.zip',
    size: 10,
    file_count: 2,
    total_extracted_bytes: 20,
    sco_count: 1,
    manifest_title: 'Paket',
    default_sco_id: 'sco-1',
    uploaded_at: '2026-12-27T08:00:00Z',
  },
  scos: ITEMS,
  settings: {
    max_score: 100,
    max_attempts: null,
    grading_method: 'highest',
    passing_score: null,
    open_at: null,
    close_at: null,
  },
  is_open: true,
  can_manage: false,
  can_start: true,
  attempts_left: null,
  open_attempt_id: 'a1',
  final_score: null,
  attempts: [ATTEMPT],
  sco_states: [],
  max_upload_bytes: 1000,
}

describe('messages of the runtime', () => {
  const frame = { name: 'frame' }
  const data = {
    nonce: 'secret-nonce',
    type: 'commit',
    sco_id: 'sco-1',
    id: 'm1',
    values: { 'cmi.core.lesson_status': 'passed' },
  }
  const event = { source: frame, origin: 'null', data }

  it('accepts what the frame of this launch reports', () => {
    assert.deepEqual(readRuntimeMessage(event, frame, LAUNCH), {
      id: 'm1',
      type: 'commit',
      values: { 'cmi.core.lesson_status': 'passed' },
    })
    for (const type of ['terminate', 'ended']) {
      const message = { ...event, data: { ...data, type } }
      assert.equal(readRuntimeMessage(message, frame, LAUNCH)?.type, type)
    }
  })

  it('ignores other windows, origins, launches and items', () => {
    const refused = [
      { ...event, source: { name: 'frame' } },
      { ...event, source: null },
      { ...event, origin: 'https://example.org' },
      { ...event, data: { ...data, nonce: 'guess' } },
      { ...event, data: { ...data, nonce: undefined } },
      { ...event, data: { ...data, sco_id: 'sco-2' } },
    ]
    for (const message of refused) {
      assert.equal(readRuntimeMessage(message, frame, LAUNCH), null)
    }
    // A player whose frame is gone must not match a message without a source.
    assert.equal(readRuntimeMessage({ ...event, source: null }, null, LAUNCH), null)
    assert.equal(readRuntimeMessage({ ...event, source: undefined }, undefined, LAUNCH), null)
  })

  it('ignores messages of another shape', () => {
    const shapes: readonly unknown[] = [
      null,
      'commit',
      [data],
      { ...data, id: '' },
      { ...data, id: 7 },
      { ...data, type: 'delete' },
      { ...data, values: undefined },
      { ...data, values: ['x'] },
      { ...data, values: { 'cmi.core.score.raw': 90 } },
    ]
    for (const shape of shapes) {
      assert.equal(readRuntimeMessage({ ...event, data: shape }, frame, LAUNCH), null)
    }
  })
})

describe('items and progress', () => {
  it('lists items with their depth and finds the next one to open', () => {
    const rows = flattenItems(ITEMS)
    assert.deepEqual(
      rows.map((row) => [row.id, row.depth]),
      [
        ['unit', 0],
        ['sco-1', 1],
        ['heading', 1],
        ['read', 1],
      ],
    )
    assert.equal(nextItem(rows, 'sco-1')?.id, 'read')
    assert.equal(nextItem(rows, 'read'), null)
    assert.equal(nextItem(rows, 'elsewhere'), null)
  })

  it('names both statuses with one word', () => {
    const progress = (
      completion_status: ScormAttempt['completion_status'],
      success_status: ScormAttempt['success_status'],
    ) => progressOf({ completion_status, success_status })
    assert.equal(progress('completed', 'passed'), 'passed')
    assert.equal(progress('completed', 'failed'), 'failed')
    assert.equal(progress('completed', 'unknown'), 'completed')
    assert.equal(progress('unknown', 'unknown'), 'incomplete')
    assert.equal(progress('not attempted', 'unknown'), 'not_attempted')
    assert.equal(progressOf(undefined), 'not_attempted')
  })

  it('tells why an attempt cannot start', () => {
    const blocked = (changes: Partial<ScormDetail>) =>
      scormStartBlocker({ ...DETAIL, can_start: false, ...changes }, NOW)
    const later = { ...DETAIL.settings, open_at: '2026-12-28T08:00:00Z' }
    assert.equal(scormStartBlocker(DETAIL, NOW), null)
    assert.equal(blocked({ is_open: false, settings: later }), 'not_open')
    assert.equal(blocked({ is_open: false }), 'closed')
    assert.equal(blocked({ attempts_left: 0 }), 'exhausted')
    assert.equal(blocked({}), 'participants_only')
  })
})

describe('durations and timers', () => {
  it('formats the time spent in both languages', () => {
    const plain = (seconds: number, locale: string) =>
      formatDuration(seconds, locale).replaceAll('\u00A0', ' ')
    assert.equal(plain(330, 'en'), '5 min 30 sec')
    assert.equal(plain(3600 + 5 * 60 + 9, 'en'), '1 hr 5 min')
    assert.equal(plain(7200, 'en'), '2 hr')
    assert.equal(plain(0, 'en'), '0 sec')
    assert.equal(plain(-5, 'en'), '0 sec')
    assert.match(plain(330, 'id'), /^5 \S+ 30 \S+$/)
  })

  it('waits until a time, but not for one that is too far away', () => {
    assert.equal(delayUntil(null, NOW), null)
    assert.equal(delayUntil('2026-12-27T08:01:00Z', NOW), 60_000)
    assert.equal(delayUntil('2026-12-27T08:01:00Z', NOW, 45_000), 15_000)
    assert.equal(delayUntil('2026-12-27T07:00:00Z', NOW), 0)
    assert.equal(delayUntil('2027-12-27T08:00:00Z', NOW), null)
    assert.equal(delayUntil('soon', NOW), null)
  })
})

describe('files and settings', () => {
  it('checks a package before it is uploaded', () => {
    assert.equal(checkPackageFile({ name: 'modul.ZIP', size: 5 }, 10), null)
    assert.equal(checkPackageFile({ name: 'modul.pdf', size: 5 }, 10), 'wrong_type')
    assert.equal(checkPackageFile({ name: 'modul.zip', size: 11 }, 10), 'too_large')
  })

  it('explains why the server refused a SCORM package', () => {
    const problem = (code: string) =>
      describePackageProblem(new ApiError(400, code, 'refused', { file: 'no SCO' }))
    assert.equal(problem('package_not_scorm')?.key, 'activity.package.errNotScorm')
    assert.equal(problem('package_no_sco')?.key, 'activity.package.errNoSco')
  })

  it('reads a passing score within the maximum', () => {
    assert.deepEqual(parsePassingScore(' ', 100), { ok: true, value: null })
    assert.deepEqual(parsePassingScore('0', 100), { ok: true, value: 0 })
    assert.deepEqual(parsePassingScore('72,5', 100), { ok: true, value: 72.5 })
    assert.deepEqual(parsePassingScore('100', 100), { ok: true, value: 100 })
    for (const bad of ['100.01', '-1', '1e1', '7.125', 'lulus']) {
      assert.deepEqual(parsePassingScore(bad, 100), { ok: false }, bad)
    }
  })

  it('sends blank fields for settings that are removed and none for those left alone', () => {
    const form = toScormForm({
      title: 'Paket',
      summary: '',
      is_visible: false,
      max_score: 50,
      max_attempts: null,
      grading_method: 'latest',
      passing_score: null,
      open_at: null,
    })
    const sent: Record<string, unknown> = {}
    form.forEach((value, name) => {
      sent[name] = value
    })
    assert.deepEqual(sent, {
      title: 'Paket',
      summary: '',
      is_visible: 'false',
      max_score: '50',
      max_attempts: '',
      grading_method: 'latest',
      passing_score: '',
      open_at: '',
    })
  })
})

describe('response guards', () => {
  it('accepts the payloads of the server', () => {
    assert.equal(isScormDetail(DETAIL), true)
    assert.equal(isScormLaunch(LAUNCH), true)
    assert.equal(isScormLaunch({ ...LAUNCH, mode: 'browse', attempt: null }), true)
    const row = {
      attempt: ATTEMPT,
      participant: { user_id: 'u1', full_name: 'Siti' },
      final_score: null,
    }
    const page = {
      items: [row],
      total: 1,
      limit: 20,
      offset: 0,
      stats: { participant_count: 1, attempt_count: 1, completed_count: 0 },
    }
    assert.equal(isScormAttemptPage(page), true)
    assert.equal(isScormAttemptPage({ ...page, stats: {} }), false)
  })

  it('rejects unknown statuses and addresses outside the package route', () => {
    const unknown = { ...ATTEMPT, completion_status: 'browsed' }
    assert.equal(isScormDetail({ ...DETAIL, attempts: [unknown] }), false)
    assert.equal(isScormDetail({ ...DETAIL, scos: [{ id: 'x' }] }), false)
    assert.equal(isScormLaunch({ ...LAUNCH, base_path: 'https://example.org/' }), false)
    assert.equal(isScormLaunch({ ...LAUNCH, nonce: '' }), false)
  })
})

it('has every SCORM text in both languages', () => {
  const keys = (messages: Readonly<Record<string, string>>) =>
    Object.keys(messages).filter((key) => /scorm/i.test(key))
  assert.deepEqual(keys(activitiesEnMessages), keys(activitiesIdMessages))
  assert.ok(keys(activitiesIdMessages).length > 100)
})
