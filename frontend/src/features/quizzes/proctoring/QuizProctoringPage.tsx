import { useQueryClient } from '@tanstack/react-query'
import { ArrowLeft, Clock, EyeOff, RefreshCw, Search, ShieldAlert } from 'lucide-react'
import { useCallback, useEffect, useMemo, useRef, useState } from 'react'
import { Link, useParams } from 'react-router'
import { ApiError } from '../../../api/types.ts'
import {
  Button,
  buttonClassName,
  cn,
  Input,
  StatusIndicator,
  Table,
  TableBody,
  TableCell,
  TableEmpty,
  TableHead,
  TableHeaderCell,
  TableRow,
} from '../../../components/ui/index.ts'
import type { StatusTone } from '../../../components/ui/index.ts'
import { getLocaleBcp47, useI18n } from '../../../core/i18n/index.ts'
import type { SiteLocale, SiteSettings } from '../../../core/i18n/index.ts'
import { activityRoute, formatDateTime } from '../../activities/utils/format.ts'
import { ErrorNotice } from '../../courses/components/Feedback.tsx'
import { toFormError } from '../../courses/utils/format.ts'
import { ServerClock } from '../offline/serverClock.ts'
import {
  getAttemptStatusMeta,
  getSubmitReasonLabel,
  participantLabel,
} from '../utils/format.ts'
import { attemptReviewRoute } from '../utils/routes.ts'
import { ExtendTimeDialog, ForceSubmitDialog } from './ProctorActionDialogs.tsx'
import {
  applyProctorFrame,
  computeRemainingClock,
  filterProctorAttempts,
} from './proctorLogic.ts'
import type { ProctorFilter } from './proctorLogic.ts'
import type { ProctorServerFrame } from './protocol.ts'
import type { ProctorAttemptRow, QuizProctorSnapshot } from './types.ts'
import {
  proctorKeys,
  useProctorExtendTimeMutation,
  useProctorForceSubmitMutation,
  useProctorSnapshotQuery,
} from './useProctorQueries.ts'
import { useProctorSocket } from './useProctorSocket.ts'
import type { ProctorSocketState } from './useProctorSocket.ts'

const FILTER_OPTIONS: readonly ProctorFilter[] = ['all', 'active', 'offline', 'submitted']

function socketBadge(
  state: ProctorSocketState,
  t: ReturnType<typeof useI18n>['t'],
): { readonly label: string; readonly tone: StatusTone } {
  switch (state) {
    case 'open':
      return { label: t('quiz.proctor.wsConnected'), tone: 'success' }
    case 'reconnecting':
      return { label: t('quiz.proctor.wsReconnecting'), tone: 'warning' }
    case 'offline':
      return { label: t('quiz.proctor.wsOffline'), tone: 'danger' }
    default:
      return { label: t('quiz.proctor.wsConnecting'), tone: 'neutral' }
  }
}

function rowParticipantName(
  row: ProctorAttemptRow,
  t: ReturnType<typeof useI18n>['t'],
): string {
  return participantLabel(row, t)
}

function formatSubmitReason(reason: string, locale: SiteLocale): string {
  if (reason === 'student' || reason === 'time_expired' || reason === 'instructor') {
    return getSubmitReasonLabel(reason, locale)
  }
  return reason
}

function formatTimeOnly(iso: string, locale: SiteLocale, siteSettings?: SiteSettings): string {
  const parsed = Date.parse(iso)
  if (Number.isNaN(parsed)) {
    return iso
  }
  const bcp47 = getLocaleBcp47(locale, siteSettings)
  try {
    return new Intl.DateTimeFormat(bcp47, {
      hour: '2-digit',
      minute: '2-digit',
      second: '2-digit',
    }).format(parsed)
  } catch {
    return new Intl.DateTimeFormat('id-ID', {
      hour: '2-digit',
      minute: '2-digit',
      second: '2-digit',
    }).format(parsed)
  }
}

interface MetricCellProps {
  readonly label: string
  readonly value: string
  readonly tone?: 'default' | 'success' | 'danger' | 'muted'
}

function MetricCell({ label, value, tone = 'default' }: MetricCellProps) {
  return (
    <div className="px-4 py-3.5">
      <p className="text-xs text-text-muted">{label}</p>
      <p
        className={cn(
          'mt-1 font-mono text-2xl font-semibold tabular-nums',
          tone === 'success' && 'text-success-foreground',
          tone === 'danger' && 'text-danger',
          tone === 'muted' && 'text-text-muted',
          tone === 'default' && 'text-foreground',
        )}
      >
        {value}
      </p>
    </div>
  )
}

/** Lazy-loaded Live Exam Proctoring Dashboard for one quiz (M6C-04). */
export function QuizProctoringPage() {
  const { courseId = '', quizId = '' } = useParams()
  const { t, locale, siteSettings, formatNumber } = useI18n()
  const queryClient = useQueryClient()

  const snapshotQuery = useProctorSnapshotQuery(quizId)
  const extendMutation = useProctorExtendTimeMutation(quizId)
  const forceMutation = useProctorForceSubmitMutation(quizId)

  const [filter, setFilter] = useState<ProctorFilter>('all')
  const [search, setSearch] = useState('')
  const [extending, setExtending] = useState<ProctorAttemptRow | null>(null)
  const [forcing, setForcing] = useState<ProctorAttemptRow | null>(null)
  const [notice, setNotice] = useState<string | null>(null)

  const [clock] = useState(() => new ServerClock())
  const refreshDebounceRef = useRef<number | undefined>(undefined)

  const snapshot = snapshotQuery.data

  // Seed calibrated server clock whenever a fresh REST snapshot arrives.
  useEffect(() => {
    if (snapshot === undefined) {
      return
    }
    const serverMs = Date.parse(snapshot.server_time)
    if (!Number.isNaN(serverMs)) {
      clock.addOneWay(serverMs, performance.now())
    }
  }, [snapshot, clock])

  const scheduleSnapshotResync = useCallback(() => {
    if (refreshDebounceRef.current !== undefined) {
      return
    }
    refreshDebounceRef.current = window.setTimeout(() => {
      refreshDebounceRef.current = undefined
      void queryClient.invalidateQueries({ queryKey: proctorKeys.snapshot(quizId) })
    }, 300)
  }, [queryClient, quizId])

  useEffect(() => {
    return () => {
      window.clearTimeout(refreshDebounceRef.current)
    }
  }, [])

  const handleFrame = useCallback(
    (frame: ProctorServerFrame) => {
      let needsRefresh = false
      queryClient.setQueryData<QuizProctorSnapshot>(proctorKeys.snapshot(quizId), (current) => {
        if (current === undefined) {
          return current
        }
        const applied = applyProctorFrame(current, frame)
        needsRefresh = applied.needsRefresh
        return applied.snapshot
      })
      if (needsRefresh) {
        scheduleSnapshotResync()
      }
    },
    [queryClient, quizId, scheduleSnapshotResync],
  )

  const handleReconnect = useCallback(() => {
    void queryClient.invalidateQueries({ queryKey: proctorKeys.snapshot(quizId) })
  }, [queryClient, quizId])

  const socketState = useProctorSocket({
    quizId,
    enabled: snapshot !== undefined && !snapshotQuery.isError,
    clock,
    onFrame: handleFrame,
    onReconnect: handleReconnect,
  })

  // Tick every second only when there is at least one active timed attempt.
  const hasActiveTimed = useMemo(
    () =>
      snapshot?.attempts.some(
        (row) => row.status === 'in_progress' && row.deadline_at !== undefined,
      ) ?? false,
    [snapshot],
  )
  const [serverNowMs, setServerNowMs] = useState(() => Date.now())
  useEffect(() => {
    if (!hasActiveTimed) {
      return
    }
    const timer = window.setInterval(() => {
      setServerNowMs(clock.now())
    }, 1_000)
    return () => window.clearInterval(timer)
  }, [hasActiveTimed, clock])

  const filteredAttempts = useMemo(
    () => (snapshot !== undefined ? filterProctorAttempts(snapshot.attempts, filter, search) : []),
    [snapshot, filter, search],
  )

  const participantByAttempt = useMemo(() => {
    const map = new Map<string, string>()
    if (snapshot !== undefined) {
      for (const row of snapshot.attempts) {
        map.set(row.attempt_id, rowParticipantName(row, t))
      }
    }
    return map
  }, [snapshot, t])

  const backPath =
    courseId !== '' && quizId !== ''
      ? activityRoute({ course_id: courseId, id: quizId })
      : '/dashboard'
  const wsStatus = socketBadge(socketState, t)

  if (snapshotQuery.isPending) {
    return (
      <div className="space-y-6">
        <p aria-live="polite" className="text-sm text-text-muted">
          {t('quiz.proctor.loading')}
        </p>
      </div>
    )
  }

  if (snapshotQuery.isError || snapshot === undefined) {
    const status = snapshotQuery.error instanceof ApiError ? snapshotQuery.error.status : undefined
    const message =
      status === 403
        ? t('quiz.proctor.forbidden')
        : status === 404
          ? t('quiz.proctor.notFound')
          : toFormError(snapshotQuery.error, undefined, undefined, locale).message

    return (
      <div className="space-y-6">
        <Link to={backPath} className={buttonClassName('ghost', 'sm', '-ms-2')}>
          <ArrowLeft className="h-4 w-4" aria-hidden="true" />
          <span>{t('quiz.proctor.backToQuiz')}</span>
        </Link>
        <ErrorNotice
          message={message}
          onRetry={status === 403 || status === 404 ? undefined : () => void snapshotQuery.refetch()}
        />
      </div>
    )
  }

  const filterLabels: Readonly<Record<ProctorFilter, string>> = {
    all: `${t('quiz.proctor.filterAll')} (${formatNumber(snapshot.attempts.length)})`,
    active: `${t('quiz.proctor.filterActive')} (${formatNumber(snapshot.summary.in_progress_count)})`,
    offline: `${t('quiz.proctor.filterOffline')} (${formatNumber(snapshot.summary.offline_count)})`,
    submitted: `${t('quiz.proctor.filterSubmitted')} (${formatNumber(snapshot.summary.submitted_count)})`,
  }

  return (
    <div className="min-w-0 space-y-8">
      <div className="space-y-3">
        <Link to={backPath} className={buttonClassName('ghost', 'sm', '-ms-2')}>
          <ArrowLeft className="h-4 w-4" aria-hidden="true" />
          <span>{t('quiz.proctor.backToQuiz')}</span>
        </Link>

        <header className="flex flex-wrap items-start justify-between gap-4 border-b border-border pb-5">
          <div className="min-w-0 space-y-1">
            <h1 className="font-display text-2xl font-semibold tracking-tight text-foreground sm:text-3xl">
              {t('quiz.proctor.title')} — {snapshot.quiz_title}
            </h1>
            <p className="text-sm text-text-muted">{t('quiz.proctor.subtitle')}</p>
          </div>
          <div
            className="flex flex-wrap items-center gap-3"
            data-testid="proctor-ws-status"
            data-ws-state={socketState}
          >
            <StatusIndicator label={wsStatus.label} tone={wsStatus.tone} />
            <Button
              variant="secondary"
              size="sm"
              loading={snapshotQuery.isFetching}
              onClick={() => void snapshotQuery.refetch()}
            >
              <RefreshCw className="h-4 w-4" aria-hidden="true" />
              <span>{t('quiz.proctor.refresh')}</span>
            </Button>
          </div>
        </header>
      </div>

      {/* Live summary strip */}
      <section
        aria-label={t('quiz.proctor.title')}
        className="grid grid-cols-2 divide-x divide-y divide-border overflow-hidden rounded-md border border-border bg-surface sm:grid-cols-4 sm:divide-y-0"
      >
        <MetricCell
          label={t('quiz.proctor.metricInProgress')}
          value={formatNumber(snapshot.summary.in_progress_count)}
        />
        <MetricCell
          label={t('quiz.proctor.metricOnline')}
          value={formatNumber(snapshot.summary.online_count)}
          tone={snapshot.summary.online_count > 0 ? 'success' : 'muted'}
        />
        <MetricCell
          label={t('quiz.proctor.metricOffline')}
          value={formatNumber(snapshot.summary.offline_count)}
          tone={snapshot.summary.offline_count > 0 ? 'danger' : 'muted'}
        />
        <MetricCell
          label={t('quiz.proctor.metricSubmitted')}
          value={formatNumber(snapshot.summary.submitted_count)}
          tone="muted"
        />
      </section>

      {notice !== null && (
        <p
          role="status"
          aria-live="polite"
          className="border-s-2 border-success bg-success-soft px-4 py-2.5 text-sm text-success-foreground"
        >
          {notice}
        </p>
      )}

      {/* Filters & Search */}
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div
          role="tablist"
          aria-label={t('quiz.proctor.filterAria')}
          className="flex flex-wrap items-center gap-1 rounded-md border border-border bg-surface p-1"
        >
          {FILTER_OPTIONS.map((key) => {
            const active = filter === key
            return (
              <button
                key={key}
                type="button"
                role="tab"
                aria-selected={active}
                onClick={() => setFilter(key)}
                className={cn(
                  'rounded-sm px-3 py-1.5 text-xs font-medium transition-colors focus-visible:outline-2 focus-visible:outline-primary',
                  active
                    ? 'bg-primary text-primary-foreground'
                    : 'text-text-muted hover:bg-surface-muted hover:text-foreground',
                )}
              >
                {filterLabels[key]}
              </button>
            )
          })}
        </div>

        <div className="relative w-full sm:w-72">
          <Search
            className="pointer-events-none absolute top-1/2 start-3 h-4 w-4 -translate-y-1/2 text-text-muted"
            aria-hidden="true"
          />
          <Input
            name="proctor_search"
            type="search"
            aria-label={t('quiz.proctor.searchAria')}
            placeholder={t('quiz.proctor.searchPlaceholder')}
            value={search}
            onChange={(event) => setSearch(event.target.value)}
            className="ps-9"
          />
        </div>
      </div>

      {/* Realtime Participant Table: compact so that every action fits a
          1280px laptop with the course sidebar open; narrower screens scroll it
          sideways inside the table wrapper. */}
      <Table>
        <TableHead>
          <TableRow>
            <TableHeaderCell compact>{t('quiz.proctor.colParticipant')}</TableHeaderCell>
            <TableHeaderCell compact>{t('quiz.proctor.colConnection')}</TableHeaderCell>
            <TableHeaderCell compact>{t('quiz.proctor.colProgress')}</TableHeaderCell>
            <TableHeaderCell compact>{t('quiz.proctor.colLastSaved')}</TableHeaderCell>
            <TableHeaderCell compact>{t('quiz.proctor.colRemaining')}</TableHeaderCell>
            <TableHeaderCell compact className="text-end">
              {t('quiz.proctor.colActions')}
            </TableHeaderCell>
          </TableRow>
        </TableHead>
        <TableBody>
          {filteredAttempts.length === 0 ? (
            <TableEmpty
              colSpan={6}
              message={
                snapshot.attempts.length === 0
                  ? t('quiz.proctor.emptyAll')
                  : t('quiz.proctor.emptyFiltered')
              }
            />
          ) : (
            filteredAttempts.map((row) => {
              const name = rowParticipantName(row, t)
              const active = row.status === 'in_progress'
              const remaining = active
                ? computeRemainingClock(row.deadline_at, serverNowMs)
                : null
              const pct =
                row.total_questions > 0
                  ? Math.min(100, Math.round((row.answered_count / row.total_questions) * 100))
                  : 0
              const finalMeta = getAttemptStatusMeta(row.status, locale)

              return (
                <TableRow
                  key={row.attempt_id}
                  data-testid="proctor-attempt-row"
                  data-attempt-id={row.attempt_id}
                  data-attempt-status={row.status}
                  data-presence={row.presence}
                  data-answered={row.answered_count}
                  data-total={row.total_questions}
                >
                  <TableCell compact>
                    <div className="max-w-48 min-w-32">
                      <p className="truncate font-medium text-foreground" title={name}>
                        {name}
                      </p>
                      <p className="truncate text-xs text-text-muted">
                        {row.user?.email ??
                          (row.user !== undefined ? `@${row.user.username}` : row.user_id)}
                        {' · '}
                        {t('quiz.attemptNumber', { number: row.attempt_number })}
                      </p>
                    </div>
                  </TableCell>

                  <TableCell compact>
                    <div className="flex min-w-32 flex-col gap-1">
                      {active ? (
                        <StatusIndicator
                          label={
                            row.presence === 'online'
                              ? t('quiz.proctor.statusOnline')
                              : t('quiz.proctor.statusOffline')
                          }
                          tone={row.presence === 'online' ? 'success' : 'danger'}
                        />
                      ) : (
                        <StatusIndicator label={finalMeta.label} tone={finalMeta.tone} />
                      )}

                      {active && row.tab_state === 'hidden' && (
                        <span className="inline-flex items-center gap-1 text-xs font-medium text-warning-foreground">
                          <EyeOff className="h-3.5 w-3.5 shrink-0" aria-hidden="true" />
                          <span>{t('quiz.proctor.tabHiddenNow')}</span>
                        </span>
                      )}

                      <span className="text-xs text-text-muted tabular-nums">
                        {active && row.last_seen_at !== undefined
                          ? t('quiz.proctor.lastSeen', {
                              time: formatTimeOnly(row.last_seen_at, locale, siteSettings),
                            })
                          : !active && row.submit_reason !== undefined
                            ? formatSubmitReason(row.submit_reason, locale)
                            : null}
                      </span>

                      {(row.disconnect_count > 0 || row.tab_hidden_count > 0) && (
                        <span className="text-xs text-text-muted tabular-nums">
                          {[
                            row.disconnect_count > 0
                              ? t('quiz.proctor.disconnectCount', {
                                  count: formatNumber(row.disconnect_count),
                                })
                              : null,
                            row.tab_hidden_count > 0
                              ? t('quiz.proctor.tabHiddenCount', {
                                  count: formatNumber(row.tab_hidden_count),
                                })
                              : null,
                          ]
                            .filter((item): item is string => item !== null)
                            .join(' · ')}
                        </span>
                      )}
                    </div>
                  </TableCell>

                  <TableCell compact>
                    <div className="min-w-24 space-y-1.5">
                      <span className="block font-mono text-xs text-foreground tabular-nums">
                        {t('quiz.proctor.progressRatio', {
                          answered: formatNumber(row.answered_count),
                          total: formatNumber(row.total_questions),
                        })}
                      </span>
                      <div className="h-1.5 w-24 overflow-hidden rounded-full bg-surface-muted">
                        <div
                          className={cn(
                            'h-full transition-all duration-300',
                            pct === 100 ? 'bg-success' : 'bg-primary',
                          )}
                          style={{ width: `${pct}%` }}
                        />
                      </div>
                    </div>
                  </TableCell>

                  <TableCell compact className="whitespace-nowrap">
                    {row.last_saved_at !== undefined ? (
                      <span className="font-mono text-xs text-text-muted tabular-nums">
                        {formatTimeOnly(row.last_saved_at, locale, siteSettings)}
                      </span>
                    ) : (
                      <span className="text-xs text-text-muted">{t('quiz.proctor.neverSaved')}</span>
                    )}
                  </TableCell>

                  <TableCell compact className="whitespace-nowrap">
                    {!active ? (
                      <span className="text-xs text-text-muted">
                        {row.submitted_at !== undefined
                          ? formatTimeOnly(row.submitted_at, locale, siteSettings)
                          : '–'}
                      </span>
                    ) : remaining === null ? (
                      <span className="text-xs text-text-muted">
                        {t('quiz.proctor.noDeadline')}
                      </span>
                    ) : (
                      <span
                        className={cn(
                          'font-mono text-sm tabular-nums',
                          remaining.urgency === 'expired' && 'font-semibold text-danger',
                          remaining.urgency === 'danger' && 'font-semibold text-danger',
                          remaining.urgency === 'warning' && 'font-medium text-warning-foreground',
                          remaining.urgency === 'normal' && 'text-foreground',
                        )}
                      >
                        {remaining.urgency === 'expired'
                          ? t('quiz.proctor.timeUp')
                          : remaining.formatted}
                      </span>
                    )}
                  </TableCell>

                  <TableCell compact className="text-end whitespace-nowrap">
                    {/* Stacked, one width: the column stays as narrow as its
                        longest label instead of the sum of both. */}
                    <div className="ms-auto flex w-max flex-col items-stretch gap-1.5">
                      {active && row.deadline_at !== undefined && (
                        <Button
                          variant="secondary"
                          size="sm"
                          aria-label={t('quiz.proctor.actionExtendAria', { name })}
                          onClick={() => {
                            setNotice(null)
                            setExtending(row)
                          }}
                        >
                          <Clock className="h-3.5 w-3.5" aria-hidden="true" />
                          <span>{t('quiz.proctor.actionExtend')}</span>
                        </Button>
                      )}
                      {active && (
                        <Button
                          variant="ghost-danger"
                          size="sm"
                          aria-label={t('quiz.proctor.actionForceAria', { name })}
                          onClick={() => {
                            setNotice(null)
                            setForcing(row)
                          }}
                        >
                          <ShieldAlert className="h-3.5 w-3.5" aria-hidden="true" />
                          <span>{t('quiz.proctor.actionForceSubmit')}</span>
                        </Button>
                      )}
                      {!active && (
                        <Link
                          to={attemptReviewRoute(snapshot.course_id, snapshot.quiz_id, row.attempt_id)}
                          className={buttonClassName('ghost', 'sm')}
                        >
                          {t('quiz.proctor.actionReview')}
                        </Link>
                      )}
                    </div>
                  </TableCell>
                </TableRow>
              )
            })
          )}
        </TableBody>
      </Table>

      {/* Proctor Action Audit Trail */}
      <section aria-labelledby="proctor-actions-heading" className="space-y-3 border-t border-border pt-6">
        <div>
          <h2
            id="proctor-actions-heading"
            className="font-display text-xl font-semibold text-foreground"
          >
            {t('quiz.proctor.actionsTitle')}
          </h2>
          <p className="text-sm text-text-muted">{t('quiz.proctor.actionsSubtitle')}</p>
        </div>

        {snapshot.recent_actions.length === 0 ? (
          <p className="text-sm text-text-muted">{t('quiz.proctor.actionsEmpty')}</p>
        ) : (
          <ul className="divide-y divide-border rounded-md border border-border bg-surface">
            {snapshot.recent_actions.map((act) => {
              const actorName = act.actor?.full_name.trim() || act.actor?.username || act.actor_id
              const targetName = participantByAttempt.get(act.attempt_id) ?? act.attempt_id
              const addedMinutes = Math.max(1, Math.round(act.delta_seconds / 60))
              const actionLabel =
                act.action === 'extend_time'
                  ? t('quiz.proctor.actionKindExtend', { minutes: formatNumber(addedMinutes) })
                  : t('quiz.proctor.actionKindForce')

              return (
                <li
                  key={act.id}
                  className="flex flex-wrap items-start justify-between gap-2 px-4 py-3 text-sm"
                >
                  <div className="min-w-0 space-y-0.5">
                    <p className="font-medium text-foreground">
                      <span>{actionLabel}</span>
                      <span className="font-normal text-text-muted">
                        {' · '}
                        {t('quiz.proctor.actionTarget', { target: targetName })}
                      </span>
                    </p>
                    <p className="text-xs text-text-muted">
                      {t('quiz.proctor.actionByActor', { actor: actorName })}
                      {act.reason !== '' ? ` — “${act.reason}”` : ''}
                    </p>
                  </div>
                  <time
                    dateTime={act.created_at}
                    className="shrink-0 font-mono text-xs text-text-muted tabular-nums"
                  >
                    {formatDateTime(act.created_at, locale)}
                  </time>
                </li>
              )
            })}
          </ul>
        )}
      </section>

      {extending !== null && (
        <ExtendTimeDialog
          attempt={extending}
          participantName={rowParticipantName(extending, t)}
          pending={extendMutation.isPending}
          onConfirm={async (minutes, reason) => {
            const targetName = rowParticipantName(extending, t)
            await extendMutation.mutateAsync({
              attemptId: extending.attempt_id,
              body: {
                extend_minutes: minutes,
                ...(reason !== '' ? { reason } : {}),
              },
            })
            setNotice(
              t('quiz.proctor.noticeExtended', {
                name: targetName,
                minutes: formatNumber(minutes),
              }),
            )
          }}
          onClose={() => setExtending(null)}
        />
      )}

      {forcing !== null && (
        <ForceSubmitDialog
          attempt={forcing}
          participantName={rowParticipantName(forcing, t)}
          pending={forceMutation.isPending}
          onConfirm={async (reason) => {
            const targetName = rowParticipantName(forcing, t)
            await forceMutation.mutateAsync({
              attemptId: forcing.attempt_id,
              body: reason !== '' ? { reason } : {},
            })
            setNotice(t('quiz.proctor.noticeForced', { name: targetName }))
          }}
          onClose={() => setForcing(null)}
        />
      )}
    </div>
  )
}
