import { useState } from 'react'
import { Navigate, useParams } from 'react-router'
import type { FormPageCrumb } from '../../../components/layout/FormPageLayout.tsx'
import { useI18n } from '../../../core/i18n/index.ts'
import { useTeachingCourse } from '../../activities/hooks/useActivityFormAccess.ts'
import { activityRoute } from '../../activities/utils/format.ts'
import { useCourseCompletionQuery } from '../../completion/hooks/useCompletionQueries.ts'
import {
  EMPTY_COMPLETION_DRAFT,
  draftFromCompletionItem,
} from '../../completion/utils/completionLogic.ts'
import { FormPage } from '../../courses/components/FormPage.tsx'
import { FormPageUnavailable } from '../../courses/components/FormPageUnavailable.tsx'
import { courseCrumb } from '../../courses/utils/routes.ts'
import { QuizEditFields } from '../components/QuizEditFields.tsx'
import { useQuizQuery } from '../hooks/useQuizQueries.ts'
import { quizSettingsInitial, useQuizSettingsForm } from '../hooks/useQuizSettingsForm.ts'
import type { QuizSettingsInitial } from '../hooks/useQuizSettingsForm.ts'
import type { QuizDetail } from '../types.ts'
import { editQuizRoute } from '../utils/routes.ts'

interface QuizEditFormProps {
  readonly quiz: QuizDetail
  readonly completionEnabled: boolean
  readonly initial: QuizSettingsInitial
  readonly breadcrumbs: readonly FormPageCrumb[]
}

function QuizEditForm({ quiz, completionEnabled, initial, breadcrumbs }: QuizEditFormProps) {
  const { t } = useI18n()
  const form = useQuizSettingsForm(quiz, completionEnabled, initial)
  const target = activityRoute(quiz)

  return (
    <FormPage
      title={t('quiz.settings.title')}
      description={t('quiz.settings.pageDesc', { title: quiz.title })}
      breadcrumbs={breadcrumbs}
      fallbackPath={target}
      width="wide"
      isDirty={form.isDirty}
      submitLabel={t('quiz.settings.save')}
      errorByStatus={{ 403: t('quiz.settings.forbidden') }}
      onSubmit={async () => {
        await form.save()
        return target
      }}
    >
      {(errors) => (
        <QuizEditFields
          quiz={quiz}
          form={form}
          completionEnabled={completionEnabled}
          errors={errors}
        />
      )}
    </FormPage>
  )
}

/** Loads the quiz first, so that an old cached copy is never saved back. */
function QuizEditor({
  courseId,
  quizId,
  completionEnabled,
  breadcrumbs,
  fallbackPath,
}: {
  readonly courseId: string
  readonly quizId: string
  readonly completionEnabled: boolean
  readonly breadcrumbs: readonly FormPageCrumb[]
  readonly fallbackPath: string
}) {
  const { t } = useI18n()
  const query = useQuizQuery(quizId)
  const completionQuery = useCourseCompletionQuery(courseId, completionEnabled)
  // Taken once, from a read made now. Later refetches, failed ones included,
  // leave the open form alone.
  const [initial, setInitial] = useState<QuizSettingsInitial | null>(null)

  const completionReady =
    !completionEnabled || completionQuery.isFetchedAfterMount || completionQuery.isError

  if (
    initial === null &&
    query.isFetchedAfterMount &&
    !query.isError &&
    query.data !== undefined &&
    completionReady
  ) {
    const item = completionQuery.data?.activities.find((a) => a.activity_id === quizId)
    setInitial(
      quizSettingsInitial(
        query.data,
        completionEnabled ? draftFromCompletionItem(item) : EMPTY_COMPLETION_DRAFT,
      ),
    )
  }

  if (initial !== null && query.data !== undefined) {
    return (
      <QuizEditForm
        quiz={query.data}
        completionEnabled={completionEnabled}
        initial={initial}
        breadcrumbs={breadcrumbs}
      />
    )
  }

  return (
    <FormPageUnavailable
      title={t('quiz.settings.title')}
      breadcrumbs={breadcrumbs}
      fallbackPath={fallbackPath}
      width="wide"
      error={query.isError ? query.error : undefined}
      onRetry={() => void query.refetch()}
      loadingLabel={t('quiz.settings.loading')}
      forbidden={{ title: t('formPage.forbiddenTitle'), body: t('quiz.settings.forbidden') }}
      notFound={{ title: t('activity.notFoundTitle'), body: t('activity.notFoundBody') }}
    />
  )
}

export function QuizEditPage() {
  const { t } = useI18n()
  const { courseId = '', quizId = '' } = useParams()
  const access = useTeachingCourse(courseId, 'quiz:manage', t('quiz.settings.forbidden'))
  const quiz = useQuizQuery(quizId).data
  const title = t('quiz.settings.title')
  const fallbackPath = activityRoute({ course_id: courseId, id: quizId })

  // A quiz opened under another course's address moves to its own.
  if (quiz !== undefined && quiz.course_id !== courseId) {
    return <Navigate to={editQuizRoute(quiz.course_id, quiz.id)} replace />
  }

  if (access.unavailable !== undefined) {
    return (
      <FormPageUnavailable
        title={title}
        breadcrumbs={[{ label: title }]}
        fallbackPath={fallbackPath}
        width="wide"
        {...access.unavailable}
      />
    )
  }

  const breadcrumbs: readonly FormPageCrumb[] = [
    courseCrumb(access.course),
    ...(quiz !== undefined ? [{ label: quiz.title, to: activityRoute(quiz) }] : []),
    { label: title },
  ]

  // Keyed so that the form never carries over between quizzes.
  return (
    <QuizEditor
      key={quizId}
      courseId={access.course.id}
      quizId={quizId}
      completionEnabled={access.course.completion_enabled}
      breadcrumbs={breadcrumbs}
      fallbackPath={fallbackPath}
    />
  )
}
