import { useCallback } from 'react'
import { RichTextEditor } from '../../../components/editor/RichTextEditor.tsx'
import { Checkbox, Input } from '../../../components/ui/index.ts'
import { useI18n } from '../../../core/i18n/index.ts'
import { uploadCourseMedia } from '../api.ts'
import type { ActivityDraft } from '../utils/draft.ts'

const TIME_ZONE = Intl.DateTimeFormat().resolvedOptions().timeZone

export interface WorkshopFieldsProps {
  readonly draft: ActivityDraft
  readonly onChange: (changes: Partial<ActivityDraft>) => void
  readonly errors: Readonly<Record<string, string>>
  readonly editing: boolean
  readonly courseId?: string
  readonly courseMaxUploadBytes?: number
}

/** Workshop scoring, peer allocation, anonymity, schedule windows, and rich instructions. */
export function WorkshopFields({
  draft,
  onChange,
  errors,
  editing,
  courseId,
  courseMaxUploadBytes,
}: WorkshopFieldsProps) {
  const { t } = useI18n()

  const handleImageUpload = useCallback(
    async (file: File): Promise<{ readonly url: string }> => {
      if (courseId === undefined) {
        throw new Error('Course context unavailable')
      }
      const uploaded = await uploadCourseMedia(courseId, file)
      return { url: uploaded.url }
    },
    [courseId],
  )
  const imageUploadHandler = courseId !== undefined ? handleImageUpload : undefined

  return (
    <fieldset className="space-y-5">
      <legend className="sr-only">{t('activity.workshop.settingsLegend')}</legend>

      <div className="grid gap-4 sm:grid-cols-3">
        <Input
          label={t('activity.workshop.submissionMaxScoreLabel')}
          name="submission_max_score"
          inputMode="decimal"
          mono
          value={draft.workshopSubmissionMaxScore}
          onChange={(event) => onChange({ workshopSubmissionMaxScore: event.target.value })}
          hint={t('activity.workshop.submissionMaxScoreHint')}
          error={errors['submission_max_score']}
          autoComplete="off"
          required
        />
        <Input
          label={t('activity.workshop.assessmentMaxScoreLabel')}
          name="assessment_max_score"
          inputMode="decimal"
          mono
          value={draft.workshopAssessmentMaxScore}
          onChange={(event) => onChange({ workshopAssessmentMaxScore: event.target.value })}
          hint={t('activity.workshop.assessmentMaxScoreHint')}
          error={errors['assessment_max_score']}
          autoComplete="off"
          required
        />
        <Input
          label={t('activity.workshop.peersPerSubmissionLabel')}
          name="peers_per_submission"
          inputMode="numeric"
          mono
          value={draft.workshopPeersPerSubmission}
          onChange={(event) => onChange({ workshopPeersPerSubmission: event.target.value })}
          hint={t('activity.workshop.peersPerSubmissionHint')}
          error={errors['peers_per_submission']}
          autoComplete="off"
          required
        />
      </div>

      <div className="space-y-3">
        <Checkbox
          label={t('activity.workshop.anonymousLabel')}
          hint={t('activity.workshop.anonymousHint')}
          checked={draft.workshopAnonymousPeerReview}
          onChange={(event) => onChange({ workshopAnonymousPeerReview: event.target.checked })}
        />
        <Checkbox
          label={t('activity.workshop.allowLateLabel')}
          hint={t('activity.workshop.allowLateHint')}
          checked={draft.workshopAllowLateSubmissions}
          onChange={(event) => onChange({ workshopAllowLateSubmissions: event.target.checked })}
        />
      </div>

      <div className="grid gap-4 sm:grid-cols-2">
        <Input
          label={t('activity.workshop.submissionStartLabel')}
          name="submission_start_at"
          type="datetime-local"
          value={draft.workshopSubmissionStartAt}
          onChange={(event) => onChange({ workshopSubmissionStartAt: event.target.value })}
          hint={t('activity.field.timezoneHint', { tz: TIME_ZONE })}
          error={errors['submission_start_at']}
        />
        <Input
          label={t('activity.workshop.submissionEndLabel')}
          name="submission_end_at"
          type="datetime-local"
          value={draft.workshopSubmissionEndAt}
          onChange={(event) => onChange({ workshopSubmissionEndAt: event.target.value })}
          hint={t('activity.field.timezoneHint', { tz: TIME_ZONE })}
          error={errors['submission_end_at']}
        />
      </div>

      <div className="grid gap-4 sm:grid-cols-2">
        <Input
          label={t('activity.workshop.assessmentStartLabel')}
          name="assessment_start_at"
          type="datetime-local"
          value={draft.workshopAssessmentStartAt}
          onChange={(event) => onChange({ workshopAssessmentStartAt: event.target.value })}
          hint={t('activity.field.timezoneHint', { tz: TIME_ZONE })}
          error={errors['assessment_start_at']}
        />
        <Input
          label={t('activity.workshop.assessmentEndLabel')}
          name="assessment_end_at"
          type="datetime-local"
          value={draft.workshopAssessmentEndAt}
          onChange={(event) => onChange({ workshopAssessmentEndAt: event.target.value })}
          hint={t('activity.field.timezoneHint', { tz: TIME_ZONE })}
          error={errors['assessment_end_at']}
        />
      </div>

      <RichTextEditor
        label={t('activity.workshop.instructionsLabel')}
        hint={t('activity.workshop.instructionsHint')}
        placeholder={t('activity.workshop.instructionsPlaceholder')}
        value={draft.workshopInstructionsHtml}
        onChange={(html) => onChange({ workshopInstructionsHtml: html })}
        error={errors['instructions_html']}
        onImageUpload={imageUploadHandler}
        imageMaxBytes={courseMaxUploadBytes}
      />

      <RichTextEditor
        label={t('activity.workshop.assessmentInstructionsLabel')}
        hint={t('activity.workshop.assessmentInstructionsHint')}
        placeholder={t('activity.workshop.assessmentInstructionsPlaceholder')}
        value={draft.workshopAssessmentInstructionsHtml}
        onChange={(html) => onChange({ workshopAssessmentInstructionsHtml: html })}
        error={errors['assessment_instructions_html']}
        onImageUpload={imageUploadHandler}
        imageMaxBytes={courseMaxUploadBytes}
      />

      {!editing && (
        <p className="text-sm text-text-muted">{t('activity.workshop.rubricAfterCreate')}</p>
      )}
    </fieldset>
  )
}
