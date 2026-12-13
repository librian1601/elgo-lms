import { ChevronDown, ChevronUp, Plus } from 'lucide-react'
import { lazy, Suspense, useMemo, useState } from 'react'
import { Link } from 'react-router'
import { ApiError } from '../../../api/types.ts'
import { useReturnToState } from '../../../components/layout/formPageNavigation.ts'
import { Button, StatusIndicator, buttonClassName, cn } from '../../../components/ui/index.ts'
import { useI18n } from '../../../core/i18n/index.ts'
import { SectionActivities } from '../../activities/components/SectionActivities.tsx'
import { useCourseActivitiesQuery, useViewerId } from '../../activities/hooks/useActivityQueries.ts'
import type { Activity } from '../../activities/types.ts'
import { CourseProgressBar } from '../../completion/components/CourseProgressBar.tsx'
import { useCourseCompletionQuery } from '../../completion/hooks/useCompletionQueries.ts'
import type { CourseActivityCompletion } from '../../completion/types.ts'
import { useSectionMutations } from '../hooks/useCourseQueries.ts'
import type { Section } from '../types.ts'
import { toFormError } from '../utils/format.ts'
import { editSectionRoute, newSectionRoute } from '../utils/routes.ts'
import { ConfirmDialog } from './ConfirmDialog.tsx'
import { ErrorNotice } from './Feedback.tsx'

export interface SectionsPanelProps {
  readonly courseId: string
  readonly sections: readonly Section[]
  readonly canEdit: boolean
  readonly canManageActivities: boolean
  readonly canManageQuizzes?: boolean
  /** Shows an "enable Edit mode" empty-state hint when the viewer can edit this course. */
  readonly canEnableEditHint?: boolean
  readonly completionEnabled?: boolean
  readonly showCompletionConditions?: boolean
  readonly isStaff?: boolean
}

const ActivityChooserModal = lazy(async () => {
  const module = await import('../../activities/chooser/ActivityChooserModal.tsx')
  return { default: module.ActivityChooserModal }
})

const NO_ACTIVITIES: readonly Activity[] = Object.freeze([])

/** Why the materials are not listed, when they are not. */
function ActivitiesNotice({ courseId }: { readonly courseId: string }) {
  const { t, locale } = useI18n()
  const viewer = useViewerId()
  const query = useCourseActivitiesQuery(courseId)

  if (viewer === null) {
    return <p className="text-sm text-text-muted">{t('course.sections.loginToView')}</p>
  }
  if (query.data !== undefined) {
    return null
  }
  if (query.isError) {
    return query.error instanceof ApiError && query.error.status === 403 ? (
      <p className="text-sm text-text-muted">{t('course.sections.enrolToView')}</p>
    ) : (
      <ErrorNotice
        message={toFormError(query.error, {}, {}, locale).message}
        onRetry={() => void query.refetch()}
      />
    )
  }
  return (
    <p aria-live="polite" className="text-sm text-text-muted">
      {t('common.loadingActivity')}
    </p>
  )
}

export function SectionsPanel({
  courseId,
  sections,
  canEdit,
  canManageActivities,
  canManageQuizzes = canManageActivities,
  canEnableEditHint = false,
  completionEnabled = false,
  showCompletionConditions = false,
  isStaff = false,
}: SectionsPanelProps) {
  const { t, locale, formatNumber } = useI18n()
  const viewer = useViewerId()
  const { remove, reorder } = useSectionMutations(courseId)
  const returnTo = useReturnToState()
  const [deleting, setDeleting] = useState<Section | null>(null)
  const [chooserSection, setChooserSection] = useState<Section | null>(null)
  const [collapsedIds, setCollapsedIds] = useState<ReadonlySet<string>>(() => new Set())

  const ordered = useMemo(() => sections.toSorted((a, b) => a.position - b.position), [sections])
  const activities = useCourseActivitiesQuery(courseId).data?.items
  const completionQuery = useCourseCompletionQuery(
    courseId,
    completionEnabled && viewer !== null && activities !== undefined,
  )
  const completionSummary = completionQuery.data
  const completionByActivity = useMemo(() => {
    const map = new Map<string, CourseActivityCompletion>()
    for (const item of completionSummary?.activities ?? []) {
      map.set(item.activity_id, item)
    }
    return map
  }, [completionSummary])
  const bySection = useMemo(() => {
    const groups = new Map<string, Activity[]>()
    for (const activity of (activities ?? []).toSorted((a, b) => a.position - b.position)) {
      const group = groups.get(activity.section_id)
      if (group === undefined) {
        groups.set(activity.section_id, [activity])
      } else {
        group.push(activity)
      }
    }
    return groups
  }, [activities])

  const toggleSection = (sectionId: string): void => {
    setCollapsedIds((current) => {
      const next = new Set(current)
      if (next.has(sectionId)) {
        next.delete(sectionId)
      } else {
        next.add(sectionId)
      }
      return next
    })
  }

  const move = (index: number, offset: -1 | 1) => {
    const next = [...ordered]
    const moved = next[index]
    const other = next[index + offset]
    if (moved === undefined || other === undefined) {
      return
    }
    next[index] = other
    next[index + offset] = moved
    reorder.mutate(next)
  }

  return (
    <div className="space-y-4">
      <h2 className="sr-only">{t('course.tabSections')}</h2>
      {reorder.isError && (
        <ErrorNotice
          message={
            toFormError(
              reorder.error,
              { 400: t('course.sections.reorderError') },
              {},
              locale,
            ).message
          }
        />
      )}

      {ordered.length > 0 && <ActivitiesNotice courseId={courseId} />}

      {completionEnabled &&
        !isStaff &&
        completionSummary !== undefined &&
        completionSummary.tracked_count > 0 && (
          <CourseProgressBar
            completedCount={completionSummary.completed_count}
            trackedCount={completionSummary.tracked_count}
            progressPercent={completionSummary.progress_percent}
          />
        )}

      {ordered.length === 0 ? (
        <p className="rounded-md border border-border bg-surface px-6 py-8 text-sm text-text-muted shadow-card">
          {canEdit
            ? t('course.sections.emptyTeacher')
            : canEnableEditHint
              ? t('course.sections.emptyEditHint')
              : t('course.sections.emptyStudent')}
        </p>
      ) : (
        <ol className="space-y-4">
          {ordered.map((section, index) => {
            const sectionActivities = bySection.get(section.id) ?? NO_ACTIVITIES
            const isExpanded = !collapsedIds.has(section.id)

            return (
              <li
                key={section.id}
                id={`section-${section.id}`}
                className="overflow-hidden rounded-md border border-border bg-surface shadow-card"
              >
                <div className="flex flex-wrap items-start gap-x-3 gap-y-2 px-5 py-4">
                  <button
                    type="button"
                    aria-expanded={isExpanded}
                    aria-label={
                      isExpanded
                        ? t('course.sectionDialog.collapseSection', { title: section.title })
                        : t('course.sectionDialog.expandSection', { title: section.title })
                    }
                    onClick={() => toggleSection(section.id)}
                    className="mt-0.5 inline-flex h-7 w-7 shrink-0 cursor-pointer items-center justify-center rounded-sm text-text-muted transition-colors hover:bg-surface-muted hover:text-foreground focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-primary"
                  >
                    <ChevronDown
                      className={cn(
                        'h-4 w-4 transition-transform duration-200 motion-reduce:transition-none',
                        !isExpanded && '-rotate-90',
                      )}
                      aria-hidden="true"
                    />
                  </button>

                  <div className="min-w-0 flex-1 basis-48 space-y-1">
                    <div className="flex flex-wrap items-baseline gap-x-2.5 gap-y-0.5">
                      <span
                        aria-hidden="true"
                        className="font-mono text-xs tabular-nums text-text-muted"
                      >
                        {String(index + 1).padStart(2, '0')}
                      </span>
                      <h3 className="font-display text-lg font-medium break-words text-foreground">
                        {section.title}
                      </h3>
                      {activities !== undefined && (
                        <span className="text-xs tabular-nums text-text-muted">
                          {sectionActivities.length === 1
                            ? t('course.sections.activityCountOne')
                            : t('course.sections.activityCount', {
                                count: formatNumber(sectionActivities.length),
                              })}
                        </span>
                      )}
                    </div>
                    {section.summary !== '' && (
                      <p className="max-w-prose text-sm break-words whitespace-pre-line text-text-muted">
                        {section.summary}
                      </p>
                    )}
                    {!section.is_visible && (
                      <StatusIndicator label={t('course.sections.hiddenBadge')} />
                    )}
                  </div>

                  {canEdit && (
                    <div className="ms-auto flex items-center gap-1">
                      <Button
                        variant="ghost"
                        size="sm"
                        aria-label={t('course.sections.moveUp', { title: section.title })}
                        disabled={index === 0 || reorder.isPending}
                        onClick={() => move(index, -1)}
                      >
                        <ChevronUp className="h-4 w-4" aria-hidden="true" />
                      </Button>
                      <Button
                        variant="ghost"
                        size="sm"
                        aria-label={t('course.sections.moveDown', { title: section.title })}
                        disabled={index === ordered.length - 1 || reorder.isPending}
                        onClick={() => move(index, 1)}
                      >
                        <ChevronDown className="h-4 w-4" aria-hidden="true" />
                      </Button>
                      <Link
                        to={editSectionRoute(courseId, section.id)}
                        state={returnTo}
                        aria-label={t('categories.editAria', { name: section.title })}
                        className={buttonClassName('ghost', 'sm')}
                      >
                        {t('common.edit')}
                      </Link>
                      <Button
                        variant="ghost-danger"
                        size="sm"
                        aria-label={t('categories.deleteAria', { name: section.title })}
                        onClick={() => setDeleting(section)}
                      >
                        {t('common.delete')}
                      </Button>
                    </div>
                  )}
                </div>

                {activities !== undefined && (
                  <div
                    className={cn(
                      'grid transition-[grid-template-rows,opacity] duration-200 ease-out motion-reduce:transition-none',
                      isExpanded ? 'grid-rows-[1fr] opacity-100' : 'grid-rows-[0fr] opacity-0',
                    )}
                  >
                    <div className="overflow-hidden">
                      <div className="border-t border-border px-5 py-3 sm:ps-14">
                        <SectionActivities
                          courseId={courseId}
                          sectionId={section.id}
                          sectionTitle={section.title}
                          activities={sectionActivities}
                          canManage={canManageActivities}
                          completionEnabled={completionEnabled}
                          showCompletionConditions={showCompletionConditions}
                          isStaff={isStaff}
                          completionByActivity={completionByActivity}
                          onAddActivity={
                            canManageActivities ? () => setChooserSection(section) : undefined
                          }
                        />
                      </div>
                    </div>
                  </div>
                )}
              </li>
            )
          })}
        </ol>
      )}

      {canEdit && (
        <Link
          to={newSectionRoute(courseId)}
          state={returnTo}
          className={buttonClassName('secondary')}
        >
          <Plus className="h-4 w-4" aria-hidden="true" />
          <span>{t('course.sections.addSection')}</span>
        </Link>
      )}

      {canManageActivities && chooserSection !== null && (
        <Suspense fallback={null}>
          <ActivityChooserModal
            open
            onClose={() => setChooserSection(null)}
            courseId={courseId}
            sectionId={chooserSection.id}
            sectionTitle={chooserSection.title}
            canManageActivities={canManageActivities}
            canManageQuizzes={canManageQuizzes}
          />
        </Suspense>
      )}

      {deleting !== null && (
        <ConfirmDialog
          title={t('course.sections.deleteTitle')}
          confirmLabel={t('course.sections.deleteConfirm')}
          pendingLabel={t('common.deleting')}
          errorByStatus={{ 403: t('course.sections.deleteForbidden') }}
          errorByCode={{
            section_not_empty: t('course.sections.deleteNotEmpty'),
            section_has_student_records: t('course.sections.deleteHasRecords'),
          }}
          onConfirm={() => remove.mutateAsync(deleting.id)}
          onClose={() => setDeleting(null)}
        >
          <p>
            {t('course.sections.deleteBodyPrefix')}{' '}
            <span className="font-semibold">{deleting.title}</span>{' '}
            {t('course.sections.deleteBodyMid')}
          </p>
          <p className="text-text-muted">{t('course.sections.deleteBodyWarning')}</p>
        </ConfirmDialog>
      )}
    </div>
  )
}
