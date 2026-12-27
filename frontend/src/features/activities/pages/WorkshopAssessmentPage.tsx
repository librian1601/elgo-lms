import { Download, ShieldCheck } from 'lucide-react'
import { useMemo, useState } from 'react'
import { Link, useNavigate, useParams } from 'react-router'
import { SafeContent } from '../../../components/ui/SafeContent.tsx'
import type { FormPageCrumb } from '../../../components/layout/FormPageLayout.tsx'
import { FormPageLayout } from '../../../components/layout/FormPageLayout.tsx'
import { buttonClassName, Input, Textarea } from '../../../components/ui/index.ts'
import { useI18n } from '../../../core/i18n/index.ts'
import { FormPage } from '../../courses/components/FormPage.tsx'
import { FormPageUnavailable } from '../../courses/components/FormPageUnavailable.tsx'
import { useCourseQuery } from '../../courses/hooks/useCourseQueries.ts'
import { courseCrumb } from '../../courses/utils/routes.ts'
import { activityRoute, formatBytes, formatDateTime, formatScore, invalidField } from '../utils/format.ts'
import {
  computeDraftRubricPreview,
  parseAssessmentScoresDraft,
} from '../workshop/guards.ts'
import type { ScoreDraftEntry } from '../workshop/guards.ts'
import type { WorkshopAssessmentDetail } from '../workshop/types.ts'
import {
  useWorkshopAssessmentQuery,
  useWorkshopMutations,
  useWorkshopQuery,
} from '../workshop/useWorkshopQueries.ts'

function initialScoreDrafts(detail: WorkshopAssessmentDetail): Record<string, ScoreDraftEntry> {
  const byId = new Map(detail.scores.map((sc) => [sc.criterion_id, sc]))
  const out: Record<string, ScoreDraftEntry> = {}
  for (const criterion of detail.criteria) {
    const existing = byId.get(criterion.id)
    out[criterion.id] = {
      points: existing !== undefined ? String(existing.points) : '',
      comment: existing?.comment ?? '',
    }
  }
  return out
}

function PeerWorkPreview({ detail }: { readonly detail: WorkshopAssessmentDetail }) {
  const { t, locale } = useI18n()
  const { submission } = detail

  return (
    <section className="space-y-3 border-b border-border pb-5">
      <div className="flex flex-wrap items-start justify-between gap-2">
        <div>
          <h2 className="font-display text-lg font-medium text-text">{submission.title}</h2>
          <div className="mt-1 flex flex-wrap items-center gap-x-3 gap-y-1 text-xs text-text-muted">
            <span>
              {submission.author !== undefined
                ? submission.author.full_name
                : t('activity.workshop.anonymousAuthor')}
            </span>
            <span>{formatDateTime(submission.submitted_at, locale)}</span>
          </div>
        </div>
        {detail.anonymous_peer_review && submission.author === undefined && (
          <span className="inline-flex items-center gap-1.5 text-xs font-medium text-text-muted">
            <ShieldCheck className="h-3.5 w-3.5" aria-hidden="true" />
            {t('activity.workshop.metaAnonymous')}
          </span>
        )}
      </div>

      {submission.content_html.trim() !== '' ? (
        <SafeContent content={submission.content_html} format="html" />
      ) : (
        <p className="text-sm text-text-muted">{t('activity.workshop.noSubmissionText')}</p>
      )}

      {submission.attachment !== undefined && (
        <div>
          <a
            href={submission.attachment.download_url}
            className="inline-flex items-center gap-2 rounded-sm border border-border bg-surface-muted px-3 py-1.5 text-xs font-medium text-text transition-colors hover:bg-bg"
          >
            <Download className="h-3.5 w-3.5" aria-hidden="true" />
            <span>{submission.attachment.file_name}</span>
            <span className="font-mono text-text-muted">
              ({formatBytes(submission.attachment.file_size, locale)})
            </span>
          </a>
        </div>
      )}
    </section>
  )
}

function AssessmentEditorForm({
  courseId,
  activityTitle,
  detail,
  breadcrumbs,
}: {
  readonly courseId: string
  readonly activityTitle: string
  readonly detail: WorkshopAssessmentDetail
  readonly breadcrumbs: readonly FormPageCrumb[]
}) {
  const { t, locale } = useI18n()
  const { submitAssessment } = useWorkshopMutations(courseId, detail.activity_id)
  const [initialScores] = useState<Record<string, ScoreDraftEntry>>(() =>
    initialScoreDrafts(detail),
  )
  const [scores, setScores] = useState<Record<string, ScoreDraftEntry>>(initialScores)
  const [overallFeedback, setOverallFeedback] = useState(detail.overall_feedback)

  const isDirty = useMemo(() => {
    if (overallFeedback !== detail.overall_feedback) {
      return true
    }
    for (const c of detail.criteria) {
      const init = initialScores[c.id]
      const cur = scores[c.id]
      if (init?.points !== cur?.points || init?.comment !== cur?.comment) {
        return true
      }
    }
    return false
  }, [detail.criteria, detail.overall_feedback, initialScores, overallFeedback, scores])

  const previewScore = useMemo(
    () => computeDraftRubricPreview(detail.criteria, scores, detail.submission_max_score),
    [detail.criteria, detail.submission_max_score, scores],
  )

  const fallbackPath = activityRoute({ course_id: courseId, id: detail.activity_id })

  const submit = async (): Promise<string> => {
    const parsed = parseAssessmentScoresDraft(detail.criteria, scores)
    if (!parsed.ok) {
      if (parsed.problem.kind === 'missing') {
        throw invalidField(
          `criterion_${parsed.problem.criterionId}`,
          t('activity.workshop.errCriterionScoreRequired'),
        )
      }
      throw invalidField(
        `criterion_${parsed.problem.criterionId}`,
        t('activity.workshop.errGradeRange', {
          max: formatScore(parsed.problem.maxPoints, locale),
        }),
      )
    }
    await submitAssessment.mutateAsync({
      assessmentId: detail.id,
      input: {
        overall_feedback: overallFeedback.trim(),
        scores: parsed.scores,
      },
    })
    return fallbackPath
  }

  return (
    <FormPage
      title={t('activity.workshop.assessPageTitle')}
      description={t('activity.workshop.assessPageDesc', { activity: activityTitle })}
      breadcrumbs={breadcrumbs}
      fallbackPath={fallbackPath}
      width="wide"
      isDirty={isDirty}
      submitLabel={
        detail.status === 'submitted'
          ? t('common.saveChanges')
          : t('activity.workshop.submitAssessmentBtn')
      }
      pendingLabel={t('common.saving')}
      errorByStatus={{ 403: t('activity.workshop.assessmentForbidden') }}
      errorByCode={{
        workshop_phase_closed: t('activity.workshop.errPhaseClosed'),
        workshop_assessment_not_open: t('activity.workshop.errAssessmentNotOpen'),
        workshop_assessment_closed: t('activity.workshop.errAssessmentClosed'),
      }}
      onSubmit={submit}
    >
      {(errors) => (
        <>
          <PeerWorkPreview detail={detail} />

          <fieldset className="space-y-5">
            <legend className="font-display text-base font-medium text-text">
              {t('activity.workshop.rubricFormHeading')}
            </legend>

            {detail.criteria.map((criterion, index) => {
              const entry = scores[criterion.id] ?? { points: '', comment: '' }
              const fieldKey = `criterion_${criterion.id}`
              return (
                <div
                  key={criterion.id}
                  className="space-y-3 border-b border-border pb-5 last:border-b-0 last:pb-0"
                >
                  <div>
                    <h3 className="text-sm font-semibold text-text">
                      <span className="me-1.5 font-mono text-xs text-text-muted tabular-nums">
                        #{index + 1}
                      </span>
                      {criterion.title}
                    </h3>
                    {criterion.description !== '' && (
                      <p className="mt-1 text-sm text-text-muted">{criterion.description}</p>
                    )}
                  </div>
                  <div className="grid gap-4 sm:grid-cols-[12rem_1fr]">
                    <Input
                      label={t('activity.workshop.pointsRangeLabel', {
                        max: formatScore(criterion.max_points, locale),
                      })}
                      name={fieldKey}
                      inputMode="decimal"
                      mono
                      value={entry.points}
                      onChange={(event) =>
                        setScores((cur) => ({
                          ...cur,
                          [criterion.id]: { ...entry, points: event.target.value },
                        }))
                      }
                      hint={t('activity.workshop.criterionWeightSummary', {
                        weight: formatScore(criterion.weight, locale),
                      })}
                      error={errors[fieldKey]}
                      required
                    />
                    <Textarea
                      label={t('activity.workshop.criterionCommentLabel')}
                      name={`comment_${criterion.id}`}
                      rows={2}
                      value={entry.comment}
                      onChange={(event) =>
                        setScores((cur) => ({
                          ...cur,
                          [criterion.id]: { ...entry, comment: event.target.value },
                        }))
                      }
                      maxLength={4000}
                    />
                  </div>
                </div>
              )
            })}
          </fieldset>

          <div className="flex flex-wrap items-center justify-between gap-2 rounded-sm border border-border bg-surface-muted px-4 py-3 text-sm">
            <span className="font-medium text-text">
              {t('activity.workshop.weightedPreviewLabel')}
            </span>
            <span className="font-mono font-semibold tabular-nums text-text">
              {previewScore !== null
                ? `${formatScore(previewScore, locale)} / ${formatScore(detail.submission_max_score, locale)}`
                : '—'}
            </span>
          </div>

          <Textarea
            label={t('activity.workshop.overallFeedbackLabel')}
            name="overall_feedback"
            rows={4}
            value={overallFeedback}
            onChange={(event) => setOverallFeedback(event.target.value)}
            error={errors['overall_feedback']}
            maxLength={20000}
          />
        </>
      )}
    </FormPage>
  )
}

function AssessmentReadOnly({
  courseId,
  activityTitle,
  detail,
  breadcrumbs,
}: {
  readonly courseId: string
  readonly activityTitle: string
  readonly detail: WorkshopAssessmentDetail
  readonly breadcrumbs: readonly FormPageCrumb[]
}) {
  const { t, locale } = useI18n()
  const navigate = useNavigate()
  const scoreByCriterion = new Map(detail.scores.map((s) => [s.criterion_id, s]))
  const backPath = activityRoute({ course_id: courseId, id: detail.activity_id })

  return (
    <FormPageLayout
      title={t('activity.workshop.viewAssessmentTitle')}
      description={t('activity.workshop.assessPageDesc', { activity: activityTitle })}
      breadcrumbs={breadcrumbs}
      backTo={backPath}
      backLabel={t('activity.workshop.backToWorkshop')}
      onLeave={() => void navigate(backPath)}
      width="wide"
    >
      <div className="space-y-6">
        <PeerWorkPreview detail={detail} />

        <div className="space-y-3">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <h2 className="font-display text-base font-medium text-text">
              {t('activity.workshop.rubricFormHeading')}
            </h2>
            {detail.total_score !== undefined && (
              <span className="font-mono text-sm font-semibold tabular-nums text-text">
                {formatScore(detail.total_score, locale)} /{' '}
                {formatScore(detail.submission_max_score, locale)}
              </span>
            )}
          </div>
          <ul className="divide-y divide-border border-t border-border">
            {detail.criteria.map((criterion) => {
              const sc = scoreByCriterion.get(criterion.id)
              return (
                <li key={criterion.id} className="space-y-1 py-3">
                  <div className="flex items-baseline justify-between gap-2">
                    <span className="text-sm font-semibold text-text">{criterion.title}</span>
                    <span className="font-mono text-sm tabular-nums text-text">
                      {sc !== undefined ? formatScore(sc.points, locale) : '—'} /{' '}
                      {formatScore(criterion.max_points, locale)}
                    </span>
                  </div>
                  {sc !== undefined && sc.comment !== '' && (
                    <p className="text-sm text-text-muted">{sc.comment}</p>
                  )}
                </li>
              )
            })}
          </ul>
        </div>

        {detail.overall_feedback !== '' && (
          <div className="space-y-1 border-t border-border pt-4">
            <h3 className="text-xs font-medium text-text-muted">
              {t('activity.workshop.overallFeedbackLabel')}
            </h3>
            <p className="whitespace-pre-wrap text-sm text-text">{detail.overall_feedback}</p>
          </div>
        )}

        <div className="flex justify-end border-t border-border pt-4">
          <Link to={backPath} className={buttonClassName('secondary', 'sm')}>
            {t('activity.workshop.backToWorkshop')}
          </Link>
        </div>
      </div>
    </FormPageLayout>
  )
}

/** Dedicated full-page peer-assessment form (guarded by useBlocker when editable). */
export function WorkshopAssessmentPage() {
  const { t } = useI18n()
  const { courseId = '', activityId = '', assessmentId = '' } = useParams()
  const courseQuery = useCourseQuery(courseId)
  const workshopQuery = useWorkshopQuery(activityId)
  const assessmentQuery = useWorkshopAssessmentQuery(activityId, assessmentId)

  const fallbackPath = activityRoute({ course_id: courseId, id: activityId })
  const title = t('activity.workshop.assessPageTitle')

  if (assessmentQuery.data === undefined) {
    return (
      <FormPageUnavailable
        title={title}
        breadcrumbs={[{ label: title }]}
        fallbackPath={fallbackPath}
        width="wide"
        error={assessmentQuery.isError ? assessmentQuery.error : undefined}
        onRetry={() => void assessmentQuery.refetch()}
        loadingLabel={t('activity.workshop.loadingAssessment')}
        notFound={{ title: t('activity.notFoundTitle'), body: t('activity.notFoundBody') }}
      />
    )
  }

  const detail = assessmentQuery.data
  const activityTitle = workshopQuery.data?.activity.title ?? t('activity.module.workshop.name')
  const breadcrumbs: FormPageCrumb[] = [
    ...(courseQuery.data !== undefined ? [courseCrumb(courseQuery.data)] : []),
    { label: activityTitle, to: fallbackPath },
    {
      label: detail.can_edit
        ? t('activity.workshop.assessPageTitle')
        : t('activity.workshop.viewAssessmentTitle'),
    },
  ]

  if (!detail.can_edit) {
    return (
      <AssessmentReadOnly
        courseId={courseId}
        activityTitle={activityTitle}
        detail={detail}
        breadcrumbs={breadcrumbs}
      />
    )
  }

  return (
    <AssessmentEditorForm
      courseId={courseId}
      activityTitle={activityTitle}
      detail={detail}
      breadcrumbs={breadcrumbs}
    />
  )
}
