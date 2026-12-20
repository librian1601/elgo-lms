import { CheckCheck } from 'lucide-react'
import { useState } from 'react'
import { Navigate, useParams } from 'react-router'
import type { FormPageCrumb } from '../../../components/layout/FormPageLayout.tsx'
import {
  Button,
  Table,
  TableBody,
  TableCell,
  TableEmpty,
  TableHead,
  TableHeaderCell,
  TableRow,
  cn,
} from '../../../components/ui/index.ts'
import { useI18n } from '../../../core/i18n/index.ts'
import { FormPage } from '../../courses/components/FormPage.tsx'
import { FormPageUnavailable } from '../../courses/components/FormPageUnavailable.tsx'
import { courseCrumb } from '../../courses/utils/routes.ts'
import { CourseGroupFilter } from '../../courses/groups/components/CourseGroupFilter.tsx'
import { useCourseGroupFilter } from '../../courses/groups/hooks.ts'
import type { CourseGroupFilterState } from '../../courses/groups/hooks.ts'
import {
  buildInitialRollCallDraft,
  isRollCallDirty,
  markAllPresent,
  toPutAttendanceRecords,
} from '../attendance/guards.ts'
import { ATTENDANCE_STATUSES } from '../attendance/types.ts'
import type {
  AttendanceSessionRecords,
  AttendanceStatus,
  RollCallDraftRow,
} from '../attendance/types.ts'
import {
  useAttendanceSessionMutations,
  useAttendanceSessionRecordsQuery,
} from '../attendance/useAttendanceQueries.ts'
import { useActivityManagedCourse } from '../hooks/useActivityFormAccess.ts'
import { useActivityQuery } from '../hooks/useActivityQueries.ts'
import type { Activity } from '../types.ts'
import { activityRoute, formatDateTime, invalidField } from '../utils/format.ts'

function statusButtonClasses(status: AttendanceStatus, active: boolean): string {
  if (!active) {
    return 'border-border bg-surface text-text-muted hover:bg-surface-muted hover:text-foreground'
  }
  switch (status) {
    case 'present':
      return 'border-success bg-success-soft text-success-foreground'
    case 'late':
      return 'border-warning bg-warning-soft text-warning-foreground'
    case 'excused':
      return 'border-primary bg-activity-attendance-bg text-activity-attendance-fg'
    case 'absent':
      return 'border-danger bg-danger-soft text-danger-foreground'
  }
}

function statusLabel(status: AttendanceStatus, t: ReturnType<typeof useI18n>['t']): string {
  switch (status) {
    case 'present':
      return t('activity.attendance.statusPresent')
    case 'late':
      return t('activity.attendance.statusLate')
    case 'excused':
      return t('activity.attendance.statusExcused')
    case 'absent':
      return t('activity.attendance.statusAbsent')
  }
}

function RollCallForm({
  activity,
  data,
  breadcrumbs,
  groupFilter,
}: {
  readonly activity: Activity
  readonly data: AttendanceSessionRecords
  readonly breadcrumbs: readonly FormPageCrumb[]
  /** Narrows the roll to one group; changing it asks first when marks are unsaved. */
  readonly groupFilter: CourseGroupFilterState
}) {
  const { t, locale } = useI18n()
  const { saveRecords } = useAttendanceSessionMutations(activity.id)
  const [initial] = useState<Readonly<Record<string, RollCallDraftRow>>>(() =>
    buildInitialRollCallDraft(data.items),
  )
  const [draft, setDraft] = useState<Readonly<Record<string, RollCallDraftRow>>>(initial)

  const sessionLabel =
    data.session.title.trim() !== ''
      ? data.session.title
      : t('activity.attendance.untitledSession', { number: 1 })
  const schedule = `${formatDateTime(data.session.starts_at, locale)} – ${formatDateTime(data.session.ends_at, locale)}`

  const setStudentRow = (userId: string, patch: Partial<RollCallDraftRow>) => {
    setDraft((current) => {
      const prev = current[userId] ?? { status: null, remarks: '' }
      return {
        ...current,
        [userId]: { ...prev, ...patch },
      }
    })
  }

  const submit = async (): Promise<string> => {
    const records = toPutAttendanceRecords(data.items, draft)
    if (records.length === 0) {
      throw invalidField('records', t('activity.attendance.errNoStatusSelected'))
    }
    await saveRecords.mutateAsync({ sessionId: data.session.id, records })
    return activityRoute(activity)
  }

  return (
    <FormPage
      title={t('activity.attendance.takeTitle')}
      description={t('activity.attendance.takeDesc', { session: sessionLabel, schedule })}
      breadcrumbs={breadcrumbs}
      fallbackPath={activityRoute(activity)}
      width="wide"
      isDirty={isRollCallDirty(data.items, draft, initial)}
      submitLabel={t('activity.attendance.saveRecords')}
      pendingLabel={t('activity.attendance.savingRecords')}
      errorByStatus={{ 403: t('activity.attendance.sessionForbidden') }}
      onSubmit={submit}
    >
      {(errors) => (
        <div className="space-y-4">
          <CourseGroupFilter filter={groupFilter} />
          {data.items.length > 0 && (
            <div className="flex flex-wrap items-center justify-between gap-2">
              {errors['records'] !== undefined ? (
                <p role="alert" className="text-xs font-medium text-danger">
                  {errors['records']}
                </p>
              ) : (
                <span className="text-xs text-text-muted">
                  {t('activity.attendance.sessionMarkedCount', {
                    count: toPutAttendanceRecords(data.items, draft).length,
                  })}
                </span>
              )}
              <Button
                type="button"
                variant="secondary"
                size="sm"
                onClick={() => setDraft((current) => markAllPresent(data.items, current))}
              >
                <CheckCheck className="h-4 w-4" aria-hidden="true" />
                <span>{t('activity.attendance.markAllPresent')}</span>
              </Button>
            </div>
          )}

          <Table>
            <TableHead>
              <TableRow>
                <TableHeaderCell>{t('activity.attendance.colStudent')}</TableHeaderCell>
                <TableHeaderCell>{t('activity.attendance.colStatus')}</TableHeaderCell>
                <TableHeaderCell>{t('activity.attendance.colRemarks')}</TableHeaderCell>
              </TableRow>
            </TableHead>
            <TableBody>
              {data.items.length === 0 ? (
                <TableEmpty colSpan={3} message={t('activity.attendance.noEnrolledStudents')} />
              ) : (
                data.items.map((student) => {
                  const row = draft[student.user_id] ?? { status: null, remarks: '' }
                  return (
                    <TableRow key={student.user_id}>
                      <TableCell>
                        <div className="min-w-0">
                          <p className="font-medium text-foreground">{student.full_name}</p>
                          <p className="text-xs text-text-muted">@{student.username}</p>
                        </div>
                      </TableCell>
                      <TableCell>
                        <div
                          role="radiogroup"
                          aria-label={`${t('activity.attendance.colStatus')} ${student.full_name}`}
                          className="flex flex-wrap gap-1.5"
                        >
                          {ATTENDANCE_STATUSES.map((status) => {
                            const active = row.status === status
                            return (
                              <button
                                key={status}
                                type="button"
                                role="radio"
                                aria-checked={active}
                                onClick={() => setStudentRow(student.user_id, { status })}
                                className={cn(
                                  'rounded-sm border px-2.5 py-1 text-xs font-medium transition-colors',
                                  statusButtonClasses(status, active),
                                )}
                              >
                                {statusLabel(status, t)}
                              </button>
                            )
                          })}
                        </div>
                      </TableCell>
                      <TableCell>
                        <input
                          type="text"
                          value={row.remarks}
                          maxLength={500}
                          aria-label={`${t('activity.attendance.colRemarks')} ${student.full_name}`}
                          placeholder={t('activity.attendance.remarksPlaceholder')}
                          onChange={(event) =>
                            setStudentRow(student.user_id, { remarks: event.target.value })
                          }
                          className="w-full min-w-40 rounded-sm border border-border bg-surface px-2.5 py-1.5 text-xs text-foreground placeholder:text-text-muted focus:border-primary focus:outline-none"
                        />
                      </TableCell>
                    </TableRow>
                  )
                })
              )}
            </TableBody>
          </Table>
        </div>
      )}
    </FormPage>
  )
}

function RollCallLoader({
  activity,
  sessionId,
  breadcrumbs,
}: {
  readonly activity: Activity
  readonly sessionId: string
  readonly breadcrumbs: readonly FormPageCrumb[]
}) {
  const { t } = useI18n()
  const groupFilter = useCourseGroupFilter(activity.course_id)
  const query = useAttendanceSessionRecordsQuery(sessionId, true, groupFilter.groupId)

  if (query.data !== undefined && query.isFetchedAfterMount) {
    return (
      <RollCallForm
        // A new roll for each group, so that marks never carry over.
        key={groupFilter.groupId ?? 'all'}
        activity={activity}
        data={query.data}
        breadcrumbs={breadcrumbs}
        groupFilter={groupFilter}
      />
    )
  }

  return (
    <FormPageUnavailable
      title={t('activity.attendance.takeTitle')}
      breadcrumbs={breadcrumbs}
      fallbackPath={activityRoute(activity)}
      width="wide"
      error={query.isError ? query.error : undefined}
      onRetry={() => void query.refetch()}
      loadingLabel={t('activity.attendance.loading')}
      notFound={{
        title: t('activity.attendance.sessionNotFoundTitle'),
        body: t('activity.attendance.sessionNotFoundBody'),
      }}
    />
  )
}

/** Dedicated full-page teacher bulk roll-call workflow (with useBlocker). */
export function AttendanceTakePage() {
  const { t } = useI18n()
  const { courseId = '', activityId = '', sessionId = '' } = useParams()
  const pageTitle = t('activity.attendance.takeTitle')
  const fallbackPath = activityRoute({ course_id: courseId, id: activityId })

  const activityQuery = useActivityQuery(activityId)
  const access = useActivityManagedCourse(courseId)
  const activity = activityQuery.data

  if (activity === undefined) {
    return (
      <FormPageUnavailable
        title={pageTitle}
        breadcrumbs={[{ label: pageTitle }]}
        fallbackPath={fallbackPath}
        width="wide"
        error={activityQuery.isError ? activityQuery.error : undefined}
        onRetry={() => void activityQuery.refetch()}
        loadingLabel={t('common.loadingActivity')}
        notFound={{ title: t('activity.notFoundTitle'), body: t('activity.notFoundBody') }}
      />
    )
  }

  if (activity.course_id !== courseId || activity.kind !== 'attendance' || sessionId === '') {
    return <Navigate to={activityRoute(activity)} replace />
  }

  if (access.unavailable !== undefined) {
    return (
      <FormPageUnavailable
        title={pageTitle}
        breadcrumbs={[{ label: pageTitle }]}
        fallbackPath={fallbackPath}
        width="wide"
        {...access.unavailable}
      />
    )
  }

  const breadcrumbs: readonly FormPageCrumb[] = [
    courseCrumb(access.course),
    { label: activity.title, to: activityRoute(activity) },
    { label: pageTitle },
  ]

  return (
    <RollCallLoader
      key={sessionId}
      activity={activity}
      sessionId={sessionId}
      breadcrumbs={breadcrumbs}
    />
  )
}
