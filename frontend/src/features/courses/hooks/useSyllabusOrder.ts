import { useMutation, useQueryClient } from '@tanstack/react-query'
import { useState } from 'react'
import { optimisticOrderOptions } from '../../../shared/dnd/optimisticChanges.ts'
import { moveActivity } from '../../activities/api.ts'
import { activityKeys } from '../../activities/hooks/useActivityQueries.ts'
import type { Activity, ActivityList } from '../../activities/types.ts'
import { reorderSections } from '../api.ts'
import type { CourseDetail, SectionList } from '../types.ts'
import { applyActivityMove, applySectionOrder, toMoveRequest } from '../utils/syllabus.ts'
import type { ActivityMove } from '../utils/syllabus.ts'
import { courseKeys } from './useCourseQueries.ts'

export interface SyllabusOrderFailure {
  readonly kind: 'section' | 'activity'
  readonly error: Error
}

export interface SyllabusOrder {
  /** The last change that was undone, until the next one or its dismissal. */
  readonly failure: SyllabusOrderFailure | null
  readonly dismissFailure: () => void
  readonly reorderSections: (sectionIds: readonly string[]) => void
  readonly moveActivity: (move: ActivityMove) => void
}

/** Changes the order of a course at once, and undoes what the server refuses. */
export function useSyllabusOrder(courseId: string): SyllabusOrder {
  const client = useQueryClient()
  const [failure, setFailure] = useState<SyllabusOrderFailure | null>(null)
  // Made once: they hold the changes that are still on their way.
  const [options] = useState(() => ({
    sections: optimisticOrderOptions<CourseDetail, readonly string[], SectionList>(client, {
      queryKey: courseKeys.detail(courseId),
      apply: applySectionOrder,
      mutationFn: (sectionIds) => reorderSections(courseId, { section_ids: [...sectionIds] }),
      onRolledBack: (error) => setFailure({ kind: 'section', error }),
    }),
    activities: optimisticOrderOptions<ActivityList, ActivityMove, Activity>(client, {
      queryKey: activityKeys.list(courseId),
      apply: applyActivityMove,
      mutationFn: (move) => moveActivity(move.activityId, toMoveRequest(move)),
      onRolledBack: (error) => setFailure({ kind: 'activity', error }),
    }),
  }))
  const sections = useMutation(options.sections)
  const activities = useMutation(options.activities)

  return {
    failure,
    dismissFailure: () => setFailure(null),
    reorderSections: (sectionIds) => {
      setFailure(null)
      sections.mutate(sectionIds)
    },
    moveActivity: (move) => {
      setFailure(null)
      activities.mutate(move)
    },
  }
}
