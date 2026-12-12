import { useState } from 'react'
import { Navigate, useParams } from 'react-router'
import type { FormPageCrumb } from '../../../components/layout/FormPageLayout.tsx'
import { Checkbox, Input, Textarea } from '../../../components/ui/index.ts'
import { useI18n } from '../../../core/i18n/index.ts'
import { useTeachingCourse } from '../../activities/hooks/useActivityFormAccess.ts'
import { activityRoute } from '../../activities/utils/format.ts'
import { FormPage } from '../../courses/components/FormPage.tsx'
import { FormPageUnavailable } from '../../courses/components/FormPageUnavailable.tsx'
import { FormSection } from '../../courses/components/FormSection.tsx'
import { hasChanges } from '../../courses/utils/changes.ts'
import { courseCrumb } from '../../courses/utils/routes.ts'
import { QuizSettingsFields } from '../components/QuizSettingsFields.tsx'
import { useQuizMutations, useQuizQuery } from '../hooks/useQuizQueries.ts'
import type { QuizDetail } from '../types.ts'
import { settingsFromQuiz, toUpdateQuiz } from '../utils/quizDraft.ts'
import type { QuizBase, QuizSettingsDraft } from '../utils/quizDraft.ts'
import { editQuizRoute } from '../utils/routes.ts'

interface Initial {
  readonly base: QuizBase
  readonly settings: QuizSettingsDraft
}

function initialOf(quiz: QuizDetail): Initial {
  return {
    base: { title: quiz.title, summary: quiz.summary, is_visible: quiz.is_visible },
    settings: settingsFromQuiz(quiz),
  }
}

interface QuizEditFormProps {
  readonly quiz: QuizDetail
  readonly initial: Initial
  readonly breadcrumbs: readonly FormPageCrumb[]
}

function QuizEditForm({ quiz, initial, breadcrumbs }: QuizEditFormProps) {
  const { t, locale } = useI18n()
  const { update } = useQuizMutations(quiz.id, quiz.course_id)
  const [base, setBase] = useState(initial.base)
  const [settings, setSettings] = useState(initial.settings)
  const target = activityRoute(quiz)

  const submit = async (): Promise<string> => {
    await update.mutateAsync(toUpdateQuiz(base, settings, initial.base, initial.settings, locale))
    return target
  }

  return (
    <FormPage
      title={t('quiz.settings.title')}
      description={t('quiz.settings.pageDesc', { title: quiz.title })}
      breadcrumbs={breadcrumbs}
      fallbackPath={target}
      width="wide"
      isDirty={hasChanges(base, initial.base) || hasChanges(settings, initial.settings)}
      submitLabel={t('quiz.settings.save')}
      errorByStatus={{ 403: t('quiz.settings.forbidden') }}
      onSubmit={submit}
    >
      {(errors) => (
        <>
          <FormSection title={t('quiz.settings.sectionGeneral')}>
            <Input
              label={t('activity.field.title')}
              name="title"
              value={base.title}
              onChange={(event) =>
                setBase((current) => ({ ...current, title: event.target.value }))
              }
              error={errors['title']}
              maxLength={200}
              autoComplete="off"
              required
            />
            <Textarea
              label={t('activity.field.summary')}
              name="summary"
              rows={3}
              value={base.summary}
              onChange={(event) =>
                setBase((current) => ({ ...current, summary: event.target.value }))
              }
              error={errors['summary']}
              maxLength={10000}
            />
            <Checkbox
              label={t('activity.field.visible')}
              checked={base.is_visible}
              onChange={(event) =>
                setBase((current) => ({ ...current, is_visible: event.target.checked }))
              }
            />
          </FormSection>
          <FormSection title={t('quiz.settings.sectionRules')} divided>
            <QuizSettingsFields
              value={settings}
              onChange={(changes) => setSettings((current) => ({ ...current, ...changes }))}
              errors={errors}
            />
          </FormSection>
        </>
      )}
    </FormPage>
  )
}

/** Loads the quiz first, so that an old cached copy is never saved back. */
function QuizEditor({
  quizId,
  breadcrumbs,
  fallbackPath,
}: {
  readonly quizId: string
  readonly breadcrumbs: readonly FormPageCrumb[]
  readonly fallbackPath: string
}) {
  const { t } = useI18n()
  const query = useQuizQuery(quizId)
  // Taken once, from a read made now. Later refetches, failed ones included,
  // leave the open form alone.
  const [initial, setInitial] = useState<Initial | null>(null)

  if (initial === null && query.isFetchedAfterMount && !query.isError && query.data !== undefined) {
    setInitial(initialOf(query.data))
  }

  if (initial !== null && query.data !== undefined) {
    return <QuizEditForm quiz={query.data} initial={initial} breadcrumbs={breadcrumbs} />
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
    <QuizEditor key={quizId} quizId={quizId} breadcrumbs={breadcrumbs} fallbackPath={fallbackPath} />
  )
}
