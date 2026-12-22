import assert from 'node:assert/strict'
import { describe, it } from 'node:test'
import { trashEnMessages } from '../../../core/i18n/locales/trash.en.ts'
import { trashIdMessages } from '../../../core/i18n/locales/trash.id.ts'
import { isEmptyTrashResult, isTrashList, isTrashSettings } from './guards.ts'
import {
  RETENTION_PRESETS,
  TRASH_FILTERS,
  TRASH_TYPE_LABEL_KEYS,
  canEmptyTrash,
  clampPage,
  confirmationMatches,
  countForFilter,
  emptyTargetCount,
  formatBytes,
  isValidRetention,
  pageCount,
  pageRange,
  parseCleanupResult,
  retentionOptions,
  trashErrorKey,
  trashQueryString,
} from './trashLogic.ts'
import type { TrashCounts, TrashList } from './types.ts'

const counts: TrashCounts = { all: 9, course: 1, section: 2, activity: 3, category: 0, user: 3 }

describe('formatBytes', () => {
  it('uses binary units with at most one decimal', () => {
    assert.equal(formatBytes(0, 'en'), '0 B')
    assert.equal(formatBytes(1023, 'en'), '1,023 B')
    assert.equal(formatBytes(1024, 'en'), '1 KB')
    assert.equal(formatBytes(1536, 'en'), '1.5 KB')
    assert.equal(formatBytes(5 * 1024 ** 2, 'en'), '5 MB')
    assert.equal(formatBytes(1.25 * 1024 ** 3, 'en'), '1.3 GB')
    assert.equal(formatBytes(3 * 1024 ** 5, 'en'), '3,072 TB')
  })

  it('follows the number format of the locale', () => {
    assert.equal(formatBytes(1536, 'id-ID'), '1,5 KB')
    assert.equal(formatBytes(2.5 * 1024 ** 2, 'id-ID'), '2,5 MB')
  })

  it('shows nothing negative or broken', () => {
    assert.equal(formatBytes(-5, 'en'), '0 B')
    assert.equal(formatBytes(Number.NaN, 'en'), '0 B')
    assert.equal(formatBytes(Number.POSITIVE_INFINITY, 'en'), '0 B')
    assert.equal(formatBytes(2048, 'not a locale!'), '2 KB')
  })
})

describe('trashErrorKey', () => {
  it('maps every conflict of the API to a message of its own', () => {
    const expected: Readonly<Record<string, string>> = {
      parent_deleted: 'admin.trash.error.parentDeleted',
      code_conflict: 'admin.trash.error.codeConflict',
      slug_conflict: 'admin.trash.error.slugConflict',
      email_conflict: 'admin.trash.error.emailConflict',
      username_conflict: 'admin.trash.error.usernameConflict',
      entity_in_use: 'admin.trash.error.entityInUse',
      purge_failed: 'admin.trash.error.purgeFailed',
      storage_cleanup_unavailable: 'admin.trash.error.cleanupUnavailable',
    }
    for (const [code, key] of Object.entries(expected)) {
      assert.equal(trashErrorKey(code, 409), key, code)
    }
  })

  it('falls back to not found, then a generic message', () => {
    assert.equal(trashErrorKey('not_found', 404), 'admin.trash.error.notFound')
    assert.equal(trashErrorKey(undefined, 404), 'admin.trash.error.notFound')
    assert.equal(trashErrorKey('internal', 500), 'admin.trash.error.generic')
    assert.equal(trashErrorKey(undefined), 'admin.trash.error.generic')
  })

  it('has every message in both languages', () => {
    const idKeys = Object.keys(trashIdMessages).sort()
    assert.deepEqual(Object.keys(trashEnMessages).sort(), idKeys)
    for (const [key, text] of Object.entries(trashEnMessages)) {
      assert.ok(text.trim().length > 0, key)
    }
    for (const filter of TRASH_FILTERS) {
      assert.ok(idKeys.includes(TRASH_TYPE_LABEL_KEYS[filter]), filter)
    }
  })
})

describe('filters and paging', () => {
  it('reads the count of a filter chip', () => {
    assert.equal(countForFilter(counts, 'all'), 9)
    assert.equal(countForFilter(counts, 'activity'), 3)
    assert.equal(countForFilter(undefined, 'user'), 0)
    assert.equal(emptyTargetCount(counts, 'section'), 2)
  })

  it('builds the list query without defaults', () => {
    assert.equal(trashQueryString({ filter: 'all', search: '  ', page: 0 }), 'limit=20')
    assert.equal(
      trashQueryString({ filter: 'user', search: ' budi@x.test ', page: 2 }),
      'type=user&q=budi%40x.test&limit=20&offset=40',
    )
    assert.equal(
      trashQueryString({ filter: 'course', search: '50%', page: -3, pageSize: 10 }),
      'type=course&q=50%25&limit=10',
    )
    const long = trashQueryString({ filter: 'all', search: 'x'.repeat(250), page: 0 })
    assert.equal(new URLSearchParams(long).get('q')?.length, 200)
  })

  it('counts pages and keeps the page in range', () => {
    assert.equal(pageCount(0), 1)
    assert.equal(pageCount(20), 1)
    assert.equal(pageCount(21), 2)
    assert.equal(clampPage(3, 41), 2)
    assert.equal(clampPage(2, 40), 1)
    assert.equal(clampPage(-1, 40), 0)
    assert.deepEqual(pageRange(1, 15), { from: 21, to: 35 })
    assert.deepEqual(pageRange(0, 0), { from: 0, to: 0 })
  })

  it('shows Empty Trash only when something is in it', () => {
    assert.equal(canEmptyTrash(0), false)
    assert.equal(canEmptyTrash(1), true)
  })

  it('needs the confirmation word', () => {
    assert.equal(confirmationMatches(' kosongkan ', 'KOSONGKAN'), true)
    assert.equal(confirmationMatches('kosong', 'KOSONGKAN'), false)
    assert.equal(confirmationMatches('', ''), false)
  })
})

describe('retention', () => {
  it('offers the presets, keeping a value set elsewhere', () => {
    assert.deepEqual(RETENTION_PRESETS, [0, 30, 60, 90, 180, 365])
    assert.deepEqual(retentionOptions(undefined), RETENTION_PRESETS)
    assert.deepEqual(retentionOptions(90), RETENTION_PRESETS)
    assert.deepEqual(retentionOptions(45), [0, 30, 45, 60, 90, 180, 365])
    assert.deepEqual(retentionOptions(5000), RETENTION_PRESETS)
  })

  it('accepts whole days from 0 to 3650', () => {
    assert.equal(isValidRetention(0), true)
    assert.equal(isValidRetention(3650), true)
    assert.equal(isValidRetention(3651), false)
    assert.equal(isValidRetention(-1), false)
    assert.equal(isValidRetention(1.5), false)
  })
})

describe('storage cleanup result', () => {
  it('reads the counts of a finished job', () => {
    assert.deepEqual(
      parseCleanupResult({
        scanned_count: 12,
        referenced_count: 8,
        skipped_recent_count: 1,
        deleted_count: 3,
        failed_delete_count: 0,
        deleted_bytes: 4096,
      }),
      { scanned: 12, referenced: 8, recent: 1, deleted: 3, failed: 0, deletedBytes: 4096 },
    )
  })

  it('has nothing before the job has a result', () => {
    assert.equal(parseCleanupResult(undefined), null)
    assert.equal(parseCleanupResult({}), null)
    assert.deepEqual(parseCleanupResult({ scanned_count: 2, deleted_count: 'x' }), {
      scanned: 2,
      referenced: 0,
      recent: 0,
      deleted: 0,
      failed: 0,
      deletedBytes: 0,
    })
  })
})

describe('response guards', () => {
  const list: TrashList = {
    items: [
      {
        id: '0190f1b2-0000-7000-8000-000000000001',
        entity_type: 'activity',
        title: 'Quiz 1',
        subtitle: 'quiz',
        parent_label: 'Biology › Week 1',
        deleted_at: '2026-12-01T10:00:00Z',
        estimated_bytes: 0,
        can_restore: false,
        restore_blocker: 'parent_deleted',
        can_purge: true,
      },
    ],
    total: 1,
    limit: 20,
    offset: 0,
    counts,
    reclaimable_bytes: 2048,
  }

  it('accepts the documented shapes', () => {
    assert.equal(isTrashList(list), true)
    assert.equal(isTrashSettings({ retention_days: 30, updated_at: '2026-12-01T10:00:00Z' }), true)
    assert.equal(isTrashSettings({ retention_days: 0 }), true)
    assert.equal(
      isEmptyTrashResult({
        purged_count: 4,
        skipped_count: 1,
        freed_bytes: 0,
        errors: [
          {
            entity_type: 'user',
            id: '0190f1b2-0000-7000-8000-000000000002',
            title: 'Budi',
            code: 'entity_in_use',
            message: 'in use',
          },
        ],
      }),
      true,
    )
  })

  it('rejects unknown types and blockers', () => {
    const item = list.items[0]
    assert.ok(item !== undefined)
    assert.equal(isTrashList({ ...list, items: [{ ...item, entity_type: 'lesson' }] }), false)
    assert.equal(isTrashList({ ...list, items: [{ ...item, restore_blocker: 'nope' }] }), false)
    assert.equal(isTrashList({ ...list, counts: { ...counts, user: -1 } }), false)
    assert.equal(isTrashSettings({ retention_days: '30' }), false)
  })
})
