import { apiRequest } from '../../api/client.ts'
import { isPortalHomepage } from './guards.ts'
import type { PortalHomepage } from './types.ts'

/** The home page visitors see: the same for everybody, so without a token. */
export function getPortalHomepage(signal?: AbortSignal): Promise<PortalHomepage> {
  return apiRequest<PortalHomepage>('/api/v1/portal/homepage', { signal, validate: isPortalHomepage })
}
