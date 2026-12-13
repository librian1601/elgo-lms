import assert from 'node:assert/strict'
import { describe, it } from 'node:test'
import { isCourse, isCourseImageUploadResponse, isCourseTagList } from '../guards.ts'
import type { Category, Course } from '../types.ts'
import type { CategoryNode } from './categoryTree.ts'
import {
  buildCreateCourseRequest,
  buildUpdateCourseRequest,
  createInitialCourseDraft,
  dateTimePartsFromIso,
  draftFromCourse,
  EMPTY_DATE_TIME,
  formatUploadLimit,
  isCourseDraftDirty,
  isoFromDateTimeParts,
  looksLikeHtml,
  MAX_COURSE_IMAGE_BYTES,
  pickDefaultCategoryId,
  plainTextSummary,
  SITE_MAX_UPLOAD_BYTES,
  validateCourseDraft,
  validateCourseImageFile,
} from './courseDraft.ts'

const SAMPLE_COURSE: Course = {
  id: '01900000-0000-7000-8000-000000000100',
  category_id: '01900000-0000-7000-8000-000000000010',
  code: 'IF-101',
  id_number: 'SIS-IF101',
  title: 'Algoritma dan Struktur Data',
  short_name: 'ASD',
  summary: '<p>Dasar <strong>algoritma</strong> &amp; struktur data.</p>',
  status: 'draft',
  visibility: 'public',
  visible: true,
  start_date: '2026-09-01T01:00:00.000Z',
  end_date: '2026-12-20T16:30:00.000Z',
  image_url: '/api/v1/course-images/abc.webp',
  course_format: 'topics',
  hidden_sections: 'collapsed',
  course_layout: 'all_sections',
  force_language: '',
  announcements_count: 5,
  show_grades: true,
  show_activity_dates: true,
  max_upload_bytes: SITE_MAX_UPLOAD_BYTES,
  completion_enabled: false,
  show_completion_conditions: true,
  group_mode: 'none',
  force_group_mode: false,
  tags: ['algoritma', 'semester-1'],
  self_enrol_enabled: false,
  has_enrollment_key: true,
  max_students: 40,
  created_by: '01900000-0000-7000-8000-000000000001',
  created_at: '2026-08-01T00:00:00Z',
  updated_at: '2026-08-02T00:00:00Z',
}

function makeNode(id: string, name: string, parentId?: string): CategoryNode {
  const category: Category = {
    id,
    name,
    slug: name.toLowerCase().replace(/\s+/g, '-'),
    description: '',
    ...(parentId !== undefined ? { parent_id: parentId } : {}),
    sort_order: 0,
    is_visible: true,
    created_at: '2026-01-01T00:00:00Z',
    updated_at: '2026-01-01T00:00:00Z',
  }
  return {
    category,
    depth: parentId === undefined ? 0 : 1,
    path: name,
    lineage: parentId === undefined ? [id] : [id, parentId],
    hidden: false,
  }
}

describe('validateCourseImageFile', () => {
  it('accepts safe raster PNG, JPEG, and WebP files within 2 MiB', () => {
    assert.equal(validateCourseImageFile({ name: 'cover.png', type: 'image/png', size: 1024 }), null)
    assert.equal(validateCourseImageFile({ name: 'photo.JPG', type: 'image/jpeg', size: 1024 }), null)
    assert.equal(
      validateCourseImageFile({ name: 'banner.webp', type: 'image/webp', size: MAX_COURSE_IMAGE_BYTES }),
      null,
    )
  })

  it('rejects SVG, unsupported formats, and oversized files', () => {
    assert.equal(
      validateCourseImageFile({ name: 'vector.svg', type: 'image/svg+xml', size: 256 }),
      'svg_rejected',
    )
    assert.equal(
      validateCourseImageFile({ name: 'compressed.svgz', type: '', size: 256 }),
      'svg_rejected',
    )
    assert.equal(
      validateCourseImageFile({ name: 'fake.png', type: 'image/svg+xml', size: 256 }),
      'svg_rejected',
    )
    assert.equal(
      validateCourseImageFile({ name: 'anim.gif', type: 'image/gif', size: 1024 }),
      'type_rejected',
    )
    assert.equal(
      validateCourseImageFile({ name: 'doc.pdf', type: 'application/pdf', size: 1024 }),
      'type_rejected',
    )
    assert.equal(
      validateCourseImageFile({ name: 'huge.png', type: 'image/png', size: MAX_COURSE_IMAGE_BYTES + 1 }),
      'too_large',
    )
  })
})

describe('date/time part helpers', () => {
  it('round-trips valid ISO timestamps and rejects invalid calendar dates', () => {
    const iso = '2026-09-15T08:45:00.000Z'
    const parts = dateTimePartsFromIso(iso)
    const back = isoFromDateTimeParts(parts)
    assert.equal(back, iso)

    assert.equal(isoFromDateTimeParts(EMPTY_DATE_TIME), null)
    assert.equal(isoFromDateTimeParts({ date: '2026-02-31', hour: '10', minute: '00' }), null)
    assert.equal(isoFromDateTimeParts({ date: '2026-04-31', hour: '10', minute: '00' }), null)
    assert.equal(isoFromDateTimeParts({ date: '2026-05-10', hour: '25', minute: '00' }), null)
  })
})

describe('pickDefaultCategoryId', () => {
  it('prefers Pembelajaran case-insensitively, then first top-level category', () => {
    const sub = makeNode('sub-1', 'Subkategori', 'root-1')
    const root = makeNode('root-1', 'Fakultas Teknik')
    const pembelajaran = makeNode('cat-pemb', 'Pembelajaran')

    assert.equal(pickDefaultCategoryId([sub, root, pembelajaran]), 'cat-pemb')
    assert.equal(pickDefaultCategoryId([sub, root]), 'root-1')
    assert.equal(pickDefaultCategoryId([sub]), 'sub-1')
    assert.equal(pickDefaultCategoryId([]), '')
  })
})

describe('courseDraft validation and builders', () => {
  it('validates required fields, end_date > start_date, and max_students', () => {
    const blank = createInitialCourseDraft('')
    assert.deepEqual(validateCourseDraft(blank), {
      title: 'title_required',
      short_name: 'short_name_required',
      code: 'code_required',
      category_id: 'category_required',
    })

    const base = {
      ...blank,
      title: 'Kalkulus I',
      shortName: 'KAL-1',
      code: 'MA-101',
      categoryId: 'cat-1',
      startDate: { date: '2026-09-01', hour: '08', minute: '00' },
    }

    assert.deepEqual(
      validateCourseDraft({
        ...base,
        endDateEnabled: true,
        endDate: EMPTY_DATE_TIME,
      }),
      { end_date: 'end_date_required' },
    )

    assert.deepEqual(
      validateCourseDraft({
        ...base,
        endDateEnabled: true,
        endDate: { date: '2026-09-01', hour: '08', minute: '00' },
      }),
      { end_date: 'end_date_before_start' },
    )

    assert.deepEqual(
      validateCourseDraft({
        ...base,
        endDateEnabled: true,
        endDate: { date: '2026-09-01', hour: '08', minute: '01' },
        maxStudents: '0',
      }),
      { max_students: 'max_students_invalid' },
    )

    assert.deepEqual(
      validateCourseDraft({
        ...base,
        endDateEnabled: true,
        endDate: { date: '2026-12-01', hour: '17', minute: '00' },
        maxStudents: '35',
      }),
      {},
    )
  })

  it('builds CreateCourseRequest with expanded authoring settings', () => {
    const draft = {
      ...createInitialCourseDraft('cat-1', new Date(2026, 8, 1, 0, 0, 0)),
      title: '  Basis Data  ',
      shortName: ' BD ',
      code: ' IF-202 ',
      idNumber: ' SIS-202 ',
      visible: false,
      endDateEnabled: true,
      endDate: { date: '2026-12-15', hour: '17', minute: '30' },
      summary: '<p>Pengantar SQL</p>',
      courseFormat: 'weekly' as const,
      hiddenSections: 'invisible' as const,
      courseLayout: 'one_section_per_page' as const,
      forceLanguage: 'id' as const,
      announcementsCount: 3,
      showGrades: false,
      showActivityDates: false,
      maxUploadBytes: 5 * 1024 * 1024,
      completionEnabled: true,
      showCompletionConditions: false,
      groupMode: 'separate' as const,
      forceGroupMode: true,
      tags: ['sql', 'database'],
      selfEnrolEnabled: true,
      enrollmentKey: 'rahasia',
      maxStudents: '60',
    }

    const req = buildCreateCourseRequest(draft)
    assert.equal(req.category_id, 'cat-1')
    assert.equal(req.code, 'IF-202')
    assert.equal(req.id_number, 'SIS-202')
    assert.equal(req.title, 'Basis Data')
    assert.equal(req.short_name, 'BD')
    assert.equal(req.visible, false)
    assert.equal(req.course_format, 'weekly')
    assert.equal(req.hidden_sections, 'invisible')
    assert.equal(req.course_layout, 'one_section_per_page')
    assert.equal(req.force_language, 'id')
    assert.equal(req.announcements_count, 3)
    assert.equal(req.show_grades, false)
    assert.equal(req.show_activity_dates, false)
    assert.equal(req.max_upload_bytes, 5 * 1024 * 1024)
    assert.equal(req.completion_enabled, true)
    assert.equal(req.show_completion_conditions, false)
    assert.equal(req.group_mode, 'separate')
    assert.equal(req.force_group_mode, true)
    assert.deepEqual(req.tags, ['sql', 'database'])
    assert.equal(req.enrollment_key, 'rahasia')
    assert.equal(req.max_students, 60)
    assert.ok(typeof req.start_date === 'string' && req.start_date.endsWith('Z'))
    assert.ok(typeof req.end_date === 'string' && req.end_date.endsWith('Z'))
  })

  it('builds minimal UpdateCourseRequest and supports nullable clears', () => {
    const initial = draftFromCourse(SAMPLE_COURSE)
    assert.equal(isCourseDraftDirty(initial, initial), false)
    assert.deepEqual(buildUpdateCourseRequest(initial, SAMPLE_COURSE), {})

    const edited = {
      ...initial,
      idNumber: '   ',
      visible: false,
      startDate: EMPTY_DATE_TIME,
      endDateEnabled: false,
      showGrades: false,
      tags: ['algoritma'],
      maxStudents: '',
      removeEnrollmentKey: true,
    }
    assert.equal(isCourseDraftDirty(edited, initial), true)
    assert.deepEqual(buildUpdateCourseRequest(edited, SAMPLE_COURSE), {
      id_number: null,
      visible: false,
      start_date: null,
      end_date: null,
      show_grades: false,
      tags: ['algoritma'],
      max_students: null,
      enrollment_key: null,
    })
  })
})

describe('summary and formatting helpers', () => {
  it('formats byte presets and extracts plain text from HTML summaries', () => {
    assert.equal(formatUploadLimit(25 * 1024 * 1024), '25 MiB')
    assert.equal(formatUploadLimit(512 * 1024), '512 KiB')
    assert.equal(formatUploadLimit(100), '100 B')

    assert.equal(looksLikeHtml('<p>Halo dunia</p>'), true)
    assert.equal(looksLikeHtml('Halo **markdown** biasa'), false)
    assert.equal(
      plainTextSummary('<p>Dasar <strong>algoritma</strong> &amp; struktur&nbsp;data.</p><p>Lanjutan</p>'),
      'Dasar algoritma & struktur data. Lanjutan',
    )
    assert.equal(plainTextSummary('   '), '')
  })
})

describe('course runtime type guards', () => {
  it('validates Course, CourseImageUploadResponse, and CourseTagList payloads', () => {
    assert.equal(isCourse(SAMPLE_COURSE), true)
    assert.equal(isCourse({ ...SAMPLE_COURSE, tags: 'not-an-array' }), false)
    assert.equal(
      isCourseImageUploadResponse({
        image_url: '/api/v1/course-images/abc.png',
        content_type: 'image/png',
        file_size: 4096,
      }),
      true,
    )
    assert.equal(isCourseImageUploadResponse({ image_url: '/x' }), false)
    assert.equal(isCourseTagList({ items: ['algoritma', 'data'] }), true)
    assert.equal(isCourseTagList({ items: [123] }), false)
  })
})
