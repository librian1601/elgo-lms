import assert from 'node:assert/strict'
import { describe, it } from 'node:test'
import { auditEnMessages } from '../../../core/i18n/locales/audit.en.ts'
import { auditIdMessages } from '../../../core/i18n/locales/audit.id.ts'
import type { AuditTranslationKey } from '../../../core/i18n/locales/audit.id.ts'
import {
  auditActionLabel,
  auditActionTone,
  auditContextLabel,
  auditFiltersFrom,
  auditOptions,
  auditQuery,
  auditResourceLabel,
  formatAuditDetails,
  hasAuditFilters,
  isRangeReversed,
  mergeAuditPages,
  parseDay,
  shortResourceId,
} from './auditLogs.ts'
import type { AuditFilters } from './auditLogs.ts'
import { isAuditLogList } from './guards.ts'
import type { AuditLogEntry, AuditLogList } from './types.ts'

const NO_FILTERS: AuditFilters = { search: '', action: '', resourceType: '', from: '', to: '' }

const ENTRY: AuditLogEntry = {
  id: '019b6f3e-0000-7000-8000-000000000001',
  actor_id: '019b6f3e-0000-7000-8000-0000000000aa',
  actor_email: 'admin@kampus.example',
  actor_name: 'Admin Kampus',
  action: 'iam.role.assigned',
  resource_type: 'role_assignment',
  resource_id: '019b6f3e-0000-7000-8000-0000000000bb',
  context_type: 'system',
  ip_address: '192.0.2.7',
  user_agent: 'Mozilla/5.0',
  request_id: 'req-1',
  summary: 'Memberikan peran teacher kepada Budi',
  details: { role: 'teacher' },
  created_at: '2026-12-30T03:04:05Z',
}

function listOf(items: readonly AuditLogEntry[]): AuditLogList {
  return { items: [...items], available_actions: [], available_resource_types: [] }
}

const inIndonesian = (key: AuditTranslationKey): string => auditIdMessages[key]
const inEnglish = (key: AuditTranslationKey): string => auditEnMessages[key]

describe('auditFiltersFrom', () => {
  it('reads the filters from the address', () => {
    const params = new URLSearchParams(
      'q=%20budi%20&action=iam.user.deleted&resource_type=user&from=2026-12-01&to=2026-12-31',
    )
    assert.deepEqual(auditFiltersFrom(params), {
      search: 'budi',
      action: 'iam.user.deleted',
      resourceType: 'user',
      from: '2026-12-01',
      to: '2026-12-31',
    })
  })

  it('has no filters by default and drops what is no day', () => {
    assert.deepEqual(auditFiltersFrom(new URLSearchParams()), NO_FILTERS)
    assert.deepEqual(auditFiltersFrom(new URLSearchParams('from=kemarin&to=2026-02-30')), NO_FILTERS)
  })
})

describe('parseDay', () => {
  it('accepts real days only', () => {
    assert.equal(parseDay('2028-02-29'), '2028-02-29')
    for (const raw of [null, '', '2026-02-29', '2026-13-01', '2026-1-1', '0026-01-01', '2026-01-01T00:00']) {
      assert.equal(parseDay(raw), '', String(raw))
    }
  })
})

describe('hasAuditFilters and isRangeReversed', () => {
  it('sees any single filter', () => {
    assert.equal(hasAuditFilters(NO_FILTERS), false)
    for (const name of ['search', 'action', 'resourceType', 'from', 'to'] as const) {
      assert.equal(hasAuditFilters({ ...NO_FILTERS, [name]: '2026-01-01' }), true, name)
    }
  })

  it('accepts one day and open ends', () => {
    assert.equal(isRangeReversed({ from: '2026-12-30', to: '2026-12-30' }), false)
    assert.equal(isRangeReversed({ from: '2026-12-30', to: '' }), false)
    assert.equal(isRangeReversed({ from: '', to: '2026-12-30' }), false)
    assert.equal(isRangeReversed({ from: '2026-12-31', to: '2026-12-30' }), true)
  })
})

describe('auditQuery', () => {
  it('leaves out empty filters', () => {
    assert.equal(auditQuery(NO_FILTERS).toString(), '')
    assert.equal(
      auditQuery({ ...NO_FILTERS, search: 'a&b', action: 'quiz.attempts.deleted' }).toString(),
      'q=a%26b&action=quiz.attempts.deleted',
    )
  })

  it('covers whole days of the browser: up to the start of the day after the last', () => {
    const query = auditQuery({ ...NO_FILTERS, from: '2026-12-30', to: '2026-12-31' })
    assert.equal(query.get('from'), new Date(2026, 11, 30).toISOString())
    assert.equal(query.get('to'), new Date(2027, 0, 1).toISOString())
  })
})

describe('mergeAuditPages', () => {
  it('keeps the order and shows an entry once', () => {
    const second = { ...ENTRY, id: '2' }
    const third = { ...ENTRY, id: '3' }
    const merged = mergeAuditPages([listOf([ENTRY, second]), listOf([second, third])])
    assert.deepEqual(
      merged.map((entry) => entry.id),
      [ENTRY.id, '2', '3'],
    )
    assert.deepEqual(mergeAuditPages([]), [])
  })
})

describe('labels', () => {
  it('names actions, resources and contexts in both languages', () => {
    assert.equal(auditActionLabel('iam.role.assigned', inIndonesian), 'Peran diberikan')
    assert.equal(auditActionLabel('iam.role.assigned', inEnglish), 'Role assigned')
    assert.equal(auditResourceLabel('quiz_attempt', inIndonesian), 'Percobaan kuis')
    assert.equal(auditContextLabel('course', inEnglish), 'Course')
  })

  it('shows what it does not know as it is', () => {
    assert.equal(auditActionLabel('plugin.x.done', inIndonesian), 'plugin.x.done')
    assert.equal(auditResourceLabel('constructor', inIndonesian), 'constructor')
    assert.equal(auditActionTone('plugin.x.done'), 'neutral')
  })

  it('marks what takes something away', () => {
    for (const action of ['iam.user.deleted', 'quiz.attempts.deleted', 'certificate.revoked']) {
      assert.equal(auditActionTone(action), 'danger', action)
    }
    assert.equal(auditActionTone('iam.user.activated'), 'success')
    assert.equal(auditActionTone('gradebook.grade.overridden'), 'warning')
  })

  it('has the same keys in both dictionaries, none of them empty', () => {
    assert.deepEqual(Object.keys(auditEnMessages), Object.keys(auditIdMessages))
    for (const text of [...Object.values(auditEnMessages), ...Object.values(auditIdMessages)]) {
      assert.notEqual(text.trim(), '')
    }
  })
})

describe('auditOptions', () => {
  it('sorts by label and keeps a selected value that the server does not list', () => {
    const upper = (value: string): string => value.toUpperCase()
    assert.deepEqual(auditOptions(['b', 'a'], 'c', upper), [
      { value: 'a', label: 'A' },
      { value: 'b', label: 'B' },
      { value: 'c', label: 'C' },
    ])
    assert.equal(auditOptions(['b', 'a'], 'a', upper).length, 2)
    assert.deepEqual(auditOptions([], '', upper), [])
  })
})

describe('shortResourceId', () => {
  it('shortens every UUID and nothing else', () => {
    assert.equal(shortResourceId('019b6f3e-0000-7000-8000-0123456789ab'), '…456789ab')
    assert.equal(
      shortResourceId('019b6f3e-0000-7000-8000-0123456789ab:019b6f3e-0000-7000-8000-ba9876543210'),
      '…456789ab:…76543210',
    )
    assert.equal(shortResourceId('smtp'), 'smtp')
  })
})

describe('formatAuditDetails', () => {
  it('indents the data and is empty without any', () => {
    assert.equal(formatAuditDetails({ changed_fields: ['host'] }), '{\n  "changed_fields": [\n    "host"\n  ]\n}')
    assert.equal(formatAuditDetails({}), '')
  })
})

describe('isAuditLogList', () => {
  it('accepts a page with and without optional fields', () => {
    const { actor_id: _, ...withoutActor } = ENTRY
    assert.equal(isAuditLogList(listOf([ENTRY, withoutActor])), true)
    assert.equal(isAuditLogList({ ...listOf([]), next_cursor: 'abc' }), true)
  })

  it('rejects anything else', () => {
    for (const value of [
      null,
      {},
      { ...listOf([]), next_cursor: 1 },
      { ...listOf([]), available_actions: [1] },
      { ...listOf([]), items: [{ ...ENTRY, details: 'x' }] },
      { ...listOf([]), items: [{ ...ENTRY, summary: undefined }] },
    ]) {
      assert.equal(isAuditLogList(value), false)
    }
  })
})
