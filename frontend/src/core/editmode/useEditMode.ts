import { useEffect } from 'react'
import { useAuthStore } from '../auth/authStore.ts'
import { resolveCanEditHere, useEditModeStore } from './editModeStore.ts'
import type { CourseEditContext } from './editModeStore.ts'

let nextCourseContextOwnerId = 1

export interface EditModeValue {
  readonly enabled: boolean
  readonly canEditHere: boolean
  readonly effectiveEditMode: boolean
  readonly setEnabled: (enabled: boolean) => void
  readonly toggleEnabled: () => void
}

/**
 * Returns the resolved Edit Mode state for the current user and page context.
 * UI authoring controls MUST check `effectiveEditMode` (never `enabled` alone).
 */
export function useEditMode(): EditModeValue {
  const status = useAuthStore((state) => state.status)
  const user = useAuthStore((state) => state.user)
  const enabled = useEditModeStore((state) => state.enabled)
  const courseContext = useEditModeStore((state) => state.courseContext)
  const setEnabled = useEditModeStore((state) => state.setEnabled)
  const toggleEnabled = useEditModeStore((state) => state.toggleEnabled)

  const actor = status === 'authenticated' ? user : null
  const canEditHere = resolveCanEditHere(actor, courseContext)
  const effectiveEditMode = enabled && canEditHere

  return {
    enabled,
    canEditHere,
    effectiveEditMode,
    setEnabled,
    toggleEnabled,
  }
}

/**
 * Registers the active course's ownership and edit capability while a course
 * page is mounted, and clears it on unmount without clobbering a newer mount.
 */
export function useRegisterCourseEditContext(context: CourseEditContext | null): void {
  const courseId = context?.courseId ?? null
  const createdBy = context?.createdBy ?? null
  const hasEditCapability = context?.hasEditCapability ?? false

  useEffect(() => {
    if (courseId === null || createdBy === null) {
      return
    }
    const ownerId = nextCourseContextOwnerId++
    useEditModeStore.getState().registerCourseContext(ownerId, {
      courseId,
      createdBy,
      hasEditCapability,
    })
    return () => {
      useEditModeStore.getState().clearCourseContext(ownerId)
    }
  }, [courseId, createdBy, hasEditCapability])
}
