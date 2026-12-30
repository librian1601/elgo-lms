import { ChevronDown } from 'lucide-react'
import type { CSSProperties, ReactNode, Ref } from 'react'
import { StatusIndicator, cn } from '../../../components/ui/index.ts'
import { useI18n } from '../../../core/i18n/index.ts'
import type { Section } from '../types.ts'

export interface SectionCardProps {
  readonly section: Section
  readonly index: number
  /** Undefined while the activities are not known. */
  readonly activityCount: number | undefined
  readonly expanded: boolean
  readonly onToggle: () => void
  /** Before and after the title: how teachers move and change the section. */
  readonly handle?: ReactNode
  readonly actions?: ReactNode
  /** Drawn over the card, which stays in place but is not seen. */
  readonly indicator?: ReactNode
  readonly headerRef?: Ref<HTMLDivElement>
  readonly headerClassName?: string
  readonly ref?: Ref<HTMLLIElement>
  readonly style?: CSSProperties
  readonly className?: string
  /** The body of the section. */
  readonly children?: ReactNode
}

/** One section of the syllabus, the same for participants and in Edit Mode. */
export function SectionCard({
  section,
  index,
  activityCount,
  expanded,
  onToggle,
  handle,
  actions,
  indicator,
  headerRef,
  headerClassName,
  ref,
  style,
  className,
  children,
}: SectionCardProps) {
  const { t, formatNumber } = useI18n()

  return (
    <li
      ref={ref}
      id={`section-${section.id}`}
      style={style}
      className={cn(
        'rounded-md border border-border bg-surface shadow-card',
        indicator !== undefined && 'relative [&>*:not([data-drop-indicator])]:opacity-0',
        className,
      )}
    >
      <div
        ref={headerRef}
        className={cn(
          'flex flex-wrap items-start gap-x-3 gap-y-2 rounded-md px-5 py-4 transition-colors',
          headerClassName,
        )}
      >
        <div className="flex shrink-0 items-center gap-0.5">
          {handle}
          <button
            type="button"
            aria-expanded={expanded}
            aria-label={
              expanded
                ? t('course.sectionDialog.collapseSection', { title: section.title })
                : t('course.sectionDialog.expandSection', { title: section.title })
            }
            onClick={onToggle}
            className="mt-0.5 inline-flex h-7 w-7 shrink-0 cursor-pointer items-center justify-center rounded-sm text-text-muted transition-colors hover:bg-surface-muted hover:text-foreground focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-primary"
          >
            <ChevronDown
              className={cn(
                'h-4 w-4 transition-transform duration-200 motion-reduce:transition-none',
                !expanded && '-rotate-90',
              )}
              aria-hidden="true"
            />
          </button>
        </div>

        <div className="min-w-0 flex-1 basis-48 space-y-1">
          <div className="flex flex-wrap items-baseline gap-x-2.5 gap-y-0.5">
            <span aria-hidden="true" className="font-mono text-xs tabular-nums text-text-muted">
              {String(index + 1).padStart(2, '0')}
            </span>
            <h3 className="font-display text-lg font-medium break-words text-foreground">
              {section.title}
            </h3>
            {activityCount !== undefined && (
              <span className="text-xs tabular-nums text-text-muted">
                {activityCount === 1
                  ? t('course.sections.activityCountOne')
                  : t('course.sections.activityCount', { count: formatNumber(activityCount) })}
              </span>
            )}
          </div>
          {section.summary !== '' && (
            <p className="max-w-prose text-sm break-words whitespace-pre-line text-text-muted">
              {section.summary}
            </p>
          )}
          {!section.is_visible && <StatusIndicator label={t('course.sections.hiddenBadge')} />}
        </div>

        {actions !== undefined && (
          <div className="ms-auto flex items-center gap-1">{actions}</div>
        )}
      </div>

      {children}
      {indicator}
    </li>
  )
}
