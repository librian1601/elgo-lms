import { useState } from 'react'
import { useI18n } from '../../../core/i18n/index.ts'
import { useCompletionMutations } from '../../completion/hooks/useCompletionQueries.ts'
import type { CourseActivityCompletion } from '../../completion/types.ts'

export interface ManualCompletion {
  /** The activity whose mark is being saved. */
  readonly togglingId: string | null
  readonly error: string | null
  readonly toggle: (item: CourseActivityCompletion) => void
}

/** Lets participants mark activities as done themselves. */
export function useManualCompletion(courseId: string): ManualCompletion {
  const { t } = useI18n()
  const { setManual } = useCompletionMutations(courseId)
  const [togglingId, setTogglingId] = useState<string | null>(null)
  const [error, setError] = useState<string | null>(null)

  const toggle = async (item: CourseActivityCompletion): Promise<void> => {
    setError(null)
    setTogglingId(item.activity_id)
    try {
      await setManual.mutateAsync({
        activityId: item.activity_id,
        status: item.status === 'completed' ? 'incomplete' : 'completed',
      })
    } catch {
      setError(t('completion.toggleError'))
    } finally {
      setTogglingId((current) => (current === item.activity_id ? null : current))
    }
  }

  return { togglingId, error, toggle: (item) => void toggle(item) }
}
