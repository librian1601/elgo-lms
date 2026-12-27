import assert from 'node:assert/strict'
import { describe, it } from 'node:test'
import type { TestContext } from 'node:test'
import { ApiError } from '../../../api/types.ts'
import { createStatementQueue } from './statementQueue.ts'
import type { SaveState } from './statementQueue.ts'
import type { H5pStatement } from './types.ts'

/** Lets promises settle between two steps of the mocked clock. */
async function settle(): Promise<void> {
  for (let i = 0; i < 20; i++) {
    await Promise.resolve()
  }
}

const statement = (sequence: number): H5pStatement => ({
  sequence,
  verb: 'answered',
  is_root: false,
})
const problem = (status: number, code = 'error') => new ApiError(status, code, 'failed')

/** A queue whose server gives the answers in turn, and then success. */
function setup(t: TestContext, answers: readonly (unknown | null)[] = []) {
  t.mock.timers.enable({ apis: ['setTimeout', 'Date'] })
  const sent: number[][] = []
  const states: SaveState[] = []
  const left = [...answers]
  const queue = createStatementQueue({
    send: async (statements) => {
      sent.push(statements.map(({ sequence }) => sequence))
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
  return { queue, sent, states, pass, last: () => states.at(-1) }
}

describe('createStatementQueue', () => {
  it('sends the first statement at once and later ones together', async (t) => {
    const { queue, sent, pass, last } = setup(t)
    queue.add(statement(1))
    assert.equal(last()?.status, 'saving')
    assert.equal(queue.isPending(), true)
    await settle()
    assert.deepEqual(sent, [[1]])
    assert.equal(last()?.status, 'saved')
    assert.equal(queue.isPending(), false)

    queue.add(statement(2))
    queue.add(statement(3))
    await pass(999)
    assert.equal(sent.length, 1)
    assert.equal(last()?.status, 'saving')
    await pass(1)
    assert.deepEqual(sent, [[1], [2, 3]])
    assert.equal(last()?.status, 'saved')
  })

  it('sends at most fifty at a time and nothing twice', async (t) => {
    const { queue, sent, pass } = setup(t)
    queue.add(statement(1))
    await settle()
    for (let sequence = 2; sequence <= 60; sequence++) {
      queue.add(statement(sequence))
      queue.add(statement(sequence))
      queue.add(statement(1))
    }
    await pass(1000)
    await pass(1000)
    assert.deepEqual(
      sent.map((batch) => batch.length),
      [1, 50, 9],
    )
    assert.equal(sent[2]?.at(-1), 60)
  })

  it('tries again after a failure, with what came meanwhile', async (t) => {
    const { queue, sent, pass, last } = setup(t, [
      new TypeError('offline'),
      problem(503),
      problem(429),
    ])
    queue.add(statement(1))
    await settle()
    assert.equal(last()?.status, 'retrying')
    queue.add(statement(2))
    assert.equal(last()?.status, 'retrying')
    await pass(1000)
    await pass(3000)
    assert.equal(last()?.status, 'retrying')
    await pass(8000)
    assert.deepEqual(sent, [[1], [1, 2], [1, 2], [1, 2]])
    assert.equal(last()?.status, 'saved')
  })

  it('does not lose good statements to a bad one', async (t) => {
    const { queue, sent, pass, last } = setup(t, [null, problem(400), null, problem(400)])
    queue.add(statement(1))
    await settle()
    for (const sequence of [2, 3, 4]) {
      queue.add(statement(sequence))
    }
    await pass(1000)
    assert.deepEqual(sent, [[1], [2, 3, 4], [2], [3], [4]])
    assert.equal(last()?.status, 'saved')
    assert.equal(last()?.rejected, true)

    // Later statements go together again.
    queue.add(statement(5))
    queue.add(statement(6))
    await pass(1000)
    assert.deepEqual(sent.at(-1), [5, 6])
  })

  it('stops when the activity closed or the server refuses', async (t) => {
    for (const [status, stop] of [
      [409, 'closed'],
      [403, 'refused'],
      [404, 'refused'],
      [401, 'refused'],
    ] as const) {
      t.mock.timers.reset()
      const { queue, sent, last } = setup(t, [problem(status)])
      queue.add(statement(1))
      await settle()
      assert.equal(last()?.status, 'stopped')
      assert.equal(last()?.stop, stop)
      assert.equal(queue.isPending(), false)
      queue.add(statement(2))
      await settle()
      assert.equal(sent.length, 1)
    }
  })

  it('finishes without a player, silently, and gives up in the end', async (t) => {
    const { queue, sent, states, pass } = setup(t)
    queue.add(statement(1))
    await settle()
    queue.add(statement(2))
    const shown = states.length
    queue.detach()
    await settle()
    assert.deepEqual(sent, [[1], [2]])
    assert.equal(states.length, shown)
    queue.add(statement(3))
    await pass(1000)
    assert.equal(sent.length, 2)

    t.mock.timers.reset()
    const offline = setup(t, Array.from({ length: 20 }, () => new TypeError('offline')))
    offline.queue.add(statement(1))
    await settle()
    offline.queue.detach()
    for (let i = 0; i < 20; i++) {
      await offline.pass(30_000)
    }
    assert.equal(offline.sent.length, 6)
    assert.equal(offline.queue.isPending(), false)
  })
})
