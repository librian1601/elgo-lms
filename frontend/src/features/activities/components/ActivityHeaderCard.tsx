import { CheckCircle2, Circle } from 'lucide-react'
import type { ReactNode } from 'react'
import { StatusIndicator, cn } from '../../../components/ui/index.ts'
import { SafeContent } from '../../../components/ui/SafeContent.tsx'
import { useI18n } from '../../../core/i18n/index.ts'
import type { CourseActivityCompletion } from '../../completion/types.ts'
import { looksLikeHtml } from '../../courses/utils/courseDraft.ts'
import type { ActivityDetail } from '../types.ts'
import { activityKindLabel } from '../utils/format.ts'
import { ActivityKindIcon } from './ActivityKindIcon.tsx'

export interface ActivityHeaderSlots {
  /** Compact status indicators or secondary actions placed on the right side of the title row. */
  readonly aside?: ReactNode
  /** Navigation strip (such as quiz tabs) attached flush to the bottom edge of the header card. */
  readonly footer?: ReactNode
}

export interface ActivityHeaderCardProps {
  readonly activity: ActivityDetail
  readonly completionEnabled: boolean
  readonly currentCompletion: CourseActivityCompletion | undefined
  readonly manualPending: boolean
  readonly onToggleManualCompletion: () => void
  readonly editControls?: ReactNode
  readonly slots?: ActivityHeaderSlots
}

/**
 * Shared Warm Studio Campus header card for every activity detail page.
 * Supports optional right-side title actions/status (`slots.aside`) and an
 * integrated bottom tab strip (`slots.footer`) without card-in-card nesting.
 */
export function ActivityHeaderCard({
  activity,
  completionEnabled,
  currentCompletion,
  manualPending,
  onToggleManualCompletion,
  editControls,
  slots,
}: ActivityHeaderCardProps) {
  const { t, locale } = useI18n()
  const aside = slots?.aside
  const footer = slots?.footer
  const showManualCompletion =
    completionEnabled &&
    currentCompletion !== undefined &&
    currentCompletion.rule.mode === 'manual' &&
    !currentCompletion.locked

  const hasRightControls = aside !== undefined || showManualCompletion

  return (
    <header className="rounded-md border border-border bg-surface shadow-card">
      <div className={cn('space-y-3', footer !== undefined ? 'px-6 pt-5 pb-4' : 'p-6')}>
        <div className="flex flex-col gap-3 sm:flex-row sm:items-start sm:justify-between">
          <div className="flex min-w-0 flex-1 items-start gap-3.5">
            <ActivityKindIcon activity={activity} size="md" className="mt-1 shrink-0" />
            <div className="min-w-0 flex-1 space-y-1.5">
              <h1 className="font-display text-2xl leading-tight font-medium tracking-tight wrap-anywhere text-foreground sm:text-3xl">
                {activity.title}
              </h1>
              <p className="flex flex-wrap items-center gap-x-4 gap-y-1 text-sm text-text-muted">
                <span>{activityKindLabel(activity, locale)}</span>
                {!activity.is_visible && (
                  <StatusIndicator label={t('course.sections.hiddenBadge')} />
                )}
                {completionEnabled &&
                  currentCompletion !== undefined &&
                  currentCompletion.rule.mode === 'auto' &&
                  currentCompletion.status === 'completed' && (
                    <span className="inline-flex items-center gap-1 text-xs font-medium text-success-foreground">
                      <CheckCircle2 className="h-3.5 w-3.5 text-success" aria-hidden="true" />
                      <span>{t('completion.autoDone')}</span>
                    </span>
                  )}
              </p>
            </div>
          </div>

          {hasRightControls && (
            <div className="flex shrink-0 flex-wrap items-center gap-3 sm:justify-end sm:pt-1">
              {aside}
              {showManualCompletion && (
                <button
                  type="button"
                  disabled={manualPending}
                  aria-pressed={currentCompletion.status === 'completed'}
                  onClick={onToggleManualCompletion}
                  className={cn(
                    'inline-flex shrink-0 cursor-pointer items-center gap-1.5 rounded-sm border px-3 py-1.5 text-xs font-medium transition-colors',
                    'focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-primary disabled:opacity-60',
                    currentCompletion.status === 'completed'
                      ? 'border-success/40 bg-success-soft text-success-foreground'
                      : 'border-border bg-surface text-text-muted hover:bg-surface-muted hover:text-foreground',
                  )}
                >
                  {currentCompletion.status === 'completed' ? (
                    <CheckCircle2 className="h-3.5 w-3.5 shrink-0 text-success" aria-hidden="true" />
                  ) : (
                    <Circle className="h-3.5 w-3.5 shrink-0" aria-hidden="true" />
                  )}
                  <span>
                    {currentCompletion.status === 'completed'
                      ? t('completion.markedDone')
                      : t('completion.markDone')}
                  </span>
                </button>
              )}
            </div>
          )}
        </div>

        {activity.summary !== '' && (
          <SafeContent
            content={activity.summary}
            format={activity.kind === 'forum' && looksLikeHtml(activity.summary) ? 'html' : 'text'}
            className="text-text-muted"
          />
        )}

        {editControls}
      </div>

      {footer !== undefined && <div className="border-t border-border px-6">{footer}</div>}
    </header>
  )
}
