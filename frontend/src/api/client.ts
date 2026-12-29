import { useQuery } from '@tanstack/react-query'
import type { UseQueryResult } from '@tanstack/react-query'
import { useAuthStore } from '../core/auth/authStore.ts'
import { isPasswordChangeRequired } from '../core/auth/passwordChange.ts'
import {
  clearSessionAndBroadcast,
  refreshSessionSingleFlight,
} from '../core/auth/sessionManager.ts'
import {
  API_BASE_URL,
  ApiError,
  isHealthResponse,
  readJsonSafely,
  toApiError,
} from './types.ts'
import type { HealthResponse } from './types.ts'

export { API_BASE_URL, ApiError } from './types.ts'
export type {
  ApiPath,
  AssignRoleRequest,
  AuthMethod,
  AvatarUploadResponse,
  ChangePasswordRequest,
  ContextType,
  CreateUserRequest,
  CreateUserResponse,
  EmailVisibility,
  InterestList,
  UpdateAccountProfileRequest,
  UserProfile,
  DependencyStatus,
  GetHealthResponse,
  HealthResponse,
  HealthStatus,
  LoginRequest,
  MeResponse,
  ProblemDetail,
  Role,
  RoleAssignment,
  RoleList,
  SessionResponse,
  UpdateUserRequest,
  User,
  UserDetail,
  UserImportExecuteResponse,
  UserImportPreviewResponse,
  UserImportPreviewRow,
  UserImportPreviewStatus,
  UserImportResultRow,
  UserImportRowStatus,
  UserList,
} from './types.ts'

/**
 * Sends the app to the password change when the server held a request there,
 * such as after an administrator set the flag on an open session.
 */
function notePasswordChangeRequired(status: number, payload: unknown): void {
  if (isPasswordChangeRequired(status, payload)) {
    useAuthStore.getState().requirePasswordChange()
  }
}

export interface ApiRequestOptions<T> {
  readonly method?: 'GET' | 'POST' | 'PUT' | 'PATCH' | 'DELETE'
  readonly headers?: HeadersInit
  readonly body?: BodyInit | null
  readonly jsonBody?: unknown
  readonly signal?: AbortSignal
  readonly auth?: boolean
  readonly credentials?: RequestCredentials
  readonly acceptedStatuses?: readonly number[]
  readonly validate: (payload: unknown) => payload is T
}

async function executeFetch(
  path: string,
  options: {
    readonly method: string
    readonly headers: Headers
    readonly body: BodyInit | null | undefined
    readonly credentials: RequestCredentials | undefined
    readonly signal: AbortSignal | undefined
  },
): Promise<Response> {
  return fetch(`${API_BASE_URL}${path}`, {
    method: options.method,
    headers: options.headers,
    body: options.body,
    credentials: options.credentials,
    signal: options.signal,
  })
}

export async function apiRequest<T>(
  path: string,
  options: ApiRequestOptions<T>,
): Promise<T> {
  const isAuthEndpoint = path.startsWith('/api/v1/auth/')
  const requiresAuth = options.auth ?? false
  const credentials: RequestCredentials | undefined =
    options.credentials ?? (isAuthEndpoint ? 'include' : undefined)

  const body: BodyInit | null | undefined =
    options.jsonBody !== undefined ? JSON.stringify(options.jsonBody) : options.body

  const buildHeaders = (token: string | null): Headers => {
    const headers = new Headers(options.headers)
    if (!headers.has('Accept')) {
      headers.set('Accept', 'application/json')
    }
    if (
      body !== undefined &&
      body !== null &&
      !(body instanceof FormData) &&
      !headers.has('Content-Type')
    ) {
      headers.set('Content-Type', 'application/json')
    }
    if (requiresAuth && token !== null && !headers.has('Authorization')) {
      headers.set('Authorization', `Bearer ${token}`)
    }
    return headers
  }

  const initialToken = requiresAuth ? useAuthStore.getState().accessToken : null
  let response = await executeFetch(path, {
    method: options.method ?? 'GET',
    headers: buildHeaders(initialToken),
    body,
    credentials,
    signal: options.signal,
  })

  if (requiresAuth && response.status === 401) {
    // Attempt a single coordinated refresh; only 401 clears auth state.
    const nextToken = await refreshSessionSingleFlight(initialToken)
    response = await executeFetch(path, {
      method: options.method ?? 'GET',
      headers: buildHeaders(nextToken),
      body,
      credentials,
      signal: options.signal,
    })

    if (response.status === 401) {
      const retryPayload = await readJsonSafely(response)
      clearSessionAndBroadcast('session_ended')
      throw toApiError(response.status, retryPayload)
    }
  }

  const payload = await readJsonSafely(response)
  const isAccepted =
    options.acceptedStatuses !== undefined
      ? options.acceptedStatuses.includes(response.status)
      : response.ok

  if (!isAccepted) {
    if (requiresAuth) {
      notePasswordChangeRequired(response.status, payload)
    }
    throw toApiError(response.status, payload)
  }

  if (!options.validate(payload)) {
    throw new ApiError(
      response.status,
      'invalid_response',
      'Server returned an unexpected response payload.',
    )
  }

  return payload
}

export interface DownloadedFile {
  readonly blob: Blob
  /** The server's name for the file, when the response lets the page read it. */
  readonly filename: string | null
  /**
   * The response headers. Across origins the page reads only the CORS-safelisted
   * ones and those the API exposes, such as `X-Export-Skipped-Count`.
   */
  readonly headers: Headers
}

const FILENAME_STAR = /filename\*\s*=\s*UTF-8''([^;]+)/i
const FILENAME_PLAIN = /filename\s*=\s*"((?:[^"\\]|\\.)*)"|filename\s*=\s*([^;\s]+)/i

function filenameOf(disposition: string | null): string | null {
  if (disposition === null) {
    return null
  }
  const encoded = FILENAME_STAR.exec(disposition)?.[1]
  if (encoded !== undefined) {
    try {
      return decodeURIComponent(encoded.trim())
    } catch {
      // Fall through to the plain name.
    }
  }
  const plain = FILENAME_PLAIN.exec(disposition)
  const name = plain?.[1]?.replace(/\\(.)/g, '$1') ?? plain?.[2]
  return name === undefined || name === '' ? null : name
}

/**
 * Reads an authenticated file into memory, refreshing the session once as
 * apiRequest does. The token travels in a header, never in a link.
 */
export async function apiDownload(
  path: string,
  options: {
    readonly accept: string
    readonly method?: 'GET' | 'POST'
    /** Sent as the JSON body of a POST. */
    readonly jsonBody?: unknown
    readonly signal?: AbortSignal
  },
): Promise<DownloadedFile> {
  const body = options.jsonBody === undefined ? undefined : JSON.stringify(options.jsonBody)
  const request = (token: string | null): Promise<Response> => {
    const headers = new Headers({ Accept: options.accept })
    if (body !== undefined) {
      headers.set('Content-Type', 'application/json')
    }
    if (token !== null) {
      headers.set('Authorization', `Bearer ${token}`)
    }
    return executeFetch(path, {
      method: options.method ?? 'GET',
      headers,
      body,
      credentials: undefined,
      signal: options.signal,
    })
  }

  const initialToken = useAuthStore.getState().accessToken
  let response = await request(initialToken)
  if (response.status === 401) {
    response = await request(await refreshSessionSingleFlight(initialToken))
    if (response.status === 401) {
      const retryPayload = await readJsonSafely(response)
      clearSessionAndBroadcast('session_ended')
      throw toApiError(response.status, retryPayload)
    }
  }
  if (!response.ok) {
    const payload = await readJsonSafely(response)
    notePasswordChangeRequired(response.status, payload)
    throw toApiError(response.status, payload)
  }
  return {
    blob: await response.blob(),
    filename: filenameOf(response.headers.get('Content-Disposition')),
    headers: response.headers,
  }
}

export const healthQueryKey = ['system', 'health'] as const

export async function getHealth(signal?: AbortSignal): Promise<HealthResponse> {
  return apiRequest<HealthResponse>('/api/v1/health', {
    method: 'GET',
    signal,
    acceptedStatuses: [200, 503],
    validate: isHealthResponse,
  })
}

export interface UseHealthQueryOptions {
  readonly enabled?: boolean
}

export function useHealthQuery(
  options?: UseHealthQueryOptions,
): UseQueryResult<HealthResponse, Error> {
  return useQuery<HealthResponse, Error>({
    queryKey: healthQueryKey,
    queryFn: ({ signal }) => getHealth(signal),
    enabled: options?.enabled ?? true,
    refetchInterval: 15_000,
    retry: false,
  })
}
