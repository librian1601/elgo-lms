import { CheckCircle2, ChevronDown, ChevronUp, Circle, Lock, Pencil, Plus, Trash2 } from 'lucide-react'
import { useState } from 'react'
import { Link } from 'react-router'
import { useReturnToState } from '../../../components/layout/formPageNavigation.ts'
import { SafeContent } from '../../../components/ui/SafeContent.tsx'
import { Button, StatusIndicator, buttonClassName, cn } from '../../../components/ui/index.ts'
import { useI18n } from '../../../core/i18n/index.ts'
import { useCompletionMutations } from '../../completion/hooks/useCompletionQueries.ts'
import type { CourseActivityCompletion } from '../../completion/types.ts'
import { ErrorNotice } from '../../courses/components/Feedback.tsx'
import { toFormError } from '../../courses/utils/format.ts'
import { editQuizRoute } from '../../quizzes/utils/routes.ts'
import { useActivityMutations } from '../hooks/useActivityQueries.ts'
import type { Activity } from '../types.ts'
import {
  activityKindLabel,
  activityRoute,
  editActivityRoute,
  formatBytes,
  newActivityRoute,
} from '../utils/format.ts'
import { ActivityKindIcon } from './ActivityKindIcon.tsx'
import { DeleteActivityDialog } from './DeleteActivityDialog.tsx'

export interface SectionActivitiesProps {
  readonly courseId: string
  readonly sectionId: string
  readonly sectionTitle: string
  /** In position order. */
  readonly activities: readonly Activity[]
  readonly canManage: boolean
  /** Opens the Activity & Resource Chooser modal for this section (only when Edit Mode is ON). */
  readonly onAddActivity?: () => void
  readonly completionEnabled?: boolean
  readonly showCompletionConditions?: boolean
  readonly isStaff?: boolean
  readonly completionByActivity?: ReadonlyMap<string, CourseActivityCompletion>
}

/** The activities of one section, and for teachers the tools to arrange them. */
export function SectionActivities({
  courseId,
  sectionId,
  sectionTitle,
  activities,
  canManage,
  onAddActivity,
  completionEnabled = false,
  showCompletionConditions = false,
  isStaff = false,
  completionByActivity,
}: SectionActivitiesProps) {
  const { t, locale, formatNumber } = useI18n()
  const { reorder } = useActivityMutations(courseId)
  const { setManual } = useCompletionMutations(courseId)
  const returnTo = useReturnToState()
  const [deleting, setDeleting] = useState<Activity | null>(null)
  const [togglingId, setTogglingId] = useState<string | null>(null)
  const [toggleError, setToggleError] = useState<string | null>(null)

  const toggleManualCompletion = async (item: CourseActivityCompletion) => {
    setToggleError(null)
    setTogglingId(item.activity_id)
    try {
      await setManual.mutateAsync({
        activityId: item.activity_id,
        status: item.status === 'completed' ? 'incomplete' : 'completed',
      })
    } catch {
      setToggleError(t('completion.toggleError'))
    } finally {
      setTogglingId((current) => (current === item.activity_id ? null : current))
    }
  }

  const autoConditionsLabel = (item: CourseActivityCompletion): string => {
    const parts: string[] = []
    if (item.rule.require_view) {
      parts.push(t('completion.condView'))
    }
    if (item.rule.require_submit) {
      parts.push(t('completion.condSubmit'))
    }
    if (item.rule.require_grade) {
      if (item.rule.min_grade_percent !== undefined && item.rule.min_grade_percent !== null) {
        parts.push(t('completion.condMinGrade', { min: formatNumber(item.rule.min_grade_percent) }))
      } else {
        parts.push(t('completion.condGrade'))
      }
    }
    return parts.join(' · ')
  }

  const move = (index: number, offset: -1 | 1) => {
    const next = [...activities]
    const moved = next[index]
    const other = next[index + offset]
    if (moved === undefined || other === undefined) {
      return
    }
    next[index] = other
    next[index + offset] = moved
    reorder.mutate({ sectionId, ordered: next })
  }

  return (
    <div className="space-y-2">
      {reorder.isError && (
        <ErrorNotice
          message={
            toFormError(
              reorder.error,
              {
                400: t('activity.reorderError'),
                403: t('activity.reorderForbidden'),
              },
              {},
              locale,
            ).message
          }
        />
      )}

      {toggleError !== null && <ErrorNotice message={toggleError} />}

      {activities.length > 0 && (
        <ul
          aria-label={t('activity.listAria', { section: sectionTitle })}
          className="divide-y divide-border"
        >
          {activities.map((activity, index) => {
            const controls = canManage ? (
              <div className="ms-auto flex items-center">
                <Button
                  variant="ghost"
                  size="sm"
                  aria-label={t('activity.moveUp', { title: activity.title })}
                  disabled={index === 0 || reorder.isPending}
                  onClick={() => move(index, -1)}
                >
                  <ChevronUp className="h-4 w-4" aria-hidden="true" />
                </Button>
                <Button
                  variant="ghost"
                  size="sm"
                  aria-label={t('activity.moveDown', { title: activity.title })}
                  disabled={index === activities.length - 1 || reorder.isPending}
                  onClick={() => move(index, 1)}
                >
                  <ChevronDown className="h-4 w-4" aria-hidden="true" />
                </Button>
                <Link
                  to={
                    activity.kind === 'quiz'
                      ? editQuizRoute(activity.course_id, activity.id)
                      : editActivityRoute(activity)
                  }
                  state={returnTo}
                  aria-label={
                    activity.kind === 'text_media'
                      ? t('activity.textMedia.editBlockAria', { title: activity.title })
                      : t('activity.editAria', { title: activity.title })
                  }
                  className={buttonClassName('ghost', 'sm')}
                >
                  <Pencil className="h-3.5 w-3.5" aria-hidden="true" />
                </Link>
                <Button
                  variant="ghost-danger"
                  size="sm"
                  aria-label={t('activity.deleteAria', { title: activity.title })}
                  onClick={() => setDeleting(activity)}
                >
                  <Trash2 className="h-3.5 w-3.5" aria-hidden="true" />
                </Button>
              </div>
            ) : null

            if (activity.kind === 'text_media') {
              const inlineHtml = activity.text_media?.content_html ?? ''
              return (
                <li
                  key={activity.id}
                  id={`activity-${activity.id}`}
                  className="space-y-2 py-3.5"
                >
                  {(canManage || !activity.is_visible) && (
                    <div className="flex flex-wrap items-center gap-2">
                      {canManage && (
                        <>
                          <ActivityKindIcon activity={activity} size="sm" />
                          <span className="min-w-0 truncate text-xs font-medium text-text-muted">
                            {activity.title}
                          </span>
                        </>
                      )}
                      {!activity.is_visible && (
                        <StatusIndicator label={t('course.sections.hiddenBadge')} />
                      )}
                      {controls}
                    </div>
                  )}
                  <div className="min-w-0">
                    {inlineHtml.trim() === '' ? (
                      <p className="text-sm text-text-muted">{t('activity.textMedia.empty')}</p>
                    ) : (
                      <SafeContent content={inlineHtml} format="html" />
                    )}
                  </div>
                </li>
              )
            }

            const comp = completionEnabled ? completionByActivity?.get(activity.id) : undefined
            const isLocked = comp?.locked === true
            const isManual = comp !== undefined && !isLocked && comp.rule.mode === 'manual'
            const isAuto = comp !== undefined && !isLocked && comp.rule.mode === 'auto'
            const isDone = comp?.status === 'completed'
            const prereqCount = comp?.prerequisite_ids.length ?? 0

            const completionAction = isManual ? (
              <button
                type="button"
                disabled={togglingId === activity.id}
                aria-pressed={isDone}
                aria-label={
                  isDone
                    ? t('completion.markIncompleteAria', { title: activity.title })
                    : t('completion.markDoneAria', { title: activity.title })
                }
                onClick={() => void toggleManualCompletion(comp)}
                className={cn(
                  'inline-flex shrink-0 cursor-pointer items-center gap-1.5 rounded-sm border px-2.5 py-1 text-xs font-medium transition-colors',
                  'focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-primary disabled:opacity-60',
                  isDone
                    ? 'border-success/40 bg-success-soft text-success-foreground'
                    : 'border-border bg-surface text-text-muted hover:bg-surface-muted hover:text-foreground',
                )}
              >
                {isDone ? (
                  <CheckCircle2 className="h-3.5 w-3.5 shrink-0 text-success" aria-hidden="true" />
                ) : (
                  <Circle className="h-3.5 w-3.5 shrink-0" aria-hidden="true" />
                )}
                <span>{isDone ? t('completion.markedDone') : t('completion.markDone')}</span>
              </button>
            ) : isAuto && isDone ? (
              <span className="inline-flex shrink-0 items-center gap-1 text-xs font-medium text-success-foreground">
                <CheckCircle2 className="h-3.5 w-3.5 shrink-0 text-success" aria-hidden="true" />
                <span>{t('completion.autoDone')}</span>
              </span>
            ) : null

            return (
              <li
                key={activity.id}
                id={`activity-${activity.id}`}
                className={cn(
                  '-mx-2 flex flex-wrap items-center gap-x-3 gap-y-1.5 rounded-sm px-2 py-2.5 transition-colors',
                  isLocked ? 'bg-surface-muted/40' : 'hover:bg-surface-muted/70',
                )}
              >
                <ActivityKindIcon activity={activity} size="md" />
                <div className="min-w-0 flex-1 basis-40">
                  {isLocked ? (
                    <div className="flex flex-wrap items-center gap-2">
                      <span className="inline-flex items-center gap-1.5 text-sm font-medium wrap-anywhere text-text-muted sm:text-base">
                        <Lock className="h-3.5 w-3.5 shrink-0" aria-hidden="true" />
                        <span>{activity.title}</span>
                      </span>
                      <StatusIndicator label={t('completion.lockedBadge')} tone="warning" variant="quiet" />
                    </div>
                  ) : (
                    <Link
                      to={activityRoute(activity)}
                      className="rounded-sm text-sm font-medium wrap-anywhere text-foreground underline-offset-4 hover:text-primary hover:underline focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-primary sm:text-base"
                    >
                      {activity.title}
                    </Link>
                  )}
                  <p className="flex flex-wrap items-center gap-x-3 gap-y-0.5 text-xs text-text-muted">
                    <span>{activityKindLabel(activity, locale)}</span>
                    {activity.resource?.file_size !== undefined && (
                      <span className="font-mono tabular-nums">
                        {formatBytes(activity.resource.file_size, locale)}
                      </span>
                    )}
                    {!activity.is_visible && (
                      <StatusIndicator label={t('course.sections.hiddenBadge')} />
                    )}
                    {isStaff && prereqCount > 0 && (
                      <span className="inline-flex items-center gap-1 text-text-muted">
                        <Lock className="h-3 w-3 shrink-0" aria-hidden="true" />
                        <span>
                          {prereqCount === 1
                            ? t('completion.prereqCountOne')
                            : t('completion.prereqCountMany', { count: formatNumber(prereqCount) })}
                        </span>
                      </span>
                    )}
                    {isAuto && !isDone && showCompletionConditions && (
                      <span>
                        {t('completion.conditionPrefix')} {autoConditionsLabel(comp)}
                      </span>
                    )}
                  </p>
                  {isLocked && comp.unmet_prerequisites.length > 0 && (
                    <div className="mt-1 flex flex-wrap items-center gap-x-2 gap-y-1 text-xs text-text-muted">
                      <span>{t('completion.lockedRequirement')}</span>
                      {comp.unmet_prerequisites.map((prereq) => (
                        <Link
                          key={prereq.id}
                          to={activityRoute({ course_id: courseId, id: prereq.id })}
                          className="font-medium text-primary underline-offset-4 hover:underline focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-primary"
                        >
                          {prereq.title}
                        </Link>
                      ))}
                    </div>
                  )}
                </div>
                {completionAction !== null && <div className="ms-auto">{completionAction}</div>}
                {controls}
              </li>
            )
          })}
        </ul>
      )}

      {canManage && (
        <div className={activities.length > 0 ? 'border-t border-border pt-2' : undefined}>
          {onAddActivity !== undefined ? (
            <Button
              variant="ghost"
              size="sm"
              className="-ms-2.5 text-primary hover:text-primary-hover"
              aria-label={t('activity.addAria', { section: sectionTitle })}
              onClick={onAddActivity}
            >
              <Plus className="h-3.5 w-3.5" aria-hidden="true" />
              <span>{t('activity.addAction')}</span>
            </Button>
          ) : (
            <Link
              to={newActivityRoute(courseId, sectionId)}
              state={returnTo}
              className={buttonClassName('ghost', 'sm', '-ms-2.5')}
              aria-label={t('activity.addAria', { section: sectionTitle })}
            >
              <Plus className="h-3.5 w-3.5" aria-hidden="true" />
              <span>{t('activity.addAction')}</span>
            </Link>
          )}
        </div>
      )}

      {deleting !== null && (
        <DeleteActivityDialog activity={deleting} onClose={() => setDeleting(null)} />
      )}
    </div>
  )
}
