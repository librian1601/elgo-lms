import { useQueryClient } from '@tanstack/react-query'
import { useEffect, useState } from 'react'
import type { RefObject } from 'react'
import { ApiError } from '../../../api/types.ts'
import { useAuthStore } from '../../../core/auth/index.ts'
import { completionKeys } from '../../completion/hooks/useCompletionQueries.ts'
import { sendH5pStatements } from './api.ts'
import { readStatement } from './h5pLogic.ts'
import { createStatementQueue, INITIAL_SAVE_STATE } from './statementQueue.ts'
import type { SaveState } from './statementQueue.ts'
import type { H5pDetail, H5pLaunch } from './types.ts'
import { h5pKeys, useViewerId } from './useH5pQueries.ts'

export interface H5pSessionOptions {
  readonly activityId: string
  readonly launch: H5pLaunch
  readonly frame: RefObject<HTMLIFrameElement | null>
}

/**
 * The player's side of the xAPI bridge: takes the statements of the content in
 * the frame and records them with the credentials of the app, which the frame
 * never sees. A preview records nothing.
 */
export function useH5pSession({ activityId, launch, frame }: H5pSessionOptions): SaveState {
  const client = useQueryClient()
  const viewer = useViewerId()
  const [save, setSave] = useState<SaveState>(INITIAL_SAVE_STATE)

  useEffect(() => {
    if (launch.mode !== 'normal') {
      return
    }
    const detailKey = h5pKeys.detail(activityId, viewer)
    const queue = createStatementQueue({
      send: async (statements) => {
        // The queue outlives the player for a moment: what one person did is
        // not recorded for the next one who signs in.
        if (useAuthStore.getState().user?.id !== viewer) {
          throw new ApiError(401, 'signed_out', 'the participant signed out')
        }
        const result = await sendH5pStatements(activityId, launch.nonce, statements)
        const known = client.getQueryData<H5pDetail>(detailKey)
        client.setQueryData<H5pDetail>(detailKey, (detail) =>
          detail === undefined ? detail : { ...detail, result },
        )
        if (result.completed && known?.result?.completed !== true) {
          void client.invalidateQueries({ queryKey: completionKeys.all })
        }
      },
      onChange: setSave,
    })
    const receive = (event: MessageEvent<unknown>) => {
      const statement = readStatement(event, frame.current?.contentWindow, launch)
      if (statement !== null) {
        queue.add(statement)
      }
    }
    const warn = (event: BeforeUnloadEvent) => {
      if (queue.isPending()) {
        event.preventDefault()
      }
    }
    window.addEventListener('message', receive)
    window.addEventListener('beforeunload', warn)
    return () => {
      window.removeEventListener('message', receive)
      window.removeEventListener('beforeunload', warn)
      queue.detach()
    }
  }, [activityId, launch, viewer, frame, client])

  return save
}
