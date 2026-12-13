import { Link } from 'react-router'
import { StatusIndicator } from '../../../components/ui/index.ts'
import { useI18n } from '../../../core/i18n/index.ts'
import type { Course } from '../types.ts'
import { plainTextSummary } from '../utils/courseDraft.ts'
import { getCourseStatusMeta } from '../utils/format.ts'

export interface CourseRegisterProps {
  readonly courses: readonly Course[]
  /** Category names by ID; an unlisted category is left out of the row. */
  readonly categoryNames: ReadonlyMap<string, string>
  readonly showStatus?: boolean
  readonly headingLevel?: 'h2' | 'h3'
}

/** Courses set out like a printed course register: code in the margin. */
export function CourseRegister({
  courses,
  categoryNames,
  showStatus = false,
  headingLevel: Heading = 'h2',
}: CourseRegisterProps) {
  const { t, locale } = useI18n()
  return (
    <ul className="divide-y divide-border border-y border-border">
      {courses.map((course) => {
        const status = getCourseStatusMeta(course.status, locale)
        const category = categoryNames.get(course.category_id)
        const excerpt = plainTextSummary(course.summary)
        return (
          <li
            key={course.id}
            className="group relative grid gap-x-5 gap-y-1 py-4 transition-colors hover:bg-surface-muted sm:grid-cols-[7.5rem_minmax(0,1fr)] sm:px-3"
          >
            <span
              translate="no"
              className="pt-1 font-mono text-xs break-words text-text-muted tabular-nums"
            >
              {course.code}
            </span>
            <div className="min-w-0 space-y-1">
              <Heading className="font-display text-lg leading-snug font-medium break-words text-foreground">
                <Link
                  to={`/courses/${course.id}`}
                  className="rounded-sm group-hover:underline after:absolute after:inset-0 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-primary"
                >
                  {course.title}
                </Link>
              </Heading>
              {excerpt !== '' && (
                <p className="line-clamp-2 max-w-prose text-sm break-words text-text-muted">
                  {excerpt}
                </p>
              )}
              <div className="flex flex-wrap items-center gap-x-4 gap-y-1 text-xs text-text-muted">
                {category !== undefined && <span className="break-words">{category}</span>}
                {showStatus && <StatusIndicator label={status.label} tone={status.tone} />}
                {showStatus && !course.visible && (
                  <StatusIndicator label={t('course.hiddenBadge')} tone="neutral" variant="quiet" />
                )}
                {course.self_enrol_enabled && course.status === 'published' && (
                  <span>{t('course.selfEnrol.title')}</span>
                )}
              </div>
            </div>
          </li>
        )
      })}
    </ul>
  )
}
