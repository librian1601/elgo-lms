import { useState } from 'react'
import { Input, Textarea } from '../../../components/ui/index.ts'
import { useI18n } from '../../../core/i18n/index.ts'
import { FormDialog } from '../../courses/components/FormDialog.tsx'
import { useSetEntryMutation } from '../hooks/useGradebookQueries.ts'
import type { GradebookItem, GradeEntry, Participant } from '../types.ts'
import {
  formatDateTime,
  formatScore,
  getSourceLabel,
  invalidField,
  MAX_FEEDBACK_LENGTH,
  parseHundredths,
} from '../utils/format.ts'

export interface EntryDialogProps {
  readonly courseId: string
  readonly item: GradebookItem
  readonly student: Participant
  readonly entry: GradeEntry | undefined
  readonly onClose: () => void
}

/** Sets or clears a teacher's grade for one cell, with its feedback. */
export function EntryDialog({ courseId, item, student, entry, onClose }: EntryDialogProps) {
  const { t, locale } = useI18n()
  const save = useSetEntryMutation(courseId)
  const manual = item.source_type === 'manual'
  const [score, setScore] = useState(
    entry?.override_score === undefined ? '' : String(entry.override_score),
  )
  const [feedback, setFeedback] = useState(entry?.feedback ?? '')
  const maxScoreText = formatScore(item.max_score, locale)
  const range = `0–${maxScoreText}`

  const submit = async () => {
    let overrideScore: number | null = null
    if (score.trim() !== '') {
      overrideScore = parseHundredths(score)
      if (overrideScore === null || overrideScore > item.max_score) {
        throw invalidField(
          'override_score',
          t('gradebook.entry.scoreRangeError', { max: maxScoreText }),
        )
      }
    }
    await save.mutateAsync({
      itemId: item.id,
      userId: student.id,
      body: { override_score: overrideScore, feedback },
    })
  }

  return (
    <FormDialog
      title={manual ? t('gradebook.entry.titleManual') : t('gradebook.entry.titleOverride')}
      description={t('gradebook.entry.desc', { item: item.title, student: student.full_name })}
      size="md"
      submitLabel={t('common.save')}
      closeOnBackdrop={false}
      errorByStatus={{
        403: t('gradebook.entry.forbidden'),
        404: t('gradebook.entry.notFound'),
      }}
      onSubmit={submit}
      onClose={onClose}
    >
      {(fields) => (
        <>
          {!manual && (
            <dl className="grid grid-cols-[auto_1fr] gap-x-4 gap-y-1 border-b border-border pb-4 text-sm">
              <dt className="text-text-muted">
                {t('gradebook.entry.sourceScoreLabel', {
                  source: getSourceLabel(item.source_type, locale).toLowerCase(),
                })}
              </dt>
              <dd className="font-mono text-foreground tabular-nums">
                {entry?.raw_score === undefined ? (
                  <span className="font-sans text-text-muted">
                    {t('gradebook.student.notGraded')}
                  </span>
                ) : (
                  <>
                    {formatScore(entry.raw_score, locale)}
                    <span className="text-text-muted"> / {maxScoreText}</span>
                  </>
                )}
              </dd>
              {entry?.graded_at !== undefined && (
                <>
                  <dt className="text-text-muted">{t('gradebook.student.gradedAt')}</dt>
                  <dd className="text-foreground tabular-nums">
                    {formatDateTime(entry.graded_at, locale)}
                  </dd>
                </>
              )}
              {entry?.overridden_at !== undefined && (
                <>
                  <dt className="text-text-muted">{t('gradebook.entry.overriddenAt')}</dt>
                  <dd className="text-foreground tabular-nums">
                    {formatDateTime(entry.overridden_at, locale)}
                  </dd>
                </>
              )}
            </dl>
          )}
          <div className="sm:w-64">
            <Input
              label={
                manual
                  ? t('gradebook.entry.scoreLabelManual', { range })
                  : t('gradebook.entry.scoreLabelOverride', { range })
              }
              hint={manual ? t('gradebook.entry.hintManual') : t('gradebook.entry.hintOverride')}
              name="override_score"
              inputMode="decimal"
              mono
              autoComplete="off"
              value={score}
              onChange={(event) => setScore(event.target.value)}
              error={fields['override_score']}
            />
          </div>
          <Textarea
            label={t('grading.feedbackLabel')}
            name="feedback"
            rows={5}
            maxLength={MAX_FEEDBACK_LENGTH}
            value={feedback}
            onChange={(event) => setFeedback(event.target.value)}
            error={fields['feedback']}
          />
        </>
      )}
    </FormDialog>
  )
}
