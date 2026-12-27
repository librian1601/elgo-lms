import { Paperclip, Trash2 } from 'lucide-react'
import { useCallback, useState } from 'react'
import { Navigate, useParams } from 'react-router'
import { RichTextEditor } from '../../../components/editor/RichTextEditor.tsx'
import type { FormPageCrumb } from '../../../components/layout/FormPageLayout.tsx'
import { Button, Input } from '../../../components/ui/index.ts'
import { useI18n } from '../../../core/i18n/index.ts'
import { FormPage } from '../../courses/components/FormPage.tsx'
import { FormPageUnavailable } from '../../courses/components/FormPageUnavailable.tsx'
import { useCourseQuery } from '../../courses/hooks/useCourseQueries.ts'
import { courseCrumb } from '../../courses/utils/routes.ts'
import { uploadCourseMedia } from '../api.ts'
import { activityRoute, formatBytes, invalidField } from '../utils/format.ts'
import type { WorkshopDetail } from '../workshop/types.ts'
import { useWorkshopMutations, useWorkshopQuery } from '../workshop/useWorkshopQueries.ts'

interface SubmissionDraft {
  readonly title: string
  readonly contentHtml: string
  readonly file: File | null
  readonly removeAttachment: boolean
}

function WorkshopSubmissionForm({
  detail,
  breadcrumbs,
}: {
  readonly detail: WorkshopDetail
  readonly breadcrumbs: readonly FormPageCrumb[]
}) {
  const { t, locale } = useI18n()
  const { activity, my_submission: existing } = detail
  const { upsertSubmission } = useWorkshopMutations(activity.course_id, activity.id)

  const initialTitle = existing?.title ?? ''
  const initialContent = existing?.content_html ?? ''
  const [draft, setDraft] = useState<SubmissionDraft>({
    title: initialTitle,
    contentHtml: initialContent,
    file: null,
    removeAttachment: false,
  })

  const isDirty =
    draft.title !== initialTitle ||
    draft.contentHtml !== initialContent ||
    draft.file !== null ||
    draft.removeAttachment

  const handleImageUpload = useCallback(
    async (file: File): Promise<{ readonly url: string }> => {
      const uploaded = await uploadCourseMedia(activity.course_id, file)
      return { url: uploaded.url }
    },
    [activity.course_id],
  )

  const submit = async (): Promise<string> => {
    const trimmedTitle = draft.title.trim()
    if (trimmedTitle === '') {
      throw invalidField('title', t('activity.workshop.errSubmissionTitleRequired'))
    }
    if (draft.file !== null && draft.file.size > detail.max_upload_bytes) {
      throw invalidField(
        'file',
        t('activity.workshop.errAttachmentTooLarge', {
          limit: formatBytes(detail.max_upload_bytes, locale),
        }),
      )
    }
    await upsertSubmission.mutateAsync({
      title: trimmedTitle,
      contentHtml: draft.contentHtml,
      file: draft.file,
      removeAttachment: draft.removeAttachment,
    })
    return activityRoute(activity)
  }

  const keptAttachment =
    existing?.attachment !== undefined && !draft.removeAttachment && draft.file === null
      ? existing.attachment
      : null

  return (
    <FormPage
      title={
        existing !== undefined
          ? t('activity.workshop.editSubmissionTitle')
          : t('activity.workshop.createSubmissionTitle')
      }
      description={t('activity.workshop.submissionFormDesc', { activity: activity.title })}
      breadcrumbs={breadcrumbs}
      fallbackPath={activityRoute(activity)}
      width="wide"
      isDirty={isDirty}
      submitLabel={
        existing !== undefined
          ? t('common.saveChanges')
          : t('activity.workshop.submitWorkBtn')
      }
      pendingLabel={t('common.saving')}
      errorByStatus={{ 403: t('activity.workshop.submissionForbidden') }}
      errorByCode={{
        workshop_phase_closed: t('activity.workshop.errPhaseClosed'),
        workshop_submission_not_open: t('activity.workshop.errSubmissionNotOpen'),
        workshop_submission_closed: t('activity.workshop.errSubmissionClosed'),
      }}
      onSubmit={submit}
    >
      {(errors) => (
        <>
          <Input
            label={t('activity.workshop.submissionTitleLabel')}
            name="title"
            value={draft.title}
            onChange={(event) =>
              setDraft((cur) => ({ ...cur, title: event.target.value }))
            }
            error={errors['title']}
            maxLength={200}
            required
          />

          <RichTextEditor
            label={t('activity.workshop.submissionBodyLabel')}
            placeholder={t('activity.workshop.submissionBodyPlaceholder')}
            value={draft.contentHtml}
            onChange={(html) => setDraft((cur) => ({ ...cur, contentHtml: html }))}
            error={errors['content_html']}
            onImageUpload={handleImageUpload}
            imageMaxBytes={detail.max_upload_bytes}
          />

          <div className="space-y-2">
            <label
              htmlFor="workshop-submission-file"
              className="block text-sm font-medium text-text"
            >
              {t('activity.workshop.attachmentLabel')}
            </label>
            <p className="text-xs text-text-muted">
              {t('activity.workshop.attachmentHint', {
                limit: formatBytes(detail.max_upload_bytes, locale),
              })}
            </p>

            {keptAttachment !== null && (
              <div className="flex flex-wrap items-center justify-between gap-2 rounded-sm border border-border bg-surface-muted px-3 py-2 text-sm">
                <span className="inline-flex items-center gap-2 text-text">
                  <Paperclip className="h-4 w-4 text-text-muted" aria-hidden="true" />
                  <span>{keptAttachment.file_name}</span>
                  <span className="font-mono text-xs text-text-muted">
                    ({formatBytes(keptAttachment.file_size, locale)})
                  </span>
                </span>
                <Button
                  type="button"
                  size="sm"
                  variant="ghost-danger"
                  onClick={() => setDraft((cur) => ({ ...cur, removeAttachment: true }))}
                >
                  <Trash2 className="h-3.5 w-3.5" aria-hidden="true" />
                  <span>{t('activity.workshop.removeAttachmentBtn')}</span>
                </Button>
              </div>
            )}

            <input
              id="workshop-submission-file"
              name="file"
              type="file"
              onChange={(event) => {
                const chosen = event.target.files?.[0] ?? null
                setDraft((cur) => ({
                  ...cur,
                  file: chosen,
                  removeAttachment: chosen !== null ? false : cur.removeAttachment,
                }))
              }}
              className="block w-full rounded-sm border border-border bg-surface px-3 py-2 text-sm text-text file:me-3 file:rounded-sm file:border-0 file:bg-surface-muted file:px-3 file:py-1 file:text-xs file:font-medium file:text-text"
            />
            {errors['file'] !== undefined && (
              <p role="alert" className="text-xs text-danger">
                {errors['file']}
              </p>
            )}
          </div>
        </>
      )}
    </FormPage>
  )
}

/** Dedicated full-page form (guarded by useBlocker) for creating or editing a Workshop submission. */
export function WorkshopSubmissionFormPage() {
  const { t } = useI18n()
  const { courseId = '', activityId = '' } = useParams()
  const courseQuery = useCourseQuery(courseId)
  const workshopQuery = useWorkshopQuery(activityId)

  const fallbackPath = activityRoute({ course_id: courseId, id: activityId })
  const title = t('activity.workshop.createSubmissionTitle')

  if (workshopQuery.data === undefined) {
    return (
      <FormPageUnavailable
        title={title}
        breadcrumbs={[{ label: title }]}
        fallbackPath={fallbackPath}
        width="wide"
        error={workshopQuery.isError ? workshopQuery.error : undefined}
        onRetry={() => void workshopQuery.refetch()}
        loadingLabel={t('activity.workshop.loading')}
        notFound={{ title: t('activity.notFoundTitle'), body: t('activity.notFoundBody') }}
      />
    )
  }

  const detail = workshopQuery.data
  if (detail.activity.course_id !== courseId || !detail.can_submit) {
    return <Navigate to={activityRoute(detail.activity)} replace />
  }

  const breadcrumbs: FormPageCrumb[] = [
    ...(courseQuery.data !== undefined ? [courseCrumb(courseQuery.data)] : []),
    { label: detail.activity.title, to: activityRoute(detail.activity) },
    {
      label:
        detail.my_submission !== undefined
          ? t('activity.workshop.editSubmissionTitle')
          : t('activity.workshop.createSubmissionTitle'),
    },
  ]

  return <WorkshopSubmissionForm detail={detail} breadcrumbs={breadcrumbs} />
}
