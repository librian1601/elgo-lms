import { Download } from 'lucide-react'
import { useState } from 'react'
import { useSearchParams } from 'react-router'
import {
  Button,
  buttonClassName,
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
import { ErrorNotice } from '../../courses/components/Feedback.tsx'
import { Pagination } from '../../courses/components/Pagination.tsx'
import { usePageParam, useUpdateParams } from '../../courses/hooks/useUrlState.ts'
import { toFormError } from '../../courses/utils/format.ts'
import { resolveDownloadUrl } from '../api.ts'
import { useSubmissionsQuery } from '../hooks/useSubmissionQueries.ts'
import type { AssignmentDetail, Submission } from '../types.ts'
import { formatDateTime, formatScore, participantName } from '../utils/format.ts'
import { GradeDialog } from './GradeDialog.tsx'

const PAGE_SIZE = 20

const STATUS_OPTIONS = [
  { value: '', label: 'Semua pengumpulan' },
  { value: 'submitted', label: 'Menunggu nilai' },
  { value: 'graded', label: 'Sudah dinilai' },
]

/** Every student's submission, oldest first, for whoever may grade. */
export function GradingPanel({ assignment }: { readonly assignment: AssignmentDetail }) {
  const [params] = useSearchParams()
  const update = useUpdateParams()
  const [page, setPage] = usePageParam()
  const raw = params.get('status')
  const status = raw === 'submitted' || raw === 'graded' ? raw : undefined
  const query = useSubmissionsQuery(assignment.id, {
    limit: PAGE_SIZE,
    offset: (page - 1) * PAGE_SIZE,
    status,
  })
  const [reviewing, setReviewing] = useState<Submission | null>(null)
  const items = query.data?.items ?? []

  return (
    <section aria-labelledby="grading-heading" className="space-y-4 border-t border-border pt-6">
      <div className="flex flex-wrap items-end justify-between gap-3">
        <div>
          <h2 id="grading-heading" className="font-display text-xl font-semibold text-foreground">
            Penilaian
          </h2>
          <p className="text-sm text-text-muted tabular-nums">
            {query.data !== undefined ? `${query.data.total} pengumpulan` : ''}
          </p>
        </div>
        <div className="w-52">
          <Select
            aria-label="Saring status pengumpulan"
            name="status"
            value={status ?? ''}
            options={STATUS_OPTIONS}
            onChange={(event) => update({ status: event.target.value, page: null })}
          />
        </div>
      </div>

      {query.isError && (
        <ErrorNotice
          message={
            toFormError(query.error, { 403: 'Anda tidak berwenang menilai tugas ini.' }).message
          }
          onRetry={() => void query.refetch()}
        />
      )}

      <Table>
        <TableHead>
          <TableRow>
            <TableHeaderCell>Peserta</TableHeaderCell>
            <TableHeaderCell>Dikirim</TableHeaderCell>
            <TableHeaderCell>Lampiran</TableHeaderCell>
            <TableHeaderCell>Nilai</TableHeaderCell>
            <TableHeaderCell className="text-right">Aksi</TableHeaderCell>
          </TableRow>
        </TableHead>
        <TableBody>
          {query.isPending ? (
            <TableEmpty colSpan={5} message="Memuat pengumpulan…" />
          ) : items.length === 0 ? (
            <TableEmpty
              colSpan={5}
              message={
                page > 1
                  ? 'Halaman ini kosong.'
                  : status !== undefined
                    ? 'Tidak ada pengumpulan dengan status ini.'
                    : 'Belum ada peserta yang mengumpulkan.'
              }
            />
          ) : (
            items.map((submission) => {
              const name = participantName(submission)
              const graded = submission.score !== undefined
              return (
                <TableRow key={submission.id}>
                  <TableCell>
                    <span className="block max-w-56 min-w-36">
                      <span className="block truncate font-medium" title={name}>
                        {name}
                      </span>
                      <span className="block truncate text-xs text-text-muted">
                        {submission.user?.email ?? submission.user_id}
                      </span>
                    </span>
                  </TableCell>
                  <TableCell>
                    <span className="flex min-w-36 flex-col items-start gap-1">
                      <span className="font-mono text-xs text-text-muted tabular-nums">
                        {formatDateTime(submission.submitted_at)}
                      </span>
                      {submission.is_late && (
                        <StatusIndicator label="Terlambat" tone="warning" variant="badge" />
                      )}
                    </span>
                  </TableCell>
                  <TableCell>
                    {submission.download_url !== undefined ? (
                      <a
                        href={resolveDownloadUrl(submission.download_url)}
                        aria-label={`Unduh lampiran ${name}`}
                        title={submission.file_name}
                        className={buttonClassName('ghost', 'sm', '-ml-2.5')}
                      >
                        <Download className="h-3.5 w-3.5" aria-hidden="true" />
                        <span>Unduh</span>
                      </a>
                    ) : (
                      <span className="text-xs text-text-muted">Tidak ada</span>
                    )}
                  </TableCell>
                  <TableCell className="whitespace-nowrap">
                    {graded ? (
                      <span className="font-mono tabular-nums">
                        {formatScore(submission.score ?? 0)} / {formatScore(assignment.max_score)}
                      </span>
                    ) : (
                      <StatusIndicator label="Perlu dinilai" tone="warning" variant="badge" />
                    )}
                  </TableCell>
                  <TableCell className="text-right whitespace-nowrap">
                    <Button
                      size="sm"
                      variant={graded ? 'ghost' : 'secondary'}
                      aria-label={`${graded ? 'Ubah nilai' : 'Beri nilai'} ${name}`}
                      onClick={() => setReviewing(submission)}
                    >
                      {graded ? 'Ubah nilai' : 'Beri Nilai'}
                    </Button>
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
        <GradeDialog
          assignment={assignment}
          submission={reviewing}
          listed={items}
          onClose={() => setReviewing(null)}
        />
      )}
    </section>
  )
}
