import { apiRequest } from '../../../api/client.ts'
import { isClusterStatusResponse } from './guards.ts'
import type { ClusterStatusResponse } from './types.ts'

export function getClusterStatus(signal?: AbortSignal): Promise<ClusterStatusResponse> {
  return apiRequest<ClusterStatusResponse>('/api/v1/admin/cluster', {
    auth: true,
    signal,
    validate: isClusterStatusResponse,
  })
}
