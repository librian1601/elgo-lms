import { useQuery } from '@tanstack/react-query'
import { getClusterStatus } from './api.ts'

export const clusterKeys = {
  status: ['admin', 'cluster'] as const,
}

const AUTO_REFRESH_MS = 10_000

/**
 * Queries read-only multi-node cluster topology & HA readiness from
 * GET /api/v1/admin/cluster. When autoRefresh is enabled, refreshes calmly
 * every 10s while the tab is visible and pauses automatically in background tabs.
 */
export function useClusterStatusQuery(autoRefresh: boolean) {
  return useQuery({
    queryKey: clusterKeys.status,
    queryFn: ({ signal }) => getClusterStatus(signal),
    staleTime: 5_000,
    refetchInterval: autoRefresh ? AUTO_REFRESH_MS : false,
    refetchIntervalInBackground: false,
    refetchOnWindowFocus: true,
  })
}
