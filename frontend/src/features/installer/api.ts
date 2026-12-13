import { useQuery } from '@tanstack/react-query'
import type { UseQueryResult } from '@tanstack/react-query'
import { ApiError, apiRequest } from '../../api/client.ts'
import { isRecord, isSiteLocale } from '../../api/types.ts'
import { isInstallDeploymentArtifacts } from './deploymentProfile.ts'
import { isInstallHostProfile } from './recommendation.ts'
import type {
  InstallCheck,
  InstallCompletePayload,
  InstallCompleteResponse,
  InstallConnectionsReport,
  InstallConnectionsRequest,
  InstallDatabaseCheck,
  InstallHostProfile,
  InstallStatus,
  SetupTokenVerification,
} from './types.ts'

/** Header of the setup token. It travels in requests only, never in storage. */
const SETUP_TOKEN_HEADER = 'X-Setup-Token'

function isInstallStatus(value: unknown): value is InstallStatus {
  if (!isRecord(value)) {
    return false
  }
  const hints = value['env_hints']
  return (
    typeof value['installed'] === 'boolean' &&
    Array.isArray(value['supported_locales']) &&
    value['supported_locales'].every(isSiteLocale) &&
    isRecord(hints) &&
    typeof hints['has_database_url'] === 'boolean' &&
    typeof hints['has_redis_url'] === 'boolean'
  )
}

function isSetupTokenVerification(value: unknown): value is SetupTokenVerification {
  return isRecord(value) && typeof value['valid'] === 'boolean'
}

function isInstallCheck(value: unknown): value is InstallCheck {
  if (!isRecord(value)) {
    return false
  }
  const status = value['status']
  return (
    (status === 'ok' || status === 'warning' || status === 'error') &&
    typeof value['code'] === 'string' &&
    typeof value['message'] === 'string'
  )
}

function isInstallDatabaseCheck(value: unknown): value is InstallDatabaseCheck {
  if (!isInstallCheck(value)) {
    return false
  }
  const record = value as Record<string, unknown>
  const version = record['server_version']
  return (
    typeof record['already_installed'] === 'boolean' &&
    (version === undefined || typeof version === 'string')
  )
}

function isInstallConnectionsReport(value: unknown): value is InstallConnectionsReport {
  return (
    isRecord(value) &&
    typeof value['ready'] === 'boolean' &&
    isInstallDatabaseCheck(value['database']) &&
    isInstallCheck(value['redis']) &&
    isInstallCheck(value['storage'])
  )
}

function isInstallCompleteResponse(value: unknown): value is InstallCompleteResponse {
  if (!isRecord(value)) {
    return false
  }
  const admin = value['admin']
  const artifacts = value['deployment_artifacts']
  return (
    value['installed'] === true &&
    isRecord(admin) &&
    typeof admin['id'] === 'string' &&
    typeof admin['email'] === 'string' &&
    typeof admin['username'] === 'string' &&
    (artifacts === undefined || isInstallDeploymentArtifacts(artifacts))
  )
}

/**
 * The installer's status, or null when the server runs the application (Live
 * Mode), where /api/v1/install/* no longer exists.
 */
export async function fetchInstallStatus(signal?: AbortSignal): Promise<InstallStatus | null> {
  try {
    return await apiRequest<InstallStatus>('/api/v1/install/status', {
      method: 'GET',
      signal,
      validate: isInstallStatus,
    })
  } catch (error: unknown) {
    if (error instanceof ApiError && error.status === 404) {
      return null
    }
    throw error
  }
}

export const installStatusQueryKey = ['installer', 'status'] as const

export function useInstallStatusQuery(): UseQueryResult<InstallStatus | null, Error> {
  return useQuery<InstallStatus | null, Error>({
    queryKey: installStatusQueryKey,
    queryFn: ({ signal }) => fetchInstallStatus(signal),
    // The installer reads it once; the wizard holds everything else.
    staleTime: Number.POSITIVE_INFINITY,
    retry: 1,
  })
}

export async function verifySetupToken(token: string): Promise<SetupTokenVerification> {
  return apiRequest<SetupTokenVerification>('/api/v1/install/verify-token', {
    method: 'POST',
    headers: { [SETUP_TOKEN_HEADER]: token },
    validate: isSetupTokenVerification,
  })
}

export async function fetchInstallHostProfile(
  token: string,
  signal?: AbortSignal,
): Promise<InstallHostProfile> {
  return apiRequest<InstallHostProfile>('/api/v1/install/host-profile', {
    method: 'GET',
    signal,
    headers: { [SETUP_TOKEN_HEADER]: token },
    validate: isInstallHostProfile,
  })
}

export async function testInstallConnections(
  token: string,
  body: InstallConnectionsRequest,
): Promise<InstallConnectionsReport> {
  return apiRequest<InstallConnectionsReport>('/api/v1/install/test-connections', {
    method: 'POST',
    headers: { [SETUP_TOKEN_HEADER]: token },
    jsonBody: body,
    validate: isInstallConnectionsReport,
  })
}

/**
 * Installs elgo-lms: multipart/form-data with the JSON payload and the
 * optional logo. The browser sets the multipart boundary itself.
 */
export async function completeInstall(
  token: string,
  payload: InstallCompletePayload,
  logo: File | null,
): Promise<InstallCompleteResponse> {
  const form = new FormData()
  form.append('payload', new Blob([JSON.stringify(payload)], { type: 'application/json' }))
  if (logo !== null) {
    form.append('logo', logo, logo.name)
  }
  return apiRequest<InstallCompleteResponse>('/api/v1/install/complete', {
    method: 'POST',
    headers: { [SETUP_TOKEN_HEADER]: token },
    body: form,
    validate: isInstallCompleteResponse,
  })
}
