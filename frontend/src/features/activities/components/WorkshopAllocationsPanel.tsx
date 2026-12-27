import { Download, Eye, EyeOff, Plus, Shuffle, Trash2 } from 'lucide-react'
import { useMemo, useState } from 'react'
import { SafeContent } from '../../../components/ui/SafeContent.tsx'
import { Button, Select, StatusIndicator } from '../../../components/ui/index.ts'
import { useI18n } from '../../../core/i18n/index.ts'
import { ConfirmDialog } from '../../courses/components/ConfirmDialog.tsx'
import { ErrorNotice } from '../../courses/components/Feedback.tsx'
import { toFormError } from '../../courses/utils/format.ts'
import { formatBytes, formatDateTime, formatScore } from '../utils/format.ts'
import { eligibleManualReviewers } from '../workshop/guards.ts'
import type { WorkshopAllocation, WorkshopDetail } from '../workshop/types.ts'
import {
  useWorkshopAllocationsQuery,
  useWorkshopMutations,
} from '../workshop/useWorkshopQueries.ts'

export interface WorkshopAllocationsPanelProps {
  readonly courseId: string
  readonly detail: WorkshopDetail
}

export function WorkshopAllocationsPanel({ courseId, detail }: WorkshopAllocationsPanelProps) {
  const { t, locale } = useI18n()
  const activityId = detail.activity.id
  const query = useWorkshopAllocationsQuery(activityId)
  const { autoAllocate, createAllocation, deleteAllocation } = useWorkshopMutations(
    courseId,
    activityId,
  )

  const [expandedSubmissionId, setExpandedSubmissionId] = useState<string | null>(null)
  const [selectedSubmissionId, setSelectedSubmissionId] = useState('')
  const [selectedReviewerId, setSelectedReviewerId] = useState('')
  const [feedbackBanner, setFeedbackBanner] = useState<string | null>(null)
  const [actionError, setActionError] = useState<string | null>(null)
  const [deletingAllocation, setDeletingAllocation] = useState<WorkshopAllocation | null>(null)

  const data = query.data
  const activeSubmission = useMemo(
    () => data?.submissions.find((s) => s.id === selectedSubmissionId),
    [data?.submissions, selectedSubmissionId],
  )
  const candidateReviewers = useMemo(
    () =>
      data === undefined
        ? []
        : eligibleManualReviewers(activeSubmission, data.reviewers, data.allocations),
    [activeSubmission, data],
  )

  const handleAutoAllocate = async () => {
    setActionError(null)
    setFeedbackBanner(null)
    try {
      const result = await autoAllocate.mutateAsync()
      setFeedbackBanner(
        t('activity.workshop.autoAllocateSuccess', {
          created: result.created_count,
          total: result.total_allocations,
        }),
      )
    } catch (cause: unknown) {
      setActionError(
        toFormError(
          cause,
          { 403: t('activity.workshop.forbidden') },
          {
            workshop_insufficient_submissions: t(
              'activity.workshop.errInsufficientSubmissions',
            ),
          },
          locale,
        ).message,
      )
    }
  }

  const handleManualAllocate = async (event: React.FormEvent) => {
    event.preventDefault()
    if (selectedSubmissionId === '' || selectedReviewerId === '') {
      return
    }
    setActionError(null)
    setFeedbackBanner(null)
    try {
      await createAllocation.mutateAsync({
        submission_id: selectedSubmissionId,
        reviewer_id: selectedReviewerId,
      })
      setSelectedReviewerId('')
      setFeedbackBanner(t('activity.workshop.manualAllocateSuccess'))
    } catch (cause: unknown) {
      setActionError(
        toFormError(
          cause,
          { 403: t('activity.workshop.forbidden') },
          {
            workshop_self_review: t('activity.workshop.errSelfReview'),
            workshop_allocation_exists: t('activity.workshop.errAllocationExists'),
          },
          locale,
        ).message,
      )
    }
  }

  if (query.data === undefined) {
    return query.isError ? (
      <ErrorNotice
        message={toFormError(query.error, undefined, undefined, locale).message}
        onRetry={() => void query.refetch()}
      />
    ) : (
      <p role="status" aria-live="polite" className="text-sm text-text-muted">
        {t('activity.workshop.loadingAllocations')}
      </p>
    )
  }

  const { submissions, allocations } = query.data

  return (
    <div className="space-y-6">
      {actionError !== null && <ErrorNotice message={actionError} />}
      {feedbackBanner !== null && (
        <div
          role="status"
          className="rounded-sm border border-border bg-success-soft px-3.5 py-2.5 text-sm text-success-foreground"
        >
          {feedbackBanner}
        </div>
      )}

      {/* Submissions list */}
      <section className="rounded-md border border-border bg-surface p-5 shadow-card">
        <div className="flex flex-wrap items-center justify-between gap-3">
          <div>
            <h2 className="font-display text-lg font-medium text-text">
              {t('activity.workshop.submissionsHeading', { count: submissions.length })}
            </h2>
            <p className="mt-1 text-sm text-text-muted">
              {t('activity.workshop.submissionsDesc')}
            </p>
          </div>
          <Button
            size="sm"
            variant="primary"
            loading={autoAllocate.isPending}
            disabled={submissions.length < 2}
            onClick={() => void handleAutoAllocate()}
          >
            <Shuffle className="h-4 w-4" aria-hidden="true" />
            <span>{t('activity.workshop.autoAllocateBtn')}</span>
          </Button>
        </div>

        <div className="mt-4 border-t border-border pt-3">
          {submissions.length === 0 ? (
            <p className="py-4 text-sm text-text-muted">{t('activity.workshop.submissionsEmpty')}</p>
          ) : (
            <ul className="divide-y divide-border">
              {submissions.map((sub) => {
                const expanded = expandedSubmissionId === sub.id
                return (
                  <li key={sub.id} className="py-3.5 first:pt-0 last:pb-0">
                    <div className="flex flex-wrap items-start justify-between gap-3">
                      <div className="min-w-0 flex-1 space-y-1">
                        <p className="font-medium text-text">{sub.title}</p>
                        <div className="flex flex-wrap items-center gap-x-3 gap-y-1 text-xs text-text-muted">
                          <span>{sub.author?.full_name ?? '—'}</span>
                          <span>{formatDateTime(sub.submitted_at, locale)}</span>
                          <span className="font-mono tabular-nums">
                            {t('activity.workshop.reviewsProgress', {
                              done: sub.reviews_received_count,
                              total: sub.reviews_assigned_count,
                            })}
                          </span>
                        </div>
                      </div>
                      <div className="flex flex-wrap items-center gap-2">
                        {sub.attachment !== undefined && (
                          <a
                            href={sub.attachment.download_url}
                            className="inline-flex items-center gap-1.5 rounded-sm border border-border bg-surface-muted px-2.5 py-1 text-xs font-medium text-text transition-colors hover:bg-bg"
                          >
                            <Download className="h-3.5 w-3.5" aria-hidden="true" />
                            <span className="max-w-44 truncate">{sub.attachment.file_name}</span>
                            <span className="font-mono text-text-muted">
                              ({formatBytes(sub.attachment.file_size, locale)})
                            </span>
                          </a>
                        )}
                        <Button
                          size="sm"
                          variant="ghost"
                          onClick={() =>
                            setExpandedSubmissionId(expanded ? null : sub.id)
                          }
                        >
                          {expanded ? (
                            <EyeOff className="h-3.5 w-3.5" aria-hidden="true" />
                          ) : (
                            <Eye className="h-3.5 w-3.5" aria-hidden="true" />
                          )}
                          <span>
                            {expanded
                              ? t('activity.workshop.hidePreview')
                              : t('activity.workshop.showPreview')}
                          </span>
                        </Button>
                      </div>
                    </div>
                    {expanded && (
                      <div className="mt-3 border-t border-border pt-3">
                        {sub.content_html.trim() !== '' ? (
                          <SafeContent content={sub.content_html} format="html" />
                        ) : (
                          <p className="text-sm text-text-muted">
                            {t('activity.workshop.noSubmissionText')}
                          </p>
                        )}
                      </div>
                    )}
                  </li>
                )
              })}
            </ul>
          )}
        </div>
      </section>

      {/* Manual allocation & allocations table */}
      <section className="rounded-md border border-border bg-surface p-5 shadow-card space-y-5">
        <div>
          <h2 className="font-display text-lg font-medium text-text">
            {t('activity.workshop.allocationsHeading', { count: allocations.length })}
          </h2>
          <p className="mt-1 text-sm text-text-muted">
            {t('activity.workshop.allocationsDesc', {
              peers: detail.settings.peers_per_submission,
            })}
          </p>
        </div>

        {submissions.length > 0 && (
          <form
            onSubmit={(event) => void handleManualAllocate(event)}
            className="grid gap-3 border-t border-border pt-4 sm:grid-cols-[1fr_1fr_auto] sm:items-end"
          >
            <Select
              label={t('activity.workshop.manualSubmissionLabel')}
              name="allocation_submission"
              value={selectedSubmissionId}
              options={[
                { value: '', label: t('activity.workshop.selectSubmissionPlaceholder') },
                ...submissions.map((sub) => ({
                  value: sub.id,
                  label: `${sub.title} — ${sub.author?.full_name ?? ''}`,
                })),
              ]}
              onChange={(event) => {
                setSelectedSubmissionId(event.target.value)
                setSelectedReviewerId('')
              }}
            />
            <Select
              label={t('activity.workshop.manualReviewerLabel')}
              name="allocation_reviewer"
              value={selectedReviewerId}
              disabled={selectedSubmissionId === ''}
              options={[
                { value: '', label: t('activity.workshop.selectReviewerPlaceholder') },
                ...candidateReviewers.map((rev) => ({
                  value: rev.id,
                  label: rev.full_name,
                })),
              ]}
              onChange={(event) => setSelectedReviewerId(event.target.value)}
            />
            <Button
              type="submit"
              size="sm"
              variant="secondary"
              loading={createAllocation.isPending}
              disabled={selectedSubmissionId === '' || selectedReviewerId === ''}
            >
              <Plus className="h-4 w-4" aria-hidden="true" />
              <span>{t('activity.workshop.addAllocationBtn')}</span>
            </Button>
          </form>
        )}

        <div className="border-t border-border pt-3">
          {allocations.length === 0 ? (
            <p className="py-4 text-sm text-text-muted">{t('activity.workshop.allocationsEmpty')}</p>
          ) : (
            <div className="overflow-x-auto">
              <table className="w-full border-collapse text-start text-sm">
                <thead>
                  <tr className="border-b border-border text-xs font-medium text-text-muted">
                    <th className="py-2 pe-3 text-start">{t('activity.workshop.colSubmission')}</th>
                    <th className="py-2 pe-3 text-start">{t('activity.workshop.colAuthor')}</th>
                    <th className="py-2 pe-3 text-start">{t('activity.workshop.colReviewer')}</th>
                    <th className="py-2 pe-3 text-start">{t('activity.workshop.colStatus')}</th>
                    <th className="py-2 pe-3 text-end">{t('activity.workshop.colScore')}</th>
                    <th className="py-2 text-end">{t('grading.colActions')}</th>
                  </tr>
                </thead>
                <tbody className="divide-y divide-border">
                  {allocations.map((alloc) => (
                    <tr key={alloc.id}>
                      <td className="py-2.5 pe-3 font-medium text-text">
                        {alloc.submission_title}
                      </td>
                      <td className="py-2.5 pe-3 text-text-muted">{alloc.author.full_name}</td>
                      <td className="py-2.5 pe-3 text-text">{alloc.reviewer.full_name}</td>
                      <td className="py-2.5 pe-3">
                        <StatusIndicator
                          label={
                            alloc.status === 'submitted'
                              ? t('activity.workshop.assessmentStatusSubmitted')
                              : t('activity.workshop.assessmentStatusPending')
                          }
                          tone={alloc.status === 'submitted' ? 'success' : 'neutral'}
                        />
                      </td>
                      <td className="py-2.5 pe-3 text-end font-mono tabular-nums text-text">
                        {alloc.total_score !== undefined
                          ? `${formatScore(alloc.total_score, locale)} / ${formatScore(detail.settings.submission_max_score, locale)}`
                          : '—'}
                      </td>
                      <td className="py-2.5 text-end">
                        <Button
                          size="sm"
                          variant="ghost-danger"
                          disabled={alloc.status === 'submitted'}
                          aria-label={t('activity.workshop.deleteAllocationAria', {
                            reviewer: alloc.reviewer.full_name,
                            submission: alloc.submission_title,
                          })}
                          onClick={() => setDeletingAllocation(alloc)}
                        >
                          <Trash2 className="h-3.5 w-3.5" aria-hidden="true" />
                        </Button>
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          )}
        </div>
      </section>

      {deletingAllocation !== null && (
        <ConfirmDialog
          title={t('activity.workshop.deleteAllocationTitle')}
          confirmLabel={t('common.delete')}
          pendingLabel={t('common.deleting')}
          errorByCode={{
            workshop_assessment_submitted: t('activity.workshop.errAssessmentSubmitted'),
          }}
          onConfirm={async () => {
            await deleteAllocation.mutateAsync(deletingAllocation.id)
          }}
          onClose={() => setDeletingAllocation(null)}
        >
          <p>
            {t('activity.workshop.deleteAllocationConfirm', {
              reviewer: deletingAllocation.reviewer.full_name,
              submission: deletingAllocation.submission_title,
            })}
          </p>
        </ConfirmDialog>
      )}
    </div>
  )
}
