import { cn, StatusIndicator } from '../../../components/ui/index.ts'
import { SafeContent } from '../../../components/ui/SafeContent.tsx'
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
  SUBMISSION_TYPE_LABELS,
} from '../utils/format.ts'
import type { DeadlineState } from '../utils/format.ts'
import { GradingPanel } from './GradingPanel.tsx'
import { SubmissionPanel } from './SubmissionPanel.tsx'

const DEADLINE_STATUS: Readonly<
  Record<DeadlineState, { readonly label: string; readonly tone: 'success' | 'warning' | 'neutral' }>
> = {
  open: { label: 'Pengumpulan dibuka', tone: 'success' },
  late: { label: 'Lewat tenggat, masih diterima sebagai terlambat', tone: 'warning' },
  closed: { label: 'Pengumpulan sudah ditutup', tone: 'neutral' },
}

function Fact({
  label,
  value,
  mono = false,
}: {
  readonly label: string
  readonly value: string
  /** For scores, sizes and times. */
  readonly mono?: boolean
}) {
  return (
    <div>
      <dt className="text-xs text-text-muted">{label}</dt>
      <dd className={cn('text-sm text-foreground', mono && 'font-mono tabular-nums')}>{value}</dd>
    </div>
  )
}

function AssignmentFacts({ assignment }: { readonly assignment: AssignmentDetail }) {
  const { due_at: dueAt, late_cutoff_at: cutoffAt, allow_late: allowLate } = assignment

  return (
    <dl className="grid gap-x-6 gap-y-3 border-y border-border py-4 sm:grid-cols-2 lg:grid-cols-3">
      <Fact label="Nilai maksimal" value={formatScore(assignment.max_score)} mono />
      <Fact
        label="Tenggat"
        value={dueAt !== undefined ? formatDateTime(dueAt) : 'Tanpa tenggat'}
        mono={dueAt !== undefined}
      />
      {dueAt !== undefined && (
        <Fact
          label="Batas akhir terlambat"
          value={
            !allowLate
              ? 'Tidak menerima terlambat'
              : cutoffAt !== undefined
                ? formatDateTime(cutoffAt)
                : 'Tanpa batas'
          }
          mono={allowLate && cutoffAt !== undefined}
        />
      )}
      <Fact label="Jenis pengumpulan" value={SUBMISSION_TYPE_LABELS[assignment.submission_type]} />
      {assignment.submission_type !== 'text' && (
        <Fact
          label="Ukuran file maksimal"
          value={formatBytes(assignment.max_file_size_bytes)}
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
  const query = useAssignmentQuery(assignmentId)
  const canGrade = useCanGrade(courseId, categoryId)
  const isStudent = useIsStudentOf(courseId)
  const now = useNow()
  const assignment = query.data

  if (assignment === undefined) {
    return query.isError ? (
      <ErrorNotice
        message={toFormError(query.error).message}
        onRetry={() => void query.refetch()}
      />
    ) : (
      <p aria-live="polite" className="text-sm text-text-muted">
        Memuat tugas…
      </p>
    )
  }

  const deadline = deadlineState(assignment, now)
  const status = DEADLINE_STATUS[deadline]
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
          Instruksi
        </h2>
        {assignment.instructions.trim() === '' ? (
          <p className="text-sm text-text-muted">Pengajar belum menulis instruksi.</p>
        ) : (
          <SafeContent content={assignment.instructions} format="markdown" />
        )}
      </section>

      {showSubmission && <SubmissionPanel assignment={assignment} deadline={deadline} />}
      {canGrade && <GradingPanel assignment={assignment} />}
    </div>
  )
}
