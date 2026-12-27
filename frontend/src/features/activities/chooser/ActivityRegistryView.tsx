import { lazy } from 'react'
import type { ComponentType, ReactNode } from 'react'
import type { ActivityHeaderSlots } from '../components/ActivityHeaderCard.tsx'
import type { ActivityDetail, ActivityKind } from '../types.ts'

export interface ActivityRegistryViewProps {
  readonly activity: ActivityDetail
  readonly categoryId: string | undefined
  readonly courseMaxUploadBytes?: number
  readonly canManage?: boolean
  readonly effectiveEditMode?: boolean
  readonly renderHeader?: (slots?: ActivityHeaderSlots) => ReactNode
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
  const Component: ComponentType<ActivityRegistryViewProps> = ({
    activity,
    categoryId,
    renderHeader,
  }) => (
    <module.QuizView
      quizId={activity.id}
      courseId={activity.course_id}
      categoryId={categoryId}
      renderHeader={renderHeader}
    />
  )
  return { default: Component }
})

const LazyFolderActivityView = lazy(async () => {
  const module = await import('../components/FolderView.tsx')
  const Component: ComponentType<ActivityRegistryViewProps> = ({
    activity,
    courseMaxUploadBytes,
    canManage = false,
    effectiveEditMode = false,
  }) => (
    <module.FolderView
      activityId={activity.id}
      activityTitle={activity.title}
      initialFiles={activity.folder_files}
      courseMaxUploadBytes={courseMaxUploadBytes}
      canManage={canManage}
      effectiveEditMode={effectiveEditMode}
    />
  )
  return { default: Component }
})

const LazyBookActivityView = lazy(async () => {
  const module = await import('../components/BookView.tsx')
  const Component: ComponentType<ActivityRegistryViewProps> = ({
    activity,
    canManage = false,
    effectiveEditMode = false,
  }) => (
    <module.BookView
      courseId={activity.course_id}
      activityId={activity.id}
      initialChapters={activity.book_chapters}
      canManage={canManage}
      effectiveEditMode={effectiveEditMode}
    />
  )
  return { default: Component }
})

const LazyForumActivityView = lazy(async () => {
  const module = await import('../components/ForumView.tsx')
  const Component: ComponentType<ActivityRegistryViewProps> = ({ activity }) => (
    <module.ForumView courseId={activity.course_id} activityId={activity.id} />
  )
  return { default: Component }
})

const LazyChoiceActivityView = lazy(async () => {
  const module = await import('../components/ChoiceView.tsx')
  const Component: ComponentType<ActivityRegistryViewProps> = ({ activity }) => (
    <module.ChoiceView courseId={activity.course_id} activityId={activity.id} />
  )
  return { default: Component }
})

const LazyAttendanceActivityView = lazy(async () => {
  const module = await import('../components/AttendanceView.tsx')
  const Component: ComponentType<ActivityRegistryViewProps> = ({ activity }) => (
    <module.AttendanceView courseId={activity.course_id} activityId={activity.id} />
  )
  return { default: Component }
})

const LazyFeedbackActivityView = lazy(async () => {
  const module = await import('../components/FeedbackView.tsx')
  const Component: ComponentType<ActivityRegistryViewProps> = ({ activity }) => (
    <module.FeedbackView courseId={activity.course_id} activityId={activity.id} />
  )
  return { default: Component }
})

const LazyGlossaryActivityView = lazy(async () => {
  const module = await import('../components/GlossaryView.tsx')
  const Component: ComponentType<ActivityRegistryViewProps> = ({ activity }) => (
    <module.GlossaryView courseId={activity.course_id} activityId={activity.id} />
  )
  return { default: Component }
})

const LazyStickyNotesActivityView = lazy(async () => {
  const module = await import('../components/StickyNotesView.tsx')
  const Component: ComponentType<ActivityRegistryViewProps> = ({ activity }) => (
    <module.StickyNotesView courseId={activity.course_id} activityId={activity.id} />
  )
  return { default: Component }
})

const LazyLessonActivityView = lazy(async () => {
  const module = await import('../components/LessonView.tsx')
  const Component: ComponentType<ActivityRegistryViewProps> = ({ activity }) => (
    <module.LessonView courseId={activity.course_id} activityId={activity.id} />
  )
  return { default: Component }
})

const LazyWikiActivityView = lazy(async () => {
  const module = await import('../components/WikiView.tsx')
  const Component: ComponentType<ActivityRegistryViewProps> = ({ activity }) => (
    <module.WikiView courseId={activity.course_id} activityId={activity.id} />
  )
  return { default: Component }
})

const LazyWorkshopActivityView = lazy(async () => {
  const module = await import('../components/WorkshopView.tsx')
  const Component: ComponentType<ActivityRegistryViewProps> = ({ activity }) => (
    <module.WorkshopView courseId={activity.course_id} activityId={activity.id} />
  )
  return { default: Component }
})

const LazyDatabaseActivityView = lazy(async () => {
  const module = await import('../components/DatabaseView.tsx')
  const Component: ComponentType<ActivityRegistryViewProps> = ({ activity }) => (
    <module.DatabaseView courseId={activity.course_id} activityId={activity.id} />
  )
  return { default: Component }
})

const LazyImscpActivityView = lazy(async () => {
  const module = await import('../components/ImscpView.tsx')
  const Component: ComponentType<ActivityRegistryViewProps> = ({ activity }) => (
    <module.ImscpView courseId={activity.course_id} activityId={activity.id} />
  )
  return { default: Component }
})

const LazyScormActivityView = lazy(async () => {
  const module = await import('../components/ScormView.tsx')
  const Component: ComponentType<ActivityRegistryViewProps> = ({ activity }) => (
    <module.ScormView courseId={activity.course_id} activityId={activity.id} />
  )
  return { default: Component }
})

const LazyH5pActivityView = lazy(async () => {
  const module = await import('../components/H5pView.tsx')
  const Component: ComponentType<ActivityRegistryViewProps> = ({ activity }) => (
    <module.H5pView courseId={activity.course_id} activityId={activity.id} />
  )
  return { default: Component }
})

const VIEW_BY_KIND: Readonly<Record<ActivityKind, ComponentType<ActivityRegistryViewProps>>> = {
  page: LazyActivityContentView,
  resource: LazyActivityContentView,
  assignment: LazyAssignmentActivityView,
  quiz: LazyQuizActivityView,
  text_media: LazyActivityContentView,
  folder: LazyFolderActivityView,
  book: LazyBookActivityView,
  forum: LazyForumActivityView,
  choice: LazyChoiceActivityView,
  attendance: LazyAttendanceActivityView,
  feedback: LazyFeedbackActivityView,
  glossary: LazyGlossaryActivityView,
  sticky_notes: LazyStickyNotesActivityView,
  wiki: LazyWikiActivityView,
  lesson: LazyLessonActivityView,
  workshop: LazyWorkshopActivityView,
  database: LazyDatabaseActivityView,
  imscp: LazyImscpActivityView,
  scorm: LazyScormActivityView,
  h5p: LazyH5pActivityView,
}

/**
 * Dispatches an activity's body viewer via the frontend Activity Registry so
 * each module loads lazily in its own chunk.
 */
export function ActivityRegistryView(props: ActivityRegistryViewProps) {
  const View = VIEW_BY_KIND[props.activity.kind]
  return <View {...props} />
}
