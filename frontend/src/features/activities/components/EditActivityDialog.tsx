import { useState } from 'react'
import { Button, Dialog } from '../../../components/ui/index.ts'
import { useI18n } from '../../../core/i18n/index.ts'
import { ErrorNotice } from '../../courses/components/Feedback.tsx'
import { FormDialog } from '../../courses/components/FormDialog.tsx'
import { toFormError } from '../../courses/utils/format.ts'
import {
  useActivityMutations,
  useActivityQuery,
  useAssignmentQuery,
} from '../hooks/useActivityQueries.ts'
import type { Activity } from '../types.ts'
import { draftFromActivity, draftFromAssignment, toActivityChange } from '../utils/draft.ts'
import type { ActivityDraft } from '../utils/draft.ts'
import { ActivityFields } from './ActivityFields.tsx'

export interface EditActivityDialogProps {
  readonly activity: Activity
  readonly onClose: () => void
}

/** Loads the current content first: a listing carries neither body nor settings. */
export function EditActivityDialog({ activity, onClose }: EditActivityDialogProps) {
  const { t, locale } = useI18n()
  const isAssignment = activity.kind === 'assignment'
  const detail = useActivityQuery(activity.id)
  const assignment = useAssignmentQuery(activity.id, isAssignment)
  const query = isAssignment ? assignment : detail
  // Taken once, from a read made now, so that an old cached copy is never saved
  // back. Later refetches, failed ones included, leave the open form alone.
  const [initial, setInitial] = useState<ActivityDraft | null>(null)

  if (initial === null && query.isFetchedAfterMount && !query.isError) {
    if (isAssignment && assignment.data !== undefined) {
      setInitial(draftFromAssignment(assignment.data))
    } else if (!isAssignment && detail.data !== undefined) {
      setInitial(draftFromActivity(detail.data))
    }
  }

  if (initial !== null) {
    return <EditForm activity={activity} initial={initial} onClose={onClose} />
  }

  return (
    <Dialog
      open
      onClose={onClose}
      title={isAssignment ? t('activity.edit.titleAssignment') : t('activity.edit.titleMaterial')}
      footer={<Button onClick={onClose}>{t('common.cancel')}</Button>}
    >
      {query.isError ? (
        <ErrorNotice
          message={toFormError(query.error, undefined, undefined, locale).message}
          onRetry={() => void query.refetch()}
        />
      ) : (
        <p aria-live="polite" className="text-sm text-text-muted">
          {t('activity.edit.loadingLatest')}
        </p>
      )}
    </Dialog>
  )
}

function EditForm({
  activity,
  initial,
  onClose,
}: EditActivityDialogProps & { readonly initial: ActivityDraft }) {
  const { t, locale } = useI18n()
  const { update } = useActivityMutations(activity.course_id)
  const [draft, setDraft] = useState(initial)

  return (
    <FormDialog
      title={
        draft.type === 'assignment'
          ? t('activity.edit.titleAssignment')
          : t('activity.edit.titleMaterial')
      }
      size="lg"
      closeOnBackdrop={false}
      submitLabel={t('common.saveChanges')}
      errorByStatus={{ 403: t('activity.edit.forbidden') }}
      onSubmit={async () => {
        await update.mutateAsync(toActivityChange(activity.id, draft, initial, locale))
      }}
      onClose={onClose}
    >
      {(errors) => (
        <ActivityFields
          draft={draft}
          onChange={(changes) => setDraft((current) => ({ ...current, ...changes }))}
          errors={errors}
          editing
        />
      )}
    </FormDialog>
  )
}
