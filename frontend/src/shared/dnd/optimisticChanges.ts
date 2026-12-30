import type { MutationOptions, QueryClient, QueryKey } from '@tanstack/react-query'

/**
 * Changes shown before the server has confirmed them.
 *
 * Restoring a snapshot is not enough once changes queue up: the snapshot of the
 * second change already contains the first, so undoing them one by one would
 * bring a refused change back. This keeps the last confirmed state and the
 * changes still on their way, and replays those that remain when one fails.
 */
export class OptimisticChanges<TState, TChange> {
  readonly #apply: (state: TState, change: TChange) => TState
  #confirmed: { readonly state: TState } | null = null
  #pending: readonly TChange[] = []

  constructor(apply: (state: TState, change: TChange) => TState) {
    this.#apply = apply
  }

  get pendingCount(): number {
    return this.#pending.length
  }

  /** Adds a change and returns what to show now. */
  begin(current: TState, change: TChange): TState {
    if (this.#pending.length === 0 || this.#confirmed === null) {
      this.#confirmed = { state: current }
    }
    this.#pending = [...this.#pending, change]
    return this.#apply(current, change)
  }

  /** The server accepted the change. */
  confirm(change: TChange): void {
    if (this.#confirmed !== null && this.#remove(change)) {
      this.#confirmed = { state: this.#apply(this.#confirmed.state, change) }
    }
  }

  /** The server refused the change: returns what to show without it. */
  reject(change: TChange): TState | null {
    if (this.#confirmed === null || !this.#remove(change)) {
      return null
    }
    return this.#pending.reduce(this.#apply, this.#confirmed.state)
  }

  #remove(change: TChange): boolean {
    const index = this.#pending.indexOf(change)
    this.#pending = index < 0 ? this.#pending : this.#pending.toSpliced(index, 1)
    return index >= 0
  }
}

type CachedQueries<TData> = readonly (readonly [QueryKey, TData | undefined])[]

export interface OptimisticOrderConfig<TData, TChange, TResult> {
  /** Every cached query under this key is changed, and read again at the end. */
  readonly queryKey: QueryKey
  /** What the server will do to the data. */
  readonly apply: (data: TData, change: TChange) => TData
  readonly mutationFn: (change: TChange) => Promise<TResult>
  /** Called for every change that was undone, also when others are queued. */
  readonly onRolledBack: (error: Error) => void
}

/**
 * Mutation options that show a change of order at once and undo it if the
 * server refuses it. Changes are sent one after the other, in the order they
 * were made, and the data is read again after the last one.
 */
export function optimisticOrderOptions<TData, TChange, TResult>(
  client: QueryClient,
  { queryKey, apply, mutationFn, onRolledBack }: OptimisticOrderConfig<TData, TChange, TResult>,
): MutationOptions<TResult, Error, TChange> {
  const changes = new OptimisticChanges<CachedQueries<TData>, TChange>((queries, change) =>
    queries.map(([key, data]) => [key, data === undefined ? data : apply(data, change)]),
  )
  const show = (queries: CachedQueries<TData>) => {
    for (const [key, data] of queries) {
      client.setQueryData(key, data)
    }
  }

  return {
    mutationFn,
    scope: { id: `order:${JSON.stringify(queryKey)}` },
    // Without a connection, fail and undo now rather than wait for it: until
    // then the page would show an order that was never saved.
    networkMode: 'always',
    onMutate: async (change) => {
      // An answer under way still has the old order and would overwrite this.
      await client.cancelQueries({ queryKey })
      show(changes.begin(client.getQueriesData<TData>({ queryKey }), change))
    },
    onSuccess: (_result, change) => changes.confirm(change),
    onError: (error, change) => {
      const restored = changes.reject(change)
      if (restored !== null) {
        show(restored)
      }
      onRolledBack(error)
    },
    onSettled: () => {
      // While others are queued the server does not know their changes yet.
      if (changes.pendingCount === 0) {
        void client.invalidateQueries({ queryKey })
      }
    },
  }
}
