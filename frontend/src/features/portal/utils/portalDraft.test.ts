import assert from 'node:assert/strict'
import { describe, it } from 'node:test'
import {
  isPortalAgendaItem,
  isPortalAgendaItemList,
  isPortalAnnouncement,
  isPortalAnnouncementList,
} from '../guards.ts'
import type { PortalAgendaItem, PortalAnnouncement } from '../types.ts'
import {
  buildCreateAgendaRequest,
  buildCreateAnnouncementRequest,
  buildUpdateAgendaRequest,
  buildUpdateAnnouncementRequest,
  createInitialAgendaDraft,
  draftFromAgendaItem,
  draftFromAnnouncement,
  EMPTY_ANNOUNCEMENT_DRAFT,
  groupAgendaByLocalDate,
  isAgendaDraftDirty,
  isAgendaOngoing,
  isAnnouncementDraftDirty,
  localDateKeyOf,
  validateAgendaDraft,
  validateAnnouncementDraft,
} from './portalDraft.ts'

describe('portal runtime type guards', () => {
  it('validates PortalAnnouncement and PortalAgendaItem responses', () => {
    const announcement: PortalAnnouncement = {
      id: 'a-1',
      title: 'Jadwal UAS',
      body_html: '<p>UAS dimulai pekan depan.</p>',
      published: true,
      pinned: true,
      published_at: '2026-12-01T08:00:00Z',
      created_at: '2026-12-01T08:00:00Z',
      updated_at: '2026-12-01T08:00:00Z',
    }
    assert.equal(isPortalAnnouncement(announcement), true)
    assert.equal(isPortalAnnouncement({ ...announcement, pinned: 'yes' }), false)
    assert.equal(
      isPortalAnnouncementList({ items: [announcement], total: 1, limit: 20, offset: 0 }),
      true,
    )

    const agenda: PortalAgendaItem = {
      id: 'ag-1',
      title: 'Ujian Akhir Semester',
      description: 'Sesuai jadwal kelas',
      starts_at: '2026-12-14T01:00:00Z',
      ends_at: '2026-12-19T10:00:00Z',
      location: 'Kampus Utama',
      published: true,
      created_at: '2026-12-01T08:00:00Z',
      updated_at: '2026-12-01T08:00:00Z',
    }
    assert.equal(isPortalAgendaItem(agenda), true)
    assert.equal(isPortalAgendaItem({ ...agenda, starts_at: 123 }), false)
    assert.equal(
      isPortalAgendaItemList({ items: [agenda], total: 1, limit: 20, offset: 0 }),
      true,
    )
  })
})

describe('announcement draft validation and patch building', () => {
  it('validates required title and non-blank HTML body', () => {
    assert.deepEqual(validateAnnouncementDraft(EMPTY_ANNOUNCEMENT_DRAFT), {
      title: 'title_required',
      body_html: 'body_required',
    })
    assert.deepEqual(
      validateAnnouncementDraft({
        ...EMPTY_ANNOUNCEMENT_DRAFT,
        title: 'Pengumuman',
        bodyHtml: '<p>   </p>',
      }),
      { body_html: 'body_required' },
    )
    assert.deepEqual(
      validateAnnouncementDraft({
        title: 'Pengumuman',
        bodyHtml: '<p>Isi resmi</p>',
        published: true,
        pinned: false,
      }),
      {},
    )
  })

  it('builds minimal create and update requests', () => {
    const created = buildCreateAnnouncementRequest({
      title: '  Libur Nasional  ',
      bodyHtml: '<p>Kegiatan ditiadakan.</p>',
      published: false,
      pinned: true,
    })
    assert.deepEqual(created, {
      title: 'Libur Nasional',
      body_html: '<p>Kegiatan ditiadakan.</p>',
      published: false,
      pinned: true,
    })

    const original: PortalAnnouncement = {
      id: 'a-1',
      title: 'Libur Nasional',
      body_html: '<p>Kegiatan ditiadakan.</p>',
      published: false,
      pinned: true,
      created_at: '2026-12-01T00:00:00Z',
      updated_at: '2026-12-01T00:00:00Z',
    }
    const initial = draftFromAnnouncement(original)
    assert.equal(isAnnouncementDraftDirty(initial, initial), false)
    assert.deepEqual(buildUpdateAnnouncementRequest(initial, original), {})

    const edited = { ...initial, published: true }
    assert.equal(isAnnouncementDraftDirty(edited, initial), true)
    assert.deepEqual(buildUpdateAnnouncementRequest(edited, original), { published: true })
  })
})

describe('agenda draft validation, patch building, and calendar grouping', () => {
  it('enforces required title, starts_at, and ends_at >= starts_at', () => {
    const base = createInitialAgendaDraft(new Date(2026, 11, 10, 8, 0, 0))
    assert.deepEqual(validateAgendaDraft(base), { title: 'title_required' })

    const invalidEnd = {
      ...base,
      title: 'Seminar',
      startsAt: { date: '2026-12-10', hour: '14', minute: '00' },
      endsAtEnabled: true,
      endsAt: { date: '2026-12-10', hour: '13', minute: '30' },
    }
    assert.deepEqual(validateAgendaDraft(invalidEnd), { ends_at: 'ends_at_before_start' })

    const validEnd = {
      ...invalidEnd,
      endsAt: { date: '2026-12-10', hour: '14', minute: '00' },
    }
    assert.deepEqual(validateAgendaDraft(validEnd), {})
  })

  it('sends ends_at: null when an existing end time is cleared on update', () => {
    const startDate = new Date(2026, 11, 14, 9, 0, 0)
    const endDate = new Date(2026, 11, 14, 12, 0, 0)
    const original: PortalAgendaItem = {
      id: 'ag-1',
      title: 'Ujian',
      description: 'Catatan',
      starts_at: startDate.toISOString(),
      ends_at: endDate.toISOString(),
      location: 'Aula',
      published: true,
      created_at: startDate.toISOString(),
      updated_at: startDate.toISOString(),
    }
    const initial = draftFromAgendaItem(original)
    assert.equal(isAgendaDraftDirty(initial, initial), false)
    assert.deepEqual(buildUpdateAgendaRequest(initial, original), {})

    const cleared = { ...initial, endsAtEnabled: false }
    assert.equal(isAgendaDraftDirty(cleared, initial), true)
    assert.deepEqual(buildUpdateAgendaRequest(cleared, original), { ends_at: null })

    const created = buildCreateAgendaRequest({
      ...initial,
      title: '  Rapat Dosen  ',
      location: '  Ruang 101 ',
      description: '  Agenda semester ',
    })
    assert.equal(created.title, 'Rapat Dosen')
    assert.equal(created.location, 'Ruang 101')
    assert.equal(created.description, 'Agenda semester')
    assert.equal(typeof created.ends_at, 'string')
  })

  it('groups multi-day agenda items across each local calendar date and detects ongoing items', () => {
    const day1 = new Date(2026, 11, 14, 8, 0, 0)
    const day3 = new Date(2026, 11, 16, 17, 0, 0)
    const item: PortalAgendaItem = {
      id: 'ag-multi',
      title: 'Pekan UAS',
      description: '',
      starts_at: day1.toISOString(),
      ends_at: day3.toISOString(),
      location: '',
      published: true,
      created_at: day1.toISOString(),
      updated_at: day1.toISOString(),
    }

    const map = groupAgendaByLocalDate([item])
    assert.equal(map.get(localDateKeyOf(new Date(2026, 11, 14)))?.length, 1)
    assert.equal(map.get(localDateKeyOf(new Date(2026, 11, 15)))?.length, 1)
    assert.equal(map.get(localDateKeyOf(new Date(2026, 11, 16)))?.length, 1)
    assert.equal(map.get(localDateKeyOf(new Date(2026, 11, 17))), undefined)

    assert.equal(isAgendaOngoing(item, new Date(2026, 11, 15, 10, 0, 0).getTime()), true)
    assert.equal(isAgendaOngoing(item, new Date(2026, 11, 13, 10, 0, 0).getTime()), false)
    assert.equal(isAgendaOngoing(item, new Date(2026, 11, 17, 10, 0, 0).getTime()), false)
  })
})
