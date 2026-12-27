import {
  CheckCircle2,
  ClipboardCheck,
  Clock,
  Download,
  FileUp,
  GraduationCap,
  ShieldCheck,
  Users,
} from 'lucide-react'
import { useMemo, useState } from 'react'
import { Link } from 'react-router'
import { SafeContent } from '../../../components/ui/SafeContent.tsx'
import { useReturnToState } from '../../../components/layout/formPageNavigation.ts'
import { buttonClassName, StatusIndicator } from '../../../components/ui/index.ts'
import { cn } from '../../../components/ui/cn.ts'
import { useI18n } from '../../../core/i18n/index.ts'
import { ExtensionSlot } from '../../../core/plugins/index.ts'
import { ErrorNotice } from '../../courses/components/Feedback.tsx'
import { toFormError } from '../../courses/utils/format.ts'
import {
  formatBytes,
  formatDateTime,
  formatScore,
  workshopAssessmentRoute,
  workshopSubmissionRoute,
} from '../utils/format.ts'
import {
  canEnterWorkshopPhase,
  WORKSHOP_PHASES,
  workshopPhaseIndex,
} from '../workshop/guards.ts'
import type { WorkshopDetail, WorkshopPhase } from '../workshop/types.ts'
import { useWorkshopMutations, useWorkshopQuery } from '../workshop/useWorkshopQueries.ts'
import { ViewTabs } from './ViewTabs.tsx'
import { WorkshopAllocationsPanel } from './WorkshopAllocationsPanel.tsx'
import { WorkshopGradingPanel } from './WorkshopGradingPanel.tsx'
import { WorkshopRubricPanel } from './WorkshopRubricPanel.tsx'

export interface WorkshopViewProps {
  readonly courseId: string
  readonly activityId: string
}

type TeacherTab = 'rubric' | 'allocations' | 'grading'

function PhaseStepper({
  detail,
  onSelectPhase,
  changingPhase,
}: {
  readonly detail: WorkshopDetail
  readonly onSelectPhase: (phase: WorkshopPhase) => void
  readonly changingPhase: boolean
}) {
  const { t } = useI18n()
  const activeIdx = workshopPhaseIndex(detail.settings.phase)

  return (
    <section
      aria-label={t('activity.workshop.stepperAria')}
      className="rounded-md border border-border bg-surface p-4 shadow-card"
    >
      <div className="flex flex-wrap items-center justify-between gap-2 pb-3">
        <span className="text-xs font-medium uppercase tracking-wide text-text-muted">
          {t('activity.workshop.phaseCurrentLabel')}
        </span>
        <div className="flex flex-wrap items-center gap-x-4 gap-y-1 text-xs text-text-muted">
          <span className="inline-flex items-center gap-1.5 font-mono tabular-nums">
            <GraduationCap className="h-3.5 w-3.5" aria-hidden="true" />
            {t('activity.workshop.metaDualMax', {
              sub: detail.settings.submission_max_score,
              ass: detail.settings.assessment_max_score,
            })}
          </span>
          <span className="inline-flex items-center gap-1.5">
            <Users className="h-3.5 w-3.5" aria-hidden="true" />
            {t('activity.workshop.metaPeers', { count: detail.settings.peers_per_submission })}
          </span>
          {detail.settings.anonymous_peer_review && (
            <span className="inline-flex items-center gap-1.5">
              <ShieldCheck className="h-3.5 w-3.5" aria-hidden="true" />
              {t('activity.workshop.metaAnonymous')}
            </span>
          )}
        </div>
      </div>

      <ol className="grid gap-2 border-t border-border pt-3 sm:grid-cols-5">
        {WORKSHOP_PHASES.map((phase, idx) => {
          const isCurrent = phase === detail.settings.phase
          const isPast = idx < activeIdx
          const allowed = canEnterWorkshopPhase(phase, detail.criteria.length)
          const label = t(`activity.workshop.phase_${phase}`)
          const hint = t(`activity.workshop.phaseHint_${phase}`)

          if (detail.can_manage) {
            return (
              <li key={phase}>
                <button
                  type="button"
                  disabled={isCurrent || changingPhase || !allowed}
                  title={!allowed ? t('activity.workshop.errCriteriaRequired') : undefined}
                  onClick={() => onSelectPhase(phase)}
                  className={cn(
                    'flex w-full flex-col items-start rounded-sm border px-3 py-2.5 text-start transition-colors',
                    isCurrent
                      ? 'border-primary bg-activity-workshop-bg text-activity-workshop-fg'
                      : isPast
                        ? 'border-border bg-surface-muted/60 text-text hover:bg-surface-muted'
                        : 'border-border bg-surface text-text-muted hover:bg-surface-muted/60 hover:text-text',
                    (!allowed && !isCurrent) && 'cursor-not-allowed opacity-55',
                  )}
                >
                  <span className="flex w-full items-center justify-between gap-1 text-xs font-semibold">
                    <span className="font-mono tabular-nums">{idx + 1}.</span>
                    {isCurrent && (
                      <span className="text-[11px] font-medium">
                        {t('activity.workshop.phaseActiveBadge')}
                      </span>
                    )}
                    {isPast && (
                      <CheckCircle2 className="h-3.5 w-3.5 text-success" aria-hidden="true" />
                    )}
                  </span>
                  <span className="mt-1 text-sm font-semibold">{label}</span>
                  <span className="mt-0.5 line-clamp-2 text-xs opacity-80">{hint}</span>
                </button>
              </li>
            )
          }

          return (
            <li
              key={phase}
              aria-current={isCurrent ? 'step' : undefined}
              className={cn(
                'flex flex-col rounded-sm border px-3 py-2.5',
                isCurrent
                  ? 'border-primary bg-activity-workshop-bg text-activity-workshop-fg'
                  : isPast
                    ? 'border-border bg-surface-muted/50 text-text'
                    : 'border-border bg-surface text-text-muted',
              )}
            >
              <span className="flex items-center justify-between text-xs font-semibold">
                <span className="font-mono tabular-nums">{idx + 1}.</span>
                {isPast && <CheckCircle2 className="h-3.5 w-3.5 text-success" aria-hidden="true" />}
              </span>
              <span className="mt-1 text-sm font-semibold">{label}</span>
              <span className="mt-0.5 line-clamp-2 text-xs opacity-80">{hint}</span>
            </li>
          )
        })}
      </ol>
    </section>
  )
}

function StudentWorkspace({
  courseId,
  detail,
}: {
  readonly courseId: string
  readonly detail: WorkshopDetail
}) {
  const { t, locale } = useI18n()
  const returnTo = useReturnToState()
  const { settings, my_submission: mySubmission, my_assessments: myAssessments } = detail
  const activityId = detail.activity.id

  const criteriaById = useMemo(
    () => new Map(detail.criteria.map((c) => [c.id, c])),
    [detail.criteria],
  )

  return (
    <div className="space-y-6">
      {/* Phase schedule & instructions */}
      {(settings.instructions_html.trim() !== '' ||
        settings.submission_end_at !== undefined ||
        settings.assessment_end_at !== undefined) && (
        <section className="rounded-md border border-border bg-surface p-5 shadow-card space-y-4">
          <div className="flex flex-wrap items-center gap-x-5 gap-y-2 text-xs text-text-muted">
            {settings.submission_end_at !== undefined && (
              <span className="inline-flex items-center gap-1.5">
                <Clock className="h-3.5 w-3.5" aria-hidden="true" />
                {t('activity.workshop.submissionDeadline', {
                  date: formatDateTime(settings.submission_end_at, locale),
                })}
              </span>
            )}
            {settings.assessment_end_at !== undefined && (
              <span className="inline-flex items-center gap-1.5">
                <Clock className="h-3.5 w-3.5" aria-hidden="true" />
                {t('activity.workshop.assessmentDeadline', {
                  date: formatDateTime(settings.assessment_end_at, locale),
                })}
              </span>
            )}
          </div>
          {settings.instructions_html.trim() !== '' && (
            <div className="space-y-2">
              <h2 className="font-display text-base font-medium text-text">
                {t('activity.workshop.instructionsLabel')}
              </h2>
              <SafeContent content={settings.instructions_html} format="html" />
            </div>
          )}
          {settings.phase === 'assessment' &&
            settings.assessment_instructions_html.trim() !== '' && (
              <div className="space-y-2 border-t border-border pt-4">
                <h2 className="font-display text-base font-medium text-text">
                  {t('activity.workshop.assessmentInstructionsLabel')}
                </h2>
                <SafeContent content={settings.assessment_instructions_html} format="html" />
              </div>
            )}
        </section>
      )}

      {/* Results summary during grading/closed */}
      {(settings.phase === 'grading' || settings.phase === 'closed') && (
        <section className="rounded-md border border-border bg-surface p-5 shadow-card space-y-4">
          <h2 className="font-display text-lg font-medium text-text">
            {t('activity.workshop.resultsHeading')}
          </h2>
          <div className="grid gap-4 sm:grid-cols-2">
            <div className="border-s-2 border-primary ps-3">
              <p className="text-xs font-medium text-text-muted">
                {t('activity.workshop.yourSubmissionGrade')}
              </p>
              <p className="mt-1 font-mono text-xl font-semibold tabular-nums text-text">
                {mySubmission?.effective_grade !== undefined
                  ? `${formatScore(mySubmission.effective_grade, locale)} / ${formatScore(settings.submission_max_score, locale)}`
                  : t('activity.workshop.notGradedYet')}
              </p>
            </div>
            <div className="border-s-2 border-accent ps-3">
              <p className="text-xs font-medium text-text-muted">
                {t('activity.workshop.yourAssessmentGrade')}
              </p>
              <p className="mt-1 font-mono text-xl font-semibold tabular-nums text-text">
                {detail.my_assessment_grade !== undefined
                  ? `${formatScore(detail.my_assessment_grade, locale)} / ${formatScore(settings.assessment_max_score, locale)}`
                  : t('activity.workshop.notGradedYet')}
              </p>
            </div>
          </div>
          {mySubmission?.teacher_feedback !== undefined && mySubmission.teacher_feedback !== '' && (
            <div className="border-t border-border pt-3">
              <p className="text-xs font-medium text-text-muted">
                {t('activity.workshop.teacherFeedbackLabel')}
              </p>
              <p className="mt-1 whitespace-pre-wrap text-sm text-text">
                {mySubmission.teacher_feedback}
              </p>
            </div>
          )}
        </section>
      )}

      {/* My submission section */}
      <section className="rounded-md border border-border bg-surface p-5 shadow-card space-y-4">
        <div className="flex flex-wrap items-start justify-between gap-3">
          <div>
            <h2 className="font-display text-lg font-medium text-text">
              {t('activity.workshop.mySubmissionHeading')}
            </h2>
            {mySubmission !== undefined && (
              <p className="mt-0.5 text-xs text-text-muted">
                {t('activity.workshop.submittedAt', {
                  date: formatDateTime(mySubmission.submitted_at, locale),
                })}
              </p>
            )}
          </div>
          {detail.can_submit && (
            <Link
              to={workshopSubmissionRoute(courseId, activityId)}
              state={returnTo}
              className={buttonClassName('primary', 'sm')}
            >
              <FileUp className="h-4 w-4" aria-hidden="true" />
              <span>
                {mySubmission !== undefined
                  ? t('activity.workshop.editSubmissionBtn')
                  : t('activity.workshop.submitWorkBtn')}
              </span>
            </Link>
          )}
        </div>

        {mySubmission === undefined ? (
          <p className="text-sm text-text-muted">
            {settings.phase === 'setup'
              ? t('activity.workshop.waitingForSubmissionPhase')
              : detail.can_submit
                ? t('activity.workshop.noSubmissionYetOpen')
                : t('activity.workshop.noSubmissionYetClosed')}
          </p>
        ) : (
          <div className="space-y-3 border-t border-border pt-4">
            <h3 className="text-base font-semibold text-text">{mySubmission.title}</h3>
            {mySubmission.content_html.trim() !== '' && (
              <SafeContent content={mySubmission.content_html} format="html" />
            )}
            {mySubmission.attachment !== undefined && (
              <div>
                <a
                  href={mySubmission.attachment.download_url}
                  className="inline-flex items-center gap-2 rounded-sm border border-border bg-surface-muted px-3 py-1.5 text-xs font-medium text-text transition-colors hover:bg-bg"
                >
                  <Download className="h-3.5 w-3.5" aria-hidden="true" />
                  <span>{mySubmission.attachment.file_name}</span>
                  <span className="font-mono text-text-muted">
                    ({formatBytes(mySubmission.attachment.file_size, locale)})
                  </span>
                </a>
              </div>
            )}
          </div>
        )}
      </section>

      {/* Assigned peer assessments */}
      {(settings.phase === 'assessment' ||
        settings.phase === 'grading' ||
        settings.phase === 'closed' ||
        myAssessments.length > 0) && (
        <section className="rounded-md border border-border bg-surface p-5 shadow-card space-y-4">
          <div>
            <h2 className="font-display text-lg font-medium text-text">
              {t('activity.workshop.peerReviewsHeading', { count: myAssessments.length })}
            </h2>
            <p className="mt-1 text-sm text-text-muted">
              {settings.anonymous_peer_review
                ? t('activity.workshop.peerReviewsAnonymousHint')
                : t('activity.workshop.peerReviewsNamedHint')}
            </p>
          </div>

          {myAssessments.length === 0 ? (
            <p className="border-t border-border pt-4 text-sm text-text-muted">
              {t('activity.workshop.noAssignedReviews')}
            </p>
          ) : (
            <ul className="divide-y divide-border border-t border-border">
              {myAssessments.map((item) => (
                <li
                  key={item.id}
                  className="flex flex-wrap items-center justify-between gap-3 py-3.5 last:pb-0"
                >
                  <div className="min-w-0 flex-1 space-y-1">
                    <p className="font-medium text-text">{item.submission_title}</p>
                    <div className="flex flex-wrap items-center gap-x-3 gap-y-1 text-xs text-text-muted">
                      <span>
                        {item.author !== undefined
                          ? item.author.full_name
                          : t('activity.workshop.anonymousAuthor')}
                      </span>
                      <StatusIndicator
                        label={
                          item.status === 'submitted'
                            ? t('activity.workshop.assessmentStatusSubmitted')
                            : t('activity.workshop.assessmentStatusPending')
                        }
                        tone={item.status === 'submitted' ? 'success' : 'warning'}
                      />
                      {item.total_score !== undefined && (
                        <span className="font-mono tabular-nums">
                          {t('activity.workshop.scoreGiven', {
                            score: formatScore(item.total_score, locale),
                            max: formatScore(settings.submission_max_score, locale),
                          })}
                        </span>
                      )}
                    </div>
                  </div>
                  <Link
                    to={workshopAssessmentRoute(courseId, activityId, item.id)}
                    state={returnTo}
                    className={buttonClassName(
                      detail.can_assess && item.status === 'pending' ? 'primary' : 'secondary',
                      'sm',
                    )}
                  >
                    <ClipboardCheck className="h-4 w-4" aria-hidden="true" />
                    <span>
                      {detail.can_assess
                        ? item.status === 'submitted'
                          ? t('activity.workshop.editAssessmentBtn')
                          : t('activity.workshop.assessNowBtn')
                        : t('activity.workshop.viewAssessmentBtn')}
                    </span>
                  </Link>
                </li>
              ))}
            </ul>
          )}
        </section>
      )}

      {/* Received peer feedback */}
      {detail.received_assessments.length > 0 && (
        <section className="rounded-md border border-border bg-surface p-5 shadow-card space-y-4">
          <h2 className="font-display text-lg font-medium text-text">
            {t('activity.workshop.receivedFeedbackHeading', {
              count: detail.received_assessments.length,
            })}
          </h2>
          <ul className="divide-y divide-border border-t border-border">
            {detail.received_assessments.map((review, index) => (
              <li key={review.id} className="space-y-2.5 py-4 last:pb-0">
                <div className="flex flex-wrap items-center justify-between gap-2">
                  <span className="text-sm font-semibold text-text">
                    {review.reviewer !== undefined
                      ? review.reviewer.full_name
                      : t('activity.workshop.anonymousReviewerNumber', { number: index + 1 })}
                  </span>
                  {review.total_score !== undefined && (
                    <span className="font-mono text-sm font-semibold tabular-nums text-text">
                      {formatScore(review.total_score, locale)} /{' '}
                      {formatScore(settings.submission_max_score, locale)}
                    </span>
                  )}
                </div>
                {review.scores !== undefined && review.scores.length > 0 && (
                  <ul className="space-y-1.5 text-xs">
                    {review.scores.map((sc) => {
                      const crit = criteriaById.get(sc.criterion_id)
                      return (
                        <li
                          key={sc.criterion_id}
                          className="flex flex-wrap items-baseline justify-between gap-2 text-text-muted"
                        >
                          <span>
                            <strong className="font-medium text-text">
                              {crit?.title ?? t('activity.workshop.criterionFallback')}
                            </strong>
                            {sc.comment !== '' ? ` — ${sc.comment}` : ''}
                          </span>
                          <span className="font-mono tabular-nums text-text">
                            {formatScore(sc.points, locale)}
                            {crit !== undefined ? ` / ${formatScore(crit.max_points, locale)}` : ''}
                          </span>
                        </li>
                      )
                    })}
                  </ul>
                )}
                {review.overall_feedback !== '' && (
                  <p className="whitespace-pre-wrap text-sm text-text">
                    {review.overall_feedback}
                  </p>
                )}
              </li>
            ))}
          </ul>
        </section>
      )}
    </div>
  )
}

/** Lazy-loaded Workshop workspace with phase stepper, teacher tabs, and learner workflow. */
export function WorkshopView({ courseId, activityId }: WorkshopViewProps) {
  const { t, locale } = useI18n()
  const query = useWorkshopQuery(activityId)
  const { setPhase } = useWorkshopMutations(courseId, activityId)
  const [teacherTab, setTeacherTab] = useState<TeacherTab>('rubric')
  const [phaseError, setPhaseError] = useState<string | null>(null)
  const slotContext = useMemo(() => ({ courseId, activityId }), [courseId, activityId])

  if (query.data === undefined) {
    return query.isError ? (
      <ErrorNotice
        message={toFormError(query.error, undefined, undefined, locale).message}
        onRetry={() => void query.refetch()}
      />
    ) : (
      <p role="status" aria-live="polite" className="text-sm text-text-muted">
        {t('activity.workshop.loading')}
      </p>
    )
  }

  const detail = query.data
  const tabsId = `workshop-${activityId}`

  const handlePhaseChange = async (nextPhase: WorkshopPhase) => {
    setPhaseError(null)
    try {
      await setPhase.mutateAsync(nextPhase)
    } catch (cause: unknown) {
      setPhaseError(
        toFormError(
          cause,
          { 403: t('activity.workshop.forbidden') },
          { workshop_criteria_required: t('activity.workshop.errCriteriaRequired') },
          locale,
        ).message,
      )
    }
  }

  return (
    <div className="space-y-6">
      <PhaseStepper
        detail={detail}
        changingPhase={setPhase.isPending}
        onSelectPhase={(phase) => void handlePhaseChange(phase)}
      />

      {phaseError !== null && <ErrorNotice message={phaseError} />}

      {detail.can_manage ? (
        <div className="space-y-4">
          <ViewTabs<TeacherTab>
            label={t('activity.workshop.tabsAria')}
            id={tabsId}
            value={teacherTab}
            onChange={setTeacherTab}
            tabs={[
              {
                value: 'rubric',
                label: t('activity.workshop.tabRubric', { count: detail.stats.criteria_count }),
              },
              {
                value: 'allocations',
                label: t('activity.workshop.tabAllocations', {
                  submissions: detail.stats.submissions_count,
                  allocations: detail.stats.allocations_count,
                }),
              },
              {
                value: 'grading',
                label: t('activity.workshop.tabGrading', {
                  done: detail.stats.assessments_submitted_count,
                  total: detail.stats.allocations_count,
                }),
              },
            ]}
          />
          <div
            id={`${tabsId}-panel`}
            role="tabpanel"
            aria-labelledby={`${tabsId}-tab-${teacherTab}`}
          >
            {teacherTab === 'rubric' ? (
              <WorkshopRubricPanel courseId={courseId} detail={detail} />
            ) : teacherTab === 'allocations' ? (
              <WorkshopAllocationsPanel courseId={courseId} detail={detail} />
            ) : (
              <WorkshopGradingPanel courseId={courseId} detail={detail} />
            )}
          </div>
        </div>
      ) : (
        <StudentWorkspace courseId={courseId} detail={detail} />
      )}

      <ExtensionSlot name="activity.workshop.footer" context={slotContext} />
    </div>
  )
}
