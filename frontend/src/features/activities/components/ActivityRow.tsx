import { CheckCircle2, Circle, Lock } from 'lucide-react'
import type { CSSProperties, ReactNode, Ref } from 'react'
import { Link } from 'react-router'
import { SafeContent } from '../../../components/ui/SafeContent.tsx'
import { StatusIndicator, cn } from '../../../components/ui/index.ts'
import { useI18n } from '../../../core/i18n/index.ts'
import type { CourseActivityCompletion } from '../../completion/types.ts'
import type { ManualCompletion } from '../hooks/useManualCompletion.ts'
import type { Activity } from '../types.ts'
import { activityKindLabel, activityRoute, formatBytes } from '../utils/format.ts'
import { ActivityKindIcon } from './ActivityKindIcon.tsx'

/** What the syllabus shows of the viewer's progress. */
export interface CompletionView {
  readonly enabled: boolean
  readonly showConditions: boolean
  readonly isStaff: boolean
  readonly byActivity: ReadonlyMap<string, CourseActivityCompletion>
}

export interface ActivityRowProps {
  readonly activity: Activity
  readonly completion: CompletionView
  readonly manual: ManualCompletion
  /** Before and after the activity: how teachers move and change it. */
  readonly handle?: ReactNode
  readonly actions?: ReactNode
  /** Drawn over the row, which stays in place but is not seen. */
  readonly indicator?: ReactNode
  readonly ref?: Ref<HTMLLIElement>
  readonly style?: CSSProperties
}

/** Transparent rather than hidden: a hidden handle would lose the focus. */
const COVERED = 'relative [&>*:not([data-drop-indicator])]:opacity-0'

/** One activity of the syllabus, the same for participants and in Edit Mode. */
export function ActivityRow({
  activity,
  completion,
  manual,
  handle,
  actions,
  indicator,
  ref,
  style,
}: ActivityRowProps) {
  const { t, locale, formatNumber } = useI18n()
  const isManaged = actions !== undefined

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

  if (activity.kind === 'text_media') {
    const inlineHtml = activity.text_media?.content_html ?? ''
    return (
      <li
        ref={ref}
        id={`activity-${activity.id}`}
        style={style}
        className={cn('space-y-2 py-3.5', indicator !== undefined && COVERED)}
      >
        {(isManaged || !activity.is_visible) && (
          <div className="flex flex-wrap items-center gap-2">
            {handle}
            {isManaged && (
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
            {actions}
          </div>
        )}
        <div className="min-w-0">
          {inlineHtml.trim() === '' ? (
            <p className="text-sm text-text-muted">{t('activity.textMedia.empty')}</p>
          ) : (
            <SafeContent content={inlineHtml} format="html" />
          )}
        </div>
        {indicator}
      </li>
    )
  }

  const comp = completion.enabled ? completion.byActivity.get(activity.id) : undefined
  const isLocked = comp?.locked === true
  const isManual = comp !== undefined && !isLocked && comp.rule.mode === 'manual'
  const isAuto = comp !== undefined && !isLocked && comp.rule.mode === 'auto'
  const isDone = comp?.status === 'completed'
  const prereqCount = comp?.prerequisite_ids.length ?? 0

  const completionAction = isManual ? (
    <button
      type="button"
      disabled={manual.togglingId === activity.id}
      aria-pressed={isDone}
      aria-label={
        isDone
          ? t('completion.markIncompleteAria', { title: activity.title })
          : t('completion.markDoneAria', { title: activity.title })
      }
      onClick={() => manual.toggle(comp)}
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
      ref={ref}
      id={`activity-${activity.id}`}
      style={style}
      className={cn(
        '-mx-2 flex flex-wrap items-center gap-x-3 gap-y-1.5 rounded-sm px-2 py-2.5 transition-colors',
        isLocked ? 'bg-surface-muted/40' : 'hover:bg-surface-muted/70',
        indicator !== undefined && COVERED,
      )}
    >
      {handle}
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
          {completion.isStaff && prereqCount > 0 && (
            <span className="inline-flex items-center gap-1 text-text-muted">
              <Lock className="h-3 w-3 shrink-0" aria-hidden="true" />
              <span>
                {prereqCount === 1
                  ? t('completion.prereqCountOne')
                  : t('completion.prereqCountMany', { count: formatNumber(prereqCount) })}
              </span>
            </span>
          )}
          {isAuto && !isDone && completion.showConditions && (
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
                to={activityRoute({ course_id: activity.course_id, id: prereq.id })}
                className="font-medium text-primary underline-offset-4 hover:underline focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-primary"
              >
                {prereq.title}
              </Link>
            ))}
          </div>
        )}
      </div>
      {completionAction !== null && <div className="ms-auto">{completionAction}</div>}
      {actions}
      {indicator}
    </li>
  )
}
