import assert from 'node:assert/strict'
import { describe, it } from 'node:test'
import type { AnswerRecord } from './examDb.ts'
import { MemoryExamStore } from './memoryExamStore.ts'

function answer(attemptId: string, questionId: string): AnswerRecord {
  return {
    attemptId,
    questionId,
    seq: 1,
    answerPayload: { option_id: 'a' },
    updatedAt: 1,
    syncedSeq: 0,
    status: 'pending',
  }
}

describe('MemoryExamStore flags', () => {
  it('keeps the ragu-ragu marks of an attempt with its answers', async () => {
    const store = new MemoryExamStore()
    await store.saveAnswers([answer('att-1', 'q-a')])
    await store.saveFlags('att-1', ['q-b', 'q-a'])

    const loaded = await store.load('att-1')
    assert.deepEqual(loaded.flags, ['q-b', 'q-a'])
    assert.equal(loaded.answers.length, 1)
  })

  it('replaces the marks on every save, and forgets them when none are left', async () => {
    const store = new MemoryExamStore()
    await store.saveFlags('att-1', ['q-a', 'q-b'])
    await store.saveFlags('att-1', ['q-b'])
    assert.deepEqual((await store.load('att-1')).flags, ['q-b'])

    await store.saveFlags('att-1', [])
    assert.deepEqual((await store.load('att-1')).flags, [])
  })

  it('does not share the caller array', async () => {
    const store = new MemoryExamStore()
    const ids = ['q-a']
    await store.saveFlags('att-1', ids)
    ids.push('q-b')
    assert.deepEqual((await store.load('att-1')).flags, ['q-a'])
  })

  it('clears the marks together with the answers when the attempt is over', async () => {
    const store = new MemoryExamStore()
    await store.saveAnswers([answer('att-1', 'q-a'), answer('att-2', 'q-a')])
    await store.saveFlags('att-1', ['q-a'])
    await store.saveFlags('att-2', ['q-a'])

    await store.clear('att-1')

    const cleared = await store.load('att-1')
    assert.deepEqual(cleared.flags, [])
    assert.deepEqual(cleared.answers, [])
    assert.equal(cleared.snapshot, null)
    // Another attempt on the same device keeps its marks.
    assert.deepEqual((await store.load('att-2')).flags, ['q-a'])
  })
})
