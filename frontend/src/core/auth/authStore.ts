import { create } from 'zustand'
import type { MeResponse } from '../../api/types.ts'
import { clearLastCourse } from '../../features/courses/utils/lastCourse.ts'
import { resetEditMode } from '../editmode/editModeStore.ts'

function clearPerAccountBrowserState(): void {
  resetEditMode()
  clearLastCourse()
}

export type AuthStatus = 'booting' | 'authenticated' | 'unauthenticated'

/**
 * Codes with which the server refuses an account that may not sign in. They
 * are kept as the session notice so that the sign-in page can say why.
 */
export const SIGN_IN_REFUSAL_CODES = [
  'account_suspended',
  'login_disabled',
  'email_not_verified',
  'account_pending_approval',
  'account_rejected',
] as const
export type SignInRefusalCode = (typeof SIGN_IN_REFUSAL_CODES)[number]

/**
 * Stable notice codes passed through auth state and cross-tab broadcasts so
 * LoginPage renders every session notification in the active interface locale.
 */
export const SESSION_NOTICE_CODES = [
  'session_expired',
  'session_ended',
  'password_changed',
  ...SIGN_IN_REFUSAL_CODES,
] as const
export type SessionNoticeCode = (typeof SESSION_NOTICE_CODES)[number]

export interface AuthState {
  readonly status: AuthStatus
  readonly accessToken: string | null
  readonly expiresAt: number | null
  readonly lastRefreshedAt: number | null
  readonly user: MeResponse | null
  readonly sessionNotice: string | null

  setAccessToken: (accessToken: string, expiresIn: number, refreshedAt?: number) => void
  setSession: (accessToken: string, expiresIn: number, user: MeResponse, refreshedAt?: number) => void
  setUser: (user: MeResponse) => void
  /** Holds the session at the password change, as the server asked. */
  requirePasswordChange: () => void
  clearSession: (notice?: string) => void
  clearSessionNotice: () => void
  setStatus: (status: AuthStatus) => void
  hasCapability: (capability: string) => boolean
}

export const useAuthStore = create<AuthState>((set, get) => ({
  status: 'booting',
  accessToken: null,
  expiresAt: null,
  lastRefreshedAt: null,
  user: null,
  sessionNotice: null,

  setAccessToken: (accessToken, expiresIn, refreshedAt = Date.now()) => {
    set({
      accessToken,
      expiresAt: refreshedAt + expiresIn * 1000,
      lastRefreshedAt: refreshedAt,
    })
  },

  setSession: (accessToken, expiresIn, user, refreshedAt = Date.now()) => {
    const previousUserId = get().user?.id ?? null
    if (previousUserId !== null && previousUserId !== user.id) {
      clearPerAccountBrowserState()
    }
    set({
      status: 'authenticated',
      accessToken,
      expiresAt: refreshedAt + expiresIn * 1000,
      lastRefreshedAt: refreshedAt,
      user,
      sessionNotice: null,
    })
  },

  setUser: (user) => {
    const previousUserId = get().user?.id ?? null
    if (previousUserId !== null && previousUserId !== user.id) {
      clearPerAccountBrowserState()
    }
    set({
      status: 'authenticated',
      user,
    })
  },

  requirePasswordChange: () => {
    const user = get().user
    if (user !== null && !user.force_password_change) {
      set({ user: { ...user, force_password_change: true } })
    }
  },

  clearSession: (notice) => {
    clearPerAccountBrowserState()
    set({
      status: 'unauthenticated',
      accessToken: null,
      expiresAt: null,
      lastRefreshedAt: null,
      user: null,
      sessionNotice: notice ?? null,
    })
  },

  clearSessionNotice: () => {
    set({ sessionNotice: null })
  },

  setStatus: (status) => {
    set({ status })
  },

  hasCapability: (capability) => {
    const currentUser = get().user
    if (currentUser === null) {
      return false
    }
    return currentUser.capabilities.includes(capability)
  },
}))

export const ADMIN_HUB_CAPABILITIES: readonly string[] = Object.freeze([
  'system:manage',
  'user:manage',
  'cohort:manage',
  'category:manage',
  'role:assign',
])

/** Whether the signed-in user must change their password before anything else. */
export function useMustChangePassword(): boolean {
  return useAuthStore(
    (state) => state.status === 'authenticated' && state.user?.force_password_change === true,
  )
}

export function hasCapability(capability: string): boolean {
  return useAuthStore.getState().hasCapability(capability)
}

export function useHasCapability(capability: string): boolean {
  return useAuthStore((state) => state.user?.capabilities.includes(capability) ?? false)
}

export function useHasAnyCapability(capabilities: readonly string[]): boolean {
  return useAuthStore((state) => {
    const userCaps = state.user?.capabilities
    if (userCaps === undefined || userCaps.length === 0) {
      return false
    }
    return capabilities.some((capability) => userCaps.includes(capability))
  })
}
