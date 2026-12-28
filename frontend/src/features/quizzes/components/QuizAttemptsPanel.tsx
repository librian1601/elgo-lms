import { AlertTriangle, Download, Trash2 } from 'lucide-react'
import { useId, useMemo, useState } from 'react'
import type { ReactNode } from 'react'
import { Link, useSearchParams } from 'react-router'
import { ApiError } from '../../../api/types.ts'
import { useReturnToState } from '../../../components/layout/formPageNavigation.ts'
import {
  Button,
  buttonClassName,
  Dialog,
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
import {
  useDeleteQuizAttemptsMutations,
  useForceSubmitMutation,
  useQuizAttemptsQuery,
} from '../hooks/useQuizQueries.ts'
import type { AttemptStatus, AttemptSummary, QuizDetail } from '../types.ts'
import {
  summarizeAttemptSelection,
  syncSelectionStatuses,
  toggleAllVisibleAttempts,
  toggleAttemptSelection,
} from '../utils/attemptSelection.ts'
import { getAttemptStatusMeta, getSubmitReasonLabel, participantLabel } from '../utils/format.ts'
import { attemptReviewRoute } from '../utils/routes.ts'
import { PassStatus, SectionScoresLine } from './SectionScores.tsx'

const PAGE_SIZE = 20

const EMPTY_ATTEMPTS: readonly AttemptSummary[] = Object.freeze([])
const EMPTY_SELECTION: ReadonlyMap<string, AttemptStatus> = new Map()

const FILTERS: readonly AttemptStatus[] = ['in_progress', 'grading', 'graded']

function isFilter(value: string | null): value is AttemptStatus {
  return FILTERS.some((status) => status === value)
}

type Forcing = { readonly kind: 'one'; readonly attempt: AttemptSummary } | { readonly kind: 'all' }

type DeletingTarget =
  | { readonly kind: 'one'; readonly attempt: AttemptSummary }
  | {
      readonly kind: 'bulk'
      readonly ids: readonly string[]
      readonly inProgressCount: number
    }

const CHECKBOX_CLASS =
  'h-4 w-4 cursor-pointer accent-primary disabled:cursor-not-allowed disabled:opacity-50'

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
  const activeConfirmId = useId()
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
  const deleteMutations = useDeleteQuizAttemptsMutations(quiz.id, quiz.course_id)
  // The review page comes back here with the same filter and page.
  const returnTo = useReturnToState()
  const [forcing, setForcing] = useState<Forcing | null>(null)
  const [forced, setForced] = useState<number | null>(null)
  const [exportError, setExportError] = useState<string | null>(null)

  const scopeKey = `${quiz.id}|${status ?? ''}|${groupId ?? ''}`
  const [selectionState, setSelectionState] = useState<{
    readonly scope: string
    readonly map: ReadonlyMap<string, AttemptStatus>
  }>(() => ({ scope: scopeKey, map: EMPTY_SELECTION }))
  const [deleting, setDeleting] = useState<DeletingTarget | null>(null)
  const [activeCountOverride, setActiveCountOverride] = useState<number | null>(null)
  const [confirmActiveTermination, setConfirmActiveTermination] = useState(false)
  const [deleteError, setDeleteError] = useState<string | null>(null)
  const [deleteNotice, setDeleteNotice] = useState<string | null>(null)

  const selected = selectionState.scope === scopeKey ? selectionState.map : EMPTY_SELECTION
  const setSelected = (
    updater:
      | ReadonlyMap<string, AttemptStatus>
      | ((prev: ReadonlyMap<string, AttemptStatus>) => ReadonlyMap<string, AttemptStatus>),
  ) => {
    setSelectionState((prev) => {
      const base = prev.scope === scopeKey ? prev.map : EMPTY_SELECTION
      const next = typeof updater === 'function' ? updater(base) : updater
      return { scope: scopeKey, map: next }
    })
  }

  const items = query.data?.items ?? EMPTY_ATTEMPTS
  const openCount = running.data?.total ?? 0
  // The scores per sub-test need the room of a laptop screen.
  const compact = quiz.sections.length > 0

  const effectiveSelected = useMemo(
    () => syncSelectionStatuses(selected, items),
    [selected, items],
  )
  const selection = useMemo(
    () => summarizeAttemptSelection(effectiveSelected, items),
    [effectiveSelected, items],
  )

  const isDeleting = deleteMutations.removeOne.isPending || deleteMutations.bulkRemove.isPending

  const statusOptions = [
    { value: '', label: t('quiz.attempts.filterAll') },
    ...FILTERS.map((value) => ({ value, label: getAttemptStatusMeta(value, locale).label })),
  ]

  const openDeleteDialog = (target: DeletingTarget) => {
    setDeleting(target)
    setActiveCountOverride(null)
    setConfirmActiveTermination(false)
    setDeleteError(null)
  }

  const closeDeleteDialog = () => {
    if (isDeleting) {
      return
    }
    setDeleting(null)
    setActiveCountOverride(null)
    setConfirmActiveTermination(false)
    setDeleteError(null)
  }

  const knownActiveInDialog =
    deleting === null
      ? 0
      : deleting.kind === 'one'
        ? deleting.attempt.status === 'in_progress'
          ? 1
          : 0
        : deleting.inProgressCount
  const effectiveActiveCount = Math.max(knownActiveInDialog, activeCountOverride ?? 0)
  const requiresActiveConfirm = effectiveActiveCount > 0

  const confirmForce = async () => {
    if (forcing === null) {
      return
    }
    const result = await force.mutateAsync(
      forcing.kind === 'one' ? [forcing.attempt.id] : undefined,
    )
    setDeleteNotice(null)
    setForced(result.attempt_ids.length)
  }

  const confirmDelete = async () => {
    if (deleting === null) {
      return
    }
    if (requiresActiveConfirm && !confirmActiveTermination) {
      return
    }
    setDeleteError(null)
    const forceActive = requiresActiveConfirm && confirmActiveTermination
    try {
      const result =
        deleting.kind === 'one'
          ? await deleteMutations.removeOne.mutateAsync({
              attemptId: deleting.attempt.id,
              forceActive,
            })
          : await deleteMutations.bulkRemove.mutateAsync({
              attempt_ids: [...deleting.ids],
              force_active: forceActive,
            })

      setSelected((prev) =>
        deleting.kind === 'bulk' ? new Map() : syncSelectionStatuses(prev, items, result.deleted_ids),
      )
      setForced(null)
      setDeleteNotice(
        result.terminated_active_count > 0
          ? t('quiz.attempts.deletedWithActiveCount', {
              count: formatNumber(result.deleted_count),
              terminated: formatNumber(result.terminated_active_count),
            })
          : t('quiz.attempts.deletedCount', {
              count: formatNumber(result.deleted_count),
            }),
      )
      setDeleting(null)
      setActiveCountOverride(null)
      setConfirmActiveTermination(false)
    } catch (cause: unknown) {
      if (
        cause instanceof ApiError &&
        cause.status === 409 &&
        cause.code === 'active_attempts_present'
      ) {
        const parsedCount = Number(cause.details?.active_count ?? 1)
        const count = Number.isFinite(parsedCount) && parsedCount > 0 ? parsedCount : 1
        setActiveCountOverride(count)
        setConfirmActiveTermination(false)
        setDeleteError(
          t('quiz.attempts.deleteActiveConflict', { count: formatNumber(count) }),
        )
        return
      }
      if (cause instanceof ApiError && cause.status === 404) {
        void query.refetch()
      }
      setDeleteError(
        toFormError(
          cause,
          {
            403: t('quiz.attempts.deleteForbidden'),
            404: t('quiz.attempts.deleteNotFound'),
          },
          undefined,
          locale,
        ).message,
      )
    }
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

      {deleteNotice !== null && (
        <p role="status" className="text-sm font-medium text-success-foreground">
          {deleteNotice}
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

      {selection.selectedCount > 0 && (
        <div
          role="region"
          aria-label={t('quiz.attempts.selectedCount', {
            count: formatNumber(selection.selectedCount),
          })}
          className="flex flex-wrap items-center justify-between gap-3 rounded-md border border-border bg-surface-muted px-4 py-2.5"
        >
          <p className="text-sm font-medium text-foreground tabular-nums">
            {selection.inProgressCount > 0
              ? t('quiz.attempts.selectedWithActive', {
                  count: formatNumber(selection.selectedCount),
                  active: formatNumber(selection.inProgressCount),
                })
              : t('quiz.attempts.selectedCount', {
                  count: formatNumber(selection.selectedCount),
                })}
          </p>
          <div className="flex flex-wrap items-center gap-2">
            <Button
              variant="ghost"
              size="sm"
              disabled={isDeleting}
              onClick={() => setSelected(new Map())}
            >
              {t('quiz.attempts.clearSelection')}
            </Button>
            <Button
              variant="danger"
              size="sm"
              disabled={isDeleting}
              onClick={() =>
                openDeleteDialog({
                  kind: 'bulk',
                  ids: selection.selectedIds,
                  inProgressCount: selection.inProgressCount,
                })
              }
            >
              <Trash2 className="h-3.5 w-3.5" aria-hidden="true" />
              <span>
                {t('quiz.attempts.deleteSelected', {
                  count: formatNumber(selection.selectedCount),
                })}
              </span>
            </Button>
          </div>
        </div>
      )}

      <Table>
        <TableHead>
          <TableRow>
            <TableHeaderCell compact={compact} className="w-10">
              <input
                type="checkbox"
                ref={(node) => {
                  if (node !== null) {
                    node.indeterminate = selection.indeterminate
                  }
                }}
                checked={selection.allVisibleSelected}
                disabled={items.length === 0 || isDeleting}
                aria-label={t('quiz.attempts.selectAllAria')}
                onChange={() =>
                  setSelected((prev) => toggleAllVisibleAttempts(syncSelectionStatuses(prev, items), items))
                }
                className={CHECKBOX_CLASS}
              />
            </TableHeaderCell>
            <TableHeaderCell compact={compact}>{t('quiz.attempts.colStudent')}</TableHeaderCell>
            <TableHeaderCell compact={compact}>{t('quiz.attempts.colAttempt')}</TableHeaderCell>
            <TableHeaderCell compact={compact}>{t('quiz.attempts.colTime')}</TableHeaderCell>
            <TableHeaderCell compact={compact}>{t('quiz.attempts.colStatus')}</TableHeaderCell>
            <TableHeaderCell compact={compact}>{t('quiz.attempts.colScore')}</TableHeaderCell>
            <TableHeaderCell compact={compact} className="text-end">
              {t('quiz.attempts.colAction')}
            </TableHeaderCell>
          </TableRow>
        </TableHead>
        <TableBody>
          {query.isPending ? (
            <TableEmpty colSpan={7} message={t('quiz.attempts.loading')} />
          ) : items.length === 0 ? (
            <TableEmpty
              colSpan={7}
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
              const isChecked = effectiveSelected.has(attempt.id)
              return (
                <TableRow key={attempt.id} data-attempt-id={attempt.id}>
                  <TableCell compact={compact} className="w-10">
                    <input
                      type="checkbox"
                      checked={isChecked}
                      disabled={isDeleting}
                      aria-label={t('quiz.attempts.selectOneAria', {
                        name,
                        number: attempt.attempt_number,
                      })}
                      onChange={() =>
                        setSelected((prev) =>
                          toggleAttemptSelection(syncSelectionStatuses(prev, items), attempt),
                        )
                      }
                      className={CHECKBOX_CLASS}
                    />
                  </TableCell>
                  <TableCell compact={compact}>
                    <span className="block max-w-56 min-w-36">
                      <span className="block truncate font-medium" title={name}>
                        {name}
                      </span>
                      <span className="block truncate text-xs text-text-muted">
                        {attempt.user?.email ??
                          (attempt.user !== undefined ? `@${attempt.user.username}` : attempt.user_id)}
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
                  <TableCell
                    compact={compact}
                    mono={attempt.score !== undefined}
                    className="whitespace-nowrap"
                  >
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
                    <span className="inline-flex items-center justify-end gap-1">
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
                      <Button
                        variant="ghost-danger"
                        size="sm"
                        disabled={isDeleting}
                        aria-label={t('quiz.attempts.deleteOneAria', {
                          name,
                          number: attempt.attempt_number,
                        })}
                        onClick={() => openDeleteDialog({ kind: 'one', attempt })}
                      >
                        <Trash2 className="h-3.5 w-3.5" aria-hidden="true" />
                        <span>{t('quiz.attempts.deleteOne')}</span>
                      </Button>
                    </span>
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

      {deleting !== null && (
        <Dialog
          open
          size="sm"
          title={
            deleting.kind === 'one'
              ? t('quiz.attempts.deleteOneTitle')
              : t('quiz.attempts.deleteManyTitle', {
                  count: formatNumber(deleting.ids.length),
                })
          }
          preventClose={isDeleting}
          closeOnBackdrop={false}
          onClose={closeDeleteDialog}
          footer={
            <>
              <Button variant="secondary" onClick={closeDeleteDialog} disabled={isDeleting}>
                {t('common.cancel')}
              </Button>
              <Button
                variant="danger"
                loading={isDeleting}
                disabled={isDeleting || (requiresActiveConfirm && !confirmActiveTermination)}
                onClick={() => void confirmDelete()}
              >
                {isDeleting ? t('quiz.attempts.deleting') : t('quiz.attempts.deleteConfirm')}
              </Button>
            </>
          }
        >
          <div className="space-y-4 text-sm text-foreground">
            {deleteError !== null && <ErrorNotice message={deleteError} />}

            <p>
              {deleting.kind === 'one'
                ? t('quiz.attempts.deleteOneBody', {
                    name: participantLabel(deleting.attempt, t),
                    number: deleting.attempt.attempt_number,
                  })
                : t('quiz.attempts.deleteManyBody', {
                    count: formatNumber(deleting.ids.length),
                  })}
            </p>

            <p className="text-text-muted">{t('quiz.attempts.deleteGradebookWarning')}</p>

            {requiresActiveConfirm && (
              <div className="space-y-3 rounded-sm border border-warning bg-warning-soft p-3.5 text-warning-foreground">
                <div className="flex items-start gap-2.5">
                  <AlertTriangle className="mt-0.5 h-4 w-4 shrink-0" aria-hidden="true" />
                  <div className="space-y-1">
                    <p className="font-semibold">
                      {t('quiz.attempts.deleteActiveWarningTitle', {
                        count: formatNumber(effectiveActiveCount),
                      })}
                    </p>
                    <p className="text-xs leading-relaxed">
                      {t('quiz.attempts.deleteActiveWarningBody')}
                    </p>
                  </div>
                </div>
                <label
                  htmlFor={activeConfirmId}
                  className="flex cursor-pointer items-start gap-2.5 rounded-sm bg-surface/80 p-2.5 text-xs font-medium text-foreground"
                >
                  <input
                    id={activeConfirmId}
                    type="checkbox"
                    checked={confirmActiveTermination}
                    disabled={isDeleting}
                    onChange={(event) => setConfirmActiveTermination(event.target.checked)}
                    className={`mt-0.5 shrink-0 ${CHECKBOX_CLASS}`}
                  />
                  <span>{t('quiz.attempts.deleteActiveConfirmLabel')}</span>
                </label>
              </div>
            )}
          </div>
        </Dialog>
      )}
    </section>
  )
}
