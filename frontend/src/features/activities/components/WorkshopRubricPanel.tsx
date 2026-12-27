import { ArrowDown, ArrowUp, Lock, Pencil, Plus, Trash2 } from 'lucide-react'
import { useState } from 'react'
import { SafeContent } from '../../../components/ui/SafeContent.tsx'
import { Button, Input, StatusIndicator, Textarea } from '../../../components/ui/index.ts'
import { useI18n } from '../../../core/i18n/index.ts'
import { ConfirmDialog } from '../../courses/components/ConfirmDialog.tsx'
import { ErrorNotice } from '../../courses/components/Feedback.tsx'
import { toFormError } from '../../courses/utils/format.ts'
import { formatScore } from '../utils/format.ts'
import { parseCriterionDraft } from '../workshop/guards.ts'
import type { CriterionDraft } from '../workshop/guards.ts'
import type { WorkshopCriterion, WorkshopDetail } from '../workshop/types.ts'
import { useWorkshopMutations } from '../workshop/useWorkshopQueries.ts'

export interface WorkshopRubricPanelProps {
  readonly courseId: string
  readonly detail: WorkshopDetail
}

const EMPTY_CRITERION_DRAFT: CriterionDraft = {
  title: '',
  description: '',
  maxPoints: '10',
  weight: '1',
}

export function WorkshopRubricPanel({ courseId, detail }: WorkshopRubricPanelProps) {
  const { t, locale } = useI18n()
  const activityId = detail.activity.id
  const { createCriterion, updateCriterion, deleteCriterion, reorderCriteria } =
    useWorkshopMutations(courseId, activityId)

  const [editingId, setEditingId] = useState<string | null>(null)
  const [adding, setAdding] = useState(false)
  const [draft, setDraft] = useState<CriterionDraft>(EMPTY_CRITERION_DRAFT)
  const [fieldErrors, setFieldErrors] = useState<Readonly<Record<string, string>>>({})
  const [actionError, setActionError] = useState<string | null>(null)
  const [deletingTarget, setDeletingTarget] = useState<WorkshopCriterion | null>(null)

  const editingCriterion = detail.criteria.find((c) => c.id === editingId)
  const hasSubmittedAssessments = detail.stats.assessments_submitted_count > 0

  const openAdd = () => {
    setEditingId(null)
    setDraft(EMPTY_CRITERION_DRAFT)
    setFieldErrors({})
    setActionError(null)
    setAdding(true)
  }

  const openEdit = (criterion: WorkshopCriterion) => {
    setAdding(false)
    setEditingId(criterion.id)
    setDraft({
      title: criterion.title,
      description: criterion.description,
      maxPoints: String(criterion.max_points),
      weight: String(criterion.weight),
    })
    setFieldErrors({})
    setActionError(null)
  }

  const cancelForm = () => {
    setAdding(false)
    setEditingId(null)
    setFieldErrors({})
    setActionError(null)
  }

  const saveForm = async (event: React.FormEvent) => {
    event.preventDefault()
    setFieldErrors({})
    setActionError(null)

    const parsed = parseCriterionDraft(draft)
    if (!parsed.ok) {
      if (parsed.problem.field === 'title') {
        setFieldErrors({ title: t('activity.workshop.errCriterionTitleRequired') })
      } else if (parsed.problem.field === 'max_points') {
        setFieldErrors({ max_points: t('activity.workshop.errCriterionMaxPoints') })
      } else {
        setFieldErrors({ weight: t('activity.workshop.errCriterionWeight') })
      }
      return
    }

    try {
      if (editingId !== null) {
        await updateCriterion.mutateAsync({ criterionId: editingId, input: parsed.value })
      } else {
        await createCriterion.mutateAsync(parsed.value)
      }
      cancelForm()
    } catch (cause: unknown) {
      const formErr = toFormError(
        cause,
        { 403: t('activity.workshop.forbidden') },
        { workshop_criterion_locked: t('activity.workshop.errCriterionLocked') },
        locale,
      )
      setFieldErrors(formErr.fields)
      setActionError(formErr.message)
    }
  }

  const move = async (index: number, delta: -1 | 1) => {
    const nextIndex = index + delta
    if (nextIndex < 0 || nextIndex >= detail.criteria.length) {
      return
    }
    setActionError(null)
    const ids = detail.criteria.map((c) => c.id)
    const current = ids[index]
    const target = ids[nextIndex]
    if (current === undefined || target === undefined) {
      return
    }
    ids[index] = target
    ids[nextIndex] = current
    try {
      await reorderCriteria.mutateAsync(ids)
    } catch (cause: unknown) {
      setActionError(toFormError(cause, undefined, undefined, locale).message)
    }
  }

  const formOpen = adding || editingId !== null
  const saving = createCriterion.isPending || updateCriterion.isPending

  return (
    <div className="space-y-6">
      <div className="rounded-md border border-border bg-surface p-5 shadow-card">
        <div className="flex flex-wrap items-start justify-between gap-3">
          <div>
            <h2 className="font-display text-lg font-medium text-text">
              {t('activity.workshop.rubricHeading')}
            </h2>
            <p className="mt-1 text-sm text-text-muted">{t('activity.workshop.rubricDesc')}</p>
          </div>
          {!formOpen && (
            <Button
              size="sm"
              variant="primary"
              disabled={hasSubmittedAssessments}
              onClick={openAdd}
            >
              <Plus className="h-4 w-4" aria-hidden="true" />
              <span>{t('activity.workshop.addCriterion')}</span>
            </Button>
          )}
        </div>

        {hasSubmittedAssessments && (
          <p className="mt-3 text-xs text-text-muted">{t('activity.workshop.rubricLockedNotice')}</p>
        )}

        {actionError !== null && (
          <div className="mt-4">
            <ErrorNotice message={actionError} />
          </div>
        )}

        {formOpen && (
          <form
            onSubmit={(event) => void saveForm(event)}
            className="mt-5 space-y-4 border-t border-border pt-5"
          >
            <h3 className="text-sm font-semibold text-text">
              {editingId !== null
                ? t('activity.workshop.editCriterionTitle')
                : t('activity.workshop.newCriterionTitle')}
            </h3>
            <Input
              label={t('activity.workshop.criterionTitleLabel')}
              name="criterion_title"
              value={draft.title}
              onChange={(event) => setDraft((cur) => ({ ...cur, title: event.target.value }))}
              error={fieldErrors['title']}
              maxLength={200}
              required
            />
            <Textarea
              label={t('activity.workshop.criterionDescLabel')}
              name="criterion_description"
              rows={3}
              value={draft.description}
              onChange={(event) => setDraft((cur) => ({ ...cur, description: event.target.value }))}
              error={fieldErrors['description']}
              maxLength={4000}
            />
            <div className="grid gap-4 sm:grid-cols-2">
              <Input
                label={t('activity.workshop.criterionMaxPointsLabel')}
                name="criterion_max_points"
                inputMode="decimal"
                mono
                value={draft.maxPoints}
                onChange={(event) => setDraft((cur) => ({ ...cur, maxPoints: event.target.value }))}
                error={fieldErrors['max_points']}
                disabled={editingCriterion?.locked === true}
                hint={
                  editingCriterion?.locked === true
                    ? t('activity.workshop.criterionScoreLockedHint')
                    : undefined
                }
                required
              />
              <Input
                label={t('activity.workshop.criterionWeightLabel')}
                name="criterion_weight"
                inputMode="decimal"
                mono
                value={draft.weight}
                onChange={(event) => setDraft((cur) => ({ ...cur, weight: event.target.value }))}
                error={fieldErrors['weight']}
                disabled={editingCriterion?.locked === true}
                required
              />
            </div>
            <div className="flex flex-wrap justify-end gap-2">
              <Button type="button" variant="secondary" size="sm" onClick={cancelForm}>
                {t('common.cancel')}
              </Button>
              <Button type="submit" variant="primary" size="sm" loading={saving}>
                {editingId !== null ? t('common.saveChanges') : t('activity.workshop.addCriterion')}
              </Button>
            </div>
          </form>
        )}

        <div className="mt-5 border-t border-border pt-4">
          {detail.criteria.length === 0 ? (
            <p className="py-4 text-sm text-text-muted">{t('activity.workshop.rubricEmpty')}</p>
          ) : (
            <ol className="divide-y divide-border">
              {detail.criteria.map((criterion, index) => (
                <li
                  key={criterion.id}
                  className="flex flex-wrap items-start justify-between gap-3 py-3.5 first:pt-0 last:pb-0"
                >
                  <div className="min-w-0 flex-1 space-y-1">
                    <div className="flex flex-wrap items-center gap-2">
                      <span className="font-mono text-xs text-text-muted tabular-nums">
                        #{index + 1}
                      </span>
                      <span className="font-medium text-text">{criterion.title}</span>
                      {criterion.locked && (
                        <StatusIndicator
                          label={t('activity.workshop.criterionLockedBadge')}
                          tone="warning"
                        />
                      )}
                    </div>
                    {criterion.description !== '' && (
                      <p className="text-sm text-text-muted">{criterion.description}</p>
                    )}
                    <div className="flex flex-wrap items-center gap-x-4 gap-y-1 text-xs text-text-muted">
                      <span className="font-mono tabular-nums">
                        {t('activity.workshop.criterionMaxPointsSummary', {
                          points: formatScore(criterion.max_points, locale),
                        })}
                      </span>
                      <span className="font-mono tabular-nums">
                        {t('activity.workshop.criterionWeightSummary', {
                          weight: formatScore(criterion.weight, locale),
                        })}
                      </span>
                    </div>
                  </div>
                  <div className="flex items-center gap-1">
                    <Button
                      variant="ghost"
                      size="sm"
                      aria-label={t('activity.workshop.moveUpAria', { title: criterion.title })}
                      disabled={index === 0 || reorderCriteria.isPending}
                      onClick={() => void move(index, -1)}
                    >
                      <ArrowUp className="h-3.5 w-3.5" aria-hidden="true" />
                    </Button>
                    <Button
                      variant="ghost"
                      size="sm"
                      aria-label={t('activity.workshop.moveDownAria', { title: criterion.title })}
                      disabled={index === detail.criteria.length - 1 || reorderCriteria.isPending}
                      onClick={() => void move(index, 1)}
                    >
                      <ArrowDown className="h-3.5 w-3.5" aria-hidden="true" />
                    </Button>
                    <Button
                      variant="ghost"
                      size="sm"
                      aria-label={t('activity.workshop.editCriterionAria', {
                        title: criterion.title,
                      })}
                      onClick={() => openEdit(criterion)}
                    >
                      <Pencil className="h-3.5 w-3.5" aria-hidden="true" />
                    </Button>
                    <Button
                      variant="ghost-danger"
                      size="sm"
                      aria-label={t('activity.workshop.deleteCriterionAria', {
                        title: criterion.title,
                      })}
                      disabled={criterion.locked}
                      title={
                        criterion.locked ? t('activity.workshop.errCriterionLocked') : undefined
                      }
                      onClick={() => setDeletingTarget(criterion)}
                    >
                      {criterion.locked ? (
                        <Lock className="h-3.5 w-3.5" aria-hidden="true" />
                      ) : (
                        <Trash2 className="h-3.5 w-3.5" aria-hidden="true" />
                      )}
                    </Button>
                  </div>
                </li>
              ))}
            </ol>
          )}
        </div>
      </div>

      {(detail.settings.instructions_html.trim() !== '' ||
        detail.settings.assessment_instructions_html.trim() !== '') && (
        <div className="rounded-md border border-border bg-surface p-5 shadow-card space-y-5">
          {detail.settings.instructions_html.trim() !== '' && (
            <section className="space-y-2">
              <h3 className="font-display text-base font-medium text-text">
                {t('activity.workshop.instructionsLabel')}
              </h3>
              <SafeContent content={detail.settings.instructions_html} format="html" />
            </section>
          )}
          {detail.settings.assessment_instructions_html.trim() !== '' && (
            <section className="space-y-2 border-t border-border pt-4 first:border-t-0 first:pt-0">
              <h3 className="font-display text-base font-medium text-text">
                {t('activity.workshop.assessmentInstructionsLabel')}
              </h3>
              <SafeContent content={detail.settings.assessment_instructions_html} format="html" />
            </section>
          )}
        </div>
      )}

      {deletingTarget !== null && (
        <ConfirmDialog
          title={t('activity.workshop.deleteCriterionTitle')}
          confirmLabel={t('common.delete')}
          pendingLabel={t('common.deleting')}
          errorByCode={{ workshop_criterion_locked: t('activity.workshop.errCriterionLocked') }}
          onConfirm={async () => {
            await deleteCriterion.mutateAsync(deletingTarget.id)
          }}
          onClose={() => setDeletingTarget(null)}
        >
          <p>
            {t('activity.workshop.deleteCriterionConfirm', { title: deletingTarget.title })}
          </p>
        </ConfirmDialog>
      )}
    </div>
  )
}
