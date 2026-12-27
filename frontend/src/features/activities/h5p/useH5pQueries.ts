import { keepPreviousData, useQuery } from '@tanstack/react-query'
import { useAuthStore } from '../../../core/auth/index.ts'
import { delayUntil } from '../scorm/scormLogic.ts'
import { getH5p, launchH5p, listH5pResults } from './api.ts'
import { nextWindowChange } from './h5pLogic.ts'

/** Asked for this long after the activity opens or closes, when the server agrees. */
const WINDOW_MARGIN_MS = 1000

export const h5pKeys = {
  /** Everything read from one activity. */
  activity: (activityId: string) => ['h5p', activityId] as const,
  detail: (activityId: string, viewer: string | null) =>
    ['h5p', activityId, 'detail', viewer] as const,
  launch: (activityId: string, revisionId: string, viewer: string | null) =>
    ['h5p', activityId, 'launch', revisionId, viewer] as const,
  results: (activityId: string, viewer: string | null) =>
    ['h5p', activityId, 'results', viewer] as const,
}

export function useViewerId(): string | null {
  return useAuthStore((state) => state.user?.id ?? null)
}

export function useH5pQuery(activityId: string, enabled = true) {
  const viewer = useViewerId()
  return useQuery({
    queryKey: h5pKeys.detail(activityId, viewer),
    queryFn: ({ signal }) => getH5p(activityId, signal),
    enabled: enabled && activityId !== '' && viewer !== null,
    refetchOnMount: 'always',
    refetchOnWindowFocus: 'always',
    // Shows by itself that the activity opened or closed.
    refetchInterval: ({ state }) => {
      const now = Date.now()
      const next = state.data === undefined ? null : nextWindowChange(state.data, now)
      return delayUntil(next, now, -WINDOW_MARGIN_MS) ?? false
    },
    retry: false,
  })
}

/**
 * The launch of one player. It is asked for once: another launch is another
 * address, which would load the content anew and lose what someone is doing.
 */
export function useH5pLaunchQuery(activityId: string, revisionId: string, enabled: boolean) {
  const viewer = useViewerId()
  return useQuery({
    queryKey: h5pKeys.launch(activityId, revisionId, viewer),
    queryFn: ({ signal }) => launchH5p(activityId, signal),
    enabled: enabled && viewer !== null,
    staleTime: Infinity,
    gcTime: 0,
    refetchOnReconnect: false,
    retry: false,
  })
}

export function useH5pResultsQuery(
  activityId: string,
  page: { readonly limit: number; readonly offset: number },
) {
  const viewer = useViewerId()
  return useQuery({
    queryKey: [...h5pKeys.results(activityId, viewer), page.limit, page.offset],
    queryFn: ({ signal }) => listH5pResults(activityId, page, signal),
    enabled: viewer !== null,
    placeholderData: keepPreviousData,
    refetchOnMount: 'always',
    retry: false,
  })
}
