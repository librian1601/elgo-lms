import { useQueryClient } from '@tanstack/react-query'
import { Trash2 } from 'lucide-react'
import { useId, useState } from 'react'
import type { FormEvent } from 'react'
import { useNavigate } from 'react-router'
import { UnsavedChangesDialog } from '../../../components/layout/UnsavedChangesDialog.tsx'
import {
  releaseUnsavedChangesGuard,
  useUnsavedChangesGuard,
} from '../../../components/layout/useUnsavedChangesGuard.ts'
import { Button, StatusIndicator } from '../../../components/ui/index.ts'
import { useI18n } from '../../../core/i18n/index.ts'
import { DeleteActivityDialog } from '../../activities/components/DeleteActivityDialog.tsx'
import { useCanManageActivities } from '../../activities/hooks/useActivityPermissions.ts'
import { activityKeys, useActivityQuery } from '../../activities/hooks/useActivityQueries.ts'
import { useCourseCompletionQuery } from '../../completion/hooks/useCompletionQueries.ts'
import {
  EMPTY_COMPLETION_DRAFT,
  draftFromCompletionItem,
} from '../../completion/utils/completionLogic.ts'
import { ErrorNotice } from '../../courses/components/Feedback.tsx'
import { useCourseQuery } from '../../courses/hooks/useCourseQueries.ts'
import { courseRoute } from '../../courses/utils/routes.ts'
import { NO_FIELD_ERRORS, revealFormError, toFormError } from '../../courses/utils/format.ts'
import type { FormError } from '../../courses/utils/format.ts'
import { quizKeys } from '../hooks/useQuizQueries.ts'
import { quizSettingsInitial, useQuizSettingsForm } from '../hooks/useQuizSettingsForm.ts'
import type { QuizSettingsInitial } from '../hooks/useQuizSettingsForm.ts'
import type { QuizDetail } from '../types.ts'
import { QuizEditFields } from './QuizEditFields.tsx'

interface FormProps {
  readonly quiz: QuizDetail
  readonly completionEnabled: boolean
  readonly initial: QuizSettingsInitial
  readonly onSaved: (next: QuizSettingsInitial) => void
}

function QuizSettingsForm({ quiz, completionEnabled, initial, onSaved }: FormProps) {
  const { t, locale } = useI18n()
  const formId = useId()
  const form = useQuizSettingsForm(quiz, completionEnabled, initial)
  const guard = useUnsavedChangesGuard(form.isDirty)
  const [pending, setPending] = useState(false)
  const [error, setError] = useState<FormError | null>(null)

  const submit = async (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault()
    setPending(true)
    setError(null)
    try {
      const saved = await form.save()
      // The form starts over from what was saved, and so is clean again.
      onSaved(
        saved !== null
          ? quizSettingsInitial(saved, form.completion)
          : { base: form.base, settings: form.settings, completion: form.completion },
      )
    } catch (cause: unknown) {
      setError(toFormError(cause, { 403: t('quiz.settings.forbidden') }, undefined, locale))
      setPending(false)
      revealFormError(formId)
    }
  }

  return (
    <>
      <form
        id={formId}
        noValidate
        onSubmit={(event) => void submit(event)}
        className="space-y-5 rounded-md border border-border bg-surface p-6 shadow-card"
      >
        {error !== null && (
          <div data-form-error="">
            <ErrorNotice message={error.message} />
          </div>
        )}
        <QuizEditFields
          quiz={quiz}
          form={form}
          completionEnabled={completionEnabled}
          errors={error?.fields ?? NO_FIELD_ERRORS}
        />
        <div className="flex flex-wrap items-center gap-3 border-t border-border pt-5">
          <Button type="submit" variant="primary" loading={pending} disabled={!form.isDirty}>
            {pending ? t('common.saving') : t('quiz.settings.save')}
          </Button>
          {form.isDirty && !pending && (
            <StatusIndicator label={t('formPage.unsavedIndicator')} tone="warning" />
          )}
        </div>
      </form>
      <UnsavedChangesDialog
        open={guard.isConfirming}
        onStay={guard.stay}
        onDiscard={guard.discard}
      />
    </>
  )
}

function DeleteQuizSection({ quizId, courseId }: { readonly quizId: string; readonly courseId: string }) {
  const { t } = useI18n()
  const navigate = useNavigate()
  const client = useQueryClient()
  const activity = useActivityQuery(quizId).data
  const [deleting, setDeleting] = useState(false)

  return (
    <section
      aria-labelledby="quiz-delete-heading"
      className="flex flex-wrap items-center justify-between gap-4 rounded-md border border-danger/40 bg-surface p-5"
    >
      <div className="space-y-1">
        <h3 id="quiz-delete-heading" className="text-sm font-semibold text-foreground">
          {t('quiz.settingsTab.deleteTitle')}
        </h3>
        <p className="max-w-prose text-sm text-text-muted">{t('quiz.settingsTab.deleteBody')}</p>
      </div>
      <Button variant="danger" disabled={activity === undefined} onClick={() => setDeleting(true)}>
        <Trash2 className="h-4 w-4" aria-hidden="true" />
        <span>{t('quiz.settingsTab.deleteAction')}</span>
      </Button>
      {deleting && activity !== undefined && (
        <DeleteActivityDialog
          activity={activity}
          onDeleted={async () => {
            releaseUnsavedChangesGuard()
            await navigate(courseRoute(courseId), { replace: true })
            client.removeQueries({ queryKey: activityKeys.detail(quizId) })
            client.removeQueries({ queryKey: quizKeys.detail(quizId) })
          }}
          onClose={() => setDeleting(false)}
        />
      )}
    </section>
  )
}

export interface QuizSettingsTabProps {
  readonly quiz: QuizDetail
  readonly courseId: string
  readonly categoryId: string | undefined
}

/** The settings of the quiz, edited in place, and the way to delete it. */
export function QuizSettingsTab({ quiz, courseId, categoryId }: QuizSettingsTabProps) {
  const { t } = useI18n()
  const course = useCourseQuery(courseId)
  const canDelete = useCanManageActivities(courseId, categoryId)
  const completionEnabled = course.data?.completion_enabled === true
  const completion = useCourseCompletionQuery(courseId, completionEnabled)
  // Taken once the course says whether completion applies; saving starts the
  // form over from what was saved.
  const [initial, setInitial] = useState<{ readonly version: number; readonly value: QuizSettingsInitial } | null>(
    null,
  )
  const ready =
    course.data !== undefined && (!completionEnabled || completion.isFetched || completion.isError)

  if (initial === null && ready) {
    const item = completion.data?.activities.find((entry) => entry.activity_id === quiz.id)
    setInitial({
      version: 0,
      value: quizSettingsInitial(
        quiz,
        completionEnabled ? draftFromCompletionItem(item) : EMPTY_COMPLETION_DRAFT,
      ),
    })
  }

  return (
    <div className="space-y-6">
      {initial === null ? (
        <p aria-live="polite" className="text-sm text-text-muted">
          {t('quiz.settings.loading')}
        </p>
      ) : (
        <QuizSettingsForm
          key={initial.version}
          quiz={quiz}
          completionEnabled={completionEnabled}
          initial={initial.value}
          onSaved={(value) => setInitial({ version: initial.version + 1, value })}
        />
      )}
      {canDelete && <DeleteQuizSection quizId={quiz.id} courseId={courseId} />}
    </div>
  )
}
