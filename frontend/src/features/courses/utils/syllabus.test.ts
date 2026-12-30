import assert from 'node:assert/strict'
import { describe, it } from 'node:test'
import type { Activity, ActivityList } from '../../activities/types.ts'
import type { CourseDetail, Section } from '../types.ts'
import {
  applyActivityMove,
  applySectionOrder,
  syllabusSections,
  toMoveRequest,
} from './syllabus.ts'

const activity = (id: string, section_id: string, position: number): Activity => ({
  id,
  course_id: 'course',
  section_id,
  kind: 'page',
  title: id.toUpperCase(),
  summary: '',
  position,
  is_visible: true,
  created_at: '2026-12-30T00:00:00Z',
  updated_at: '2026-12-30T00:00:00Z',
})

const section = (id: string, position: number): Section => ({
  id,
  course_id: 'course',
  title: id,
  summary: '',
  position,
  is_visible: true,
  created_at: '2026-12-30T00:00:00Z',
  updated_at: '2026-12-30T00:00:00Z',
})

const sections = [section('one', 0), section('two', 1), section('three', 2)]
// Not in order, as a cache may hold them.
const list: ActivityList = {
  items: [activity('x', 'two', 0), activity('b', 'one', 1), activity('a', 'one', 0)],
}

/** { one: 'a0 b1' }: ids and positions, by section. */
function spell({ items }: ActivityList): Record<string, string> {
  return Object.fromEntries(
    syllabusSections(sections, items).map(({ id, items: inside }) => [
      id,
      inside.map((item) => `${item.id}${item.position}`).join(' '),
    ]),
  )
}

describe('syllabusSections', () => {
  it('puts activities into their section in order and keeps empty sections', () => {
    assert.deepEqual(spell(list), { one: 'a0 b1', two: 'x0', three: '' })
  })
})

describe('applyActivityMove', () => {
  const move = (activityId: string, sectionId: string, position: number) =>
    applyActivityMove(list, { activityId, sectionId, position })

  it('renumbers the section when moving inside it', () => {
    assert.deepEqual(spell(move('b', 'one', 0)), { one: 'b0 a1', two: 'x0', three: '' })
  })

  it('renumbers both sections when moving across', () => {
    assert.deepEqual(spell(move('a', 'two', 0)), { one: 'b0', two: 'a0 x1', three: '' })
    assert.deepEqual(spell(move('a', 'two', 9)), { one: 'b0', two: 'x0 a1', three: '' })
  })

  it('moves into a section without activities', () => {
    assert.deepEqual(spell(move('x', 'three', 0)), { one: 'a0 b1', two: '', three: 'x0' })
  })

  it('returns the same list when nothing moves', () => {
    assert.equal(move('a', 'one', 0), list)
    assert.equal(move('unknown', 'two', 0), list)
  })
})

describe('applySectionOrder', () => {
  const course = { id: 'course', sections } as unknown as CourseDetail
  const order = (ids: readonly string[]) =>
    applySectionOrder(course, ids).sections.map(({ id, position }) => `${id}${position}`)

  it('orders and renumbers the sections', () => {
    assert.deepEqual(order(['three', 'one', 'two']), ['three0', 'one1', 'two2'])
  })

  it('keeps a section the order does not know, at the end', () => {
    assert.deepEqual(order(['two', 'one']), ['two0', 'one1', 'three2'])
  })
})

describe('toMoveRequest', () => {
  it('names the target as the API does', () => {
    assert.deepEqual(toMoveRequest({ activityId: 'a', sectionId: 'two', position: 3 }), {
      target_section_id: 'two',
      target_position: 3,
    })
  })
})
