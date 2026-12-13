import { lazy } from 'react'
import type { ComponentType } from 'react'
import type { ActivityDetail, ActivityKind } from '../types.ts'

export interface ActivityRegistryViewProps {
  readonly activity: ActivityDetail
  readonly categoryId: string | undefined
}

const LazyActivityContentView = lazy(async () => {
  const module = await import('../components/ActivityContent.tsx')
  const Component: ComponentType<ActivityRegistryViewProps> = ({ activity }) => (
    <module.ActivityContent activity={activity} />
  )
  return { default: Component }
})

const LazyAssignmentActivityView = lazy(async () => {
  const module = await import('../components/AssignmentView.tsx')
  const Component: ComponentType<ActivityRegistryViewProps> = ({ activity, categoryId }) => (
    <module.AssignmentView
      assignmentId={activity.id}
      courseId={activity.course_id}
      categoryId={categoryId}
    />
  )
  return { default: Component }
})

const LazyQuizActivityView = lazy(async () => {
  const module = await import('../../quizzes/components/QuizView.tsx')
  const Component: ComponentType<ActivityRegistryViewProps> = ({ activity, categoryId }) => (
    <module.QuizView
      quizId={activity.id}
      courseId={activity.course_id}
      categoryId={categoryId}
    />
  )
  return { default: Component }
})

const VIEW_BY_KIND: Readonly<Record<ActivityKind, ComponentType<ActivityRegistryViewProps>>> = {
  page: LazyActivityContentView,
  resource: LazyActivityContentView,
  assignment: LazyAssignmentActivityView,
  quiz: LazyQuizActivityView,
}

/**
 * Dispatches an activity's body viewer via the frontend Activity Registry so
 * each module loads lazily in its own chunk.
 */
export function ActivityRegistryView({ activity, categoryId }: ActivityRegistryViewProps) {
  const View = VIEW_BY_KIND[activity.kind]
  return <View activity={activity} categoryId={categoryId} />
}
