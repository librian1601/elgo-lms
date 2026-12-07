import { useQuery } from '@tanstack/react-query'
import type { UseQueryResult } from '@tanstack/react-query'
import type { components, operations, paths } from './generated/schema.d.ts'

export type ApiPath = keyof paths
export type HealthResponse = components['schemas']['HealthResponse']
export type HealthStatus = components['schemas']['HealthStatus']
export type DependencyStatus = components['schemas']['DependencyStatus']
export type GetHealthResponse =
  | operations['getHealth']['responses'][200]['content']['application/json']
  | operations['getHealth']['responses'][503]['content']['application/json']

export interface ApiProblem {
  readonly code: string
  readonly message: string
  readonly details?: Readonly<Record<string, string>>
}

export class ApiError extends Error {
  readonly status: number
  readonly code: string
  readonly details?: Readonly<Record<string, string>>

  constructor(
    status: number,
    code: string,
    message: string,
    details?: Readonly<Record<string, string>>,
  ) {
    super(message)
    this.name = 'ApiError'
    this.status = status
    this.code = code
    if (details !== undefined) {
      this.details = details
    }
  }
}

const DEFAULT_API_BASE_URL = 'http://localhost:8080'

function resolveApiBaseUrl(): string {
  const configured = import.meta.env.VITE_API_BASE_URL?.trim()
  const baseUrl = configured && configured.length > 0 ? configured : DEFAULT_API_BASE_URL
  return baseUrl.replace(/\/+$/, '')
}

export const API_BASE_URL: string = resolveApiBaseUrl()

function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === 'object' && value !== null && !Array.isArray(value)
}

function parseApiProblem(payload: unknown): ApiProblem | null {
  if (!isRecord(payload)) {
    return null
  }
  const code = payload['code']
  const message = payload['message']
  if (typeof code !== 'string' || typeof message !== 'string') {
    return null
  }

  const rawDetails = payload['details']
  let details: Record<string, string> | undefined
  if (isRecord(rawDetails)) {
    const parsed: Record<string, string> = {}
    for (const [key, value] of Object.entries(rawDetails)) {
      if (typeof value === 'string') {
        parsed[key] = value
      }
    }
    if (Object.keys(parsed).length > 0) {
      details = parsed
    }
  }

  return {
    code,
    message,
    ...(details !== undefined ? { details } : {}),
  }
}

function isHealthStatus(value: unknown): value is HealthStatus {
  return value === 'ok' || value === 'degraded'
}

function isDependencyStatus(value: unknown): value is DependencyStatus {
  return value === 'up' || value === 'down'
}

function isHealthResponse(value: unknown): value is GetHealthResponse {
  if (!isRecord(value)) {
    return false
  }
  return (
    isHealthStatus(value['status']) &&
    isDependencyStatus(value['database']) &&
    isDependencyStatus(value['redis']) &&
    typeof value['timestamp'] === 'string'
  )
}

export interface ApiRequestOptions<T> {
  readonly method?: 'GET' | 'POST' | 'PUT' | 'PATCH' | 'DELETE'
  readonly headers?: HeadersInit
  readonly body?: BodyInit | null
  readonly signal?: AbortSignal
  readonly acceptedStatuses?: readonly number[]
  readonly validate: (payload: unknown) => payload is T
}

async function readJsonSafely(response: Response): Promise<unknown> {
  const text = await response.text()
  if (text.trim().length === 0) {
    return null
  }
  try {
    return JSON.parse(text) as unknown
  } catch {
    return null
  }
}

export async function apiRequest<T>(
  path: ApiPath,
  options: ApiRequestOptions<T>,
): Promise<T> {
  const headers = new Headers(options.headers)
  if (!headers.has('Accept')) {
    headers.set('Accept', 'application/json')
  }
  if (
    options.body !== undefined &&
    options.body !== null &&
    !(options.body instanceof FormData) &&
    !headers.has('Content-Type')
  ) {
    headers.set('Content-Type', 'application/json')
  }

  const response = await fetch(`${API_BASE_URL}${path}`, {
    method: options.method ?? 'GET',
    headers,
    body: options.body,
    signal: options.signal,
  })

  const payload = await readJsonSafely(response)
  const isAccepted =
    options.acceptedStatuses !== undefined
      ? options.acceptedStatuses.includes(response.status)
      : response.ok

  if (!isAccepted) {
    const problem = parseApiProblem(payload)
    if (problem !== null) {
      throw new ApiError(response.status, problem.code, problem.message, problem.details)
    }
    throw new ApiError(
      response.status,
      'http_error',
      `Request failed with HTTP ${response.status}`,
    )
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

export const healthQueryKey = ['system', 'health'] as const

export async function getHealth(signal?: AbortSignal): Promise<HealthResponse> {
  return apiRequest<HealthResponse>('/api/v1/health', {
    method: 'GET',
    signal,
    acceptedStatuses: [200, 503],
    validate: isHealthResponse,
  })
}

export function useHealthQuery(): UseQueryResult<HealthResponse, Error> {
  return useQuery<HealthResponse, Error>({
    queryKey: healthQueryKey,
    queryFn: ({ signal }) => getHealth(signal),
    refetchInterval: 15_000,
    retry: false,
  })
}
