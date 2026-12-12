import { create } from 'zustand'

export const EDIT_MODE_STORAGE_KEY = 'elgo-lms:edit-mode:v1'

export interface StorageLike {
  getItem: (key: string) => string | null
  setItem: (key: string, value: string) => void
  removeItem: (key: string) => void
}

/**
 * Page-scoped course metadata registered by course views so Edit Mode
 * visibility can enforce both capability and course ownership (`created_by`).
 */
export interface CourseEditContext {
  readonly courseId: string
  readonly createdBy: string
  readonly hasEditCapability: boolean
}

export interface EditModeActor {
  readonly id: string
  readonly capabilities: readonly string[]
}

/**
 * Decides whether the Edit Mode toggle may appear in the active view:
 * - Anonymous visitors: never.
 * - System administrators (`system:manage`): every page.
 * - Non-admin teachers / course creators: ONLY inside courses they created
 *   (`course.created_by === user.id`) where they hold an edit capability.
 * - Students: never.
 */
export function resolveCanEditHere(
  actor: EditModeActor | null,
  courseContext: CourseEditContext | null,
): boolean {
  if (actor === null) {
    return false
  }
  if (actor.capabilities.includes('system:manage')) {
    return true
  }
  if (courseContext === null) {
    return false
  }
  return courseContext.hasEditCapability && courseContext.createdBy === actor.id
}

function getBrowserStorage(): StorageLike | null {
  if (typeof globalThis === 'undefined' || !('localStorage' in globalThis)) {
    return null
  }
  try {
    return globalThis.localStorage
  } catch {
    return null
  }
}

export function readStoredEditMode(storage: StorageLike | null = getBrowserStorage()): boolean {
  if (storage === null) {
    return false
  }
  try {
    return storage.getItem(EDIT_MODE_STORAGE_KEY) === 'true'
  } catch {
    return false
  }
}

function persistEditMode(enabled: boolean, storage: StorageLike | null): void {
  if (storage === null) {
    return
  }
  try {
    if (enabled) {
      storage.setItem(EDIT_MODE_STORAGE_KEY, 'true')
    } else {
      storage.removeItem(EDIT_MODE_STORAGE_KEY)
    }
  } catch {
    // Ignore storage write errors in restricted browsing contexts.
  }
}

export interface EditModeStoreState {
  readonly enabled: boolean
  readonly courseContext: CourseEditContext | null
  readonly courseOwnerId: number | null
  setEnabled: (enabled: boolean) => void
  toggleEnabled: () => void
  registerCourseContext: (ownerId: number, context: CourseEditContext) => void
  clearCourseContext: (ownerId: number) => void
  reset: () => void
}

export function createEditModeStore(storage: StorageLike | null = getBrowserStorage()) {
  return create<EditModeStoreState>((set, get) => ({
    enabled: readStoredEditMode(storage),
    courseContext: null,
    courseOwnerId: null,

    setEnabled: (enabled) => {
      set({ enabled })
      persistEditMode(enabled, storage)
    },

    toggleEnabled: () => {
      get().setEnabled(!get().enabled)
    },

    registerCourseContext: (ownerId, context) => {
      set({ courseContext: context, courseOwnerId: ownerId })
    },

    clearCourseContext: (ownerId) => {
      if (get().courseOwnerId !== ownerId) {
        return
      }
      set({ courseContext: null, courseOwnerId: null })
    },

    reset: () => {
      set({ enabled: false, courseContext: null, courseOwnerId: null })
      persistEditMode(false, storage)
    },
  }))
}

export const useEditModeStore = createEditModeStore()

/** Resets the Edit Mode preference and clears localStorage on logout/session clear. */
export function resetEditMode(): void {
  useEditModeStore.getState().reset()
}
