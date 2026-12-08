import { UserPlus } from 'lucide-react'
import { useState } from 'react'
import {
  Button,
  StatusIndicator,
  Table,
  TableBody,
  TableCell,
  TableEmpty,
  TableHead,
  TableHeaderCell,
  TableRow,
} from '../../../components/ui/index.ts'
import { useAuthStore } from '../../../core/auth/index.ts'
import {
  PARTICIPANTS_PAGE_SIZE,
  useEnrollmentMutations,
  useEnrollmentsQuery,
} from '../hooks/useEnrollmentQueries.ts'
import { usePageParam } from '../hooks/useUrlState.ts'
import type { Enrollment } from '../types.ts'
import { ENROLLMENT_STATUS, formatDate, ROLE_LABELS, toFormError } from '../utils/format.ts'
import { AddParticipantDialog } from './AddParticipantDialog.tsx'
import { ConfirmDialog } from './ConfirmDialog.tsx'
import { EditParticipantDialog } from './EditParticipantDialog.tsx'
import { ErrorNotice } from './Feedback.tsx'
import { Pagination } from './Pagination.tsx'

function participantName(enrollment: Enrollment): string {
  return enrollment.user?.full_name ?? 'Akun tidak tersedia'
}

export function ParticipantsPanel({ courseId }: { readonly courseId: string }) {
  const currentUserId = useAuthStore((state) => state.user?.id)
  const [page, setPage] = usePageParam()
  const query = useEnrollmentsQuery(courseId, {
    limit: PARTICIPANTS_PAGE_SIZE,
    offset: (page - 1) * PARTICIPANTS_PAGE_SIZE,
  })
  const { remove } = useEnrollmentMutations(courseId)
  const [adding, setAdding] = useState(false)
  const [editing, setEditing] = useState<Enrollment | null>(null)
  const [removing, setRemoving] = useState<Enrollment | null>(null)
  const items = query.data?.items ?? []

  return (
    <div className="space-y-4">
      <h2 className="sr-only">Peserta</h2>
      <div className="flex flex-wrap items-center justify-between gap-3">
        <p className="text-sm text-text-muted tabular-nums">
          {query.data !== undefined ? `${query.data.total} peserta terdaftar` : ''}
        </p>
        <Button variant="primary" onClick={() => setAdding(true)}>
          <UserPlus className="h-4 w-4" aria-hidden="true" />
          <span>Tambah Peserta Manual</span>
        </Button>
      </div>

      {query.isError && (
        <ErrorNotice
          message={toFormError(query.error).message}
          onRetry={() => void query.refetch()}
        />
      )}

      <Table>
        <TableHead>
          <TableRow>
            <TableHeaderCell>Nama</TableHeaderCell>
            <TableHeaderCell>Peran</TableHeaderCell>
            <TableHeaderCell>Status</TableHeaderCell>
            <TableHeaderCell>Terdaftar</TableHeaderCell>
            <TableHeaderCell className="text-right">Aksi</TableHeaderCell>
          </TableRow>
        </TableHead>
        <TableBody>
          {query.isPending ? (
            <TableEmpty colSpan={5} message="Memuat peserta…" />
          ) : items.length === 0 ? (
            <TableEmpty
              colSpan={5}
              message={page > 1 ? 'Halaman ini kosong.' : 'Belum ada peserta.'}
            />
          ) : (
            items.map((enrollment) => {
              const status = ENROLLMENT_STATUS[enrollment.status]
              const name = participantName(enrollment)
              return (
                <TableRow key={enrollment.id}>
                  <TableCell>
                    <span className="block max-w-64 min-w-40">
                      <span className="block truncate font-medium" title={name}>
                        {name}
                        {enrollment.user_id === currentUserId && (
                          <span className="font-normal text-text-muted"> (Anda)</span>
                        )}
                      </span>
                      <span className="block truncate text-xs text-text-muted">
                        {enrollment.user?.email ?? enrollment.user_id}
                      </span>
                    </span>
                  </TableCell>
                  <TableCell className="whitespace-nowrap">
                    {ROLE_LABELS[enrollment.role_slug]}
                  </TableCell>
                  <TableCell>
                    <StatusIndicator label={status.label} tone={status.tone} />
                  </TableCell>
                  <TableCell className="font-mono text-xs whitespace-nowrap text-text-muted tabular-nums">
                    {formatDate(enrollment.created_at)}
                  </TableCell>
                  <TableCell className="text-right whitespace-nowrap">
                    <Button
                      variant="ghost"
                      size="sm"
                      aria-label={`Ubah ${name}`}
                      onClick={() => setEditing(enrollment)}
                    >
                      Ubah
                    </Button>
                    <Button
                      variant="ghost-danger"
                      size="sm"
                      aria-label={`Hapus ${name}`}
                      onClick={() => setRemoving(enrollment)}
                    >
                      Hapus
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
        pageSize={PARTICIPANTS_PAGE_SIZE}
        total={query.data?.total ?? 0}
        busy={query.isFetching}
        onPageChange={setPage}
      />

      {adding && <AddParticipantDialog courseId={courseId} onClose={() => setAdding(false)} />}

      {editing !== null && (
        <EditParticipantDialog
          enrollment={editing}
          name={participantName(editing)}
          onClose={() => setEditing(null)}
        />
      )}

      {removing !== null && (
        <ConfirmDialog
          title="Hapus peserta"
          confirmLabel="Hapus peserta"
          pendingLabel="Menghapus…"
          errorByStatus={{ 403: 'Anda tidak berwenang menghapus peserta.' }}
          onConfirm={() => remove.mutateAsync(removing.id)}
          onClose={() => setRemoving(null)}
        >
          <p>
            Keluarkan <span className="font-semibold">{participantName(removing)}</span> dari kelas
            ini?
          </p>
          {removing.user_id === currentUserId && (
            <p className="text-text-muted">
              Ini adalah pendaftaran Anda sendiri. Anda dapat kehilangan akses ke kelas ini.
            </p>
          )}
        </ConfirmDialog>
      )}
    </div>
  )
}
