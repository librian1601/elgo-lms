import {
  CalendarCheck2,
  ClipboardCheck,
  Clock,
  Download,
  KeyRound,
  Pencil,
  Plus,
  Trash2,
} from 'lucide-react'
import { useMemo, useState } from 'react'
import { Link } from 'react-router'
import { ApiError } from '../../../api/types.ts'
import { useReturnToState } from '../../../components/layout/formPageNavigation.ts'
import {
  Button,
  Input,
  StatusIndicator,
  Table,
  TableBody,
  TableCell,
  TableEmpty,
  TableHead,
  TableHeaderCell,
  TableRow,
  buttonClassName,
  cn,
} from '../../../components/ui/index.ts'
import type { StatusTone } from '../../../components/ui/index.ts'
import { useI18n } from '../../../core/i18n/index.ts'
import { ExtensionSlot } from '../../../core/plugins/index.ts'
import { ConfirmDialog } from '../../courses/components/ConfirmDialog.tsx'
import { ErrorNotice } from '../../courses/components/Feedback.tsx'
import { toFormError } from '../../courses/utils/format.ts'
import { saveFile } from '../../gradebook/utils/format.ts'
import { exportAttendanceCsv } from '../attendance/api.ts'
import type {
  AttendanceSession,
  AttendanceStatus,
  AttendanceStudentSummary,
} from '../attendance/types.ts'
import {
  useAttendanceSessionMutations,
  useAttendanceSessionsQuery,
  useAttendanceSummaryQuery,
} from '../attendance/useAttendanceQueries.ts'
import {
  editAttendanceSessionRoute,
  formatDateTime,
  newAttendanceSessionRoute,
  takeAttendanceSessionRoute,
} from '../utils/format.ts'
import { CourseGroupFilter } from '../../courses/groups/components/CourseGroupFilter.tsx'
import { useCourseGroupFilter } from '../../courses/groups/hooks.ts'
import { pathWithGroupParam } from '../../courses/groups/utils.ts'

export interface AttendanceViewProps {
  readonly courseId: string
  readonly activityId: string
}

type AttendanceTab = 'sessions' | 'summary'

function statusMeta(
  status: AttendanceStatus | undefined,
  t: ReturnType<typeof useI18n>['t'],
): { readonly label: string; readonly tone: StatusTone } {
  switch (status) {
    case 'present':
      return { label: t('activity.attendance.statusPresent'), tone: 'success' }
    case 'late':
      return { label: t('activity.attendance.statusLate'), tone: 'warning' }
    case 'excused':
      return { label: t('activity.attendance.statusExcused'), tone: 'neutral' }
    case 'absent':
      return { label: t('activity.attendance.statusAbsent'), tone: 'danger' }
    default:
      return { label: t('activity.attendance.statusUnmarked'), tone: 'neutral' }
  }
}

function sessionDisplayTitle(
  session: AttendanceSession,
  index: number,
  t: ReturnType<typeof useI18n>['t'],
): string {
  return session.title.trim() !== ''
    ? session.title
    : t('activity.attendance.untitledSession', { number: index + 1 })
}

function mapSelfMarkError(
  cause: unknown,
  t: ReturnType<typeof useI18n>['t'],
  locale: ReturnType<typeof useI18n>['locale'],
): string {
  if (cause instanceof ApiError) {
    if (cause.status === 429 || cause.code === 'rate_limited') {
      return t('activity.attendance.errRateLimited')
    }
    switch (cause.code) {
      case 'invalid_attendance_code':
        return t('activity.attendance.errInvalidPin')
      case 'attendance_self_mark_closed':
        return t('activity.attendance.errSelfMarkClosed')
      case 'attendance_self_mark_disabled':
        return t('activity.attendance.errSelfMarkDisabled')
      case 'attendance_already_marked':
        return t('activity.attendance.errAlreadyMarked')
    }
  }
  return toFormError(cause, undefined, undefined, locale).message
}

function StudentSelfMarkCard({
  activityId,
  session,
  sessionTitle,
}: {
  readonly activityId: string
  readonly session: AttendanceSession
  readonly sessionTitle: string
}) {
  const { t, locale } = useI18n()
  const { selfMark } = useAttendanceSessionMutations(activityId)
  const [pin, setPin] = useState('')
  const [error, setError] = useState<string | null>(null)
  const [done, setDone] = useState(false)

  const handleSubmit = async (event: React.FormEvent) => {
    event.preventDefault()
    if (session.requires_code && pin.trim() === '') {
      setError(t('activity.attendance.errPinRequired'))
      return
    }
    setError(null)
    try {
      await selfMark.mutateAsync({ sessionId: session.id, code: pin })
      setDone(true)
    } catch (cause: unknown) {
      setError(mapSelfMarkError(cause, t, locale))
    }
  }

  return (
    <section className="space-y-3 rounded-md border border-primary/50 bg-activity-attendance-bg/50 p-5 shadow-card">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div className="space-y-0.5">
          <p className="inline-flex items-center gap-1.5 text-xs font-semibold uppercase tracking-wide text-activity-attendance-fg">
            <CalendarCheck2 className="h-3.5 w-3.5" aria-hidden="true" />
            <span>{t('activity.attendance.selfMarkCardTitle')}</span>
          </p>
          <h3 className="font-display text-base font-semibold text-foreground">{sessionTitle}</h3>
        </div>
        <StatusIndicator
          label={t('activity.attendance.sessionLiveNow')}
          tone="success"
          variant="badge"
        />
      </div>

      <p className="text-sm text-text-muted">
        {t('activity.attendance.selfMarkCardBody')} ·{' '}
        <span className="font-mono text-xs tabular-nums">
          {formatDateTime(session.starts_at, locale)} – {formatDateTime(session.ends_at, locale)}
        </span>
      </p>

      {done && (
        <div
          role="status"
          aria-live="polite"
          className="rounded-sm border border-success bg-success-soft px-3 py-2 text-sm text-success-foreground"
        >
          {t('activity.attendance.selfMarkSuccess')}
        </div>
      )}

      {error !== null && <ErrorNotice message={error} />}

      {!done && (
        <form
          onSubmit={(event) => void handleSubmit(event)}
          className="flex flex-col gap-3 sm:flex-row sm:items-end"
        >
          {session.requires_code && (
            <div className="sm:w-64">
              <Input
                label={t('activity.attendance.selfMarkPinInputLabel')}
                name={`pin-${session.id}`}
                value={pin}
                onChange={(event) => {
                  setPin(event.target.value)
                  setError(null)
                }}
                placeholder={t('activity.attendance.selfMarkPinPlaceholder')}
                maxLength={32}
                autoComplete="off"
                spellCheck={false}
                required
              />
            </div>
          )}
          <Button type="submit" loading={selfMark.isPending}>
            {selfMark.isPending
              ? t('activity.attendance.selfMarkSubmitting')
              : t('activity.attendance.selfMarkSubmit')}
          </Button>
        </form>
      )}
    </section>
  )
}

function StudentAttendanceSummaryCard({
  summary,
  totalSessions,
}: {
  readonly summary: AttendanceStudentSummary | undefined
  readonly totalSessions: number
}) {
  const { t } = useI18n()
  const rate = summary?.attendance_rate ?? 0
  const present = summary?.present_count ?? 0
  const late = summary?.late_count ?? 0
  const excused = summary?.excused_count ?? 0
  const absent = summary?.absent_count ?? 0
  const unmarked = summary?.unmarked_count ?? totalSessions

  return (
    <section className="space-y-4 rounded-md border border-border bg-surface p-5 shadow-card">
      <div className="flex flex-wrap items-baseline justify-between gap-2">
        <div>
          <h2 className="font-display text-lg font-semibold text-foreground">
            {t('activity.attendance.studentMyRate')}
          </h2>
          <p className="text-xs text-text-muted">{t('activity.attendance.summaryFormulaHint')}</p>
        </div>
        <span className="font-mono text-2xl font-semibold tabular-nums text-activity-attendance-fg">
          {rate.toFixed(1)}%
        </span>
      </div>

      <div
        role="progressbar"
        aria-valuenow={Math.round(rate)}
        aria-valuemin={0}
        aria-valuemax={100}
        aria-label={t('activity.attendance.studentMyRate')}
        className="h-2.5 w-full overflow-hidden rounded-full bg-surface-muted"
      >
        <div
          className="h-full rounded-full bg-activity-attendance-fg transition-all"
          style={{ width: `${Math.min(100, Math.max(0, rate))}%` }}
        />
      </div>

      <dl className="grid grid-cols-2 gap-3 pt-1 sm:grid-cols-5">
        <div className="rounded-sm border border-border bg-bg/50 px-3 py-2">
          <dt className="text-xs text-text-muted">{t('activity.attendance.statusPresent')}</dt>
          <dd className="font-mono text-base font-semibold tabular-nums text-foreground">
            {present}
          </dd>
        </div>
        <div className="rounded-sm border border-border bg-bg/50 px-3 py-2">
          <dt className="text-xs text-text-muted">{t('activity.attendance.statusLate')}</dt>
          <dd className="font-mono text-base font-semibold tabular-nums text-foreground">{late}</dd>
        </div>
        <div className="rounded-sm border border-border bg-bg/50 px-3 py-2">
          <dt className="text-xs text-text-muted">{t('activity.attendance.statusExcused')}</dt>
          <dd className="font-mono text-base font-semibold tabular-nums text-foreground">
            {excused}
          </dd>
        </div>
        <div className="rounded-sm border border-border bg-bg/50 px-3 py-2">
          <dt className="text-xs text-text-muted">{t('activity.attendance.statusAbsent')}</dt>
          <dd className="font-mono text-base font-semibold tabular-nums text-foreground">
            {absent}
          </dd>
        </div>
        <div className="rounded-sm border border-border bg-bg/50 px-3 py-2">
          <dt className="text-xs text-text-muted">{t('activity.attendance.colUnmarked')}</dt>
          <dd className="font-mono text-base font-semibold tabular-nums text-text-muted">
            {unmarked}
          </dd>
        </div>
      </dl>
    </section>
  )
}

function TeacherSummaryTable({
  students,
  totalSessions,
}: {
  readonly students: readonly AttendanceStudentSummary[]
  readonly totalSessions: number
}) {
  const { t } = useI18n()

  return (
    <section className="space-y-3 rounded-md border border-border bg-surface p-5 shadow-card">
      <div className="flex flex-wrap items-baseline justify-between gap-2">
        <div>
          <h2 className="font-display text-lg font-semibold text-foreground">
            {t('activity.attendance.tabSummary')}
          </h2>
          <p className="text-xs text-text-muted">{t('activity.attendance.summaryFormulaHint')}</p>
        </div>
        <span className="font-mono text-xs tabular-nums text-text-muted">
          {t('activity.attendance.summaryTotalSessions', { count: totalSessions })}
        </span>
      </div>

      <Table>
        <TableHead>
          <TableRow>
            <TableHeaderCell>{t('activity.attendance.colStudent')}</TableHeaderCell>
            <TableHeaderCell className="text-end">
              {t('activity.attendance.statusPresent')}
            </TableHeaderCell>
            <TableHeaderCell className="text-end">
              {t('activity.attendance.statusLate')}
            </TableHeaderCell>
            <TableHeaderCell className="text-end">
              {t('activity.attendance.statusExcused')}
            </TableHeaderCell>
            <TableHeaderCell className="text-end">
              {t('activity.attendance.statusAbsent')}
            </TableHeaderCell>
            <TableHeaderCell className="text-end">
              {t('activity.attendance.colUnmarked')}
            </TableHeaderCell>
            <TableHeaderCell className="text-end">
              {t('activity.attendance.colRate')}
            </TableHeaderCell>
          </TableRow>
        </TableHead>
        <TableBody>
          {students.length === 0 ? (
            <TableEmpty colSpan={7} message={t('activity.attendance.summaryEmpty')} />
          ) : (
            students.map((st) => (
              <TableRow key={st.user_id}>
                <TableCell>
                  <div className="min-w-0">
                    <p className="font-medium text-foreground">{st.full_name}</p>
                    <p className="text-xs text-text-muted">
                      @{st.username}
                      {st.email !== undefined && st.email !== '' ? ` · ${st.email}` : ''}
                    </p>
                  </div>
                </TableCell>
                <TableCell mono className="text-end">
                  {st.present_count}
                </TableCell>
                <TableCell mono className="text-end">
                  {st.late_count}
                </TableCell>
                <TableCell mono className="text-end">
                  {st.excused_count}
                </TableCell>
                <TableCell mono className="text-end">
                  {st.absent_count}
                </TableCell>
                <TableCell mono className="text-end text-text-muted">
                  {st.unmarked_count}
                </TableCell>
                <TableCell mono className="text-end font-semibold">
                  {st.attendance_rate.toFixed(1)}%
                </TableCell>
              </TableRow>
            ))
          )}
        </TableBody>
      </Table>
    </section>
  )
}

/** Lazy-loaded Attendance workspace (Teacher sessions/summary & Student check-in/history). */
export function AttendanceView({ courseId, activityId }: AttendanceViewProps) {
  const { t, locale } = useI18n()
  const returnTo = useReturnToState()
  const [tab, setTab] = useState<AttendanceTab>('sessions')
  const [deletingSession, setDeletingSession] = useState<{
    readonly session: AttendanceSession
    readonly title: string
  } | null>(null)
  const [exporting, setExporting] = useState(false)
  const [exportError, setExportError] = useState<string | null>(null)

  const sessionsQuery = useAttendanceSessionsQuery(activityId)
  const managesSessions = sessionsQuery.data?.can_manage === true
  const groupFilter = useCourseGroupFilter(courseId, managesSessions)
  // Only managers narrow by group; the server refuses a group from anyone else.
  const groupId = managesSessions ? groupFilter.groupId : undefined
  const summaryQuery = useAttendanceSummaryQuery(activityId, true, groupId)
  const { remove } = useAttendanceSessionMutations(activityId)

  const slotContext = useMemo(() => ({ courseId, activityId }), [courseId, activityId])

  if (sessionsQuery.isPending) {
    return (
      <p role="status" aria-live="polite" className="text-sm text-text-muted">
        {t('activity.attendance.loading')}
      </p>
    )
  }

  if (sessionsQuery.isError) {
    return (
      <ErrorNotice
        message={toFormError(sessionsQuery.error, undefined, undefined, locale).message}
        onRetry={() => void sessionsQuery.refetch()}
      />
    )
  }

  const { items: sessions, can_manage: canManage } = sessionsQuery.data

  const handleExport = async () => {
    setExporting(true)
    setExportError(null)
    try {
      const file = await exportAttendanceCsv(activityId, groupId)
      saveFile(file.blob, file.filename ?? `attendance-${activityId}.csv`)
    } catch (cause: unknown) {
      setExportError(
        toFormError(cause, { 403: t('activity.attendance.exportForbidden') }, undefined, locale)
          .message,
      )
    } finally {
      setExporting(false)
    }
  }

  if (!canManage) {
    const selfMarkableSessions = sessions
      .map((session, index) => ({
        session,
        title: sessionDisplayTitle(session, index, t),
      }))
      .filter(({ session }) => session.is_open_for_self_mark && session.my_record === undefined)

    return (
      <div className="space-y-6">
        <StudentAttendanceSummaryCard
          summary={summaryQuery.data?.students[0]}
          totalSessions={summaryQuery.data?.total_sessions ?? sessions.length}
        />

        {selfMarkableSessions.map(({ session, title }) => (
          <StudentSelfMarkCard
            key={session.id}
            activityId={activityId}
            session={session}
            sessionTitle={title}
          />
        ))}

        <section className="space-y-3 rounded-md border border-border bg-surface p-5 shadow-card">
          <h2 className="font-display text-lg font-semibold text-foreground">
            {t('activity.attendance.studentHistoryHeading')}
          </h2>

          {sessions.length === 0 ? (
            <p className="text-sm text-text-muted">{t('activity.attendance.emptyStudent')}</p>
          ) : (
            <ul className="divide-y divide-border">
              {sessions.map((session, index) => {
                const title = sessionDisplayTitle(session, index, t)
                const badge = statusMeta(session.my_record?.status, t)
                return (
                  <li
                    key={session.id}
                    className="flex flex-wrap items-start justify-between gap-3 py-3.5 first:pt-1 last:pb-1"
                  >
                    <div className="min-w-0 space-y-1">
                      <p className="text-sm font-medium text-foreground">{title}</p>
                      <p className="inline-flex items-center gap-1.5 font-mono text-xs tabular-nums text-text-muted">
                        <Clock className="h-3.5 w-3.5" aria-hidden="true" />
                        <span>
                          {formatDateTime(session.starts_at, locale)} –{' '}
                          {formatDateTime(session.ends_at, locale)}
                        </span>
                      </p>
                      {session.description !== '' && (
                        <p className="text-xs text-text-muted">{session.description}</p>
                      )}
                      {session.my_record !== undefined && session.my_record.remarks !== '' && (
                        <p className="text-xs text-text-muted">“{session.my_record.remarks}”</p>
                      )}
                    </div>
                    <div className="flex flex-wrap items-center gap-2">
                      {session.my_record?.self_marked && (
                        <span className="rounded-sm border border-border bg-surface-muted px-2 py-0.5 text-xs text-text-muted">
                          {t('activity.attendance.selfMarkedTag')}
                        </span>
                      )}
                      <StatusIndicator label={badge.label} tone={badge.tone} variant="badge" />
                    </div>
                  </li>
                )
              })}
            </ul>
          )}
        </section>

        <ExtensionSlot name="activity.attendance.footer" context={slotContext} />
      </div>
    )
  }

  return (
    <div className="space-y-6">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div
          role="tablist"
          aria-label={t('activity.attendance.tabSessions')}
          className="inline-flex rounded-sm border border-border bg-surface p-0.5"
        >
          <button
            type="button"
            role="tab"
            aria-selected={tab === 'sessions'}
            onClick={() => setTab('sessions')}
            className={cn(
              'rounded-sm px-3 py-1.5 text-xs font-medium transition-colors',
              tab === 'sessions'
                ? 'bg-primary text-primary-foreground'
                : 'text-text-muted hover:text-foreground',
            )}
          >
            {t('activity.attendance.tabSessions')}
          </button>
          <button
            type="button"
            role="tab"
            aria-selected={tab === 'summary'}
            onClick={() => setTab('summary')}
            className={cn(
              'rounded-sm px-3 py-1.5 text-xs font-medium transition-colors',
              tab === 'summary'
                ? 'bg-primary text-primary-foreground'
                : 'text-text-muted hover:text-foreground',
            )}
          >
            {t('activity.attendance.tabSummary')}
          </button>
        </div>

        <div className="flex flex-wrap items-end gap-2">
          <CourseGroupFilter className="w-full sm:w-52" filter={groupFilter} />
          <Link
            to={newAttendanceSessionRoute(courseId, activityId)}
            state={returnTo}
            className={buttonClassName('primary', 'sm')}
          >
            <Plus className="h-4 w-4" aria-hidden="true" />
            <span>{t('activity.attendance.addSession')}</span>
          </Link>
          <Button
            variant="secondary"
            size="sm"
            loading={exporting}
            onClick={() => void handleExport()}
          >
            <Download className="h-4 w-4" aria-hidden="true" />
            <span>
              {exporting
                ? t('activity.attendance.exportingCsv')
                : t('activity.attendance.exportCsv')}
            </span>
          </Button>
        </div>
      </div>

      {exportError !== null && <ErrorNotice message={exportError} />}

      {tab === 'sessions' ? (
        <section className="space-y-3 rounded-md border border-border bg-surface p-5 shadow-card">
          {sessions.length === 0 ? (
            <p className="text-sm text-text-muted">{t('activity.attendance.emptyTeacher')}</p>
          ) : (
            <ul className="divide-y divide-border">
              {sessions.map((session, index) => {
                const title = sessionDisplayTitle(session, index, t)
                const marked = session.counts?.total_marked ?? 0
                return (
                  <li
                    key={session.id}
                    className="flex flex-col gap-3 py-4 first:pt-1 last:pb-1 lg:flex-row lg:items-center lg:justify-between"
                  >
                    <div className="min-w-0 space-y-1.5">
                      <div className="flex flex-wrap items-center gap-2">
                        <h3 className="text-sm font-semibold text-foreground">{title}</h3>
                        {session.is_open_for_self_mark && (
                          <StatusIndicator
                            label={t('activity.attendance.sessionLiveNow')}
                            tone="success"
                            variant="badge"
                          />
                        )}
                        {session.allow_self_mark && (
                          <span className="rounded-sm border border-border bg-surface-muted px-2 py-0.5 text-xs text-text-muted">
                            {t('activity.attendance.sessionSelfMarkEnabled')}
                          </span>
                        )}
                        {session.self_mark_code !== null &&
                          session.self_mark_code !== undefined &&
                          session.self_mark_code !== '' && (
                            <span className="inline-flex items-center gap-1 rounded-sm bg-activity-attendance-bg px-2 py-0.5 font-mono text-xs font-medium text-activity-attendance-fg">
                              <KeyRound className="h-3 w-3" aria-hidden="true" />
                              {t('activity.attendance.sessionPinLabel', {
                                code: session.self_mark_code,
                              })}
                            </span>
                          )}
                      </div>

                      <p className="inline-flex items-center gap-1.5 font-mono text-xs tabular-nums text-text-muted">
                        <Clock className="h-3.5 w-3.5" aria-hidden="true" />
                        <span>
                          {formatDateTime(session.starts_at, locale)} –{' '}
                          {formatDateTime(session.ends_at, locale)}
                        </span>
                      </p>

                      {session.description !== '' && (
                        <p className="text-xs text-text-muted">{session.description}</p>
                      )}

                      {session.counts !== undefined && (
                        <div className="flex flex-wrap items-center gap-3 font-mono text-xs tabular-nums text-text-muted">
                          <span>{t('activity.attendance.sessionMarkedCount', { count: marked })}</span>
                          <span>
                            {t('activity.attendance.statusPresent')}: {session.counts.present}
                          </span>
                          <span>
                            {t('activity.attendance.statusLate')}: {session.counts.late}
                          </span>
                          <span>
                            {t('activity.attendance.statusExcused')}: {session.counts.excused}
                          </span>
                          <span>
                            {t('activity.attendance.statusAbsent')}: {session.counts.absent}
                          </span>
                        </div>
                      )}
                    </div>

                    <div className="flex flex-wrap items-center gap-2">
                      <Link
                        to={pathWithGroupParam(
                          takeAttendanceSessionRoute(courseId, activityId, session.id),
                          groupId,
                        )}
                        state={returnTo}
                        className={buttonClassName('primary', 'sm')}
                      >
                        <ClipboardCheck className="h-4 w-4" aria-hidden="true" />
                        <span>{t('activity.attendance.takeAttendance')}</span>
                      </Link>
                      <Link
                        to={editAttendanceSessionRoute(courseId, activityId, session.id)}
                        state={returnTo}
                        className={buttonClassName('secondary', 'sm')}
                      >
                        <Pencil className="h-4 w-4" aria-hidden="true" />
                        <span>{t('activity.attendance.editSession')}</span>
                      </Link>
                      <Button
                        variant="ghost-danger"
                        size="sm"
                        aria-label={`${t('activity.attendance.deleteSession')} ${title}`}
                        onClick={() => setDeletingSession({ session, title })}
                      >
                        <Trash2 className="h-4 w-4" aria-hidden="true" />
                      </Button>
                    </div>
                  </li>
                )
              })}
            </ul>
          )}
        </section>
      ) : summaryQuery.isPending ? (
        <p role="status" aria-live="polite" className="text-sm text-text-muted">
          {t('activity.attendance.loading')}
        </p>
      ) : summaryQuery.isError ? (
        <ErrorNotice
          message={toFormError(summaryQuery.error, undefined, undefined, locale).message}
          onRetry={() => void summaryQuery.refetch()}
        />
      ) : (
        <TeacherSummaryTable
          students={summaryQuery.data.students}
          totalSessions={summaryQuery.data.total_sessions}
        />
      )}

      {deletingSession !== null && (
        <ConfirmDialog
          title={t('activity.attendance.deleteSessionTitle')}
          confirmLabel={t('activity.attendance.deleteSessionConfirm')}
          pendingLabel={t('common.deleting')}
          errorByStatus={{ 403: t('activity.attendance.deleteSessionForbidden') }}
          onConfirm={async () => {
            await remove.mutateAsync(deletingSession.session.id)
          }}
          onClose={() => setDeletingSession(null)}
        >
          <p>{t('activity.attendance.deleteSessionBody', { title: deletingSession.title })}</p>
        </ConfirmDialog>
      )}

      <ExtensionSlot name="activity.attendance.footer" context={slotContext} />
    </div>
  )
}
