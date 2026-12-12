import { useCallback, useState } from 'react'
import type { DraftChange, UserDraft } from '../utils/userDraft.ts'

/** The state of a user form, started from initial. */
export function useUserDraft(initial: UserDraft): readonly [UserDraft, DraftChange] {
  const [draft, setDraft] = useState(initial)
  const change = useCallback<DraftChange>((changes) => {
    setDraft((current) => ({
      ...current,
      ...(typeof changes === 'function' ? changes(current) : changes),
    }))
  }, [])
  return [draft, change] as const
}
