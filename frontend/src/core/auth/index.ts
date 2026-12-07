export { hasCapability, useAuthStore, useHasCapability } from './authStore.ts'
export type { AuthState, AuthStatus } from './authStore.ts'
export {
  bootstrapAuth,
  clearSessionAndBroadcast,
  endSessionAfterSelfPasswordChange,
  ensureAuthChannel,
  loginWithCredentials,
  logoutSession,
  refreshCurrentUser,
  refreshSessionSingleFlight,
} from './sessionManager.ts'
