import { useCallback, useEffect, useRef, useState } from 'react'
import type { RefObject } from 'react'
import { saveScormAttempt } from './api.ts'
import { createSaveQueue, INITIAL_SAVE_STATE } from './saveQueue.ts'
import type { SaveState } from './saveQueue.ts'
import { readRuntimeMessage } from './scormLogic.ts'
import type { ScormAttempt, ScormLaunch, ScormValues } from './types.ts'

/** The runtime answers at once, after the frames inside the page if there are any. */
const END_TIMEOUT_MS = 1500
const SAVE_TIMEOUT_MS = 10_000

/** `stopped`: the server takes nothing more, so there is nothing to wait for. */
export type SessionEnd = 'saved' | 'unsaved' | 'stopped'

interface Session {
  readonly end: () => Promise<SessionEnd>
  readonly isPending: () => boolean
}

export interface ScormSessionOptions {
  readonly activityId: string
  readonly launch: ScormLaunch
  /** Off while previewing, and for items that report nothing. */
  readonly recording: boolean
  readonly frame: RefObject<HTMLIFrameElement | null>
  /** Called after the server took the end of the SCO. */
  readonly onTerminated: () => void
}

/**
 * The player's side of the SCORM bridge: takes the messages of the runtime in
 * the frame and saves them with the credentials of the app, which the frame
 * never sees.
 */
export function useScormSession({
  activityId,
  launch,
  recording,
  frame,
  onTerminated,
}: ScormSessionOptions) {
  const [save, setSave] = useState<SaveState>(INITIAL_SAVE_STATE)
  const [attempt, setAttempt] = useState<ScormAttempt | null>(launch.attempt)
  const [endedBySco, setEndedBySco] = useState(false)
  const session = useRef<Session | null>(null)
  const attemptId = launch.attempt?.id

  useEffect(() => {
    if (!recording || attemptId === undefined) {
      return
    }
    const queue = createSaveQueue({
      send: async (operation) => {
        setAttempt(await saveScormAttempt(activityId, attemptId, operation))
        if (operation.kind === 'terminate') {
          onTerminated()
        }
      },
      onChange: setSave,
    })
    const seen = new Set<string>()
    // Whether the end was reported and nothing after it: SCORM 1.2 content may
    // finish on one page and initialize again on the next.
    let terminated = false
    let answered: ((values: ScormValues) => void) | null = null

    const receive = (event: MessageEvent<unknown>) => {
      const message = readRuntimeMessage(event, frame.current?.contentWindow, launch)
      if (message === null || seen.has(message.id)) {
        return
      }
      seen.add(message.id)
      if (message.type === 'ended') {
        answered?.(message.values)
        return
      }
      terminated = message.type === 'terminate'
      setEndedBySco(terminated)
      queue.add(launch.sco_id, message.values, terminated ? { bySco: true } : undefined)
    }
    window.addEventListener('message', receive)

    // Lets the content save its last changes before the frame goes.
    const askToEnd = async (): Promise<ScormValues> => {
      let timer: number | undefined
      const values = await new Promise<ScormValues>((resolve) => {
        answered = resolve
        timer = window.setTimeout(() => resolve({}), END_TIMEOUT_MS)
        // The sandboxed page has no origin to name; the nonce is its own.
        frame.current?.contentWindow?.postMessage({ nonce: launch.nonce, type: 'end' }, '*')
      })
      window.clearTimeout(timer)
      answered = null
      return values
    }

    session.current = {
      end: async () => {
        const values = await askToEnd()
        if (!terminated) {
          terminated = true
          queue.add(launch.sco_id, values, { bySco: false })
        }
        if (await queue.flush(SAVE_TIMEOUT_MS)) {
          return 'saved'
        }
        return queue.isPending() ? 'unsaved' : 'stopped'
      },
      isPending: queue.isPending,
    }
    return () => {
      window.removeEventListener('message', receive)
      queue.dispose()
      session.current = null
    }
  }, [activityId, attemptId, launch, recording, frame, onTerminated])

  const end = useCallback(
    async (): Promise<SessionEnd> => (await session.current?.end()) ?? 'saved',
    [],
  )
  const isPending = useCallback(() => session.current?.isPending() ?? false, [])

  return { save, attempt, endedBySco, end, isPending }
}
