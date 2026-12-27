import { ApiError } from '../../../api/types.ts'
import type { ScormValues } from './types.ts'

export type SaveOperation =
  | { readonly kind: 'commit'; readonly scoId: string; readonly values: ScormValues }
  | { readonly kind: 'terminate'; readonly scoId: string; readonly bySco: boolean }

/**
 * Why nothing more is saved: the attempt was finished before, the activity
 * closed, or the server does not accept this session any longer.
 */
export type SaveStop = 'completed' | 'closed' | 'refused'

export interface SaveState {
  readonly status: 'idle' | 'saving' | 'saved' | 'retrying' | 'stopped'
  readonly stop: SaveStop | null
  /** The server did not take a value the content had set. */
  readonly rejected: boolean
}

export const INITIAL_SAVE_STATE: SaveState = { status: 'idle', stop: null, rejected: false }

/** Server limits for one commit are 1000 values and 1 MiB. */
const MAX_BATCH_VALUES = 1000
const MAX_BATCH_BYTES = 512 * 1024
/** Content may commit after every value it sets; those go together. */
const COMMIT_INTERVAL_MS = 1000
const RETRY_DELAYS_MS = [1000, 3000, 8000, 15_000, 30_000]

const size = (values: ScormValues): number =>
  new TextEncoder().encode(JSON.stringify(values)).length

const fits = (values: ScormValues): boolean =>
  Object.keys(values).length <= MAX_BATCH_VALUES && size(values) <= MAX_BATCH_BYTES

function halves(values: ScormValues): readonly ScormValues[] {
  const entries = Object.entries(values)
  const middle = Math.ceil(entries.length / 2)
  return [entries.slice(0, middle), entries.slice(middle)].map((half) => Object.fromEntries(half))
}

function batches(values: ScormValues): readonly ScormValues[] {
  const count = Object.keys(values).length
  if (count === 0) {
    return []
  }
  return count === 1 || fits(values) ? [values] : halves(values).flatMap(batches)
}

/** Adds an operation, together with the commit before it if that is possible. */
function append(
  operations: readonly SaveOperation[],
  next: SaveOperation,
): readonly SaveOperation[] {
  const last = operations.at(-1)
  if (last?.kind === 'commit' && next.kind === 'commit' && last.scoId === next.scoId) {
    const values = { ...last.values, ...next.values }
    if (fits(values)) {
      return [...operations.slice(0, -1), { ...last, values }]
    }
  }
  return [...operations, next]
}

type Outcome = 'retry' | 'invalid' | SaveStop

function classify(error: unknown): Outcome {
  if (!(error instanceof ApiError)) {
    return 'retry' // the network
  }
  if (error.status === 409) {
    return error.code === 'scorm_attempt_completed' ? 'completed' : 'closed'
  }
  if (error.status === 400) {
    return 'invalid'
  }
  return error.status === 408 || error.status === 429 || error.status >= 500 ? 'retry' : 'refused'
}

export interface SaveQueueOptions {
  readonly send: (operation: SaveOperation) => Promise<void>
  readonly onChange: (state: SaveState) => void
}

export interface SaveQueue {
  /** Saves values, and then the end of the SCO if there is one to report. */
  readonly add: (scoId: string, values: ScormValues, end?: { readonly bySco: boolean }) => void
  /** Saves at once; resolves to whether everything arrived within the time. */
  readonly flush: (timeoutMs: number) => Promise<boolean>
  readonly isPending: () => boolean
  /** Stops sending, for a player that is gone. */
  readonly dispose: () => void
}

/**
 * Saves what the content reports, one request after another. A request that
 * fails is sent again: values are set to what they are, and the end of a SCO
 * travels without values, so that a request that arrived twice adds no time.
 */
export function createSaveQueue({ send, onChange }: SaveQueueOptions): SaveQueue {
  let waiting: readonly SaveOperation[] = []
  let state = INITIAL_SAVE_STATE
  let running = false
  let urgent = false
  let disposed = false
  let nextCommitAt = 0
  let wake: () => void = () => {}
  const idle = new Set<() => void>()

  const publish = (changes: Partial<SaveState>) => {
    state = { ...state, ...changes }
    if (!disposed) {
      onChange(state)
    }
  }
  const pause = (ms: number) =>
    new Promise<void>((resolve) => {
      const timer = setTimeout(resolve, ms)
      wake = () => {
        clearTimeout(timer)
        resolve()
      }
    })
  const stop = (reason: SaveStop) => {
    waiting = []
    publish({ status: 'stopped', stop: reason })
  }

  const run = async () => {
    if (running) {
      return
    }
    running = true
    let failures = 0
    while (!disposed) {
      const [operation, ...rest] = waiting
      if (operation === undefined) {
        break
      }
      const early = nextCommitAt - Date.now()
      if (operation.kind === 'commit' && rest.length === 0 && early > 0 && !urgent) {
        await pause(early)
        continue
      }
      waiting = rest
      if (failures === 0) {
        publish({ status: 'saving' })
      }
      try {
        await send(operation)
        failures = 0
        nextCommitAt = Date.now() + COMMIT_INTERVAL_MS
      } catch (error: unknown) {
        const outcome = classify(error)
        if (outcome === 'retry') {
          // What was reported meanwhile replaces older values.
          waiting = waiting.reduce(append, [operation])
          publish({ status: 'retrying' })
          await pause(RETRY_DELAYS_MS[Math.min(failures, RETRY_DELAYS_MS.length - 1)] ?? 0)
          failures += 1
        } else if (outcome !== 'invalid') {
          stop(outcome)
        } else if (operation.kind === 'commit' && Object.keys(operation.values).length > 1) {
          // One bad value must not take the others with it.
          const parts = halves(operation.values).map((values) => ({ ...operation, values }))
          waiting = [...parts, ...waiting]
        } else {
          publish({ rejected: true })
        }
      }
    }
    running = false
    if (state.stop === null) {
      publish({ status: 'saved' })
    }
    for (const resolve of idle) {
      resolve()
    }
    idle.clear()
  }

  return {
    add: (scoId, values, end) => {
      if (state.stop !== null || disposed) {
        return
      }
      for (const part of batches(values)) {
        waiting = append(waiting, { kind: 'commit', scoId, values: part })
      }
      if (end !== undefined) {
        waiting = append(waiting, { kind: 'terminate', scoId, bySco: end.bySco })
        wake()
      }
      if (waiting.length > 0) {
        publish({ status: state.status === 'retrying' ? 'retrying' : 'saving' })
        void run()
      }
    },
    flush: async (timeoutMs) => {
      if (running) {
        urgent = true
        wake()
        let timer: ReturnType<typeof setTimeout> | undefined
        await new Promise<void>((resolve) => {
          idle.add(resolve)
          timer = setTimeout(resolve, timeoutMs)
        })
        clearTimeout(timer)
        urgent = false
      }
      return !running && (state.stop === null || state.stop === 'completed')
    },
    isPending: () => running && !disposed,
    dispose: () => {
      disposed = true
      wake()
    },
  }
}
