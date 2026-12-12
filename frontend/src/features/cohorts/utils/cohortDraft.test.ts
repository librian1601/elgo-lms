import assert from 'node:assert/strict'
import { describe, it } from 'node:test'
import {
  isAddCohortMembersResponse,
  isCohort,
  isCohortList,
  isCohortMemberList,
  isCourseCohortSyncList,
  isRemoveCohortMembersResponse,
  isUserCandidateList,
} from '../guards.ts'
import type { Cohort } from '../types.ts'
import {
  buildCreateCohortRequest,
  buildUpdateCohortRequest,
  draftFromCohort,
  EMPTY_COHORT_DRAFT,
  isCohortDraftDirty,
  userInitials,
  validateCohortDraft,
} from './cohortDraft.ts'

const SAMPLE_SYSTEM_COHORT: Cohort = {
  id: '01900000-0000-7000-8000-000000000010',
  name: 'Angkatan 2026',
  id_number: 'ANGKATAN-2026',
  description: '<p>Mahasiswa baru 2026</p>',
  scope: 'system',
  visible: true,
  member_count: 12,
  created_by: '01900000-0000-7000-8000-000000000001',
  created_at: '2026-01-01T00:00:00Z',
  updated_at: '2026-01-02T00:00:00Z',
}

const SAMPLE_CATEGORY_COHORT: Cohort = {
  ...SAMPLE_SYSTEM_COHORT,
  id: '01900000-0000-7000-8000-000000000011',
  name: 'Kelas X IPA',
  scope: 'category',
  category_id: '01900000-0000-7000-8000-000000000099',
}

describe('cohortDraft helpers', () => {
  it('converts cohort to draft and detects dirty fields', () => {
    const initial = draftFromCohort(SAMPLE_SYSTEM_COHORT)
    assert.deepEqual(initial, {
      name: 'Angkatan 2026',
      idNumber: 'ANGKATAN-2026',
      description: '<p>Mahasiswa baru 2026</p>',
      scope: 'system',
      categoryId: '',
      visible: true,
    })
    assert.equal(isCohortDraftDirty(initial, initial), false)
    assert.equal(isCohortDraftDirty({ ...initial, visible: false }, initial), true)
    assert.equal(isCohortDraftDirty({ ...initial, idNumber: '' }, initial), true)
  })

  it('validates required name and category_id for category scope', () => {
    assert.deepEqual(validateCohortDraft(EMPTY_COHORT_DRAFT), { name: 'name_required' })
    assert.deepEqual(
      validateCohortDraft({
        ...EMPTY_COHORT_DRAFT,
        name: '  ',
        scope: 'category',
        categoryId: '',
      }),
      { name: 'name_required', category_id: 'category_required' },
    )
    assert.deepEqual(
      validateCohortDraft({
        ...EMPTY_COHORT_DRAFT,
        name: 'Valid System',
        scope: 'system',
      }),
      {},
    )
    assert.deepEqual(
      validateCohortDraft({
        ...EMPTY_COHORT_DRAFT,
        name: 'Valid Category',
        scope: 'category',
        categoryId: '01900000-0000-7000-8000-000000000099',
      }),
      {},
    )
  })

  it('builds CreateCohortRequest trimming text and omitting blank optional fields', () => {
    assert.deepEqual(
      buildCreateCohortRequest({
        name: '  Angkatan 2026  ',
        idNumber: '   ',
        description: '<p>Halo</p>',
        scope: 'system',
        categoryId: 'should-be-omitted',
        visible: true,
      }),
      {
        name: 'Angkatan 2026',
        description: '<p>Halo</p>',
        scope: 'system',
        visible: true,
      },
    )

    assert.deepEqual(
      buildCreateCohortRequest({
        name: 'Kelas X',
        idNumber: ' X-2026 ',
        description: '',
        scope: 'category',
        categoryId: '01900000-0000-7000-8000-000000000099',
        visible: false,
      }),
      {
        name: 'Kelas X',
        id_number: 'X-2026',
        description: '',
        scope: 'category',
        category_id: '01900000-0000-7000-8000-000000000099',
        visible: false,
      },
    )
  })

  it('builds minimal UpdateCohortRequest including nullable resets', () => {
    const unchanged = draftFromCohort(SAMPLE_SYSTEM_COHORT)
    assert.deepEqual(buildUpdateCohortRequest(unchanged, SAMPLE_SYSTEM_COHORT), {})

    assert.deepEqual(
      buildUpdateCohortRequest({ ...unchanged, idNumber: '   ' }, SAMPLE_SYSTEM_COHORT),
      { id_number: null },
    )

    assert.deepEqual(
      buildUpdateCohortRequest(
        {
          ...unchanged,
          scope: 'category',
          categoryId: '01900000-0000-7000-8000-000000000099',
        },
        SAMPLE_SYSTEM_COHORT,
      ),
      {
        scope: 'category',
        category_id: '01900000-0000-7000-8000-000000000099',
      },
    )

    const catDraft = draftFromCohort(SAMPLE_CATEGORY_COHORT)
    assert.deepEqual(
      buildUpdateCohortRequest(
        { ...catDraft, scope: 'system', categoryId: '' },
        SAMPLE_CATEGORY_COHORT,
      ),
      {
        scope: 'system',
        category_id: null,
      },
    )
  })

  it('extracts deterministic avatar initials', () => {
    assert.equal(userInitials('Budi Santoso', 'budi'), 'BS')
    assert.equal(userInitials('Siti Nur Haliza', 'siti'), 'SH')
    assert.equal(userInitials('Budi', 'budi'), 'BU')
    assert.equal(userInitials('   ', 'ahmad'), 'AH')
    assert.equal(userInitials('', ''), '?')
  })
})

describe('cohorts runtime type guards', () => {
  it('validates Cohort and CohortList payloads', () => {
    assert.equal(isCohort(SAMPLE_SYSTEM_COHORT), true)
    assert.equal(isCohort({ ...SAMPLE_SYSTEM_COHORT, scope: 'invalid' }), false)
    assert.equal(
      isCohortList({ items: [SAMPLE_SYSTEM_COHORT, SAMPLE_CATEGORY_COHORT], total: 2, limit: 20, offset: 0 }),
      true,
    )
    assert.equal(isCohortList({ items: [], total: '0', limit: 20, offset: 0 }), false)
  })

  it('validates cohort member, mutation, sync, and candidate payloads', () => {
    assert.equal(
      isCohortMemberList({
        items: [
          {
            user_id: '01900000-0000-7000-8000-000000000002',
            username: 'budi',
            full_name: 'Budi Santoso',
            email: 'budi@example.edu',
            is_active: true,
            added_at: '2026-01-01T00:00:00Z',
          },
        ],
        total: 1,
        limit: 20,
        offset: 0,
      }),
      true,
    )
    assert.equal(
      isAddCohortMembersResponse({
        added_count: 1,
        already_member_count: 0,
        added_user_ids: ['01900000-0000-7000-8000-000000000002'],
      }),
      true,
    )
    assert.equal(
      isRemoveCohortMembersResponse({
        removed_count: 1,
        removed_user_ids: ['01900000-0000-7000-8000-000000000002'],
      }),
      true,
    )
    assert.equal(
      isCourseCohortSyncList({
        items: [
          {
            id: '01900000-0000-7000-8000-000000000050',
            course_id: '01900000-0000-7000-8000-000000000060',
            cohort_id: SAMPLE_SYSTEM_COHORT.id,
            cohort_name: SAMPLE_SYSTEM_COHORT.name,
            cohort_id_number: SAMPLE_SYSTEM_COHORT.id_number,
            cohort_scope: 'system',
            member_count: 12,
            role_slug: 'student',
            created_at: '2026-01-01T00:00:00Z',
          },
        ],
      }),
      true,
    )
    assert.equal(
      isCourseCohortSyncList({
        items: [
          {
            id: '1',
            course_id: '2',
            cohort_id: '3',
            cohort_name: 'X',
            cohort_scope: 'system',
            member_count: 0,
            role_slug: 'system_admin',
            created_at: '2026-01-01T00:00:00Z',
          },
        ],
      }),
      false,
    )
    assert.equal(
      isUserCandidateList({
        items: [
          {
            id: '01900000-0000-7000-8000-000000000002',
            username: 'budi',
            full_name: 'Budi Santoso',
          },
        ],
        total: 1,
        limit: 20,
        offset: 0,
      }),
      true,
    )
    assert.equal(isUserCandidateList({ items: [{ id: 123 }], total: 1, limit: 20, offset: 0 }), false)
  })
})
