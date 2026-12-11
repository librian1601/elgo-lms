import { useState } from 'react'
import { useNavigate } from 'react-router'
import { RadioGroup } from '../../../components/ui/index.ts'
import type { RadioOption } from '../../../components/ui/index.ts'
import { useI18n } from '../../../core/i18n/index.ts'
import { FormDialog } from '../../courses/components/FormDialog.tsx'
import { useActivityMutations } from '../hooks/useActivityQueries.ts'
import { EMPTY_DRAFT, toNewActivity } from '../utils/draft.ts'
import { activityRoute } from '../utils/format.ts'
import type { ActivityDraft, DraftType } from '../utils/draft.ts'
import { ActivityFields } from './ActivityFields.tsx'

export interface CreateActivityDialogProps {
  readonly courseId: string
  readonly sectionId: string
  readonly sectionTitle: string
  readonly onClose: () => void
}

export function CreateActivityDialog({
  courseId,
  sectionId,
  sectionTitle,
  onClose,
}: CreateActivityDialogProps) {
  const { t, locale } = useI18n()
  const navigate = useNavigate()
  const { create } = useActivityMutations(courseId)
  const [draft, setDraft] = useState<ActivityDraft>(EMPTY_DRAFT)
  const change = (changes: Partial<ActivityDraft>) =>
    setDraft((current) => ({ ...current, ...changes }))

  const typeOptions: readonly RadioOption<DraftType>[] = [
    {
      value: 'file',
      label: t('activity.create.optFileLabel'),
      hint: t('activity.create.optFileHint'),
    },
    {
      value: 'url',
      label: t('activity.create.optUrlLabel'),
      hint: t('activity.create.optUrlHint'),
    },
    {
      value: 'page',
      label: t('activity.create.optPageLabel'),
      hint: t('activity.create.optPageHint'),
    },
    {
      value: 'assignment',
      label: t('activity.create.optAssignmentLabel'),
      hint: t('activity.create.optAssignmentHint'),
    },
    {
      value: 'quiz',
      label: t('activity.create.optQuizLabel'),
      hint: t('activity.create.optQuizHint'),
    },
  ]

  const submitLabels: Readonly<Record<DraftType, string>> = {
    file: t('activity.create.submitFile'),
    url: t('activity.create.submitUrl'),
    page: t('activity.create.submitPage'),
    assignment: t('activity.create.submitAssignment'),
    quiz: t('activity.create.submitQuiz'),
  }

  return (
    <FormDialog
      title={t('activity.create.title')}
      description={t('activity.create.desc', { section: sectionTitle })}
      size="lg"
      closeOnBackdrop={false}
      submitLabel={submitLabels[draft.type]}
      pendingLabel={draft.type === 'file' ? t('activity.create.uploading') : t('common.saving')}
      errorByStatus={{ 403: t('activity.create.forbidden') }}
      onSubmit={async () => {
        const id = await create.mutateAsync({ sectionId, input: toNewActivity(draft, locale) })
        if (draft.type === 'quiz') {
          // A new quiz has no questions yet: they are picked on its page.
          void navigate(activityRoute({ course_id: courseId, id }))
        }
      }}
      onClose={onClose}
    >
      {(errors) => (
        <>
          <RadioGroup
            legend={t('activity.create.legend')}
            name="type"
            value={draft.type}
            options={typeOptions}
            // The picker is remounted per type, so a chosen file is forgotten too.
            onChange={(type) => change({ type, file: null })}
          />
          <ActivityFields draft={draft} onChange={change} errors={errors} editing={false} />
        </>
      )}
    </FormDialog>
  )
}
