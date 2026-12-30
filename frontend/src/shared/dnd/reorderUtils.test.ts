import assert from 'node:assert/strict'
import { describe, it } from 'node:test'
import {
  changedOrder,
  changedPlacement,
  dropItemOver,
  dropZoneId,
  findPlacement,
  moveItemBetweenContainers,
  reorderList,
} from './reorderUtils.ts'
import type { ItemContainer } from './reorderUtils.ts'

type Item = { readonly id: string }
type Containers = readonly ItemContainer<Item>[]

/** `build({ one: 'abc', two: '' })`: containers of single-letter items. */
function build(spec: Readonly<Record<string, string>>): Containers {
  return Object.entries(spec).map(([id, letters]) => ({
    id,
    items: [...letters].map((letter) => ({ id: letter })),
  }))
}

function spell(containers: Containers): Record<string, string> {
  return Object.fromEntries(
    containers.map((container) => [container.id, container.items.map((item) => item.id).join('')]),
  )
}

describe('reorderList', () => {
  const list = ['a', 'b', 'c', 'd']

  it('moves an item down, up and to both ends', () => {
    assert.deepEqual(reorderList(list, 0, 2), ['b', 'c', 'a', 'd'])
    assert.deepEqual(reorderList(list, 3, 1), ['a', 'd', 'b', 'c'])
    assert.deepEqual(reorderList(list, 2, 0), ['c', 'a', 'b', 'd'])
    assert.deepEqual(reorderList(list, 0, 3), ['b', 'c', 'd', 'a'])
  })

  it('clamps positions outside the list', () => {
    assert.deepEqual(reorderList(list, 0, 99), ['b', 'c', 'd', 'a'])
    assert.deepEqual(reorderList(list, 2, -5), ['c', 'a', 'b', 'd'])
  })

  it('returns the same list when nothing moves, and never changes its input', () => {
    assert.equal(reorderList(list, 1, 1), list)
    assert.equal(reorderList(list, 3, 99), list)
    assert.equal(reorderList(list, 9, 0), list)
    assert.equal(reorderList(list, -1, 0), list)
    assert.deepEqual(list, ['a', 'b', 'c', 'd'])
  })
})

describe('moveItemBetweenContainers', () => {
  const before = build({ one: 'abc', two: 'xy', empty: '' })
  const move = (itemId: string, containerId: string, index: number) =>
    moveItemBetweenContainers(before, itemId, { containerId, index })

  it('moves within a container', () => {
    assert.deepEqual(spell(move('a', 'one', 2)), { one: 'bca', two: 'xy', empty: '' })
    assert.deepEqual(spell(move('c', 'one', 0)), { one: 'cab', two: 'xy', empty: '' })
    assert.deepEqual(spell(move('a', 'one', 99)), { one: 'bca', two: 'xy', empty: '' })
  })

  it('moves to the start, middle and end of another container', () => {
    assert.deepEqual(spell(move('b', 'two', 0)), { one: 'ac', two: 'bxy', empty: '' })
    assert.deepEqual(spell(move('b', 'two', 1)), { one: 'ac', two: 'xby', empty: '' })
    assert.deepEqual(spell(move('b', 'two', 2)), { one: 'ac', two: 'xyb', empty: '' })
    assert.deepEqual(spell(move('b', 'two', 99)), { one: 'ac', two: 'xyb', empty: '' })
  })

  it('moves into an empty container, and the last item out of one', () => {
    const filled = move('a', 'empty', 0)
    assert.deepEqual(spell(filled), { one: 'bc', two: 'xy', empty: 'a' })
    const back = moveItemBetweenContainers(filled, 'a', { containerId: 'one', index: 0 })
    assert.deepEqual(spell(back), { one: 'abc', two: 'xy', empty: '' })
  })

  it('returns the same containers when nothing moves', () => {
    assert.equal(move('b', 'one', 1), before)
    assert.equal(move('c', 'one', 99), before)
    assert.equal(move('unknown', 'two', 0), before)
    assert.equal(move('a', 'unknown', 0), before)
    assert.deepEqual(spell(before), { one: 'abc', two: 'xy', empty: '' })
  })

  it('keeps the containers it does not touch', () => {
    const after = move('a', 'two', 0)
    assert.equal(after[2], before[2])
    assert.equal(move('a', 'one', 1)[1], before[1])
  })
})

describe('dropItemOver', () => {
  const before = build({ one: 'abc', two: 'xy', empty: '' })
  const drop = (itemId: string, overId: string, after?: boolean) =>
    spell(dropItemOver(before, itemId, overId, after))

  it('takes the place of the item it is dropped on', () => {
    assert.deepEqual(drop('a', 'c'), { one: 'bca', two: 'xy', empty: '' })
    assert.deepEqual(drop('c', 'a'), { one: 'cab', two: 'xy', empty: '' })
    assert.deepEqual(drop('a', 'y'), { one: 'bc', two: 'xay', empty: '' })
    assert.deepEqual(drop('a', 'y', true), { one: 'bc', two: 'xya', empty: '' })
  })

  it('goes last in a container dropped on as a whole', () => {
    assert.deepEqual(drop('a', dropZoneId('empty')), { one: 'bc', two: 'xy', empty: 'a' })
    assert.deepEqual(drop('a', dropZoneId('two')), { one: 'bc', two: 'xya', empty: '' })
  })

  it('stays when dropped on itself or on something unknown', () => {
    assert.equal(dropItemOver(before, 'a', 'a'), before)
    assert.equal(dropItemOver(before, 'a', 'unknown'), before)
    assert.equal(dropItemOver(before, 'a', dropZoneId('unknown')), before)
  })
})

describe('what to send', () => {
  const before = build({ one: 'abc', two: '' })

  it('finds an item', () => {
    assert.deepEqual(findPlacement(before, 'c'), { containerId: 'one', index: 2 })
    assert.equal(findPlacement(before, 'z'), null)
  })

  it('names the new place of a moved item', () => {
    const after = moveItemBetweenContainers(before, 'b', { containerId: 'two', index: 7 })
    assert.deepEqual(changedPlacement(before, after, 'b'), { containerId: 'two', index: 0 })
  })

  it('has nothing to send after a move that ends where it began', () => {
    const away = moveItemBetweenContainers(before, 'b', { containerId: 'two', index: 0 })
    const back = moveItemBetweenContainers(away, 'b', { containerId: 'one', index: 1 })
    assert.notEqual(back, before)
    assert.equal(changedPlacement(before, back, 'b'), null)
    assert.equal(changedPlacement(before, before, 'unknown'), null)
  })

  it('lists the whole order only if it changed', () => {
    const items = before[0]?.items ?? []
    assert.deepEqual(changedOrder(items, reorderList(items, 0, 1)), ['b', 'a', 'c'])
    assert.equal(changedOrder(items, [...items]), null)
  })
})
