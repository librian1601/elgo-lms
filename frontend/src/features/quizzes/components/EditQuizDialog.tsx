import { useState } from 'react'
import { Button, Checkbox, Dialog, Input, Textarea } from '../../../components/ui/index.ts'
import { useI18n } from '../../../core/i18n/index.ts'
import { ErrorNotice } from '../../courses/components/Feedback.tsx'
import { FormDialog } from '../../courses/components/FormDialog.tsx'
import { toFormError } from '../../courses/utils/format.ts'
import { useQuizMutations, useQuizQuery } from '../hooks/useQuizQueries.ts'
import type { QuizDetail } from '../types.ts'
import { settingsFromQuiz, toUpdateQuiz } from '../utils/quizDraft.ts'
import type { QuizBase, QuizSettingsDraft } from '../utils/quizDraft.ts'
import { QuizSettingsFields } from './QuizSettingsFields.tsx'

export interface EditQuizDialogProps {
  readonly quizId: string
  readonly courseId: string
  readonly onClose: () => void
}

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

/** Loads the quiz first, so that an old cached copy is never saved back. */
export function EditQuizDialog({ quizId, courseId, onClose }: EditQuizDialogProps) {
  const { t, locale } = useI18n()
  const query = useQuizQuery(quizId)
  const [initial, setInitial] = useState<Initial | null>(null)

  if (initial === null && query.isFetchedAfterMount && !query.isError && query.data !== undefined) {
    setInitial(initialOf(query.data))
  }

  if (initial !== null) {
    return <EditForm quizId={quizId} courseId={courseId} initial={initial} onClose={onClose} />
  }

  return (
    <Dialog
      open
      onClose={onClose}
      title={t('quiz.settings.title')}
      footer={<Button onClick={onClose}>{t('common.cancel')}</Button>}
    >
      {query.isError ? (
        <ErrorNotice
          message={toFormError(query.error, undefined, undefined, locale).message}
          onRetry={() => void query.refetch()}
        />
      ) : (
        <p aria-live="polite" className="text-sm text-text-muted">
          {t('quiz.settings.loading')}
        </p>
      )}
    </Dialog>
  )
}

function EditForm({
  quizId,
  courseId,
  initial,
  onClose,
}: EditQuizDialogProps & { readonly initial: Initial }) {
  const { t, locale } = useI18n()
  const { update } = useQuizMutations(quizId, courseId)
  const [base, setBase] = useState(initial.base)
  const [settings, setSettings] = useState(initial.settings)

  return (
    <FormDialog
      title={t('quiz.settings.title')}
      size="lg"
      closeOnBackdrop={false}
      submitLabel={t('quiz.settings.save')}
      errorByStatus={{ 403: t('quiz.settings.forbidden') }}
      onSubmit={async () => {
        await update.mutateAsync(
          toUpdateQuiz(base, settings, initial.base, initial.settings, locale),
        )
      }}
      onClose={onClose}
    >
      {(errors) => (
        <>
          <Input
            label={t('activity.field.title')}
            name="title"
            value={base.title}
            onChange={(event) => setBase((current) => ({ ...current, title: event.target.value }))}
            error={errors['title']}
            maxLength={200}
            autoComplete="off"
            required
          />
          <Textarea
            label={t('activity.field.summary')}
            name="summary"
            rows={2}
            value={base.summary}
            onChange={(event) =>
              setBase((current) => ({ ...current, summary: event.target.value }))
            }
            error={errors['summary']}
            maxLength={10000}
          />
          <QuizSettingsFields
            value={settings}
            onChange={(changes) => setSettings((current) => ({ ...current, ...changes }))}
            errors={errors}
          />
          <Checkbox
            label={t('activity.field.visible')}
            checked={base.is_visible}
            onChange={(event) =>
              setBase((current) => ({ ...current, is_visible: event.target.checked }))
            }
          />
        </>
      )}
    </FormDialog>
  )
}
