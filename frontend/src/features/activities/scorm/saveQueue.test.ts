import assert from 'node:assert/strict'
import { describe, it } from 'node:test'
import type { TestContext } from 'node:test'
import { ApiError } from '../../../api/types.ts'
import { createSaveQueue } from './saveQueue.ts'
import type { SaveOperation, SaveState } from './saveQueue.ts'
import type { ScormValues } from './types.ts'

/** Lets promises settle between two steps of the mocked clock. */
async function settle(): Promise<void> {
  for (let i = 0; i < 20; i++) {
    await Promise.resolve()
  }
}

/** A queue whose server answers with the errors given, then with success. */
function setup(t: TestContext, answers: readonly (unknown | null)[] = []) {
  t.mock.timers.enable({ apis: ['setTimeout', 'Date'] })
  const sent: SaveOperation[] = []
  const states: SaveState[] = []
  const left = [...answers]
  const queue = createSaveQueue({
    send: async (operation) => {
      sent.push(operation)
      const answer = left.shift() ?? null
      if (answer !== null) {
        throw answer
      }
    },
    onChange: (state) => states.push(state),
  })
  const pass = async (ms: number) => {
    t.mock.timers.tick(ms)
    await settle()
  }
  const last = () => states.at(-1)
  return { queue, sent, states, pass, last }
}

const problem = (status: number, code = 'error') => new ApiError(status, code, 'failed')

describe('save queue', () => {
  it('saves the first change at once and gathers those that follow', async (t) => {
    const { queue, sent, states, pass, last } = setup(t)
    queue.add('a', { x: '1' })
    await settle()
    queue.add('a', { x: '2' })
    queue.add('a', { x: '3', y: '1' })
    await settle()
    assert.equal(sent.length, 1)
    assert.equal(last()?.status, 'saving')
    await pass(1000)
    assert.deepEqual(sent, [
      { kind: 'commit', scoId: 'a', values: { x: '1' } },
      { kind: 'commit', scoId: 'a', values: { x: '3', y: '1' } },
    ])
    assert.equal(last()?.status, 'saved')
    assert.equal(queue.isPending(), false)
    assert.ok(states.every((state) => state.stop === null && !state.rejected))
  })

  it('sends the values before the end of the SCO, without waiting', async (t) => {
    const { queue, sent } = setup(t)
    queue.add('a', { x: '1' })
    await settle()
    queue.add('a', { x: '2' }, { bySco: true })
    await settle()
    assert.deepEqual(sent.slice(1), [
      { kind: 'commit', scoId: 'a', values: { x: '2' } },
      { kind: 'terminate', scoId: 'a', bySco: true },
    ])
    queue.add('a', {}, { bySco: false })
    await settle()
    assert.deepEqual(sent.at(-1), { kind: 'terminate', scoId: 'a', bySco: false })
  })

  it('tries again after network and server errors, with the newest values', async (t) => {
    const { queue, sent, pass, last } = setup(t, [new TypeError('offline'), problem(503), problem(429)])
    queue.add('a', { x: '1', y: '1' })
    await settle()
    assert.equal(last()?.status, 'retrying')
    assert.equal(queue.isPending(), true)
    queue.add('a', { x: '2' })
    await pass(1000)
    await pass(3000)
    await pass(8000)
    assert.equal(sent.length, 4)
    // Values that changed while waiting go in the same request, or the next.
    await pass(1000)
    const seen = Object.assign({}, ...sent.map((item) => (item.kind === 'commit' ? item.values : {})))
    assert.deepEqual(seen, { x: '2', y: '1' })
    assert.equal(last()?.status, 'saved')
  })

  it('never repeats values with the end of a SCO', async (t) => {
    const { queue, sent, pass } = setup(t, [null, new TypeError('offline')])
    queue.add('a', { 'cmi.core.session_time': '00:05:00' }, { bySco: true })
    await settle()
    await pass(1000)
    assert.deepEqual(
      sent.map((item) => item.kind),
      ['commit', 'terminate', 'terminate'],
    )
  })

  it('stops when the attempt is over, closed or refused', async (t) => {
    const cases = [
      [problem(409, 'scorm_attempt_completed'), 'completed', true],
      [problem(409, 'scorm_closed'), 'closed', false],
      [problem(403), 'refused', false],
      [problem(404), 'refused', false],
    ] as const
    for (const [error, stop, fine] of cases) {
      const { queue, sent, last } = setup(t, [error])
      queue.add('a', { x: '1' }, { bySco: true })
      await settle()
      queue.add('a', { x: '2' })
      await settle()
      assert.equal(sent.length, 1)
      assert.deepEqual(last(), { status: 'stopped', stop, rejected: false })
      assert.equal(await queue.flush(1000), fine)
      t.mock.timers.reset()
    }
  })

  it('drops only the value the server does not accept', async (t) => {
    t.mock.timers.enable({ apis: ['setTimeout', 'Date'] })
    const stored: Record<string, string> = {}
    let state: SaveState | undefined
    const queue = createSaveQueue({
      send: async (operation) => {
        if (operation.kind !== 'commit') {
          return
        }
        if ('bad' in operation.values) {
          throw problem(400, 'validation_failed')
        }
        Object.assign(stored, operation.values)
      },
      onChange: (next) => {
        state = next
      },
    })
    queue.add('a', { a: '1', b: '2', bad: 'x', c: '3', d: '4' }, { bySco: true })
    for (let i = 0; i < 10; i++) {
      t.mock.timers.tick(1000)
      await settle()
    }
    assert.deepEqual(stored, { a: '1', b: '2', c: '3', d: '4' })
    assert.deepEqual(state, { status: 'saved', stop: null, rejected: true })
  })

  it('splits what is too much for one request', async (t) => {
    const { queue, sent } = setup(t)
    const many: ScormValues = Object.fromEntries(
      Array.from({ length: 2500 }, (_, index) => [`cmi.interactions.${index}.id`, 'x']),
    )
    queue.add('a', many, { bySco: true })
    await settle()
    await settle()
    const sizes = sent.map((item) =>
      item.kind === 'commit' ? Object.keys(item.values).length : 0,
    )
    assert.ok(sizes.every((size) => size <= 1000))
    assert.equal(sizes.reduce((sum, size) => sum + size, 0), 2500)
    assert.equal(sent.at(-1)?.kind, 'terminate')
  })

  it('flushes at once and gives up after the time given', async (t) => {
    const { queue, sent, pass } = setup(t, [null, null, new TypeError('offline')])
    queue.add('a', { x: '1' })
    await settle()
    queue.add('a', { x: '2' })
    assert.equal(await queue.flush(5000), true)
    assert.equal(sent.length, 2)

    queue.add('a', { x: '3' })
    const flushed = queue.flush(500)
    await settle()
    await pass(500)
    assert.equal(await flushed, false)
    assert.equal(queue.isPending(), true)
    await pass(1000)
    assert.equal(await queue.flush(500), true)
    assert.equal(await queue.flush(500), true)
  })

  it('says nothing after the player is gone', async (t) => {
    const { queue, states, sent } = setup(t)
    queue.dispose()
    queue.add('a', { x: '1' })
    await settle()
    assert.deepEqual([states.length, sent.length], [0, 0])
  })
})
