import { create } from 'zustand'
import { ApiError } from '../../api/types.ts'

/** Address of the web installer, served while the backend is in Setup Mode. */
export const INSTALL_PATH = '/install'

/**
 * Error code of the 503 every API route but the installer's answers while the
 * backend is not installed yet (Setup Mode).
 */
export const SETUP_REQUIRED_CODE = 'setup_required'

export function isSetupRequiredError(error: unknown): boolean {
  return error instanceof ApiError && error.status === 503 && error.code === SETUP_REQUIRED_CODE
}

interface SetupModeState {
  /** The backend said it is not installed: every page but the installer is pointless. */
  readonly setupRequired: boolean
  readonly markSetupRequired: () => void
}

export const useSetupModeStore = create<SetupModeState>()((set) => ({
  setupRequired: false,
  markSetupRequired: () => set({ setupRequired: true }),
}))

/** Records Setup Mode when error says so; the router then opens the installer. */
export function reportSetupRequired(error: unknown): void {
  if (isSetupRequiredError(error)) {
    useSetupModeStore.getState().markSetupRequired()
  }
}

/**
 * Retry policy for queries: a backend in Setup Mode will not change its answer,
 * so setup_required fails at once and the installer opens without delay.
 */
export function retryUnlessSetupRequired(limit: number) {
  return (failureCount: number, error: unknown): boolean =>
    !isSetupRequiredError(error) && failureCount < limit
}
