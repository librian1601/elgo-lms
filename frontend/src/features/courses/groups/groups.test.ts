import assert from 'node:assert/strict'
import { describe, it } from 'node:test'
import type { Enrollment } from '../types.ts'
import {
  isAutoAssignResult,
  isCourseGroup,
  isCourseGroupList,
  isCourseGroupMemberList,
} from './guards.ts'
import type { CourseGroup } from './types.ts'
import {
  autoGroupNames,
  buildCreateGroupRequest,
  buildUpdateGroupRequest,
  draftFromGroup,
  EMPTY_GROUP_DRAFT,
  groupCandidates,
  isGroupDraftDirty,
  pathWithGroupId,
  pathWithGroupParam,
  resolveGroupFilter,
  showsGroupsToLearners,
  takenGroupNames,
  threadGroupChoice,
  validateAutoAssign,
  validateGroupDraft,
} from './utils.ts'

const GROUP: CourseGroup = {
  id: '01900000-0000-7000-8000-0000000000a1',
  course_id: '01900000-0000-7000-8000-000000000100',
  name: 'Kelompok A',
  id_number: 'KEL-A',
  description: '<p>Tugas proyek</p>',
  member_count: 2,
  is_member: true,
  created_at: '2026-09-01T01:00:00.000Z',
  updated_at: '2026-09-01T01:00:00.000Z',
}

const OTHER: CourseGroup = {
  ...GROUP,
  id: '01900000-0000-7000-8000-0000000000b2',
  name: 'Kelompok B',
  is_member: false,
}

function enrollment(
  userId: string,
  fullName: string,
  extra: Partial<Enrollment> = {},
): Enrollment {
  return {
    id: `e-${userId}`,
    course_id: GROUP.course_id,
    user_id: userId,
    role_slug: 'student',
    status: 'active',
    enrol_method: 'manual',
    user: { id: userId, username: fullName.toLowerCase().replace(/\s+/g, '.'), full_name: fullName },
    created_at: '2026-09-01T01:00:00.000Z',
    updated_at: '2026-09-01T01:00:00.000Z',
    ...extra,
  }
}

describe('group draft', () => {
  it('validates the name and code lengths', () => {
    assert.deepEqual(validateGroupDraft(EMPTY_GROUP_DRAFT), { name: 'required' })
    assert.deepEqual(validateGroupDraft({ ...EMPTY_GROUP_DRAFT, name: '   ' }), { name: 'required' })
    assert.deepEqual(
      validateGroupDraft({ name: 'x'.repeat(101), idNumber: 'y'.repeat(101), description: '' }),
      { name: 'too_long', id_number: 'too_long' },
    )
    assert.deepEqual(validateGroupDraft({ name: 'A', idNumber: '', description: '' }), {})
  })

  it('builds a create request without empty optional fields', () => {
    assert.deepEqual(
      buildCreateGroupRequest({ name: ' Kelompok A ', idNumber: '  ', description: '<p></p>' }),
      { name: 'Kelompok A' },
    )
    assert.deepEqual(
      buildCreateGroupRequest({ name: 'A', idNumber: ' K1 ', description: '<p>Hai</p>' }),
      { name: 'A', id_number: 'K1', description: '<p>Hai</p>' },
    )
  })

  it('sends only changes, and a cleared code as null', () => {
    const initial = draftFromGroup(GROUP)
    assert.deepEqual(buildUpdateGroupRequest(initial, initial), {})
    assert.equal(isGroupDraftDirty(initial, initial), false)
    const edited = { ...initial, name: 'Kelompok Alpha', idNumber: '' }
    assert.deepEqual(buildUpdateGroupRequest(edited, initial), {
      name: 'Kelompok Alpha',
      id_number: null,
    })
    assert.equal(isGroupDraftDirty(edited, initial), true)
    // An editor emptied to a bare paragraph clears the description.
    assert.deepEqual(buildUpdateGroupRequest({ ...initial, description: '<p><br></p>' }, initial), {
      description: '',
    })
    assert.equal(isGroupDraftDirty({ ...initial, name: ' Kelompok A ' }, initial), false)
  })
})

describe('auto-assign', () => {
  it('validates the prefix and the count', () => {
    assert.deepEqual(validateAutoAssign({ namePrefix: 'Kelompok ', groupCount: '4', onlyUngrouped: true }), {})
    assert.deepEqual(validateAutoAssign({ namePrefix: '  ', groupCount: '', onlyUngrouped: true }), {
      name_prefix: 'required',
      group_count: 'required',
    })
    for (const count of ['1', '51', '2.5', 'x']) {
      assert.deepEqual(
        validateAutoAssign({ namePrefix: 'K', groupCount: count, onlyUngrouped: false }),
        { group_count: 'out_of_range' },
        count,
      )
    }
    assert.deepEqual(
      validateAutoAssign({ namePrefix: 'p'.repeat(98), groupCount: '2', onlyUngrouped: false }),
      { name_prefix: 'too_long' },
    )
  })

  it('names groups as the server does', () => {
    assert.deepEqual(autoGroupNames('Kelompok ', 3), ['Kelompok 1', 'Kelompok 2', 'Kelompok 3'])
    assert.deepEqual(autoGroupNames('  Tim   ', 2), ['Tim 1', 'Tim 2'])
    assert.deepEqual(autoGroupNames('G', 2), ['G1', 'G2'])
  })

  it('finds planned names already taken, ignoring case', () => {
    assert.deepEqual(takenGroupNames(['Kelompok A', 'Kelompok C'], [{ name: 'kelompok a' }]), [
      'Kelompok A',
    ])
  })
})

describe('group filter', () => {
  it('trusts the address until the groups are known', () => {
    assert.equal(resolveGroupFilter('', undefined), undefined)
    assert.equal(resolveGroupFilter(GROUP.id, undefined), GROUP.id)
    assert.equal(resolveGroupFilter(GROUP.id, [GROUP, OTHER]), GROUP.id)
    assert.equal(resolveGroupFilter('gone', [GROUP]), undefined)
    assert.equal(resolveGroupFilter(GROUP.id, []), undefined)
  })

  it('adds group_id only when a group is chosen', () => {
    assert.equal(pathWithGroupId('/api/v1/x', undefined), '/api/v1/x')
    assert.equal(pathWithGroupId('/api/v1/x', 'a b'), '/api/v1/x?group_id=a%20b')
    assert.equal(pathWithGroupId('/api/v1/x?limit=5', 'g'), '/api/v1/x?limit=5&group_id=g')
    assert.equal(pathWithGroupParam('/courses/c/take', 'g'), '/courses/c/take?group=g')
    assert.equal(pathWithGroupParam('/courses/c/take', ''), '/courses/c/take')
  })

  it('shows learners the groups only when a group mode is on', () => {
    assert.equal(showsGroupsToLearners('none'), false)
    assert.equal(showsGroupsToLearners(undefined), false)
    assert.equal(showsGroupsToLearners('separate'), true)
    assert.equal(showsGroupsToLearners('visible'), true)
  })
})

describe('group candidates', () => {
  const participants = [
    enrollment('u3', 'Citra Dewi', { user: { id: 'u3', username: 'citra', full_name: 'Citra Dewi', email: 'citra@sekolah.id' } }),
    enrollment('u1', 'Andi Saputra'),
    enrollment('u2', 'Budi Santoso'),
    enrollment('u4', 'Dian Lestari', { status: 'suspended' }),
  ]

  it('offers active participants outside the group, by name', () => {
    const found = groupCandidates(participants, [{ user_id: 'u2' }], '', 'id')
    assert.deepEqual(
      found.map((candidate) => candidate.userId),
      ['u1', 'u3'],
    )
  })

  it('searches name, username and email', () => {
    assert.deepEqual(
      groupCandidates(participants, [], 'SEKOLAH', 'id').map((c) => c.userId),
      ['u3'],
    )
    assert.deepEqual(
      groupCandidates(participants, [], 'budi', 'id').map((c) => c.userId),
      ['u2'],
    )
    assert.deepEqual(groupCandidates(participants, [], 'zzz', 'id'), [])
  })
})

describe('thread group choice', () => {
  it('lets forum managers choose any group or none', () => {
    const choice = threadGroupChoice([GROUP, OTHER], true, 'separate')
    assert.deepEqual(
      choice.options.map((option) => option.value),
      ['', GROUP.id, OTHER.id],
    )
    assert.equal(choice.defaultValue, '')
    assert.equal(choice.blocked, false)
  })

  it('keeps participants to their own groups when groups are on', () => {
    const choice = threadGroupChoice([GROUP, OTHER], false, 'visible')
    assert.deepEqual(
      choice.options.map((option) => option.value),
      [GROUP.id],
    )
    assert.equal(choice.defaultValue, GROUP.id)
    const groupless = threadGroupChoice([OTHER], false, 'separate')
    assert.deepEqual(groupless.options, [])
    assert.equal(groupless.blocked, true)
  })

  it('lets participants post for everyone without a group mode', () => {
    const choice = threadGroupChoice([GROUP, OTHER], false, 'none')
    assert.deepEqual(
      choice.options.map((option) => option.value),
      ['', GROUP.id],
    )
    assert.equal(choice.defaultValue, '')
  })
})

describe('guards', () => {
  it('accepts the server shapes', () => {
    assert.equal(isCourseGroup(GROUP), true)
    assert.equal(isCourseGroup({ ...GROUP, member_count: '2' }), false)
    assert.equal(
      isCourseGroupList({ items: [GROUP], group_mode: 'separate', can_manage: false }),
      true,
    )
    assert.equal(isCourseGroupList({ items: [GROUP], group_mode: 'teams', can_manage: false }), false)
    assert.equal(
      isCourseGroupMemberList({
        items: [
          {
            user_id: 'u1',
            added_at: '2026-09-01T01:00:00.000Z',
            role_slug: 'student',
            user: { id: 'u1', username: 'andi', full_name: 'Andi' },
          },
        ],
      }),
      true,
    )
    assert.equal(isCourseGroupMemberList({ items: [{ user_id: 'u1' }] }), false)
    assert.equal(
      isAutoAssignResult({
        dry_run: true,
        assigned_count: 1,
        groups: [{ name: 'G1', members: [{ id: 'u1', username: 'andi', full_name: 'Andi' }] }],
      }),
      true,
    )
    assert.equal(isAutoAssignResult({ dry_run: true, assigned_count: 1, groups: [{}] }), false)
  })
})
