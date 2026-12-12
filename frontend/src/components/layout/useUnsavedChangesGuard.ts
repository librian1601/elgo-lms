import { useCallback, useEffect, useState } from 'react'

export interface UnsavedChangesGuard {
  /**
   * Runs `onLeave` at once when nothing would be lost; otherwise opens the
   * confirmation first, and runs it only if the user chooses to discard.
   */
  readonly confirmLeave: (onLeave: () => void) => void
  /** Whether the confirmation is open. */
  readonly isConfirming: boolean
  /** Closes the confirmation and keeps the user on the form. */
  readonly stay: () => void
  /** Closes the confirmation and runs the leave it was opened for. */
  readonly discard: () => void
}

/**
 * Protects a form with unsaved changes.
 *
 * Closing or reloading the tab triggers the browser's own warning. Leaving in
 * the app goes through `confirmLeave`, which the Back, breadcrumb and Cancel
 * controls of a form page call; render `UnsavedChangesDialog` with the state
 * this returns.
 *
 * The app uses `<BrowserRouter>`, not a data router, so `useBlocker` is not
 * available: links elsewhere in the shell and the browser's back button are
 * not intercepted.
 */
export function useUnsavedChangesGuard(isDirty: boolean): UnsavedChangesGuard {
  const [pendingLeave, setPendingLeave] = useState<(() => void) | null>(null)

  useEffect(() => {
    if (!isDirty) {
      return
    }
    const warn = (event: BeforeUnloadEvent): void => {
      event.preventDefault()
      // Older browsers show their prompt only when returnValue is set.
      event.returnValue = ''
    }
    window.addEventListener('beforeunload', warn)
    return () => {
      window.removeEventListener('beforeunload', warn)
    }
  }, [isDirty])

  const confirmLeave = useCallback(
    (onLeave: () => void) => {
      if (!isDirty) {
        onLeave()
        return
      }
      setPendingLeave(() => onLeave)
    },
    [isDirty],
  )

  const stay = useCallback(() => {
    setPendingLeave(null)
  }, [])

  const discard = useCallback(() => {
    setPendingLeave(null)
    pendingLeave?.()
  }, [pendingLeave])

  return { confirmLeave, isConfirming: pendingLeave !== null, stay, discard }
}
