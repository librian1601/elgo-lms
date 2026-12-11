import { useId, useState } from 'react'
import type { FormEvent } from 'react'
import { ApiError } from '../../../api/types.ts'
import { Button, Dialog, Input, StatusIndicator, Textarea } from '../../../components/ui/index.ts'
import { SafeContent } from '../../../components/ui/SafeContent.tsx'
import { useI18n } from '../../../core/i18n/index.ts'
import { ErrorNotice } from '../../courses/components/Feedback.tsx'
import { focusFirstInvalid, NO_FIELD_ERRORS, toFormError } from '../../courses/utils/format.ts'
import type { FormError } from '../../courses/utils/format.ts'
import { findSubmission } from '../api.ts'
import { useGradeMutation } from '../hooks/useSubmissionQueries.ts'
import type { AssignmentDetail, Submission } from '../types.ts'
import {
  formatDateTime,
  formatScore,
  invalidField,
  parseDecimal,
  participantName,
} from '../utils/format.ts'
import { FileAttachment } from './FileAttachment.tsx'

export interface GradeDialogProps {
  readonly assignment: AssignmentDetail
  readonly submission: Submission
  /** The listed rows, which carry download URLs that have not expired. */
  readonly listed: readonly Submission[]
  readonly onClose: () => void
}

export function GradeDialog({ assignment, submission, listed, onClose }: GradeDialogProps) {
  const { t, locale } = useI18n()
  const formId = useId()
  const grade = useGradeMutation(assignment.id)
  // The version being read. Only an explicit reload replaces it, so that the
  // submitted_at sent with the grade is that of the work on screen.
  const [version, setVersion] = useState(submission)
  const [score, setScore] = useState(
    submission.score === undefined ? '' : String(submission.score),
  )
  const [feedback, setFeedback] = useState(submission.feedback)
  const [error, setError] = useState<FormError | null>(null)
  const [outdated, setOutdated] = useState(false)
  const [reloaded, setReloaded] = useState(false)
  const [reloading, setReloading] = useState(false)
  const fields = error?.fields ?? NO_FIELD_ERRORS

  const fresh = listed.find(
    (item) => item.id === version.id && item.submitted_at === version.submitted_at,
  )
  const maxScoreText = formatScore(assignment.max_score, locale)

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
      onClose()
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
      const latest = await findSubmission(assignment.id, version.id)
      if (latest === null) {
        throw new ApiError(404, 'not_found', 'Submission not found')
      }
      setVersion(latest)
      setOutdated(false)
      setReloaded(true)
    } catch (cause: unknown) {
      setError(toFormError(cause, undefined, undefined, locale))
    } finally {
      setReloading(false)
    }
  }

  return (
    <Dialog
      open
      onClose={onClose}
      title={t('grading.dialogTitle')}
      description={participantName(version, locale)}
      size="lg"
      preventClose={grade.isPending}
      closeOnBackdrop={false}
      footer={
        <>
          <Button onClick={onClose} disabled={grade.isPending}>
            {t('common.cancel')}
          </Button>
          <Button
            type="submit"
            form={formId}
            variant="primary"
            loading={grade.isPending}
            disabled={outdated}
          >
            {grade.isPending ? t('common.saving') : t('grading.saveGrade')}
          </Button>
        </>
      }
    >
      <div className="space-y-5">
        {outdated && (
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

        <div className="space-y-3">
          <p className="flex flex-wrap items-center gap-x-3 gap-y-1 text-xs text-text-muted">
            <span>{t('grading.submittedLabel')}</span>
            <span className="tabular-nums">{formatDateTime(version.submitted_at, locale)}</span>
            {version.is_late && (
              <StatusIndicator label={t('submission.lateBadge')} tone="warning" variant="badge" />
            )}
          </p>
          {version.text_content !== '' && (
            <SafeContent content={version.text_content} format="text" />
          )}
          {version.file_name !== undefined && (
            <FileAttachment
              fileName={version.file_name}
              fileSize={version.file_size}
              mimeType={version.mime_type}
              downloadUrl={fresh?.download_url ?? version.download_url}
            />
          )}
        </div>

        <form
          id={formId}
          noValidate
          onSubmit={(event) => void save(event)}
          className="space-y-4 border-t border-border pt-4"
        >
          <div className="sm:w-56">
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
            rows={5}
            value={feedback}
            onChange={(event) => setFeedback(event.target.value)}
            error={fields['feedback']}
            maxLength={20000}
          />
        </form>
      </div>
    </Dialog>
  )
}
