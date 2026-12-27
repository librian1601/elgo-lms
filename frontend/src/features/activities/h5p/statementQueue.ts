import { ApiError } from '../../../api/types.ts'
import type { H5pStatement } from './types.ts'

/** Why nothing more is saved: the activity closed, or the server refused. */
export type SaveStop = 'closed' | 'refused'

export interface SaveState {
  readonly status: 'idle' | 'saving' | 'saved' | 'retrying' | 'stopped'
  readonly stop: SaveStop | null
  /** The server did not take something the content reported. */
  readonly rejected: boolean
}

export const INITIAL_SAVE_STATE: SaveState = { status: 'idle', stop: null, rejected: false }

/** The server's limit for one request. */
const MAX_BATCH = 50
/** Content may report several things at once; those go together. */
const SEND_INTERVAL_MS = 1000
const RETRY_DELAYS_MS = [1000, 3000, 8000, 15_000, 30_000]

type Outcome = 'retry' | 'invalid' | SaveStop

function classify(error: unknown): Outcome {
  if (!(error instanceof ApiError)) {
    return 'retry' // the network
  }
  if (error.status === 409) {
    return 'closed'
  }
  if (error.status === 400) {
    return 'invalid'
  }
  return error.status === 408 || error.status === 429 || error.status >= 500 ? 'retry' : 'refused'
}

export interface StatementQueueOptions {
  readonly send: (statements: readonly H5pStatement[]) => Promise<void>
  readonly onChange: (state: SaveState) => void
}

export interface StatementQueue {
  readonly add: (statement: H5pStatement) => void
  readonly isPending: () => boolean
  /**
   * For a player that is gone: tells nobody any more, and sends what is waiting
   * without pause, giving up once every retry failed.
   */
  readonly detach: () => void
}

/**
 * Sends the statements of the content, one request after another and in their
 * order. A request that fails is sent again: the server counts a statement once
 * by its sequence number.
 */
export function createStatementQueue({ send, onChange }: StatementQueueOptions): StatementQueue {
  let waiting: readonly H5pStatement[] = []
  let state = INITIAL_SAVE_STATE
  let last = 0
  let running = false
  let detached = false
  let nextSendAt = 0
  /** How many statements go one by one, after the server refused them together. */
  let single = 0
  let wake: () => void = () => {}

  const publish = (changes: Partial<SaveState>) => {
    state = { ...state, ...changes }
    if (!detached) {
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

  const run = async () => {
    if (running) {
      return
    }
    running = true
    let failures = 0
    while (waiting.length > 0) {
      const early = nextSendAt - Date.now()
      if (early > 0 && single === 0 && !detached) {
        await pause(early)
        continue
      }
      const batch = waiting.slice(0, single > 0 ? 1 : MAX_BATCH)
      if (failures === 0) {
        publish({ status: 'saving' })
      }
      try {
        await send(batch)
        failures = 0
        nextSendAt = Date.now() + SEND_INTERVAL_MS
        waiting = waiting.slice(batch.length)
        single = Math.max(single - 1, 0)
      } catch (error: unknown) {
        const outcome = classify(error)
        if (outcome === 'retry') {
          const delay = RETRY_DELAYS_MS[failures]
          if (delay === undefined && detached) {
            break
          }
          publish({ status: 'retrying' })
          await pause(delay ?? RETRY_DELAYS_MS.at(-1) ?? 0)
          failures += 1
        } else if (outcome !== 'invalid') {
          waiting = []
          publish({ status: 'stopped', stop: outcome })
        } else if (batch.length > 1) {
          // One bad statement must not take the others with it.
          single = batch.length
        } else {
          failures = 0
          waiting = waiting.slice(1)
          single = Math.max(single - 1, 0)
          publish({ rejected: true })
        }
      }
    }
    running = false
    if (state.stop === null) {
      publish({ status: 'saved' })
    }
  }

  return {
    add: (statement) => {
      // Sequence numbers rise, or the server would refuse the request.
      if (state.stop !== null || detached || statement.sequence <= last) {
        return
      }
      last = statement.sequence
      waiting = [...waiting, statement]
      if (state.status !== 'retrying') {
        publish({ status: 'saving' })
      }
      void run()
    },
    isPending: () => running,
    detach: () => {
      detached = true
      wake()
    },
  }
}
