import { cn, StatusIndicator } from '../../../components/ui/index.ts'
import { SafeContent } from '../../../components/ui/SafeContent.tsx'
import { useI18n } from '../../../core/i18n/index.ts'
import { ErrorNotice } from '../../courses/components/Feedback.tsx'
import { toFormError } from '../../courses/utils/format.ts'
import { useCanGrade, useIsStudentOf } from '../hooks/useActivityPermissions.ts'
import { useAssignmentQuery } from '../hooks/useActivityQueries.ts'
import { useNow } from '../hooks/useNow.ts'
import type { AssignmentDetail } from '../types.ts'
import {
  deadlineState,
  formatBytes,
  formatDateTime,
  formatScore,
  getSubmissionTypeLabel,
} from '../utils/format.ts'
import type { DeadlineState } from '../utils/format.ts'
import { GradingPanel } from './GradingPanel.tsx'
import { SubmissionPanel } from './SubmissionPanel.tsx'

function Fact({
  label,
  value,
  mono = false,
}: {
  readonly label: string
  readonly value: string
  /** For scores and file sizes. */
  readonly mono?: boolean
}) {
  return (
    <div>
      <dt className="text-xs text-text-muted">{label}</dt>
      <dd className={cn('text-sm text-foreground tabular-nums', mono && 'font-mono')}>{value}</dd>
    </div>
  )
}

function AssignmentFacts({ assignment }: { readonly assignment: AssignmentDetail }) {
  const { t, locale } = useI18n()
  const { due_at: dueAt, late_cutoff_at: cutoffAt, allow_late: allowLate } = assignment

  return (
    <dl className="grid gap-x-6 gap-y-3 rounded-md border border-border bg-surface p-5 shadow-card sm:grid-cols-2 lg:grid-cols-3">
      <Fact
        label={t('assignment.fact.maxScore')}
        value={formatScore(assignment.max_score, locale)}
        mono
      />
      <Fact
        label={t('assignment.fact.dueAt')}
        value={dueAt !== undefined ? formatDateTime(dueAt, locale) : t('assignment.fact.noDueDate')}
      />
      {dueAt !== undefined && (
        <Fact
          label={t('assignment.fact.lateCutoff')}
          value={
            !allowLate
              ? t('assignment.fact.noLateAllowed')
              : cutoffAt !== undefined
                ? formatDateTime(cutoffAt, locale)
                : t('assignment.fact.noCutoff')
          }
        />
      )}
      <Fact
        label={t('assignment.fact.submissionType')}
        value={getSubmissionTypeLabel(assignment.submission_type, locale)}
      />
      {assignment.submission_type !== 'text' && (
        <Fact
          label={t('assignment.fact.maxFileSize')}
          value={formatBytes(assignment.max_file_size_bytes, locale)}
          mono
        />
      )}
    </dl>
  )
}

export interface AssignmentViewProps {
  readonly assignmentId: string
  readonly courseId: string
  readonly categoryId: string | undefined
}

export function AssignmentView({ assignmentId, courseId, categoryId }: AssignmentViewProps) {
  const { t, locale } = useI18n()
  const query = useAssignmentQuery(assignmentId)
  const canGrade = useCanGrade(courseId, categoryId)
  const isStudent = useIsStudentOf(courseId)
  const now = useNow()
  const assignment = query.data

  if (assignment === undefined) {
    return query.isError ? (
      <ErrorNotice
        message={toFormError(query.error, undefined, undefined, locale).message}
        onRetry={() => void query.refetch()}
      />
    ) : (
      <p aria-live="polite" className="text-sm text-text-muted">
        {t('assignment.loading')}
      </p>
    )
  }

  const deadline = deadlineState(assignment, now)
  const deadlineStatus: Readonly<
    Record<DeadlineState, { readonly label: string; readonly tone: 'success' | 'warning' | 'neutral' }>
  > = {
    open: { label: t('assignment.status.open'), tone: 'success' },
    late: { label: t('assignment.status.late'), tone: 'warning' },
    closed: { label: t('assignment.status.closed'), tone: 'neutral' },
  }
  const status = deadlineStatus[deadline]
  // Graders who are not also students have nothing of their own to hand in.
  const showSubmission = !canGrade || isStudent || assignment.my_submission !== undefined

  return (
    <div className="space-y-6">
      <div className="space-y-3">
        <StatusIndicator label={status.label} tone={status.tone} />
        <AssignmentFacts assignment={assignment} />
      </div>

      <section aria-labelledby="instructions-heading" className="space-y-3">
        <h2 id="instructions-heading" className="font-display text-xl font-semibold text-foreground">
          {t('assignment.instructionsTitle')}
        </h2>
        {assignment.instructions.trim() === '' ? (
          <p className="text-sm text-text-muted">{t('assignment.noInstructions')}</p>
        ) : (
          <SafeContent content={assignment.instructions} format="markdown" />
        )}
      </section>

      {showSubmission && <SubmissionPanel assignment={assignment} deadline={deadline} />}
      {canGrade && <GradingPanel assignment={assignment} />}
    </div>
  )
}
