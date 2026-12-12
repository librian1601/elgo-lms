import { useId, useState } from 'react'
import type { FormEvent } from 'react'
import { Navigate, useParams } from 'react-router'
import { ApiError } from '../../../api/types.ts'
import { FormPageLayout } from '../../../components/layout/FormPageLayout.tsx'
import type { FormPageCrumb } from '../../../components/layout/FormPageLayout.tsx'
import { useFormPageNavigation } from '../../../components/layout/formPageNavigation.ts'
import { Button, Input, StatusIndicator, Textarea } from '../../../components/ui/index.ts'
import { SafeContent } from '../../../components/ui/SafeContent.tsx'
import { useI18n } from '../../../core/i18n/index.ts'
import { ErrorNotice } from '../../courses/components/Feedback.tsx'
import { FormPageUnavailable } from '../../courses/components/FormPageUnavailable.tsx'
import { useCourseQuery } from '../../courses/hooks/useCourseQueries.ts'
import { focusFirstInvalid, NO_FIELD_ERRORS, toFormError } from '../../courses/utils/format.ts'
import type { FormError } from '../../courses/utils/format.ts'
import { courseCrumb } from '../../courses/utils/routes.ts'
import { findSubmission } from '../api.ts'
import { FileAttachment } from '../components/FileAttachment.tsx'
import { useAssignmentQuery } from '../hooks/useActivityQueries.ts'
import { useGradeMutation, useSubmissionQuery } from '../hooks/useSubmissionQueries.ts'
import type { AssignmentDetail, Submission } from '../types.ts'
import {
  activityRoute,
  formatDateTime,
  formatScore,
  invalidField,
  parseDecimal,
  participantName,
  submissionRoute,
} from '../utils/format.ts'

/** The work being graded, to read beside the form. */
function SubmissionReference({
  submission,
  downloadUrl,
}: {
  readonly submission: Submission
  readonly downloadUrl: string | undefined
}) {
  const { t, locale } = useI18n()
  const headingId = useId()

  return (
    <div className="space-y-4">
      <article
        aria-labelledby={headingId}
        className="space-y-4 rounded-md border border-border bg-surface p-6 shadow-card sm:p-7"
      >
        <header className="space-y-1.5">
          <h2 id={headingId} className="font-display text-lg font-medium text-foreground">
            {t('grading.submissionHeading')}
          </h2>
          <p className="flex flex-wrap items-center gap-x-3 gap-y-1 text-xs text-text-muted">
            <span>{t('grading.submittedLabel')}</span>
            <span className="tabular-nums">{formatDateTime(submission.submitted_at, locale)}</span>
            {submission.is_late && (
              <StatusIndicator label={t('submission.lateBadge')} tone="warning" variant="badge" />
            )}
          </p>
        </header>
        <div className="border-t border-border pt-4 text-sm leading-relaxed text-foreground">
          {submission.text_content !== '' ? (
            <SafeContent content={submission.text_content} format="text" />
          ) : (
            <p className="text-text-muted">{t('grading.noText')}</p>
          )}
        </div>
      </article>
      {submission.file_name !== undefined && (
        <FileAttachment
          fileName={submission.file_name}
          fileSize={submission.file_size}
          mimeType={submission.mime_type}
          downloadUrl={downloadUrl}
        />
      )}
    </div>
  )
}

interface GradeFormProps {
  readonly assignment: AssignmentDetail
  /** The submission as last read; it changes when the list is refreshed. */
  readonly latest: Submission
  readonly breadcrumbs: readonly FormPageCrumb[]
  readonly fallbackPath: string
}

function GradeForm({ assignment, latest, breadcrumbs, fallbackPath }: GradeFormProps) {
  const { t, locale } = useI18n()
  const formId = useId()
  const navigation = useFormPageNavigation(fallbackPath)
  const grade = useGradeMutation(assignment.id)
  // The version being read. Only an explicit reload replaces it, so that the
  // submitted_at sent with the grade is that of the work on screen.
  const [version, setVersion] = useState(latest)
  const [initialScore] = useState(latest.score === undefined ? '' : String(latest.score))
  const [initialFeedback] = useState(latest.feedback)
  const [score, setScore] = useState(initialScore)
  const [feedback, setFeedback] = useState(initialFeedback)
  const [error, setError] = useState<FormError | null>(null)
  const [outdated, setOutdated] = useState(false)
  const [reloaded, setReloaded] = useState(false)
  const [reloading, setReloading] = useState(false)
  const fields = error?.fields ?? NO_FIELD_ERRORS
  const maxScoreText = formatScore(assignment.max_score, locale)

  // The refreshed read carries a fresh download URL for the same version, and
  // shows a resubmission before the server has to refuse the grade.
  const isSameVersion = latest.id === version.id && latest.submitted_at === version.submitted_at
  const resubmitted =
    outdated || Date.parse(latest.submitted_at) > Date.parse(version.submitted_at)

  const save = async (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault()
    setError(null)
    try {
      if (score.trim() === '') {
        throw invalidField('score', t('grading.scoreRequired'))
      }
      const value = parseDecimal(score)
      if (value === null || value > assignment.max_score) {
        throw invalidField('score', t('grading.scoreRangeError', { max: maxScoreText }))
      }
      await grade.mutateAsync({
        submissionId: version.id,
        body: { score: value, feedback, submitted_at: version.submitted_at },
      })
      navigation.finish(activityRoute(assignment))
    } catch (cause: unknown) {
      if (cause instanceof ApiError && cause.code === 'submission_changed') {
        setOutdated(true)
        setReloaded(false)
        return
      }
      setError(toFormError(cause, { 403: t('grading.forbidden') }, undefined, locale))
      focusFirstInvalid(formId)
    }
  }

  const reload = async () => {
    setReloading(true)
    setError(null)
    try {
      const fresh = await findSubmission(assignment.id, version.id)
      if (fresh === null) {
        throw new ApiError(404, 'not_found', 'Submission not found')
      }
      setVersion(fresh)
      setOutdated(false)
      setReloaded(true)
    } catch (cause: unknown) {
      setError(toFormError(cause, undefined, undefined, locale))
    } finally {
      setReloading(false)
    }
  }

  return (
    <FormPageLayout
      title={t('grading.dialogTitle')}
      description={t('grading.pageDesc', {
        name: participantName(version, locale),
        assignment: assignment.title,
      })}
      breadcrumbs={breadcrumbs}
      backTo={navigation.backTo}
      backLabel={t('formPage.back')}
      onLeave={navigation.leave}
      isDirty={score !== initialScore || feedback !== initialFeedback}
      reference={
        <SubmissionReference
          submission={version}
          downloadUrl={isSameVersion ? latest.download_url : version.download_url}
        />
      }
      actions={{
        formId,
        submitLabel: t('grading.saveGrade'),
        pendingLabel: t('common.saving'),
        pending: grade.isPending,
        submitDisabled: resubmitted,
      }}
    >
      <form id={formId} noValidate onSubmit={(event) => void save(event)} className="space-y-5">
        {resubmitted && (
          <div
            role="alert"
            className="space-y-3 rounded-sm border border-warning bg-warning-soft px-4 py-3 text-sm text-warning-foreground"
          >
            <p>{t('grading.changedMessage')}</p>
            <Button size="sm" loading={reloading} onClick={() => void reload()}>
              {reloading ? t('grading.reloading') : t('grading.reloadLatest')}
            </Button>
          </div>
        )}
        {reloaded && (
          <p role="status" className="text-sm font-medium text-success-foreground">
            {t('grading.reloadedNotice')}
          </p>
        )}
        {error !== null && <ErrorNotice message={error.message} />}

        <div className="max-w-48">
          <Input
            label={t('grading.scoreLabel', { max: maxScoreText })}
            name="score"
            inputMode="decimal"
            mono
            value={score}
            onChange={(event) => setScore(event.target.value)}
            error={fields['score']}
            autoComplete="off"
            required
          />
        </div>
        <Textarea
          label={t('grading.feedbackLabel')}
          name="feedback"
          rows={10}
          value={feedback}
          onChange={(event) => setFeedback(event.target.value)}
          error={fields['feedback']}
          maxLength={20000}
        />
      </form>
    </FormPageLayout>
  )
}

export function SubmissionGradePage() {
  const { t, locale } = useI18n()
  const { courseId = '', activityId = '', submissionId = '' } = useParams()
  const assignmentQuery = useAssignmentQuery(activityId)
  const submissionQuery = useSubmissionQuery(activityId, submissionId)
  // Only for the breadcrumb: the grade does not wait for it.
  const course = useCourseQuery(courseId).data
  const title = t('grading.dialogTitle')
  const fallbackPath = activityRoute({ course_id: courseId, id: activityId })
  const assignment = assignmentQuery.data

  const crumbs: FormPageCrumb[] = course !== undefined ? [courseCrumb(course)] : []

  if (assignment === undefined) {
    return (
      <FormPageUnavailable
        title={title}
        breadcrumbs={[...crumbs, { label: title }]}
        fallbackPath={fallbackPath}
        error={assignmentQuery.isError ? assignmentQuery.error : undefined}
        onRetry={() => void assignmentQuery.refetch()}
        loadingLabel={t('common.loadingActivity')}
        notFound={{ title: t('activity.notFoundTitle'), body: t('activity.notFoundBody') }}
      />
    )
  }
  if (assignment.course_id !== courseId) {
    return <Navigate to={submissionRoute(assignment, submissionId)} replace />
  }

  crumbs.push({ label: assignment.title, to: activityRoute(assignment) })
  const submission = submissionQuery.data

  if (submission === undefined) {
    return (
      <FormPageUnavailable
        title={title}
        breadcrumbs={[...crumbs, { label: title }]}
        fallbackPath={fallbackPath}
        error={submissionQuery.isError ? submissionQuery.error : undefined}
        onRetry={() => void submissionQuery.refetch()}
        loadingLabel={t('grading.loading')}
        forbidden={{ title: t('formPage.forbiddenTitle'), body: t('grading.forbidden') }}
        notFound={{ title: t('grading.notFoundTitle'), body: t('grading.notFoundBody') }}
      />
    )
  }

  // Keyed so that a grade never carries over between submissions.
  return (
    <GradeForm
      key={submission.id}
      assignment={assignment}
      latest={submission}
      breadcrumbs={[...crumbs, { label: participantName(submission, locale) }]}
      fallbackPath={fallbackPath}
    />
  )
}
