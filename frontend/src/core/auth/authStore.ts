import { create } from 'zustand'
import type { MeResponse } from '../../api/types.ts'
import { resetEditMode } from '../editmode/editModeStore.ts'

export type AuthStatus = 'booting' | 'authenticated' | 'unauthenticated'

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
    set({
      status: 'authenticated',
      user,
    })
  },

  clearSession: (notice) => {
    resetEditMode()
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
  'category:manage',
  'role:assign',
])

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
