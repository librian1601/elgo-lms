import { Download } from 'lucide-react'
import { useState } from 'react'
import type { ReactNode } from 'react'
import { Link, useSearchParams } from 'react-router'
import { useReturnToState } from '../../../components/layout/formPageNavigation.ts'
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
import { useI18n } from '../../../core/i18n/index.ts'
import { formatDateTime, formatScore } from '../../activities/utils/format.ts'
import { ConfirmDialog } from '../../courses/components/ConfirmDialog.tsx'
import { ErrorNotice } from '../../courses/components/Feedback.tsx'
import { Pagination } from '../../courses/components/Pagination.tsx'
import { usePageParam, useUpdateParams } from '../../courses/hooks/useUrlState.ts'
import { toFormError } from '../../courses/utils/format.ts'
import { saveFile } from '../../gradebook/utils/format.ts'
import { exportQuizAttempts } from '../api.ts'
import { useForceSubmitMutation, useQuizAttemptsQuery } from '../hooks/useQuizQueries.ts'
import type { AttemptStatus, AttemptSummary, QuizDetail } from '../types.ts'
import { getAttemptStatusMeta, getSubmitReasonLabel, participantLabel } from '../utils/format.ts'
import { attemptReviewRoute } from '../utils/routes.ts'
import { PassStatus, SectionScoresLine } from './SectionScores.tsx'

const PAGE_SIZE = 20

const FILTERS: readonly AttemptStatus[] = ['in_progress', 'grading', 'graded']

function isFilter(value: string | null): value is AttemptStatus {
  return FILTERS.some((status) => status === value)
}

type Forcing = { readonly kind: 'one'; readonly attempt: AttemptSummary } | { readonly kind: 'all' }

/** Downloads every attempt the filters let through, not just the page shown. */
function ExportCsvButton({
  quizId,
  status,
  groupId,
  disabled,
  onError,
}: {
  readonly quizId: string
  readonly status: AttemptStatus | undefined
  readonly groupId: string | undefined
  readonly disabled: boolean
  readonly onError: (message: string | null) => void
}) {
  const { t, locale } = useI18n()
  const [pending, setPending] = useState(false)

  const run = async () => {
    setPending(true)
    onError(null)
    try {
      const file = await exportQuizAttempts(quizId, { status, group_id: groupId })
      saveFile(file.blob, file.filename ?? `quiz-${quizId}-attempts.csv`)
    } catch (cause: unknown) {
      onError(
        toFormError(cause, { 403: t('quiz.attempts.exportForbidden') }, undefined, locale).message,
      )
    } finally {
      setPending(false)
    }
  }

  return (
    <Button loading={pending} disabled={disabled || pending} onClick={() => void run()}>
      <Download className="h-4 w-4" aria-hidden="true" />
      <span>{pending ? t('quiz.attempts.exporting') : t('quiz.attempts.exportCsv')}</span>
    </Button>
  )
}

export interface QuizAttemptsPanelProps {
  readonly quiz: QuizDetail
  /** Narrows the list to one course group. */
  readonly groupId?: string
  /** More filters, shown beside the status filter. */
  readonly filters?: ReactNode
}

/** Everyone's attempts: who is still writing, and whose essays wait. */
export function QuizAttemptsPanel({ quiz, groupId, filters }: QuizAttemptsPanelProps) {
  const { t, locale, formatNumber } = useI18n()
  const [params] = useSearchParams()
  const update = useUpdateParams()
  const [page, setPage] = usePageParam()
  const raw = params.get('status')
  const status = isFilter(raw) ? raw : undefined
  const group = groupId !== undefined ? { group_id: groupId } : {}
  const query = useQuizAttemptsQuery(quiz.id, {
    limit: PAGE_SIZE,
    offset: (page - 1) * PAGE_SIZE,
    ...(status !== undefined ? { status } : {}),
    ...group,
  })
  // How many are still open, whatever the status filter shows.
  const running = useQuizAttemptsQuery(quiz.id, {
    limit: 1,
    offset: 0,
    status: 'in_progress',
    ...group,
  })
  const force = useForceSubmitMutation(quiz.id)
  // The review page comes back here with the same filter and page.
  const returnTo = useReturnToState()
  const [forcing, setForcing] = useState<Forcing | null>(null)
  const [forced, setForced] = useState<number | null>(null)
  const [exportError, setExportError] = useState<string | null>(null)
  const items = query.data?.items ?? []
  const openCount = running.data?.total ?? 0
  // The scores per sub-test need the room of a laptop screen.
  const compact = quiz.sections.length > 0

  const statusOptions = [
    { value: '', label: t('quiz.attempts.filterAll') },
    ...FILTERS.map((value) => ({ value, label: getAttemptStatusMeta(value, locale).label })),
  ]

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
    <section aria-labelledby="attempts-heading" className="space-y-4">
      <div className="flex flex-wrap items-end justify-between gap-3">
        <div>
          <h2 id="attempts-heading" className="font-display text-xl font-semibold text-foreground">
            {t('quiz.attempts.title')}
          </h2>
          <p className="text-sm text-text-muted tabular-nums">
            {query.data !== undefined
              ? t('quiz.attempts.count', { count: formatNumber(query.data.total) })
              : ''}
            {openCount > 0 &&
              t('quiz.attempts.inProgressCount', { count: formatNumber(openCount) })}
          </p>
        </div>
        <div className="flex flex-wrap items-end gap-2">
          {/* Submitting all would reach past the group the list is narrowed to. */}
          {openCount > 0 && groupId === undefined && (
            <Button variant="ghost-danger" onClick={() => setForcing({ kind: 'all' })}>
              {t('quiz.attempts.forceAll')}
            </Button>
          )}
          {filters}
          <div className="w-56">
            <Select
              aria-label={t('quiz.attempts.filterAria')}
              name="status"
              value={status ?? ''}
              options={statusOptions}
              onChange={(event) => update({ status: event.target.value, page: null })}
            />
          </div>
          <ExportCsvButton
            quizId={quiz.id}
            status={status}
            groupId={groupId}
            disabled={query.data === undefined || query.data.total === 0}
            onError={setExportError}
          />
        </div>
      </div>

      {forced !== null && (
        <p role="status" className="text-sm font-medium text-success-foreground">
          {forced === 0
            ? t('quiz.attempts.forcedNone')
            : t('quiz.attempts.forcedCount', { count: formatNumber(forced) })}
        </p>
      )}

      {exportError !== null && <ErrorNotice message={exportError} />}
      {query.isError && (
        <ErrorNotice
          message={
            toFormError(query.error, { 403: t('quiz.attempts.forbidden') }, undefined, locale)
              .message
          }
          onRetry={() => void query.refetch()}
        />
      )}

      <Table>
        <TableHead>
          <TableRow>
            <TableHeaderCell compact={compact}>{t('quiz.attempts.colStudent')}</TableHeaderCell>
            <TableHeaderCell compact={compact}>{t('quiz.attempts.colAttempt')}</TableHeaderCell>
            <TableHeaderCell compact={compact}>{t('quiz.attempts.colTime')}</TableHeaderCell>
            <TableHeaderCell compact={compact}>{t('quiz.attempts.colStatus')}</TableHeaderCell>
            <TableHeaderCell compact={compact}>{t('quiz.attempts.colScore')}</TableHeaderCell>
            <TableHeaderCell compact={compact} className="text-end">{t('quiz.attempts.colAction')}</TableHeaderCell>
          </TableRow>
        </TableHead>
        <TableBody>
          {query.isPending ? (
            <TableEmpty colSpan={6} message={t('quiz.attempts.loading')} />
          ) : items.length === 0 ? (
            <TableEmpty
              colSpan={6}
              message={
                page > 1
                  ? t('catalog.emptyPage')
                  : status !== undefined
                    ? t('quiz.attempts.emptyFiltered')
                    : t('quiz.attempts.emptyAll')
              }
            />
          ) : (
            items.map((attempt) => {
              const name = participantLabel(attempt, t)
              const state = getAttemptStatusMeta(attempt.status, locale)
              const open = attempt.status === 'in_progress'
              return (
                <TableRow key={attempt.id} data-attempt-id={attempt.id}>
                  <TableCell compact={compact}>
                    <span className="block max-w-56 min-w-36">
                      <span className="block truncate font-medium" title={name}>
                        {name}
                      </span>
                      <span className="block truncate text-xs text-text-muted">
                        {attempt.user?.email ?? (attempt.user !== undefined ? `@${attempt.user.username}` : attempt.user_id)}
                      </span>
                    </span>
                  </TableCell>
                  <TableCell compact={compact} mono>
                    {t('quiz.attemptNumber', { number: attempt.attempt_number })}
                  </TableCell>
                  <TableCell compact={compact}>
                    <span className="flex min-w-40 flex-col gap-0.5 text-xs text-text-muted tabular-nums">
                      <span>
                        {t('quiz.attempts.timeStarted', {
                          time: formatDateTime(attempt.started_at, locale),
                        })}
                      </span>
                      {attempt.submitted_at !== undefined ? (
                        <span>
                          {t('quiz.attempts.timeSubmitted', {
                            time: formatDateTime(attempt.submitted_at, locale),
                          })}
                        </span>
                      ) : (
                        attempt.deadline_at !== undefined && (
                          <span>
                            {t('quiz.attempts.timeDeadline', {
                              time: formatDateTime(attempt.deadline_at, locale),
                            })}
                          </span>
                        )
                      )}
                    </span>
                  </TableCell>
                  <TableCell compact={compact}>
                    <span className="flex min-w-36 flex-col items-start gap-1">
                      <StatusIndicator label={state.label} tone={state.tone} />
                      {attempt.submit_reason !== undefined && (
                        <span className="text-xs text-text-muted">
                          {getSubmitReasonLabel(attempt.submit_reason, locale)}
                        </span>
                      )}
                    </span>
                  </TableCell>
                  <TableCell compact={compact} mono={attempt.score !== undefined} className="whitespace-nowrap">
                    {attempt.score !== undefined
                      ? `${formatScore(attempt.score, locale)} / ${formatScore(attempt.max_score, locale)}`
                      : '–'}
                    {attempt.section_scores.length > 0 && (
                      <span className="mt-1 block min-w-40 space-y-1">
                        <SectionScoresLine attempt={attempt} />
                        <PassStatus passed={attempt.passed} />
                      </span>
                    )}
                  </TableCell>
                  <TableCell compact={compact} className="text-end whitespace-nowrap">
                    <Link
                      to={attemptReviewRoute(quiz.course_id, quiz.id, attempt.id)}
                      state={returnTo}
                      aria-label={
                        attempt.status === 'grading'
                          ? t('quiz.attempts.gradeAria', { name })
                          : t('quiz.attempts.reviewAria', { name })
                      }
                      className={buttonClassName('ghost', 'sm')}
                    >
                      {attempt.status === 'grading'
                        ? t('quiz.attempts.gradeEssay')
                        : t('quiz.attempts.review')}
                    </Link>
                    {open && (
                      <Button
                        variant="ghost-danger"
                        size="sm"
                        aria-label={t('quiz.attempts.forceOneAria', { name })}
                        onClick={() => setForcing({ kind: 'one', attempt })}
                      >
                        {t('quiz.attempts.forceOne')}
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

      {forcing !== null && (
        <ConfirmDialog
          title={
            forcing.kind === 'all'
              ? t('quiz.attempts.forceAllTitle')
              : t('quiz.attempts.forceOneTitle')
          }
          confirmLabel={t('quiz.attempts.forceOne')}
          pendingLabel={t('quiz.attempts.forcing')}
          errorByStatus={{ 403: t('quiz.attempts.forceForbidden') }}
          onConfirm={confirmForce}
          onClose={() => setForcing(null)}
        >
          <p>
            {forcing.kind === 'all'
              ? t('quiz.attempts.forceAllBody', { count: formatNumber(openCount) })
              : t('quiz.attempts.forceOneBody', { name: participantLabel(forcing.attempt, t) })}
          </p>
          <p className="text-text-muted">{t('quiz.attempts.forceWarning')}</p>
        </ConfirmDialog>
      )}
    </section>
  )
}
