import assert from 'node:assert/strict'
import { describe, it } from 'node:test'
import {
  firstFlaggedIndex,
  flaggedNumbers,
  parseFlagRecord,
  pruneFlags,
  sameFlags,
  toggleFlag,
} from './examFlags.ts'

const questions = ['q-a', 'q-b', 'q-c', 'q-d', 'q-e'].map((id) => ({ question_id: id }))

describe('toggleFlag', () => {
  it('adds a mark, then takes it away again', () => {
    const empty: ReadonlySet<string> = new Set()
    const marked = toggleFlag(empty, 'q-b')
    assert.deepEqual([...marked], ['q-b'])
    assert.deepEqual([...toggleFlag(marked, 'q-b')], [])
  })

  it('never changes the set it is given', () => {
    const marks: ReadonlySet<string> = new Set(['q-a'])
    toggleFlag(marks, 'q-c')
    toggleFlag(marks, 'q-a')
    assert.deepEqual([...marks], ['q-a'])
  })

  it('keeps the other marks', () => {
    const marks = toggleFlag(toggleFlag(new Set(['q-a']), 'q-d'), 'q-a')
    assert.deepEqual([...marks], ['q-d'])
  })
})

describe('flaggedNumbers', () => {
  it('lists one-based numbers in exam order, whatever order they were marked in', () => {
    let marks: ReadonlySet<string> = new Set()
    for (const id of ['q-e', 'q-b', 'q-d']) {
      marks = toggleFlag(marks, id)
    }
    assert.deepEqual(flaggedNumbers(questions, marks), [2, 4, 5])
  })

  it('is empty without marks', () => {
    assert.deepEqual(flaggedNumbers(questions, new Set()), [])
  })

  it('leaves out marks of questions the attempt does not have', () => {
    assert.deepEqual(flaggedNumbers(questions, new Set(['q-gone', 'q-c'])), [3])
  })
})

describe('firstFlaggedIndex', () => {
  it('finds the first marked question in exam order', () => {
    assert.equal(firstFlaggedIndex(questions, new Set(['q-d', 'q-b'])), 1)
  })

  it('is -1 without marks', () => {
    assert.equal(firstFlaggedIndex(questions, new Set()), -1)
  })
})

describe('pruneFlags', () => {
  it('drops marks of questions no longer in the attempt', () => {
    const kept = pruneFlags(new Set(['q-a', 'q-gone', 'q-e']), questions)
    assert.deepEqual([...kept].sort(), ['q-a', 'q-e'])
  })

  it('keeps the same marks when all questions are there', () => {
    const marks = new Set(['q-a', 'q-c'])
    assert.equal(sameFlags(pruneFlags(marks, questions), marks), true)
  })
})

describe('sameFlags', () => {
  it('compares contents, not order', () => {
    assert.equal(sameFlags(new Set(['a', 'b']), new Set(['b', 'a'])), true)
    assert.equal(sameFlags(new Set(['a']), new Set(['a', 'b'])), false)
    assert.equal(sameFlags(new Set(['a', 'c']), new Set(['a', 'b'])), false)
  })
})

describe('parseFlagRecord', () => {
  it('reads the marks of the attempt asked for', () => {
    const marks = parseFlagRecord(
      { attemptId: 'att-1', questionIds: ['q-a', 'q-c'], updatedAt: 1 },
      'att-1',
    )
    assert.deepEqual([...marks], ['q-a', 'q-c'])
  })

  it('reads a missing record, or one of another attempt, as no marks', () => {
    assert.equal(parseFlagRecord(undefined, 'att-1').size, 0)
    assert.equal(parseFlagRecord(null, 'att-1').size, 0)
    assert.equal(parseFlagRecord({ attemptId: 'att-2', questionIds: ['q-a'] }, 'att-1').size, 0)
  })

  it('drops entries another version of the app may have written', () => {
    const marks = parseFlagRecord(
      { attemptId: 'att-1', questionIds: ['q-a', 7, '', null, 'q-b'] },
      'att-1',
    )
    assert.deepEqual([...marks], ['q-a', 'q-b'])
    assert.equal(parseFlagRecord({ attemptId: 'att-1', questionIds: 'q-a' }, 'att-1').size, 0)
    assert.equal(parseFlagRecord(['att-1'], 'att-1').size, 0)
  })
})
