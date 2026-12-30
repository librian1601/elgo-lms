import assert from 'node:assert/strict'
import { describe, it } from 'node:test'
import { MutationObserver, QueryClient } from '@tanstack/react-query'
import { OptimisticChanges, optimisticOrderOptions } from './optimisticChanges.ts'
import { reorderList } from './reorderUtils.ts'

interface Move {
  readonly item: string
  readonly to: number
}

const apply = (order: string, move: Move): string =>
  reorderList([...order], order.indexOf(move.item), move.to).join('')

describe('OptimisticChanges', () => {
  it('shows changes at once and goes back when one is refused', () => {
    const changes = new OptimisticChanges(apply)
    const move = { item: 'a', to: 2 }
    assert.equal(changes.begin('abc', move), 'bca')
    assert.equal(changes.reject(move), 'abc')
    assert.equal(changes.pendingCount, 0)
  })

  it('keeps later changes when an earlier one is refused', () => {
    const changes = new OptimisticChanges(apply)
    const first = { item: 'a', to: 2 }
    const second = { item: 'c', to: 0 }
    assert.equal(changes.begin(changes.begin('abc', first), second), 'cba')
    assert.equal(changes.reject(first), 'cab')
    // A plain snapshot of the second change would bring the first one back.
    assert.equal(changes.reject(second), 'abc')
  })

  it('goes back to the confirmed state, not to the start', () => {
    const changes = new OptimisticChanges(apply)
    const first = { item: 'a', to: 2 }
    const second = { item: 'c', to: 0 }
    changes.begin(changes.begin('abc', first), second)
    changes.confirm(first)
    assert.equal(changes.reject(second), 'bca')
  })

  it('ignores a change it does not know', () => {
    const changes = new OptimisticChanges(apply)
    assert.equal(changes.reject({ item: 'a', to: 1 }), null)
    changes.confirm({ item: 'a', to: 1 })
    assert.equal(changes.pendingCount, 0)
  })
})

/** A client whose server answers when the test says so. */
function setup() {
  const key = ['list', 'viewer']
  const client = new QueryClient()
  client.setQueryData(key, 'abc')
  const sent: { readonly move: Move; readonly settle: (error?: Error) => void }[] = []
  const errors: string[] = []
  let refreshes = 0
  client.invalidateQueries = () => {
    refreshes += 1
    return Promise.resolve()
  }
  const observer = new MutationObserver(
    client,
    optimisticOrderOptions<string, Move, void>(client, {
      queryKey: ['list'],
      apply,
      mutationFn: (move) =>
        new Promise((resolve, reject) => {
          sent.push({ move, settle: (error) => (error === undefined ? resolve() : reject(error)) })
        }),
      onRolledBack: (error) => errors.push(error.message),
    }),
  )
  return {
    client,
    sent,
    errors,
    shown: () => client.getQueryData<string>(key),
    refreshes: () => refreshes,
    move: (item: string, to: number) => {
      observer.mutate({ item, to }).catch(() => undefined)
    },
    tick: () => new Promise((resolve) => setTimeout(resolve, 5)),
  }
}

describe('optimisticOrderOptions', () => {
  it('shows the new order before the server answers and reads it again after', async () => {
    const { client, sent, errors, shown, refreshes, move, tick } = setup()
    move('a', 2)
    await tick()
    assert.equal(shown(), 'bca')
    assert.equal(refreshes(), 0)
    sent[0]?.settle()
    await tick()
    assert.equal(shown(), 'bca')
    assert.equal(refreshes(), 1)
    assert.deepEqual(errors, [])
    client.clear()
  })

  it('restores the order and reports the error when the request fails', async () => {
    const { client, sent, errors, shown, refreshes, move, tick } = setup()
    move('a', 2)
    await tick()
    sent[0]?.settle(new Error('offline'))
    await tick()
    assert.equal(shown(), 'abc')
    assert.deepEqual(errors, ['offline'])
    assert.equal(refreshes(), 1)
    client.clear()
  })

  it('sends quick changes one by one and undoes only the refused one', async () => {
    const { client, sent, errors, shown, refreshes, move, tick } = setup()
    move('a', 2)
    move('c', 0)
    await tick()
    assert.equal(shown(), 'cba')
    assert.deepEqual(sent.map(({ move: { item } }) => item), ['a'], 'the second waits for the first')

    sent[0]?.settle(new Error('refused'))
    await tick()
    assert.equal(shown(), 'cab')
    assert.deepEqual(sent.map(({ move: { item } }) => item), ['a', 'c'])
    assert.equal(refreshes(), 0, 'not read again while a change is on its way')

    sent[1]?.settle()
    await tick()
    assert.equal(shown(), 'cab')
    assert.deepEqual(errors, ['refused'])
    assert.equal(refreshes(), 1)
    client.clear()
  })
})
