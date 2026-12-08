import { useState } from 'react'
import { Button, StatusIndicator } from '../../../components/ui/index.ts'
import { SafeContent } from '../../../components/ui/SafeContent.tsx'
import { ErrorNotice } from '../../courses/components/Feedback.tsx'
import { toFormError } from '../../courses/utils/format.ts'
import type { FormError } from '../../courses/utils/format.ts'
import { useMySubmissionQuery } from '../hooks/useSubmissionQueries.ts'
import type { AssignmentDetail, Submission } from '../types.ts'
import { formatDateTime, formatScore } from '../utils/format.ts'
import type { DeadlineState } from '../utils/format.ts'
import { FileAttachment } from './FileAttachment.tsx'
import { SubmissionForm } from './SubmissionForm.tsx'

function SubmittedWork({
  submission,
  maxScore,
}: {
  readonly submission: Submission
  readonly maxScore: number
}) {
  const graded = submission.status === 'graded'

  return (
    <div className="space-y-5">
      <div className="flex flex-wrap items-center gap-x-4 gap-y-2">
        <StatusIndicator label={graded ? 'Sudah dinilai' : 'Sudah dikumpulkan'} tone="success" />
        {submission.is_late && <StatusIndicator label="Terlambat" tone="warning" variant="badge" />}
        <span className="font-mono text-xs text-text-muted tabular-nums">
          {formatDateTime(submission.submitted_at)}
        </span>
      </div>

      {graded && submission.score !== undefined && (
        <div className="space-y-3 border-l-2 border-primary pl-4">
          <p className="text-sm text-text-muted">
            Nilai{' '}
            <span className="ml-2 font-mono text-2xl font-medium text-foreground tabular-nums">
              {formatScore(submission.score)} / {formatScore(maxScore)}
            </span>
          </p>
          {submission.feedback !== '' && (
            <div className="space-y-1">
              <h3 className="text-sm font-semibold text-foreground">Umpan balik pengajar</h3>
              <SafeContent content={submission.feedback} format="text" />
            </div>
          )}
        </div>
      )}

      {submission.text_content !== '' && (
        <div className="space-y-1">
          <h3 className="text-sm font-semibold text-foreground">Jawaban Anda</h3>
          <SafeContent content={submission.text_content} format="text" />
        </div>
      )}

      {submission.file_name !== undefined && (
        <FileAttachment
          fileName={submission.file_name}
          fileSize={submission.file_size}
          mimeType={submission.mime_type}
          downloadUrl={submission.download_url}
        />
      )}
    </div>
  )
}

export interface SubmissionPanelProps {
  readonly assignment: AssignmentDetail
  readonly deadline: DeadlineState
}

/** A student's own work: what was handed in, its grade, and handing in again. */
export function SubmissionPanel({ assignment, deadline }: SubmissionPanelProps) {
  const hasSummary = assignment.my_submission !== undefined
  const query = useMySubmissionQuery(assignment.id, hasSummary)
  const [revising, setRevising] = useState(false)
  const [error, setError] = useState<FormError | null>(null)
  const [sent, setSent] = useState(false)
  const [drafting, setDrafting] = useState(false)

  const submission = query.data ?? null
  const loading = hasSummary && query.data === undefined
  // A deadline passing mid-sentence keeps the form, so the draft is not lost;
  // the server still refuses it, and says why.
  const open = submission?.status !== 'graded' && (deadline !== 'closed' || drafting)
  const showForm = open && !loading && (submission === null || revising)

  return (
    <section aria-labelledby="my-submission-heading" className="space-y-5 border-t border-border pt-6">
      <h2 id="my-submission-heading" className="font-display text-xl font-semibold text-foreground">
        Pengumpulan Anda
      </h2>

      <p role="status" className="text-sm font-medium text-success-foreground empty:hidden">
        {sent && !revising ? 'Tugas Anda sudah terkirim.' : ''}
      </p>

      {loading ? (
        query.isError ? (
          <ErrorNotice
            message={toFormError(query.error).message}
            onRetry={() => void query.refetch()}
          />
        ) : (
          <p aria-live="polite" className="text-sm text-text-muted">
            Memuat pengumpulan…
          </p>
        )
      ) : submission !== null ? (
        <SubmittedWork submission={submission} maxScore={assignment.max_score} />
      ) : (
        <div className="space-y-1">
          <StatusIndicator label="Belum dikumpulkan" />
          {deadline === 'closed' && (
            <p className="text-sm text-text-muted">Pengumpulan tugas sudah ditutup.</p>
          )}
        </div>
      )}

      {/* The form shows its own error; without the form it appears here. */}
      {!showForm && error !== null && <ErrorNotice message={error.message} />}

      {showForm && deadline === 'late' && (
        <p className="text-sm text-warning-foreground">
          Tenggat sudah lewat. Pengumpulan sekarang akan ditandai terlambat.
        </p>
      )}

      {showForm && deadline === 'closed' && (
        <p className="text-sm text-warning-foreground">
          Pengumpulan sudah ditutup. Salin jawaban Anda bila masih diperlukan.
        </p>
      )}

      {showForm ? (
        <SubmissionForm
          assignment={assignment}
          previous={submission}
          error={error}
          onError={setError}
          onEdit={() => setDrafting(true)}
          onSubmitted={() => {
            setDrafting(false)
            setRevising(false)
            setSent(true)
          }}
          onCancel={
            submission === null
              ? undefined
              : () => {
                  setDrafting(false)
                  setRevising(false)
                  setError(null)
                }
          }
        />
      ) : (
        open &&
        submission !== null && (
          <Button
            onClick={() => {
              setSent(false)
              setError(null)
              setRevising(true)
            }}
          >
            Ubah pengumpulan
          </Button>
        )
      )}
    </section>
  )
}
