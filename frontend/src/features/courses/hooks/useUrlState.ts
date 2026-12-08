import { useCallback, useEffect, useRef, useState } from 'react'
import { useSearchParams } from 'react-router'

const SEARCH_DEBOUNCE_MS = 300

/** Sets or clears query parameters without adding a history entry. */
export function useUpdateParams() {
  const [, setParams] = useSearchParams()
  return useCallback(
    (changes: Readonly<Record<string, string | null>>) => {
      setParams(
        (current) => {
          const next = new URLSearchParams(current)
          for (const [key, value] of Object.entries(changes)) {
            if (value === null || value === '') {
              next.delete(key)
            } else {
              next.set(key, value)
            }
          }
          return next
        },
        { replace: true },
      )
    },
    [setParams],
  )
}

/** The one-based `page` query parameter. */
export function usePageParam() {
  const [params] = useSearchParams()
  const update = useUpdateParams()
  const parsed = Number(params.get('page') ?? '1')
  const page = Number.isInteger(parsed) && parsed > 0 ? parsed : 1
  const setPage = (next: number) => update({ page: next > 1 ? String(next) : null })
  return [page, setPage] as const
}

/**
 * A search box backed by a query parameter. The box follows every keystroke;
 * the parameter, and so the request, follows after a pause.
 */
export function useSearchParamInput(name: string) {
  const [params] = useSearchParams()
  const update = useUpdateParams()
  const committed = params.get(name) ?? ''
  const [input, setInput] = useState(committed)
  const [seen, setSeen] = useState(committed)
  const timer = useRef<number | undefined>(undefined)

  // The router's updater sees the parameters of its own render, so a delayed
  // write must use the latest one or it would undo a filter changed meanwhile.
  const latestUpdate = useRef(update)
  useEffect(() => {
    latestUpdate.current = update
  }, [update])

  // Follow outside changes, such as the back button.
  if (committed !== seen) {
    setSeen(committed)
    setInput(committed)
  }

  useEffect(() => () => window.clearTimeout(timer.current), [])

  const onChange = (value: string) => {
    setInput(value)
    window.clearTimeout(timer.current)
    timer.current = window.setTimeout(
      () => latestUpdate.current({ [name]: value, page: null }),
      SEARCH_DEBOUNCE_MS,
    )
  }

  const clear = () => {
    window.clearTimeout(timer.current)
    setInput('')
  }

  return { input, committed, onChange, clear }
}
