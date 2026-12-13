import { ChevronDown, ChevronUp, Pencil, Plus, Trash2 } from 'lucide-react'
import { useState } from 'react'
import { Link } from 'react-router'
import { useReturnToState } from '../../../components/layout/formPageNavigation.ts'
import { SafeContent } from '../../../components/ui/SafeContent.tsx'
import { Button, StatusIndicator, buttonClassName } from '../../../components/ui/index.ts'
import { useI18n } from '../../../core/i18n/index.ts'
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
}

/** The activities of one section, and for teachers the tools to arrange them. */
export function SectionActivities({
  courseId,
  sectionId,
  sectionTitle,
  activities,
  canManage,
  onAddActivity,
}: SectionActivitiesProps) {
  const { t, locale } = useI18n()
  const { reorder } = useActivityMutations(courseId)
  const returnTo = useReturnToState()
  const [deleting, setDeleting] = useState<Activity | null>(null)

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

            return (
              <li
                key={activity.id}
                id={`activity-${activity.id}`}
                className="-mx-2 flex flex-wrap items-center gap-x-3 gap-y-1.5 rounded-sm px-2 py-2.5 transition-colors hover:bg-surface-muted/70"
              >
                <ActivityKindIcon activity={activity} size="md" />
                <div className="min-w-0 flex-1 basis-40">
                  <Link
                    to={activityRoute(activity)}
                    className="rounded-sm text-sm font-medium wrap-anywhere text-foreground underline-offset-4 hover:text-primary hover:underline focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-primary sm:text-base"
                  >
                    {activity.title}
                  </Link>
                  <p className="flex flex-wrap items-center gap-x-3 text-xs text-text-muted">
                    <span>{activityKindLabel(activity, locale)}</span>
                    {activity.resource?.file_size !== undefined && (
                      <span className="font-mono tabular-nums">
                        {formatBytes(activity.resource.file_size, locale)}
                      </span>
                    )}
                    {!activity.is_visible && (
                      <StatusIndicator label={t('course.sections.hiddenBadge')} />
                    )}
                  </p>
                </div>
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
