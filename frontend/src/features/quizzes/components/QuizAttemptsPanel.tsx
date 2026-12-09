import { useState } from 'react'
import { useSearchParams } from 'react-router'
import {
  Button,
  Select,
  StatusIndicator,
  Table,
  TableBody,
  TableCell,
  TableEmpty,
  TableHead,
  TableHeaderCell,
  TableRow,
} from '../../../components/ui/index.ts'
import { formatDateTime, formatScore } from '../../activities/utils/format.ts'
import { ConfirmDialog } from '../../courses/components/ConfirmDialog.tsx'
import { ErrorNotice } from '../../courses/components/Feedback.tsx'
import { Pagination } from '../../courses/components/Pagination.tsx'
import { usePageParam, useUpdateParams } from '../../courses/hooks/useUrlState.ts'
import { toFormError } from '../../courses/utils/format.ts'
import { useForceSubmitMutation, useQuizAttemptsQuery } from '../hooks/useQuizQueries.ts'
import type { AttemptStatus, AttemptSummary, QuizDetail } from '../types.ts'
import { ATTEMPT_STATUS, participantLabel, SUBMIT_REASON_LABELS } from '../utils/format.ts'
import { AttemptReviewDialog } from './AttemptReviewDialog.tsx'

const PAGE_SIZE = 20

const FILTERS: readonly AttemptStatus[] = ['in_progress', 'grading', 'graded']

const STATUS_OPTIONS = [
  { value: '', label: 'Semua percobaan' },
  ...FILTERS.map((status) => ({ value: status, label: ATTEMPT_STATUS[status].label })),
]

function isFilter(value: string | null): value is AttemptStatus {
  return FILTERS.some((status) => status === value)
}

const FORCE_ERRORS_BY_STATUS: Readonly<Record<number, string>> = {
  403: 'Anda tidak berwenang mengakhiri ujian kuis ini.',
}

type Forcing = { readonly kind: 'one'; readonly attempt: AttemptSummary } | { readonly kind: 'all' }

/** Everyone's attempts: who is still writing, and whose essays wait. */
export function QuizAttemptsPanel({ quiz }: { readonly quiz: QuizDetail }) {
  const [params] = useSearchParams()
  const update = useUpdateParams()
  const [page, setPage] = usePageParam()
  const raw = params.get('status')
  const status = isFilter(raw) ? raw : undefined
  const query = useQuizAttemptsQuery(quiz.id, {
    limit: PAGE_SIZE,
    offset: (page - 1) * PAGE_SIZE,
    ...(status !== undefined ? { status } : {}),
  })
  // How many are still open, whatever the filter shows.
  const running = useQuizAttemptsQuery(quiz.id, { limit: 1, offset: 0, status: 'in_progress' })
  const force = useForceSubmitMutation(quiz.id)
  const [reviewing, setReviewing] = useState<AttemptSummary | null>(null)
  const [forcing, setForcing] = useState<Forcing | null>(null)
  const [forced, setForced] = useState<number | null>(null)
  const items = query.data?.items ?? []
  const openCount = running.data?.total ?? 0

  const confirmForce = async () => {
    if (forcing === null) {
      return
    }
    const result = await force.mutateAsync(
      forcing.kind === 'one' ? [forcing.attempt.id] : undefined,
    )
    setForced(result.attempt_ids.length)
  }

  return (
    <section aria-labelledby="attempts-heading" className="space-y-4 border-t border-border pt-6">
      <div className="flex flex-wrap items-end justify-between gap-3">
        <div>
          <h2 id="attempts-heading" className="font-display text-xl font-semibold text-foreground">
            Percobaan Peserta
          </h2>
          <p className="text-sm text-text-muted tabular-nums">
            {query.data !== undefined ? `${query.data.total} percobaan` : ''}
            {openCount > 0 && ` · ${openCount} sedang mengerjakan`}
          </p>
        </div>
        <div className="flex flex-wrap items-end gap-2">
          {openCount > 0 && (
            <Button variant="ghost-danger" onClick={() => setForcing({ kind: 'all' })}>
              Akhiri Paksa Semua
            </Button>
          )}
          <div className="w-56">
            <Select
              aria-label="Saring status percobaan"
              name="status"
              value={status ?? ''}
              options={STATUS_OPTIONS}
              onChange={(event) => update({ status: event.target.value, page: null })}
            />
          </div>
        </div>
      </div>

      {forced !== null && (
        <p role="status" className="text-sm font-medium text-success-foreground">
          {forced === 0
            ? 'Tidak ada ujian yang masih berjalan.'
            : `${forced} ujian diakhiri dan dikumpulkan.`}
        </p>
      )}

      {query.isError && (
        <ErrorNotice
          message={
            toFormError(query.error, { 403: 'Anda tidak berwenang melihat percobaan kuis ini.' })
              .message
          }
          onRetry={() => void query.refetch()}
        />
      )}

      <Table>
        <TableHead>
          <TableRow>
            <TableHeaderCell>Peserta</TableHeaderCell>
            <TableHeaderCell>Percobaan</TableHeaderCell>
            <TableHeaderCell>Waktu</TableHeaderCell>
            <TableHeaderCell>Status</TableHeaderCell>
            <TableHeaderCell>Nilai</TableHeaderCell>
            <TableHeaderCell className="text-right">Aksi</TableHeaderCell>
          </TableRow>
        </TableHead>
        <TableBody>
          {query.isPending ? (
            <TableEmpty colSpan={6} message="Memuat percobaan…" />
          ) : items.length === 0 ? (
            <TableEmpty
              colSpan={6}
              message={
                page > 1
                  ? 'Halaman ini kosong.'
                  : status !== undefined
                    ? 'Tidak ada percobaan dengan status ini.'
                    : 'Belum ada peserta yang mengerjakan kuis ini.'
              }
            />
          ) : (
            items.map((attempt) => {
              const name = participantLabel(attempt)
              const state = ATTEMPT_STATUS[attempt.status]
              const open = attempt.status === 'in_progress'
              return (
                <TableRow key={attempt.id} data-attempt-id={attempt.id}>
                  <TableCell>
                    <span className="block max-w-56 min-w-36">
                      <span className="block truncate font-medium" title={name}>
                        {name}
                      </span>
                      <span className="block truncate text-xs text-text-muted">
                        {attempt.user?.email ?? attempt.user_id}
                      </span>
                    </span>
                  </TableCell>
                  <TableCell mono>ke-{attempt.attempt_number}</TableCell>
                  <TableCell>
                    <span className="flex min-w-40 flex-col gap-0.5 font-mono text-xs text-text-muted tabular-nums">
                      <span>Mulai {formatDateTime(attempt.started_at)}</span>
                      {attempt.submitted_at !== undefined ? (
                        <span>Selesai {formatDateTime(attempt.submitted_at)}</span>
                      ) : (
                        attempt.deadline_at !== undefined && (
                          <span>Batas {formatDateTime(attempt.deadline_at)}</span>
                        )
                      )}
                    </span>
                  </TableCell>
                  <TableCell>
                    <span className="flex min-w-36 flex-col items-start gap-1">
                      <StatusIndicator label={state.label} tone={state.tone} />
                      {attempt.submit_reason !== undefined && (
                        <span className="text-xs text-text-muted">
                          {SUBMIT_REASON_LABELS[attempt.submit_reason]}
                        </span>
                      )}
                    </span>
                  </TableCell>
                  <TableCell mono={attempt.score !== undefined} className="whitespace-nowrap">
                    {attempt.score !== undefined
                      ? `${formatScore(attempt.score)} / ${formatScore(attempt.max_score)}`
                      : '–'}
                  </TableCell>
                  <TableCell className="text-right whitespace-nowrap">
                    <Button
                      variant="ghost"
                      size="sm"
                      aria-label={`${attempt.status === 'grading' ? 'Nilai' : 'Periksa'} jawaban ${name}`}
                      onClick={() => setReviewing(attempt)}
                    >
                      {attempt.status === 'grading' ? 'Nilai esai' : 'Periksa'}
                    </Button>
                    {open && (
                      <Button
                        variant="ghost-danger"
                        size="sm"
                        aria-label={`Akhiri paksa ujian ${name}`}
                        onClick={() => setForcing({ kind: 'one', attempt })}
                      >
                        Akhiri Paksa
                      </Button>
                    )}
                  </TableCell>
                </TableRow>
              )
            })
          )}
        </TableBody>
      </Table>

      <Pagination
        page={page}
        pageSize={PAGE_SIZE}
        total={query.data?.total ?? 0}
        busy={query.isFetching}
        onPageChange={setPage}
      />

      {reviewing !== null && (
        <AttemptReviewDialog
          quizId={quiz.id}
          attempt={reviewing}
          onClose={() => setReviewing(null)}
        />
      )}

      {forcing !== null && (
        <ConfirmDialog
          title={forcing.kind === 'all' ? 'Akhiri semua ujian yang berjalan?' : 'Akhiri paksa ujian ini?'}
          confirmLabel="Akhiri Paksa"
          pendingLabel="Mengakhiri…"
          errorByStatus={FORCE_ERRORS_BY_STATUS}
          onConfirm={confirmForce}
          onClose={() => setForcing(null)}
        >
          <p>
            {forcing.kind === 'all'
              ? `${openCount} peserta yang masih mengerjakan akan langsung dihentikan.`
              : `Ujian ${participantLabel(forcing.attempt)} akan langsung dihentikan.`}
          </p>
          <p className="text-text-muted">
            Jawaban yang sudah tersimpan di server dikumpulkan dan dinilai otomatis. Layar ujian
            peserta terkunci saat itu juga dan tidak bisa dibuka lagi.
          </p>
        </ConfirmDialog>
      )}
    </section>
  )
}
