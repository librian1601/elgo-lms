import { BookOpen, ChevronDown } from 'lucide-react'
import { useMemo, useState } from 'react'
import { Link, useLocation } from 'react-router'
import { cn } from '../../../components/ui/cn.ts'
import { useI18n } from '../../../core/i18n/index.ts'
import { ActivityKindIcon } from '../../activities/components/ActivityKindIcon.tsx'
import type { Activity } from '../../activities/types.ts'
import { activityRoute } from '../../activities/utils/format.ts'
import type { Section } from '../types.ts'

export interface CourseIndexNavProps {
  readonly courseId: string
  readonly sections: readonly Section[]
  readonly activities: readonly Activity[] | undefined
  readonly activeActivityId?: string
  readonly onNavigate: () => void
}

const NO_ACTIVITIES: readonly Activity[] = Object.freeze([])

export function CourseIndexNav({
  courseId,
  sections,
  activities,
  activeActivityId,
  onNavigate,
}: CourseIndexNavProps) {
  const { t } = useI18n()
  const location = useLocation()
  const [collapsedIds, setCollapsedIds] = useState<ReadonlySet<string>>(() => new Set())

  const orderedSections = useMemo(
    () => sections.toSorted((a, b) => a.position - b.position),
    [sections],
  )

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

  const activeSectionId = useMemo(() => {
    if (activeActivityId === undefined || activities === undefined) {
      return null
    }
    return activities.find((item) => item.id === activeActivityId)?.section_id ?? null
  }, [activeActivityId, activities])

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

  const courseHomePath = `/courses/${encodeURIComponent(courseId)}`
  const isOverviewActive = activeActivityId === undefined && location.pathname === courseHomePath

  return (
    <nav aria-label={t('course.indexTitle')} className="space-y-3">
      <Link
        to={courseHomePath}
        onClick={onNavigate}
        aria-current={isOverviewActive ? 'page' : undefined}
        className={cn(
          'flex items-center gap-2.5 rounded-sm px-2.5 py-2 text-sm transition-colors',
          'focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-primary',
          isOverviewActive
            ? 'bg-surface-muted font-medium text-foreground'
            : 'text-text-muted hover:bg-surface-muted hover:text-foreground',
        )}
      >
        <BookOpen className="h-4 w-4 shrink-0 text-primary" aria-hidden="true" />
        <span className="truncate">{t('course.indexOverview')}</span>
      </Link>

      <div className="border-t border-border pt-3">
        {orderedSections.length === 0 ? (
          <p className="px-2.5 text-xs text-text-muted">{t('course.indexEmptySections')}</p>
        ) : (
          <ol className="space-y-1.5">
            {orderedSections.map((section, index) => {
              const sectionActivities = bySection.get(section.id) ?? NO_ACTIVITIES
              const isActiveParent = activeSectionId === section.id
              // Always keep the section holding the open activity expanded unless explicitly collapsed.
              const isExpanded = !collapsedIds.has(section.id)

              return (
                <li key={section.id} className="space-y-1">
                  <button
                    type="button"
                    aria-expanded={isExpanded}
                    aria-label={t('course.indexToggleSection', { title: section.title })}
                    onClick={() => toggleSection(section.id)}
                    className={cn(
                      'flex w-full cursor-pointer items-center gap-2 rounded-sm px-2 py-1.5 text-start text-xs font-semibold transition-colors',
                      'focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-primary',
                      isActiveParent
                        ? 'text-primary'
                        : 'text-foreground hover:bg-surface-muted',
                    )}
                  >
                    <ChevronDown
                      className={cn(
                        'h-3.5 w-3.5 shrink-0 text-text-muted transition-transform duration-150 motion-reduce:transition-none',
                        !isExpanded && '-rotate-90',
                      )}
                      aria-hidden="true"
                    />
                    <span className="shrink-0 tabular-nums text-text-muted">{index + 1}.</span>
                    <span className="min-w-0 flex-1 truncate">{section.title}</span>
                  </button>

                  <div
                    className={cn(
                      'grid transition-[grid-template-rows,opacity] duration-200 ease-out motion-reduce:transition-none',
                      isExpanded ? 'grid-rows-[1fr] opacity-100' : 'grid-rows-[0fr] opacity-0',
                    )}
                  >
                    <div className="overflow-hidden">
                      {activities === undefined ? (
                        <Link
                          to={`${courseHomePath}#section-${encodeURIComponent(section.id)}`}
                          onClick={onNavigate}
                          className="ms-5 block rounded-sm px-2 py-1 text-xs text-text-muted transition-colors hover:bg-surface-muted hover:text-foreground"
                        >
                          {section.title}
                        </Link>
                      ) : sectionActivities.length === 0 ? (
                        <p className="ms-7 py-1 text-xs text-text-muted">
                          {t('course.indexEmptyActivities')}
                        </p>
                      ) : (
                        <ul className="ms-3 space-y-0.5 border-s border-border ps-2.5 pb-1">
                          {sectionActivities.map((activity) => {
                            const isCurrent = activity.id === activeActivityId
                            const target =
                              activity.kind === 'text_media'
                                ? `${courseHomePath}#activity-${encodeURIComponent(activity.id)}`
                                : activityRoute(activity)
                            return (
                              <li key={activity.id}>
                                <Link
                                  to={target}
                                  onClick={onNavigate}
                                  aria-current={isCurrent ? 'page' : undefined}
                                  className={cn(
                                    'flex items-center gap-2 rounded-sm px-2 py-1.5 text-xs transition-colors',
                                    'focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-primary',
                                    isCurrent
                                      ? 'bg-surface-muted font-medium text-foreground'
                                      : 'text-text-muted hover:bg-surface-muted hover:text-foreground',
                                  )}
                                >
                                  <ActivityKindIcon activity={activity} size="sm" />
                                  <span className="min-w-0 flex-1 truncate">{activity.title}</span>
                                </Link>
                              </li>
                            )
                          })}
                        </ul>
                      )}
                    </div>
                  </div>
                </li>
              )
            })}
          </ol>
        )}
      </div>
    </nav>
  )
}
