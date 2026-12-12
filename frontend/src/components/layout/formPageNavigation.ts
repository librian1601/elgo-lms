import { useCallback, useEffect, useRef } from 'react'
import { useLocation, useNavigate } from 'react-router'
import { releaseUnsavedChangesGuard } from './useUnsavedChangesGuard.ts'

/** History state a link to a form page carries, so the form can return there. */
export interface ReturnToState {
  readonly returnTo: string
}

/** The state for a link to a form page: the current path, query included. */
export function useReturnToState(): ReturnToState {
  const { pathname, search } = useLocation()
  return { returnTo: `${pathname}${search}` }
}

/** Only an in-app path is followed; anything else falls back to the default. */
function readReturnTo(state: unknown): string | null {
  if (typeof state !== 'object' || state === null || !('returnTo' in state)) {
    return null
  }
  const value = state.returnTo
  return typeof value === 'string' && value.startsWith('/') && !value.startsWith('//')
    ? value
    : null
}

function pathnameOf(path: string): string {
  const end = path.search(/[?#]/)
  return end === -1 ? path : path.slice(0, end)
}

export interface FormPageNavigation {
  /** Where Back and Cancel lead: the page the form was opened from, else the fallback. */
  readonly backTo: string
  /**
   * Returns to `backTo`, stepping back in history when the form was opened in
   * the app. The unsaved changes guard still asks first when the form is dirty.
   */
  readonly leave: () => void
  /**
   * Shows `target` after a save, past the unsaved changes guard. When the form
   * was opened from that same screen, it steps back instead, so the tab,
   * filter and page are kept.
   */
  readonly finish: (target: string) => void
}

export function useFormPageNavigation(fallback: string): FormPageNavigation {
  const location = useLocation()
  const navigate = useNavigate()
  const returnTo = readReturnTo(location.state)
  // A save that ends after the user left anyway must not pull them back.
  const mounted = useRef(true)

  useEffect(() => {
    mounted.current = true
    return () => {
      mounted.current = false
    }
  }, [])

  const leave = useCallback(() => {
    if (!mounted.current) {
      return
    }
    if (returnTo !== null) {
      void navigate(-1)
    } else {
      void navigate(fallback, { replace: true })
    }
  }, [fallback, navigate, returnTo])

  const finish = useCallback(
    (target: string) => {
      if (!mounted.current) {
        return
      }
      releaseUnsavedChangesGuard()
      if (returnTo !== null && pathnameOf(returnTo) === pathnameOf(target)) {
        void navigate(-1)
      } else {
        void navigate(target, { replace: true })
      }
    },
    [navigate, returnTo],
  )

  return { backTo: returnTo ?? fallback, leave, finish }
}
