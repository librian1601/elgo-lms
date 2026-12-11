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
import { useI18n } from '../../../core/i18n/index.ts'
import {
  PARTICIPANTS_PAGE_SIZE,
  useEnrollmentMutations,
  useEnrollmentsQuery,
} from '../hooks/useEnrollmentQueries.ts'
import { usePageParam } from '../hooks/useUrlState.ts'
import type { Enrollment } from '../types.ts'
import {
  getCourseRoleLabel,
  getEnrollmentStatusMeta,
  toFormError,
} from '../utils/format.ts'
import { AddParticipantDialog } from './AddParticipantDialog.tsx'
import { ConfirmDialog } from './ConfirmDialog.tsx'
import { EditParticipantDialog } from './EditParticipantDialog.tsx'
import { ErrorNotice } from './Feedback.tsx'
import { Pagination } from './Pagination.tsx'

export function ParticipantsPanel({ courseId }: { readonly courseId: string }) {
  const { t, locale, formatDate, formatNumber } = useI18n()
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

  const participantName = (enrollment: Enrollment): string =>
    enrollment.user?.full_name ?? t('course.participants.unavailableAccount')

  return (
    <div className="space-y-4">
      <h2 className="sr-only">{t('course.tabParticipants')}</h2>
      <div className="flex flex-wrap items-center justify-between gap-3">
        <p className="text-sm text-text-muted tabular-nums">
          {query.data !== undefined
            ? t('course.participants.count', { count: formatNumber(query.data.total) })
            : ''}
        </p>
        <Button variant="primary" onClick={() => setAdding(true)}>
          <UserPlus className="h-4 w-4" aria-hidden="true" />
          <span>{t('course.participants.addManual')}</span>
        </Button>
      </div>

      {query.isError && (
        <ErrorNotice
          message={toFormError(query.error, undefined, undefined, locale).message}
          onRetry={() => void query.refetch()}
        />
      )}

      <Table>
        <TableHead>
          <TableRow>
            <TableHeaderCell>{t('course.participants.colName')}</TableHeaderCell>
            <TableHeaderCell>{t('course.participants.colRole')}</TableHeaderCell>
            <TableHeaderCell>{t('course.participants.colStatus')}</TableHeaderCell>
            <TableHeaderCell>{t('course.participants.colEnrolled')}</TableHeaderCell>
            <TableHeaderCell className="text-end">{t('course.participants.colActions')}</TableHeaderCell>
          </TableRow>
        </TableHead>
        <TableBody>
          {query.isPending ? (
            <TableEmpty colSpan={5} message={t('course.participants.loading')} />
          ) : items.length === 0 ? (
            <TableEmpty
              colSpan={5}
              message={page > 1 ? t('catalog.emptyPage') : t('course.participants.empty')}
            />
          ) : (
            items.map((enrollment) => {
              const status = getEnrollmentStatusMeta(enrollment.status, locale)
              const name = participantName(enrollment)
              return (
                <TableRow key={enrollment.id}>
                  <TableCell>
                    <span className="block max-w-64 min-w-40">
                      <span className="block truncate font-medium" title={name}>
                        {name}
                        {enrollment.user_id === currentUserId && (
                          <span className="font-normal text-text-muted">
                            {' '}
                            {t('course.participants.you')}
                          </span>
                        )}
                      </span>
                      <span className="block truncate text-xs text-text-muted">
                        {enrollment.user?.email ?? enrollment.user_id}
                      </span>
                    </span>
                  </TableCell>
                  <TableCell className="whitespace-nowrap">
                    {getCourseRoleLabel(enrollment.role_slug, locale)}
                  </TableCell>
                  <TableCell>
                    <StatusIndicator label={status.label} tone={status.tone} />
                  </TableCell>
                  <TableCell className="text-xs whitespace-nowrap text-text-muted tabular-nums">
                    {formatDate(enrollment.created_at, {
                      day: 'numeric',
                      month: 'short',
                      year: 'numeric',
                    })}
                  </TableCell>
                  <TableCell className="text-end whitespace-nowrap">
                    <Button
                      variant="ghost"
                      size="sm"
                      aria-label={t('course.participants.editAria', { name })}
                      onClick={() => setEditing(enrollment)}
                    >
                      {t('course.participants.edit')}
                    </Button>
                    <Button
                      variant="ghost-danger"
                      size="sm"
                      aria-label={t('course.participants.removeAria', { name })}
                      onClick={() => setRemoving(enrollment)}
                    >
                      {t('common.delete')}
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
          title={t('course.participants.removeTitle')}
          confirmLabel={t('course.participants.removeConfirm')}
          pendingLabel={t('common.deleting')}
          errorByStatus={{ 403: t('course.participants.removeForbidden') }}
          onConfirm={() => remove.mutateAsync(removing.id)}
          onClose={() => setRemoving(null)}
        >
          <p>
            {t('course.participants.removeBodyPrefix')}{' '}
            <span className="font-semibold">{participantName(removing)}</span>{' '}
            {t('course.participants.removeBodySuffix')}
          </p>
          {removing.user_id === currentUserId && (
            <p className="text-text-muted">{t('course.participants.removeSelfWarning')}</p>
          )}
        </ConfirmDialog>
      )}
    </div>
  )
}
