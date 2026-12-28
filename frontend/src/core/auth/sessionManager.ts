import { queryClient } from '../../api/queryClient.ts'
import {
  API_BASE_URL,
  ApiError,
  isMeResponse,
  isRecord,
  isSessionResponse,
  readJsonSafely,
  toApiError,
} from '../../api/types.ts'
import type { LdapLoginRequest, LoginRequest, MeResponse, SessionResponse } from '../../api/types.ts'
import { clearLastCourse } from '../../features/courses/utils/lastCourse.ts'
import { resetEditMode } from '../editmode/editModeStore.ts'
import { preloadLocaleDictionary } from '../i18n/translator.ts'
import { reportSetupRequired } from '../setup/setupMode.ts'
import { SIGN_IN_REFUSAL_CODES, useAuthStore } from './authStore.ts'
import type { SignInRefusalCode } from './authStore.ts'

/**
 * Purges per-account client state and all cached TanStack Query entries when
 * signing out or switching to a different account, while keeping global
 * non-user browser preferences (theme mode, public theme/site caches, UI layout).
 */
function clearPerAccountCaches(): void {
  resetEditMode()
  clearLastCourse()
  queryClient.clear()
}

function refusalOf(error: ApiError): SignInRefusalCode | undefined {
  return SIGN_IN_REFUSAL_CODES.find((code) => code === error.code)
}

const AUTH_CHANNEL_NAME = 'elgo-lms:auth'
const REFRESH_LOCK_NAME = 'elgo-lms:auth-refresh'
const RECENT_REFRESH_WINDOW_MS = 5_000
const BROADCAST_SETTLE_DELAY_MS = 25

type AuthBroadcastMessage =
  | {
      readonly type: 'session_refreshed'
      readonly accessToken: string
      readonly expiresIn: number
      readonly refreshedAt: number
    }
  | {
      readonly type: 'session_logged_in'
      readonly accessToken: string
      readonly expiresIn: number
      readonly refreshedAt: number
    }
  | {
      readonly type: 'session_cleared'
      readonly clearedAt: number
      readonly notice?: string
    }

let authChannel: BroadcastChannel | null = null
let channelInitialized = false
let inFlightRefresh: Promise<string> | null = null
let inFlightBootstrap: Promise<void> | null = null
let lastRemoteClearedAt = 0

function parseBroadcastMessage(raw: unknown): AuthBroadcastMessage | null {
  if (!isRecord(raw)) {
    return null
  }
  const type = raw['type']
  if (type === 'session_refreshed' || type === 'session_logged_in') {
    const accessToken = raw['accessToken']
    const expiresIn = raw['expiresIn']
    const refreshedAt = raw['refreshedAt']
    if (
      typeof accessToken === 'string' &&
      typeof expiresIn === 'number' &&
      typeof refreshedAt === 'number'
    ) {
      return { type, accessToken, expiresIn, refreshedAt }
    }
    return null
  }
  if (type === 'session_cleared') {
    const clearedAt = raw['clearedAt']
    const notice = raw['notice']
    if (typeof clearedAt === 'number' && (notice === undefined || typeof notice === 'string')) {
      return {
        type,
        clearedAt,
        ...(notice !== undefined ? { notice } : {}),
      }
    }
  }
  return null
}

function broadcast(message: AuthBroadcastMessage): void {
  ensureAuthChannel()
  if (authChannel === null) {
    return
  }
  try {
    authChannel.postMessage(message)
  } catch {
    // Ignore broadcast failures if the channel is closed.
  }
}

function delay(ms: number): Promise<void> {
  return new Promise((resolve) => {
    window.setTimeout(resolve, ms)
  })
}

async function fetchMeWithToken(accessToken: string, signal?: AbortSignal): Promise<MeResponse> {
  const response = await fetch(`${API_BASE_URL}/api/v1/auth/me`, {
    method: 'GET',
    credentials: 'include',
    headers: {
      Accept: 'application/json',
      Authorization: `Bearer ${accessToken}`,
    },
    signal,
  })
  const payload = await readJsonSafely(response)
  if (!response.ok) {
    throw toApiError(response.status, payload)
  }
  if (!isMeResponse(payload)) {
    throw new ApiError(
      response.status,
      'invalid_response',
      'Server returned an unexpected profile payload.',
    )
  }
  return payload
}

async function performRefreshRequest(): Promise<SessionResponse> {
  const response = await fetch(`${API_BASE_URL}/api/v1/auth/refresh`, {
    method: 'POST',
    credentials: 'include',
    headers: {
      Accept: 'application/json',
    },
  })
  const payload = await readJsonSafely(response)
  if (!response.ok) {
    throw toApiError(response.status, payload)
  }
  if (!isSessionResponse(payload)) {
    throw new ApiError(
      response.status,
      'invalid_response',
      'Server returned an unexpected session payload.',
    )
  }
  return payload
}

export function ensureAuthChannel(): void {
  if (channelInitialized) {
    return
  }
  channelInitialized = true
  if (typeof window === 'undefined' || typeof BroadcastChannel === 'undefined') {
    return
  }

  const channel = new BroadcastChannel(AUTH_CHANNEL_NAME)
  channel.onmessage = (event: MessageEvent<unknown>) => {
    const message = parseBroadcastMessage(event.data)
    if (message === null) {
      return
    }

    const store = useAuthStore.getState()
    if (message.type === 'session_refreshed') {
      store.setAccessToken(message.accessToken, message.expiresIn, message.refreshedAt)
      return
    }

    if (message.type === 'session_logged_in') {
      const previousUserId = store.user?.id ?? null
      store.setAccessToken(message.accessToken, message.expiresIn, message.refreshedAt)
      void fetchMeWithToken(message.accessToken)
        .then(async (me) => {
          if (me.preferred_language !== undefined) {
            await preloadLocaleDictionary(me.preferred_language).catch(() => undefined)
          }
          if (previousUserId !== me.id) {
            clearPerAccountCaches()
          } else {
            queryClient.clear()
          }
          useAuthStore.getState().setSession(
            message.accessToken,
            message.expiresIn,
            me,
            message.refreshedAt,
          )
        })
        .catch(() => {
          // Leave existing state intact if the background profile sync fails.
        })
      return
    }

    if (message.type === 'session_cleared') {
      lastRemoteClearedAt = message.clearedAt
      store.clearSession(message.notice)
      queryClient.clear()
    }
  }
  authChannel = channel
}

async function withCrossTabRefreshLock<T>(task: () => Promise<T>): Promise<T> {
  if (typeof navigator !== 'undefined' && navigator.locks !== undefined) {
    return navigator.locks.request(REFRESH_LOCK_NAME, task)
  }
  return task()
}

/**
 * Refreshes the access token using strict single-flight coordination within
 * this tab and across same-origin tabs via Web Locks + BroadcastChannel.
 *
 * Only clears auth state on HTTP 401; transient 5xx or network failures leave
 * the in-memory session untouched.
 */
export async function refreshSessionSingleFlight(failedAccessToken: string | null): Promise<string> {
  ensureAuthChannel()

  if (inFlightRefresh !== null) {
    return inFlightRefresh
  }

  const attemptStartedAt = Date.now()
  const promise = withCrossTabRefreshLock(async () => {
    const current = useAuthStore.getState()

    // Another tab already rotated the token while we waited for the lock.
    if (
      failedAccessToken !== null &&
      current.accessToken !== null &&
      current.accessToken !== failedAccessToken
    ) {
      return current.accessToken
    }

    // During boot, another tab may have just refreshed moments ago.
    if (
      failedAccessToken === null &&
      current.accessToken !== null &&
      current.lastRefreshedAt !== null &&
      Date.now() - current.lastRefreshedAt < RECENT_REFRESH_WINDOW_MS
    ) {
      return current.accessToken
    }

    // Another tab just confirmed the session is revoked/expired.
    if (lastRemoteClearedAt >= attemptStartedAt) {
      throw new ApiError(401, 'session_expired', 'session_expired')
    }

    try {
      const session = await performRefreshRequest()
      const refreshedAt = Date.now()
      useAuthStore.getState().setAccessToken(session.access_token, session.expires_in, refreshedAt)
      broadcast({
        type: 'session_refreshed',
        accessToken: session.access_token,
        expiresIn: session.expires_in,
        refreshedAt,
      })
      // Allow queued sibling tabs to receive the BroadcastChannel message
      // before the Web Lock releases.
      await delay(BROADCAST_SETTLE_DELAY_MS)
      return session.access_token
    } catch (error: unknown) {
      if (error instanceof ApiError && error.status === 401) {
        const clearedAt = Date.now()
        const hadSession =
          useAuthStore.getState().user !== null || useAuthStore.getState().accessToken !== null
        const notice = hadSession ? (refusalOf(error) ?? 'session_expired') : undefined
        useAuthStore.getState().clearSession(notice)
        if (hadSession) {
          queryClient.clear()
          broadcast({
            type: 'session_cleared',
            clearedAt,
            ...(notice !== undefined ? { notice } : {}),
          })
          await delay(BROADCAST_SETTLE_DELAY_MS)
        }
      }
      throw error
    }
  }).finally(() => {
    inFlightRefresh = null
  })

  inFlightRefresh = promise
  return promise
}

/**
 * Silently attempts to restore an existing cookie-backed session on app boot.
 * Idempotent under React StrictMode double-mounts.
 */
export function bootstrapAuth(): Promise<void> {
  ensureAuthChannel()

  const state = useAuthStore.getState()
  if (state.status === 'authenticated' && state.user !== null) {
    return Promise.resolve()
  }

  if (inFlightBootstrap !== null) {
    return inFlightBootstrap
  }

  inFlightBootstrap = (async () => {
    try {
      const accessToken = await refreshSessionSingleFlight(null)
      const me = await fetchMeWithToken(accessToken)
      if (me.preferred_language !== undefined) {
        await preloadLocaleDictionary(me.preferred_language).catch(() => undefined)
      }
      const refreshed = useAuthStore.getState()
      const previousUserId = refreshed.user?.id ?? null
      if (previousUserId !== null && previousUserId !== me.id) {
        clearPerAccountCaches()
      }
      const expiresInSeconds =
        refreshed.expiresAt !== null
          ? Math.max(0, Math.round((refreshed.expiresAt - Date.now()) / 1000))
          : 900
      useAuthStore
        .getState()
        .setSession(accessToken, expiresInSeconds, me, refreshed.lastRefreshedAt ?? Date.now())
    } catch (error: unknown) {
      if (error instanceof ApiError && error.status === 401) {
        const hadSession =
          useAuthStore.getState().user !== null || useAuthStore.getState().accessToken !== null
        useAuthStore.getState().clearSession()
        if (hadSession) {
          queryClient.clear()
        }
      } else {
        // Backend unreachable or 5xx during cold boot: allow login view without crashing.
        // A backend in Setup Mode sends the router to the web installer.
        reportSetupRequired(error)
        useAuthStore.getState().setStatus('unauthenticated')
      }
    }
  })()

  return inFlightBootstrap
}

export async function loginWithCredentials(input: LoginRequest): Promise<MeResponse> {
  ensureAuthChannel()

  const response = await fetch(`${API_BASE_URL}/api/v1/auth/login`, {
    method: 'POST',
    credentials: 'include',
    headers: {
      Accept: 'application/json',
      'Content-Type': 'application/json',
    },
    body: JSON.stringify(input),
  })
  const payload = await readJsonSafely(response)
  if (!response.ok) {
    throw toApiError(response.status, payload)
  }
  if (!isSessionResponse(payload)) {
    throw new ApiError(
      response.status,
      'invalid_response',
      'Server returned an unexpected login response.',
    )
  }

  return adoptSession(payload)
}

export async function loginWithLdap(input: LdapLoginRequest): Promise<MeResponse> {
  ensureAuthChannel()

  const response = await fetch(`${API_BASE_URL}/api/v1/auth/ldap/login`, {
    method: 'POST',
    credentials: 'include',
    headers: {
      Accept: 'application/json',
      'Content-Type': 'application/json',
    },
    body: JSON.stringify(input),
  })
  const payload = await readJsonSafely(response)
  if (!response.ok) {
    throw toApiError(response.status, payload)
  }
  if (!isSessionResponse(payload)) {
    throw new ApiError(
      response.status,
      'invalid_response',
      'Server returned an unexpected login response.',
    )
  }

  return adoptSession(payload)
}

/**
 * Makes session the current one in every tab: after signing in, and after a
 * password change, which ends all other sessions and opens this one.
 */
export async function adoptSession(session: SessionResponse): Promise<MeResponse> {
  ensureAuthChannel()
  const startedAt = Date.now()
  const previousUserId = useAuthStore.getState().user?.id ?? null
  const me = await fetchMeWithToken(session.access_token)
  if (me.preferred_language !== undefined) {
    await preloadLocaleDictionary(me.preferred_language).catch(() => undefined)
  }
  // Clear prior account caches BEFORE committing the new session so components
  // mounting or re-rendering for the new user never glimpse the previous user's
  // TanStack Query data (even with keepPreviousData) or per-user localStorage state.
  if (previousUserId !== me.id) {
    clearPerAccountCaches()
  } else {
    queryClient.clear()
  }
  useAuthStore.getState().setSession(session.access_token, session.expires_in, me, startedAt)
  broadcast({
    type: 'session_logged_in',
    accessToken: session.access_token,
    expiresIn: session.expires_in,
    refreshedAt: startedAt,
  })
  return me
}

/**
 * Finishes a sign-in that left only the refresh cookie behind, as Google's does,
 * on the page load that follows it. Restoring the session at boot fetches it;
 * this adds what a new sign-in needs beyond that: nothing of whoever used this
 * browser before stays, and the other tabs learn that the account may differ.
 */
export async function adoptCookieSession(): Promise<void> {
  resetEditMode()
  clearLastCourse()
  await bootstrapAuth()

  const { status, accessToken, expiresAt, lastRefreshedAt } = useAuthStore.getState()
  if (status !== 'authenticated' || accessToken === null || expiresAt === null) {
    return
  }
  broadcast({
    type: 'session_logged_in',
    accessToken,
    expiresIn: Math.max(0, Math.round((expiresAt - Date.now()) / 1000)),
    refreshedAt: lastRefreshedAt ?? Date.now(),
  })
}

export async function refreshCurrentUser(): Promise<MeResponse | null> {
  const token = useAuthStore.getState().accessToken
  if (token === null) {
    return null
  }
  const me = await fetchMeWithToken(token)
  useAuthStore.getState().setUser(me)
  return me
}

export function clearSessionAndBroadcast(notice?: string): void {
  ensureAuthChannel()
  const clearedAt = Date.now()
  useAuthStore.getState().clearSession(notice)
  queryClient.clear()
  broadcast({
    type: 'session_cleared',
    clearedAt,
    ...(notice !== undefined ? { notice } : {}),
  })
}

export async function logoutSession(notice?: string): Promise<void> {
  ensureAuthChannel()
  try {
    await fetch(`${API_BASE_URL}/api/v1/auth/logout`, {
      method: 'POST',
      credentials: 'include',
      headers: {
        Accept: 'application/json',
      },
    })
  } catch {
    // Best-effort server logout; always clear local in-memory state.
  }

  clearSessionAndBroadcast(notice)
}

export async function endSessionAfterSelfPasswordChange(): Promise<void> {
  await logoutSession('password_changed')
}
