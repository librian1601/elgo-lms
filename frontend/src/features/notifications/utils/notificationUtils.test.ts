import assert from 'node:assert/strict'
import { describe, it } from 'node:test'
import type { NotificationItem, NotificationList } from '../types.ts'
import {
  applyCreatedToList,
  applyReadAllToList,
  applyReadToList,
  formatUnreadBadge,
  parseNotificationServerFrame,
  resolveSafeInternalLink,
} from './notificationUtils.ts'

function sampleNotification(overrides: Partial<NotificationItem> = {}): NotificationItem {
  return {
    id: '01900000-0000-7000-8000-000000000001',
    category: 'grade',
    event_type: 'assignment.graded',
    title: 'Tugas dinilai',
    body: 'Nilai Anda: 95 / 100',
    link_url: '/courses/c1/activities/a1',
    metadata: {},
    read_at: null,
    created_at: '2026-10-01T10:00:00Z',
    ...overrides,
  }
}

describe('formatUnreadBadge', () => {
  it('hides zero/negative/non-finite counts and caps above 99 to 99+', () => {
    assert.equal(formatUnreadBadge(0), null)
    assert.equal(formatUnreadBadge(-3), null)
    assert.equal(formatUnreadBadge(Number.NaN), null)
    assert.equal(formatUnreadBadge(1), '1')
    assert.equal(formatUnreadBadge(42), '42')
    assert.equal(formatUnreadBadge(99), '99')
    assert.equal(formatUnreadBadge(100), '99+')
    assert.equal(formatUnreadBadge(1234), '99+')
  })
})

describe('resolveSafeInternalLink', () => {
  it('permits clean relative SPA routes starting with a single slash', () => {
    assert.equal(resolveSafeInternalLink('/courses/123'), '/courses/123')
    assert.equal(resolveSafeInternalLink('/#pengumuman'), '/#pengumuman')
    assert.equal(resolveSafeInternalLink('  /calendar?month=2026-10  '), '/calendar?month=2026-10')
  })

  it('rejects external URLs, protocol-relative URLs, JS schemes, and control chars', () => {
    assert.equal(resolveSafeInternalLink(''), null)
    assert.equal(resolveSafeInternalLink(null), null)
    assert.equal(resolveSafeInternalLink('https://evil.example/steal'), null)
    assert.equal(resolveSafeInternalLink('http://evil.example/'), null)
    assert.equal(resolveSafeInternalLink('//evil.example/path'), null)
    assert.equal(resolveSafeInternalLink('javascript:alert(1)'), null)
    assert.equal(resolveSafeInternalLink('/javascript:alert(1)'), null)
    assert.equal(resolveSafeInternalLink('/courses/1\\evil'), null)
    assert.equal(resolveSafeInternalLink('/courses/1\r\nInject: 1'), null)
  })
})

describe('notification unread state sync helpers', () => {
  it('prepends created items, deduplicates, marks single read, and marks all read', () => {
    const n1 = sampleNotification({ id: 'n1' })
    const n2 = sampleNotification({ id: 'n2', title: 'Pengumuman' })
    const list: NotificationList = { items: [n1], unread_count: 1 }

    const withN2 = applyCreatedToList(list, n2, 2, 8)
    assert.equal(withN2?.items.length, 2)
    assert.equal(withN2?.items[0]?.id, 'n2')
    assert.equal(withN2?.unread_count, 2)

    const dedup = applyCreatedToList(withN2, n2, 2, 8)
    assert.equal(dedup?.items.length, 2)

    const afterRead = applyReadToList(withN2, 'n2', 1, '2026-10-01T11:00:00Z', false)
    assert.equal(afterRead?.unread_count, 1)
    assert.equal(afterRead?.items[0]?.read_at, '2026-10-01T11:00:00Z')
    assert.equal(afterRead?.items[1]?.read_at, null)

    const unreadOnlyAfterRead = applyReadToList(withN2, 'n2', 1, '2026-10-01T11:00:00Z', true)
    assert.equal(unreadOnlyAfterRead?.items.length, 1)
    assert.equal(unreadOnlyAfterRead?.items[0]?.id, 'n1')

    const afterReadAll = applyReadAllToList(withN2, '2026-10-01T12:00:00Z', false)
    assert.equal(afterReadAll?.unread_count, 0)
    assert.ok(afterReadAll?.items.every((item) => item.read_at !== null))
  })

  it('parses valid WebSocket notification frames and ignores invalid payloads', () => {
    const n = sampleNotification({ id: 'ws-1' })
    const created = parseNotificationServerFrame({
      type: 'notification.created',
      payload: { notification: n, unread_count: 5 },
    })
    assert.equal(created?.type, 'notification.created')
    if (created?.type === 'notification.created') {
      assert.equal(created.unreadCount, 5)
      assert.equal(created.notification.id, 'ws-1')
    }

    const read = parseNotificationServerFrame({
      type: 'notification.read',
      payload: { notification_id: 'ws-1', unread_count: 4 },
    })
    assert.deepEqual(read, { type: 'notification.read', notificationId: 'ws-1', unreadCount: 4 })

    const readAll = parseNotificationServerFrame({
      type: 'notification.read_all',
      payload: { unread_count: 0 },
    })
    assert.deepEqual(readAll, { type: 'notification.read_all', unreadCount: 0 })

    assert.equal(parseNotificationServerFrame({ type: 'notification.created', payload: {} }), null)
    assert.equal(parseNotificationServerFrame('not-json-object'), null)
  })
})
