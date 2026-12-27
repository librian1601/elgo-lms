import assert from 'node:assert/strict'
import { describe, it } from 'node:test'
import {
  EMPTY_ENTRY_FIELD_DRAFT,
  initialEntryDrafts,
  isAllowedRasterImageFile,
  isDatabaseDetail,
  isDatabaseEntryDetail,
  isDatabaseEntryPage,
  isSafeHttpUrl,
  isValidIsoDate,
  parseDatabaseFieldDraft,
  parseEntryDraftValues,
  parseMaxEntriesPerUser,
  parseOptionsText,
  parseSignedNumber,
  stripHtmlPreview,
} from './guards.ts'
import type { DatabaseEntry, DatabaseField } from './types.ts'

const NOW = '2026-12-27T10:00:00Z'

function makeField(partial: Partial<DatabaseField> & Pick<DatabaseField, 'id' | 'name' | 'field_type'>): DatabaseField {
  return {
    activity_id: 'act-1',
    position: 0,
    description: '',
    required: false,
    show_in_list: true,
    options: [],
    locked: false,
    created_at: NOW,
    updated_at: NOW,
    ...partial,
  }
}

describe('databaseLogic — settings & field schema parsing', () => {
  it('validates max_entries_per_user boundaries', () => {
    assert.deepEqual(parseMaxEntriesPerUser(''), { ok: true, value: null })
    assert.deepEqual(parseMaxEntriesPerUser('  '), { ok: true, value: null })
    assert.deepEqual(parseMaxEntriesPerUser('1'), { ok: true, value: 1 })
    assert.deepEqual(parseMaxEntriesPerUser('1000'), { ok: true, value: 1000 })
    assert.deepEqual(parseMaxEntriesPerUser('0'), { ok: false })
    assert.deepEqual(parseMaxEntriesPerUser('1001'), { ok: false })
    assert.deepEqual(parseMaxEntriesPerUser('-5'), { ok: false })
    assert.deepEqual(parseMaxEntriesPerUser('3.5'), { ok: false })
  })

  it('parses select/multiselect options with case-insensitive duplicate rejection', () => {
    assert.deepEqual(parseOptionsText('  Alpha \n\n Beta \r\n Gamma '), {
      ok: true,
      options: ['Alpha', 'Beta', 'Gamma'],
    })
    assert.deepEqual(parseOptionsText('   \n  '), { ok: false, kind: 'required' })
    assert.deepEqual(parseOptionsText('Draft\ndraft'), { ok: false, kind: 'duplicate' })

    const tooMany = Array.from({ length: 101 }, (_, idx) => `Opt ${idx}`).join('\n')
    assert.deepEqual(parseOptionsText(tooMany), { ok: false, kind: 'too_many' })
  })

  it('validates field drafts across non-option and option field types', () => {
    assert.deepEqual(
      parseDatabaseFieldDraft({
        name: '   ',
        fieldType: 'text',
        description: '',
        required: false,
        showInList: true,
        optionsText: '',
      }),
      { ok: false, problem: { field: 'name', kind: 'required' } },
    )

    assert.deepEqual(
      parseDatabaseFieldDraft({
        name: 'A'.repeat(121),
        fieldType: 'text',
        description: '',
        required: false,
        showInList: true,
        optionsText: '',
      }),
      { ok: false, problem: { field: 'name', kind: 'too_long' } },
    )

    assert.deepEqual(
      parseDatabaseFieldDraft({
        name: 'Category',
        fieldType: 'select',
        description: 'Pick one',
        required: true,
        showInList: true,
        optionsText: '',
      }),
      { ok: false, problem: { field: 'options', kind: 'required' } },
    )

    const valid = parseDatabaseFieldDraft({
      name: '  Tags  ',
      fieldType: 'multiselect',
      description: '  Topics  ',
      required: false,
      showInList: true,
      optionsText: 'Go\nTypeScript\nPostgres',
    })
    assert.equal(valid.ok, true)
    if (valid.ok) {
      assert.equal(valid.value.name, 'Tags')
      assert.equal(valid.value.description, 'Topics')
      assert.deepEqual(valid.value.options, ['Go', 'TypeScript', 'Postgres'])
    }
  })
})

describe('databaseLogic — scalar, URL, date, image & entry validation', () => {
  it('enforces safe http/https URLs and rejects script/data protocols', () => {
    assert.equal(isSafeHttpUrl('https://elgo.example.org/docs?a=1'), true)
    assert.equal(isSafeHttpUrl('http://localhost:8080/test'), true)
    assert.equal(isSafeHttpUrl('javascript:alert(1)'), false)
    assert.equal(isSafeHttpUrl('data:text/html,<script>alert(1)</script>'), false)
    assert.equal(isSafeHttpUrl('/relative/path'), false)
    assert.equal(isSafeHttpUrl(''), false)
  })

  it('validates real calendar ISO dates and rejects impossible dates', () => {
    assert.equal(isValidIsoDate('2026-12-27'), true)
    assert.equal(isValidIsoDate('2024-02-29'), true)
    assert.equal(isValidIsoDate('2025-02-29'), false)
    assert.equal(isValidIsoDate('2026-13-01'), false)
    assert.equal(isValidIsoDate('27-12-2026'), false)
  })

  it('parses signed numbers with dot or comma decimal separator', () => {
    assert.equal(parseSignedNumber('42'), 42)
    assert.equal(parseSignedNumber('-12.75'), -12.75)
    assert.equal(parseSignedNumber('3,14'), 3.14)
    assert.equal(parseSignedNumber('abc'), null)
    assert.equal(parseSignedNumber(''), null)
  })

  it('accepts only PNG/JPEG/WebP raster images and rejects SVG/GIF', () => {
    assert.equal(isAllowedRasterImageFile({ name: 'photo.png', type: 'image/png' }), true)
    assert.equal(isAllowedRasterImageFile({ name: 'photo.jpg', type: 'image/jpeg' }), true)
    assert.equal(isAllowedRasterImageFile({ name: 'photo.webp', type: 'image/webp' }), true)
    assert.equal(isAllowedRasterImageFile({ name: 'vector.svg', type: 'image/svg+xml' }), false)
    assert.equal(isAllowedRasterImageFile({ name: 'sneaky.svg', type: '' }), false)
    assert.equal(isAllowedRasterImageFile({ name: 'anim.gif', type: 'image/gif' }), false)
  })

  it('validates all 10 field types and file preservation/removal on edit', () => {
    const fields: readonly DatabaseField[] = [
      makeField({ id: 'f-text', name: 'Title', field_type: 'text', required: true }),
      makeField({ id: 'f-area', name: 'Summary', field_type: 'textarea', required: true }),
      makeField({ id: 'f-num', name: 'Score', field_type: 'number', required: true }),
      makeField({ id: 'f-date', name: 'Date', field_type: 'date', required: true }),
      makeField({ id: 'f-url', name: 'Repo', field_type: 'url', required: true }),
      makeField({ id: 'f-sel', name: 'Track', field_type: 'select', required: true, options: ['Backend', 'Frontend'] }),
      makeField({ id: 'f-multi', name: 'Skills', field_type: 'multiselect', required: true, options: ['Go', 'TS', 'SQL'] }),
      makeField({ id: 'f-chk', name: 'Confirmed', field_type: 'checkbox', required: true }),
      makeField({ id: 'f-file', name: 'Report', field_type: 'file', required: true }),
      makeField({ id: 'f-img', name: 'Cover', field_type: 'image', required: false }),
    ]

    const pdfFile = new File([new Uint8Array(512)], 'report.pdf', { type: 'application/pdf' })
    const pngFile = new File([new Uint8Array(256)], 'cover.png', { type: 'image/png' })
    const svgFile = new File(['<svg></svg>'], 'bad.svg', { type: 'image/svg+xml' })
    const hugeFile = new File([new Uint8Array(2048)], 'huge.pdf', { type: 'application/pdf' })

    const baseDrafts = {
      'f-text': { ...EMPTY_ENTRY_FIELD_DRAFT, text: 'Project Alpha' },
      'f-area': { ...EMPTY_ENTRY_FIELD_DRAFT, text: '<p>Built with Go</p>' },
      'f-num': { ...EMPTY_ENTRY_FIELD_DRAFT, text: '95.5' },
      'f-date': { ...EMPTY_ENTRY_FIELD_DRAFT, text: '2026-12-27' },
      'f-url': { ...EMPTY_ENTRY_FIELD_DRAFT, text: 'https://example.org/alpha' },
      'f-sel': { ...EMPTY_ENTRY_FIELD_DRAFT, text: 'Backend' },
      'f-multi': { ...EMPTY_ENTRY_FIELD_DRAFT, options: ['Go', 'SQL'] },
      'f-chk': { ...EMPTY_ENTRY_FIELD_DRAFT, checked: true },
      'f-file': { ...EMPTY_ENTRY_FIELD_DRAFT, file: pdfFile },
      'f-img': { ...EMPTY_ENTRY_FIELD_DRAFT, file: pngFile },
    }

    const okRes = parseEntryDraftValues(fields, baseDrafts, undefined, 1024, 1024)
    assert.equal(okRes.ok, true)
    if (okRes.ok) {
      assert.equal(okRes.payload.values.length, 10)
      assert.equal(okRes.files['f-file']?.name, 'report.pdf')
      assert.equal(okRes.files['f-img']?.name, 'cover.png')
    }

    // Reject javascript: URL
    const badUrl = parseEntryDraftValues(
      fields,
      { ...baseDrafts, 'f-url': { ...EMPTY_ENTRY_FIELD_DRAFT, text: 'javascript:alert(1)' } },
      undefined,
      1024,
      1024,
    )
    assert.deepEqual(badUrl, { ok: false, problem: { fieldId: 'f-url', kind: 'invalid_url' } })

    // Reject SVG on image field
    const badSvg = parseEntryDraftValues(
      fields,
      { ...baseDrafts, 'f-img': { ...EMPTY_ENTRY_FIELD_DRAFT, file: svgFile } },
      undefined,
      1024,
      1024,
    )
    assert.deepEqual(badSvg, { ok: false, problem: { fieldId: 'f-img', kind: 'invalid_image_type' } })

    // Reject file over course limit
    const tooBig = parseEntryDraftValues(
      fields,
      { ...baseDrafts, 'f-file': { ...EMPTY_ENTRY_FIELD_DRAFT, file: hugeFile } },
      undefined,
      1024,
      1024,
    )
    assert.deepEqual(tooBig, {
      ok: false,
      problem: { fieldId: 'f-file', kind: 'file_too_large', limit: 1024 },
    })

    // Existing entry preserves required file when no replacement uploaded
    const existingEntry: DatabaseEntry = {
      id: 'entry-1',
      activity_id: 'act-1',
      author: { id: 'u1', full_name: 'Rina' },
      status: 'approved',
      created_at: NOW,
      updated_at: NOW,
      can_edit: true,
      can_delete: true,
      can_approve: false,
      values: [
        { field_id: 'f-text', field_type: 'text', value_text: 'Project Alpha' },
        { field_id: 'f-area', field_type: 'textarea', value_text: '<p>Built with Go</p>' },
        { field_id: 'f-num', field_type: 'number', value_number: 95.5 },
        { field_id: 'f-date', field_type: 'date', value_date: '2026-12-27' },
        { field_id: 'f-url', field_type: 'url', value_text: 'https://example.org/alpha' },
        { field_id: 'f-sel', field_type: 'select', value_text: 'Backend' },
        { field_id: 'f-multi', field_type: 'multiselect', value_options: ['Go', 'SQL'] },
        { field_id: 'f-chk', field_type: 'checkbox', value_bool: true },
        {
          field_id: 'f-file',
          field_type: 'file',
          file: {
            file_name: 'existing.pdf',
            file_size: 400,
            mime_type: 'application/pdf',
            download_url: '/api/v1/downloads/abc',
            download_expires_at: NOW,
          },
        },
      ],
    }

    const editDrafts = initialEntryDrafts(fields, existingEntry)
    const editOk = parseEntryDraftValues(fields, editDrafts, existingEntry, 1024, 1024)
    assert.equal(editOk.ok, true)

    // Removing a required existing file fails validation
    const editRemoveReq = parseEntryDraftValues(
      fields,
      { ...editDrafts, 'f-file': { ...EMPTY_ENTRY_FIELD_DRAFT, removeFile: true } },
      existingEntry,
      1024,
      1024,
    )
    assert.deepEqual(editRemoveReq, { ok: false, problem: { fieldId: 'f-file', kind: 'required' } })
  })

  it('strips rich HTML tags cleanly for list excerpts', () => {
    assert.equal(stripHtmlPreview('<p>Hello &amp; <strong>World</strong></p>'), 'Hello & World')
    assert.equal(stripHtmlPreview('<p>' + 'word '.repeat(40) + '</p>', 30).length <= 30, true)
  })
})

describe('databaseLogic — runtime API type guards', () => {
  it('validates DatabaseDetail, DatabaseEntryPage, and DatabaseEntryDetail payloads', () => {
    const field = makeField({ id: 'f1', name: 'Name', field_type: 'text', required: true })
    const detail = {
      activity: {
        id: 'act-1',
        course_id: 'course-1',
        section_id: 'sec-1',
        kind: 'database',
        title: 'Project Directory',
        position: 0,
        is_visible: true,
      },
      settings: {
        activity_id: 'act-1',
        require_approval: true,
        allow_student_entries: true,
        max_entries_per_user: 3,
        created_at: NOW,
        updated_at: NOW,
      },
      fields: [field],
      counts: { approved_count: 1, pending_count: 1, my_entries_count: 1 },
      can_manage: true,
      can_add_entry: true,
      window_status: 'open',
      max_upload_bytes: 10485760,
      max_image_bytes: 5242880,
    }

    assert.equal(isDatabaseDetail(detail), true)
    assert.equal(isDatabaseDetail({ ...detail, window_status: 'invalid' }), false)

    const entry = {
      id: 'entry-1',
      activity_id: 'act-1',
      author: { id: 'u1', full_name: 'Adi' },
      status: 'pending',
      created_at: NOW,
      updated_at: NOW,
      can_edit: true,
      can_delete: true,
      can_approve: true,
      values: [{ field_id: 'f1', field_type: 'text', value_text: 'Solar Car' }],
    }

    assert.equal(isDatabaseEntryPage({ items: [entry], total: 1, limit: 20, offset: 0 }), true)
    assert.equal(isDatabaseEntryPage({ items: [{ id: 'bad' }], total: 1, limit: 20, offset: 0 }), false)
    assert.equal(
      isDatabaseEntryDetail({ entry, fields: [field], previous_entry_id: 'entry-0', next_entry_id: 'entry-2' }),
      true,
    )
  })
})
