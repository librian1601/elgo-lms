import { useCallback, useEffect } from 'react'
import { useBlocker } from 'react-router'
import type { BlockerFunction } from 'react-router'

export interface UnsavedChangesGuard {
  /** Whether a navigation is held while the user decides. */
  readonly isConfirming: boolean
  /** Cancels the held navigation and keeps the user on the form. */
  readonly stay: () => void
  /** Lets the held navigation go on, dropping the changes. */
  readonly discard: () => void
}

/**
 * Set by a form page that leaves on its own after a successful save, so its
 * guard lets that one navigation through although the form still holds the
 * values it just saved. The router asks the guard once per navigation, which
 * consumes it.
 */
let releasedNavigation = false

/** Lets the next in-app navigation pass the unsaved changes guard once. */
export function releaseUnsavedChangesGuard(): void {
  releasedNavigation = true
}

/**
 * Protects a form with unsaved changes.
 *
 * While the form is dirty, every in-app navigation that would leave it is held
 * by the router (`useBlocker`): links in the top bar and sidebars, breadcrumbs,
 * Back and Cancel, and the browser's back and forward buttons. Render
 * `UnsavedChangesDialog` with the state this returns to let the user decide.
 * Closing or reloading the tab triggers the browser's own warning instead.
 */
export function useUnsavedChangesGuard(isDirty: boolean): UnsavedChangesGuard {
  // A release left over by a page that never navigated must not open this one.
  useEffect(() => {
    releasedNavigation = false
  }, [])

  const shouldBlock = useCallback<BlockerFunction>(
    ({ currentLocation, nextLocation }) => {
      if (releasedNavigation) {
        releasedNavigation = false
        return false
      }
      return (
        isDirty &&
        (currentLocation.pathname !== nextLocation.pathname ||
          currentLocation.search !== nextLocation.search)
      )
    },
    [isDirty],
  )
  const blocker = useBlocker(shouldBlock)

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

  const stay = useCallback(() => {
    blocker.reset?.()
  }, [blocker])

  const discard = useCallback(() => {
    blocker.proceed?.()
  }, [blocker])

  return { isConfirming: blocker.state === 'blocked', stay, discard }
}
