import assert from 'node:assert/strict'
import { describe, it } from 'node:test'
import {
  computeWikiLineDiff,
  deriveWikiSlug,
  draftFromWikiPage,
  htmlToComparisonLines,
  isValidWikiSlug,
  isWiki,
  isWikiPage,
  isWikiPageVersionDetail,
  isWikiPageVersionList,
  MAX_EDIT_SUMMARY,
  MAX_PAGE_TITLE,
  parseCreateWikiPageDraft,
  parseUpdateWikiPageDraft,
  resolveActiveWikiPageId,
} from './guards.ts'
import type { Wiki, WikiPage, WikiPageVersionDetail, WikiPageVersionList } from './types.ts'

const SAMPLE_PAGE: WikiPage = {
  id: 'page-home',
  activity_id: 'wiki-1',
  slug: 'beranda',
  title: 'Beranda',
  is_home: true,
  current_version_number: 2,
  locked: false,
  content_html: '<h2>Pengantar</h2><p>Selamat datang di wiki kelas.</p>',
  edit_summary: 'Isi awal',
  author: { id: 'u-1', full_name: 'Budi Santoso' },
  can_edit: true,
  can_lock: true,
  can_delete: false,
  created_at: '2026-12-27T00:00:00Z',
  updated_at: '2026-12-27T00:00:00Z',
}

const SAMPLE_WIKI: Wiki = {
  activity: {
    id: 'wiki-1',
    course_id: 'course-1',
    section_id: 'sec-1',
    kind: 'wiki',
    title: 'Wiki Biologi',
    summary: '',
    position: 0,
    is_visible: true,
    created_at: '2026-12-27T00:00:00Z',
    updated_at: '2026-12-27T00:00:00Z',
  },
  first_page_title: 'Beranda',
  locked: false,
  page_count: 2,
  home_page_id: 'page-home',
  can_create_page: true,
  can_manage: true,
  pages: [
    {
      id: 'page-home',
      activity_id: 'wiki-1',
      slug: 'beranda',
      title: 'Beranda',
      is_home: true,
      current_version_number: 2,
      locked: false,
      created_at: '2026-12-27T00:00:00Z',
      updated_at: '2026-12-27T00:00:00Z',
    },
    {
      id: 'page-2',
      activity_id: 'wiki-1',
      slug: 'bab-1',
      title: 'Bab 1',
      is_home: false,
      current_version_number: 1,
      locked: true,
      created_at: '2026-12-27T00:00:00Z',
      updated_at: '2026-12-27T00:00:00Z',
    },
  ],
}

describe('wiki runtime type guards', () => {
  it('validates wiki, page, and version payloads', () => {
    assert.equal(isWiki(SAMPLE_WIKI), true)
    assert.equal(isWiki({ ...SAMPLE_WIKI, pages: null }), false)

    assert.equal(isWikiPage(SAMPLE_PAGE), true)
    assert.equal(isWikiPage({ ...SAMPLE_PAGE, author: undefined }), true)
    assert.equal(isWikiPage({ ...SAMPLE_PAGE, can_edit: 'yes' }), false)

    const list: WikiPageVersionList = {
      items: [
        {
          id: 'ver-2',
          page_id: 'page-home',
          version_number: 2,
          edit_summary: 'Revisi',
          content_length: 42,
          author: { id: 'u-1', full_name: 'Budi' },
          created_at: '2026-12-27T00:00:00Z',
        },
      ],
    }
    assert.equal(isWikiPageVersionList(list), true)
    assert.equal(isWikiPageVersionList({ items: [{ version_number: '2' }] }), false)

    const detail: WikiPageVersionDetail = {
      id: 'ver-2',
      page_id: 'page-home',
      version_number: 2,
      content_html: '<p>Isi</p>',
      edit_summary: 'Revisi',
      created_at: '2026-12-27T00:00:00Z',
    }
    assert.equal(isWikiPageVersionDetail(detail), true)
    assert.equal(isWikiPageVersionDetail({ ...detail, content_html: 123 }), false)
  })
})

describe('wiki slug and draft validation', () => {
  it('derives and validates URL slugs', () => {
    assert.equal(deriveWikiSlug('Panduan Praktikum & Tugas 1!'), 'panduan-praktikum-tugas-1')
    assert.equal(deriveWikiSlug('---'), '')
    assert.equal(isValidWikiSlug('bab-1-pengantar'), true)
    assert.equal(isValidWikiSlug('Upper'), false)
    assert.equal(isValidWikiSlug('double--hyphen'), false)
    assert.equal(isValidWikiSlug('-leading'), false)
    assert.equal(isValidWikiSlug('trailing-'), false)
  })

  it('validates create and update page drafts including expected_version', () => {
    const emptyTitle = parseCreateWikiPageDraft({
      title: '   ',
      slug: '',
      contentHtml: '<p>Hi</p>',
      editSummary: '',
    })
    assert.deepEqual(emptyTitle, {
      ok: false,
      problem: { kind: 'title_required', field: 'title' },
    })

    const longTitle = parseCreateWikiPageDraft({
      title: 'A'.repeat(MAX_PAGE_TITLE + 1),
      slug: '',
      contentHtml: '<p>Hi</p>',
      editSummary: '',
    })
    assert.deepEqual(longTitle, {
      ok: false,
      problem: { kind: 'title_too_long', field: 'title' },
    })

    const badSlug = parseCreateWikiPageDraft({
      title: 'Valid',
      slug: 'Bad Slug!',
      contentHtml: '<p>Hi</p>',
      editSummary: '',
    })
    assert.deepEqual(badSlug, {
      ok: false,
      problem: { kind: 'slug_invalid', field: 'slug' },
    })

    const blankHtml = parseCreateWikiPageDraft({
      title: 'Valid',
      slug: '',
      contentHtml: '<p>   </p>',
      editSummary: '',
    })
    assert.deepEqual(blankHtml, {
      ok: false,
      problem: { kind: 'content_required', field: 'content_html' },
    })

    const longSummary = parseUpdateWikiPageDraft(
      {
        title: 'Valid',
        slug: 'valid',
        contentHtml: '<p>Body</p>',
        editSummary: 's'.repeat(MAX_EDIT_SUMMARY + 1),
      },
      2,
    )
    assert.deepEqual(longSummary, {
      ok: false,
      problem: { kind: 'summary_too_long', field: 'edit_summary' },
    })

    const okUpdate = parseUpdateWikiPageDraft(
      { ...draftFromWikiPage(SAMPLE_PAGE), editSummary: 'Tambah contoh' },
      2,
    )
    assert.deepEqual(okUpdate, {
      ok: true,
      input: {
        title: 'Beranda',
        content_html: SAMPLE_PAGE.content_html,
        expected_version: 2,
        edit_summary: 'Tambah contoh',
      },
    })
  })
})

describe('wiki navigation and version diff helpers', () => {
  it('resolves requested page or falls back to home_page_id', () => {
    assert.equal(resolveActiveWikiPageId(SAMPLE_WIKI, 'page-2'), 'page-2')
    assert.equal(resolveActiveWikiPageId(SAMPLE_WIKI, 'missing'), 'page-home')
    assert.equal(resolveActiveWikiPageId(SAMPLE_WIKI, null), 'page-home')
  })

  it('computes clean line diffs between HTML versions', () => {
    assert.deepEqual(
      htmlToComparisonLines('<h2>Judul</h2><p>Baris &amp; satu</p><p>Baris dua</p>'),
      ['Judul', 'Baris & satu', 'Baris dua'],
    )

    const diff = computeWikiLineDiff(
      '<p>Baris tetap</p><p>Baris lama</p>',
      '<p>Baris tetap</p><p>Baris baru</p>',
    )
    assert.deepEqual(diff, [
      { kind: 'same', text: 'Baris tetap' },
      { kind: 'removed', text: 'Baris lama' },
      { kind: 'added', text: 'Baris baru' },
    ])
  })
})
