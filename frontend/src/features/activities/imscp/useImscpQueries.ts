import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useAuthStore } from '../../../core/auth/index.ts'
import { completionKeys } from '../../completion/hooks/useCompletionQueries.ts'
import { getImscp, launchImscp, recordImscpProgress } from './api.ts'
import { renewDelay } from './imscpLogic.ts'
import type { ImscpDetail } from './types.ts'

export const imscpKeys = {
  activity: (activityId: string) => ['imscp', activityId] as const,
  detail: (activityId: string, viewer: string | null) =>
    ['imscp', activityId, 'detail', viewer] as const,
  launch: (activityId: string, revisionId: string, viewer: string | null) =>
    ['imscp', activityId, 'launch', revisionId, viewer] as const,
}

function useViewerId(): string | null {
  return useAuthStore((state) => state.user?.id ?? null)
}

export function useImscpQuery(activityId: string, enabled = true) {
  const viewer = useViewerId()
  return useQuery({
    queryKey: imscpKeys.detail(activityId, viewer),
    queryFn: ({ signal }) => getImscp(activityId, signal),
    enabled: enabled && activityId !== '' && viewer !== null,
    refetchOnWindowFocus: 'always',
    retry: false,
  })
}

/** A launch token for the revision, renewed before it expires. */
export function useImscpLaunchQuery(activityId: string, revisionId: string) {
  const viewer = useViewerId()
  return useQuery({
    queryKey: imscpKeys.launch(activityId, revisionId, viewer),
    queryFn: ({ signal }) => launchImscp(activityId, signal),
    enabled: viewer !== null,
    // Fresh until it is due for renewal. Timers stand still while a computer
    // sleeps, so a tab that comes back renews a token that is due.
    staleTime: ({ state }) =>
      state.data === undefined ? 0 : renewDelay(state.data.expires_at, state.dataUpdatedAt),
    refetchOnWindowFocus: true,
    refetchInterval: ({ state }) =>
      state.data === undefined ? false : renewDelay(state.data.expires_at, Date.now()),
    // A token cached by an earlier visit may be about to expire.
    gcTime: 0,
    retry: false,
  })
}

export function useRecordImscpProgress(activityId: string) {
  const client = useQueryClient()
  const viewer = useViewerId()
  return useMutation({
    mutationFn: (itemId: string) => recordImscpProgress(activityId, itemId),
    onSuccess: async (progress) => {
      const key = imscpKeys.detail(activityId, viewer)
      const known = client.getQueryData<ImscpDetail>(key)
      if (known !== undefined && known.package.revision_id !== progress.revision_id) {
        // The package was replaced while it was being read.
        await client.invalidateQueries({ queryKey: key })
        return
      }
      client.setQueryData<ImscpDetail>(key, (detail) =>
        detail === undefined ? detail : { ...detail, progress },
      )
      if (progress.completed && known?.progress.completed !== true) {
        await client.invalidateQueries({ queryKey: completionKeys.all })
      }
    },
    // Most likely the page is no longer in the package: show what is there now.
    onError: () =>
      client.invalidateQueries({ queryKey: imscpKeys.detail(activityId, viewer) }),
  })
}
