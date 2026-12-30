import { Link } from 'react-router'
import { StatusIndicator, cn } from '../../../components/ui/index.ts'
import type { StatusTone } from '../../../components/ui/index.ts'
import { useI18n } from '../../../core/i18n/index.ts'
import type { Course, CourseStatus } from '../types.ts'
import { plainTextSummary } from '../utils/courseDraft.ts'
import { CourseCover } from './CourseCover.tsx'

export interface CourseCardGridProps {
  readonly courses: readonly Course[]
  readonly categoryNames: ReadonlyMap<string, string>
  readonly showStatus?: boolean
  readonly headingLevel?: 'h2' | 'h3'
  /** `container` follows the width of the surrounding `@container`, not of the window. */
  readonly columns?: 2 | 3 | 'container'
}

const STATUS_TONES: Readonly<Record<CourseStatus, StatusTone>> = {
  draft: 'warning',
  published: 'success',
  archived: 'neutral',
}

/** Tactile Warm Studio Campus course cards backed by deterministic SVG covers. */
export function CourseCardGrid({
  courses,
  categoryNames,
  showStatus = false,
  headingLevel: Heading = 'h2',
  columns = 3,
}: CourseCardGridProps) {
  const { t } = useI18n()

  const statusLabel = (status: CourseStatus): string => {
    if (status === 'published') {
      return t('myCourses.statusPublished')
    }
    if (status === 'archived') {
      return t('myCourses.statusArchived')
    }
    return t('myCourses.statusDraft')
  }

  return (
    <ul
      className={cn(
        'grid grid-cols-1 gap-5',
        columns === 'container' ? '@lg:grid-cols-2 @3xl:grid-cols-3' : 'sm:grid-cols-2',
        columns === 3 && 'lg:grid-cols-3',
      )}
    >
      {courses.map((course) => {
        const category = categoryNames.get(course.category_id)
        const excerpt = plainTextSummary(course.summary)
        const isOpen = course.status === 'published' && course.visibility === 'public' && course.visible
        return (
          <li
            key={course.id}
            className={cn(
              'group relative flex flex-col overflow-hidden rounded-md border border-border bg-surface shadow-card',
              'transition-[transform,box-shadow,border-color] duration-150 motion-reduce:transition-none',
              'hover:-translate-y-0.5 hover:border-primary/40 hover:shadow-card-hover',
            )}
          >
            <CourseCover
              seed={`${course.id}:${course.category_id}:${course.code}`}
              code={course.code}
              imageUrl={course.image_url}
              isOpen={isOpen}
            />

            <div className="flex flex-1 flex-col justify-between p-5">
              <div className="space-y-2">
                <div className="flex items-start justify-between gap-2">
                  <Heading className="font-display text-lg leading-snug font-medium break-words text-foreground">
                    <Link
                      to={`/courses/${course.id}`}
                      className="rounded-sm after:absolute after:inset-0 group-hover:text-primary focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-primary"
                    >
                      {course.title}
                    </Link>
                  </Heading>
                </div>

                {excerpt !== '' && (
                  <p className="line-clamp-2 text-sm leading-relaxed break-words text-text-muted">
                    {excerpt}
                  </p>
                )}
              </div>

              <div className="mt-4 flex flex-wrap items-center justify-between gap-2 border-t border-border pt-3 text-xs text-text-muted">
                <div className="flex min-w-0 flex-wrap items-center gap-x-3 gap-y-1">
                  {category !== undefined && <span className="truncate">{category}</span>}
                  {showStatus && (
                    <StatusIndicator
                      label={statusLabel(course.status)}
                      tone={STATUS_TONES[course.status]}
                      variant="quiet"
                    />
                  )}
                  {showStatus && !course.visible && (
                    <StatusIndicator
                      label={t('course.hiddenBadge')}
                      tone="neutral"
                      variant="quiet"
                    />
                  )}
                </div>

                {course.self_enrol_enabled && course.status === 'published' && (
                  <span className="shrink-0 font-medium text-accent-foreground">
                    {t('myCourses.selfEnrolOpen')}
                  </span>
                )}
              </div>
            </div>
          </li>
        )
      })}
    </ul>
  )
}
