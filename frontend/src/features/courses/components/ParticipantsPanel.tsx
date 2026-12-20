import { UserPlus } from 'lucide-react'
import { useState } from 'react'
import { Link } from 'react-router'
import { useReturnToState } from '../../../components/layout/formPageNavigation.ts'
import {
  Button,
  StatusIndicator,
  buttonClassName,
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
import { CourseCohortSyncsSection } from '../../cohorts/components/CourseCohortSyncsSection.tsx'
import { CourseGroupFilter } from '../groups/components/CourseGroupFilter.tsx'
import { useCourseGroupFilter } from '../groups/hooks.ts'
import {
  PARTICIPANTS_PAGE_SIZE,
  useEnrollmentMutations,
  useEnrollmentsQuery,
} from '../hooks/useEnrollmentQueries.ts'
import { usePageParam } from '../hooks/useUrlState.ts'
import type { EnrolMethod, Enrollment } from '../types.ts'
import {
  getCourseRoleLabel,
  getEnrollmentStatusMeta,
  toFormError,
} from '../utils/format.ts'
import { editParticipantRoute, newParticipantRoute } from '../utils/routes.ts'
import { ConfirmDialog } from './ConfirmDialog.tsx'
import { ErrorNotice } from './Feedback.tsx'
import { Pagination } from './Pagination.tsx'

export interface ParticipantsPanelProps {
  readonly courseId: string
  readonly canManageCohortSyncs?: boolean
  readonly showCohortSyncEditHint?: boolean
}

export function ParticipantsPanel({
  courseId,
  canManageCohortSyncs = true,
  showCohortSyncEditHint = false,
}: ParticipantsPanelProps) {
  const { t, locale, formatDate, formatNumber } = useI18n()
  const currentUserId = useAuthStore((state) => state.user?.id)
  const [page, setPage] = usePageParam()
  const groupFilter = useCourseGroupFilter(courseId)
  const query = useEnrollmentsQuery(courseId, {
    limit: PARTICIPANTS_PAGE_SIZE,
    offset: (page - 1) * PARTICIPANTS_PAGE_SIZE,
    ...(groupFilter.groupId !== undefined ? { groupId: groupFilter.groupId } : {}),
  })
  const { remove } = useEnrollmentMutations(courseId)
  // Carries ?tab=participants&page=…, so saving lands back on this page of the list.
  const returnTo = useReturnToState()
  const [removing, setRemoving] = useState<Enrollment | null>(null)
  const items = query.data?.items ?? []

  const participantName = (enrollment: Enrollment): string =>
    enrollment.user?.full_name ?? t('course.participants.unavailableAccount')

  const enrolMethodLabel = (method: EnrolMethod): string => {
    switch (method) {
      case 'cohort_sync':
        return t('course.participants.methodCohortSync')
      case 'self_enrol_key':
        return t('course.participants.methodSelfEnrol')
      default:
        return t('course.participants.methodManual')
    }
  }

  return (
    <div className="space-y-4">
      <h2 className="sr-only">{t('course.tabParticipants')}</h2>
      <div className="flex flex-wrap items-end justify-between gap-3">
        <div className="flex flex-wrap items-end gap-4">
          <CourseGroupFilter filter={groupFilter} />
          <p className="text-sm text-text-muted tabular-nums sm:pb-2">
            {query.data !== undefined
              ? t('course.participants.count', { count: formatNumber(query.data.total) })
              : ''}
          </p>
        </div>
        <Link
          to={newParticipantRoute(courseId)}
          state={returnTo}
          className={buttonClassName('primary')}
        >
          <UserPlus className="h-4 w-4" aria-hidden="true" />
          <span>{t('course.participants.addManual')}</span>
        </Link>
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
            <TableHeaderCell>{t('course.participants.colMethod')}</TableHeaderCell>
            <TableHeaderCell>{t('course.participants.colStatus')}</TableHeaderCell>
            <TableHeaderCell>{t('course.participants.colEnrolled')}</TableHeaderCell>
            <TableHeaderCell className="text-end">{t('course.participants.colActions')}</TableHeaderCell>
          </TableRow>
        </TableHead>
        <TableBody>
          {query.isPending ? (
            <TableEmpty colSpan={6} message={t('course.participants.loading')} />
          ) : items.length === 0 ? (
            <TableEmpty
              colSpan={6}
              message={
                page > 1
                  ? t('catalog.emptyPage')
                  : groupFilter.groupId !== undefined
                    ? t('groups.filter.emptyGroup')
                    : t('course.participants.empty')
              }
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
                        {enrollment.user?.email ?? (enrollment.user !== undefined ? `@${enrollment.user.username}` : enrollment.user_id)}
                      </span>
                    </span>
                  </TableCell>
                  <TableCell className="whitespace-nowrap">
                    {getCourseRoleLabel(enrollment.role_slug, locale)}
                  </TableCell>
                  <TableCell className="text-xs whitespace-nowrap text-text-muted">
                    {enrolMethodLabel(enrollment.enrol_method)}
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
                    <Link
                      to={editParticipantRoute(courseId, enrollment.user_id)}
                      state={returnTo}
                      aria-label={t('course.participants.editAria', { name })}
                      className={buttonClassName('ghost', 'sm')}
                    >
                      {t('course.participants.edit')}
                    </Link>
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

      <CourseCohortSyncsSection
        courseId={courseId}
        canManageSyncs={canManageCohortSyncs}
        showEditModeHint={showCohortSyncEditHint}
      />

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
