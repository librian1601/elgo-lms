import assert from 'node:assert/strict'
import { describe, it } from 'node:test'
import { buildIssueCandidates, completedUserIds, filterCandidates } from './issueCandidates.ts'

const participant = (id: string, full_name: string) => ({
  user_id: id,
  user: { id, username: `user.${id}`, full_name },
})

const STUDENTS = [participant('c', 'Citra'), participant('a', 'Adi'), participant('b', 'Budi')]

describe('issue candidates', () => {
  it('sorts by name and marks certificates and completion', () => {
    const candidates = buildIssueCandidates(
      STUDENTS,
      [
        { user_id: 'b', status: 'valid' },
        { user_id: 'c', status: 'revoked' },
      ],
      new Set(['a', 'c']),
    )
    assert.deepEqual(
      candidates.map((item) => [item.name, item.certificate, item.completed]),
      [
        ['Adi', 'none', true],
        ['Budi', 'valid', false],
        ['Citra', 'revoked', true],
      ],
    )
  })

  it('does not claim that somebody is unfinished when completion is unknown', () => {
    const [first] = buildIssueCandidates([{ user_id: 'x' }], [], null)
    assert.deepEqual(first, {
      userId: 'x',
      name: '',
      username: '',
      certificate: 'none',
      completed: null,
    })
  })

  it('counts a course without tracked activities as not completed', () => {
    const row = (id: string, tracked_count: number, completed_count: number) => ({
      user: { id, username: id, full_name: id },
      tracked_count,
      completed_count,
    })
    assert.deepEqual(
      [...completedUserIds([row('done', 3, 3), row('part', 3, 2), row('none', 0, 0)])],
      ['done'],
    )
  })

  it('searches names and usernames without regard to case', () => {
    const candidates = buildIssueCandidates(STUDENTS, [], null)
    assert.deepEqual(filterCandidates(candidates, ' ADI ').map((item) => item.userId), ['a'])
    assert.deepEqual(filterCandidates(candidates, 'user.b').map((item) => item.userId), ['b'])
    assert.equal(filterCandidates(candidates, '').length, 3)
    assert.equal(filterCandidates(candidates, 'zzz').length, 0)
  })
})
