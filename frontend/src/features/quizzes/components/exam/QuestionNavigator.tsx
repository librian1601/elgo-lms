import { useEffect, useRef } from 'react'
import { cn } from '../../../../components/ui/index.ts'
import { useI18n } from '../../../../core/i18n/index.ts'
import { groupNavigatorItems, shortSectionTitle } from '../../utils/quizSections.ts'
import type { Indexed, NavigatorGroup } from '../../utils/quizSections.ts'

export type NavigatorMark = 'unanswered' | 'answered' | 'unsynced' | 'rejected'

export interface NavigatorItem {
  readonly questionId: string
  readonly mark: NavigatorMark
  /** Marked "ragu-ragu" by the participant, answered or not. */
  readonly flagged: boolean
  /** The sub-test of the question; null outside any. */
  readonly sectionId: string | null
  readonly sectionTitle: string | null
}

export interface QuestionNavigatorProps {
  readonly items: readonly NavigatorItem[]
  readonly activeIndex: number
  readonly onSelect: (index: number) => void
  /** A grid beside the question, or a scrolling strip under the header. */
  readonly layout: 'grid' | 'strip'
  /** Shows the sub-tests as one run of numbers, without their names. */
  readonly mixed: boolean
}

/** The colours of a number: a "ragu-ragu" mark wins over the answer state. */
function toneClasses(item: NavigatorItem): string {
  if (item.flagged) {
    return 'border-warning bg-warning-soft text-warning-foreground hover:border-warning-foreground'
  }
  return item.mark !== 'unanswered'
    ? 'border-primary bg-primary text-primary-foreground hover:border-primary-hover hover:bg-primary-hover'
    : 'border-border bg-surface text-text-muted hover:border-text-muted hover:text-foreground'
}

/** The name of a sub-test and how many of its questions are answered. */
function GroupHeading({
  group,
  layout,
}: {
  readonly group: NavigatorGroup<NavigatorItem>
  readonly layout: 'grid' | 'strip'
}) {
  const { t, formatNumber } = useI18n()
  const title = group.title ?? t('quiz.sections.outsideShort')
  const counts = {
    answered: formatNumber(group.answered),
    total: formatNumber(group.items.length),
  }
  return (
    <p
      title={title}
      className={cn(
        // Relative: holds the text for screen readers inside the scrolling list.
        'relative flex items-baseline gap-2 text-xs text-text-muted',
        layout === 'grid' ? 'justify-between' : 'shrink-0',
      )}
    >
      <span className={cn('font-medium text-foreground', layout === 'grid' && 'wrap-anywhere')}>
        {layout === 'grid' ? title : shortSectionTitle(title)}
      </span>
      <span aria-hidden="true" className="shrink-0 font-mono tabular-nums">
        {counts.answered}/{counts.total}
      </span>
      <span className="sr-only">{t('exam.nav.sectionAnswered', counts)}</span>
    </p>
  )
}

const GRID = 'grid grid-cols-5 gap-2'
/** The grid of an exam with sub-tests is long: it scrolls on its own. */
const GRID_SCROLL = '-m-1 max-h-[55svh] overflow-y-auto overscroll-y-contain p-1'

/** Numbered buttons for every question, marked by state and grouped by sub-test. */
export function QuestionNavigator({
  items,
  activeIndex,
  onSelect,
  layout,
  mixed,
}: QuestionNavigatorProps) {
  const { t } = useI18n()
  const activeRef = useRef<HTMLButtonElement>(null)

  const markLabels: Readonly<Record<NavigatorMark, string>> = {
    unanswered: t('exam.nav.markUnanswered'),
    answered: t('exam.nav.markAnswered'),
    unsynced: t('exam.nav.markUnsynced'),
    rejected: t('exam.nav.markRejected'),
  }

  const groups = groupNavigatorItems(items, mixed)
  const sectioned = groups.some((group) => group.sectionId !== null)
  const scrolls = sectioned || mixed

  // Keep the current number in sight as the student moves on: in the strip,
  // and in the grid of an exam with sub-tests, which scrolls on its own.
  useEffect(() => {
    if (layout === 'strip') {
      activeRef.current?.scrollIntoView({ block: 'nearest', inline: 'center' })
    } else if (scrolls) {
      activeRef.current?.scrollIntoView({ block: 'nearest' })
    }
  }, [activeIndex, layout, scrolls])

  const numbers = (entries: readonly Indexed<NavigatorItem>[], className: string) => (
    <ol className={className}>
      {entries.map(({ item, index }) => {
        const active = index === activeIndex
        const answered = item.mark !== 'unanswered'
        const state = item.flagged
          ? `${markLabels[item.mark]}, ${t('exam.nav.markFlagged')}`
          : markLabels[item.mark]
        return (
          <li key={item.questionId} className={layout === 'strip' ? 'shrink-0' : undefined}>
            <button
              ref={active ? activeRef : undefined}
              type="button"
              aria-current={active ? 'step' : undefined}
              aria-label={`${t('quiz.questionNumber', { number: index + 1 })}, ${state}`}
              onClick={() => onSelect(index)}
              className={cn(
                'relative flex h-9 cursor-pointer items-center justify-center rounded-sm border font-mono text-sm tabular-nums transition-colors',
                'focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-primary',
                layout === 'grid' ? 'w-full' : 'w-9',
                toneClasses(item),
                active && 'font-semibold ring-2 ring-foreground ring-offset-2 ring-offset-bg',
              )}
            >
              {index + 1}
              {item.flagged && answered && (
                <span
                  aria-hidden="true"
                  className="absolute inset-x-0 bottom-0.5 mx-auto h-1.5 w-1.5 rounded-full bg-warning-foreground"
                />
              )}
              {(item.mark === 'unsynced' || item.mark === 'rejected') && (
                <span
                  aria-hidden="true"
                  className={cn(
                    'absolute -top-1 -end-1 h-2.5 w-2.5 rounded-full ring-2 ring-bg',
                    item.mark === 'rejected' ? 'bg-danger' : 'bg-accent',
                  )}
                />
              )}
            </button>
          </li>
        )
      })}
    </ol>
  )

  const strip = 'flex overflow-x-auto overscroll-x-contain px-0.5 py-2'
  if (!sectioned) {
    return numbers(
      items.map((item, index) => ({ item, index })),
      layout === 'grid' ? cn(GRID, scrolls && GRID_SCROLL) : cn(strip, 'gap-2'),
    )
  }
  return (
    <div
      className={layout === 'grid' ? cn(GRID_SCROLL, 'space-y-5') : cn(strip, 'gap-5')}
    >
      {groups.map((group) => (
        <div
          key={group.sectionId ?? 'outside'}
          className={layout === 'grid' ? 'space-y-2' : 'flex items-center gap-2.5'}
        >
          <GroupHeading group={group} layout={layout} />
          {numbers(group.items, layout === 'grid' ? GRID : 'flex gap-2')}
        </div>
      ))}
    </div>
  )
}

/** What the marks of the navigator mean. */
export function NavigatorLegend() {
  const { t } = useI18n()
  return (
    <ul className="space-y-1.5 text-xs text-text-muted">
      <li className="flex items-center gap-2">
        <span
          aria-hidden="true"
          className="h-3 w-3 shrink-0 rounded-xs border border-primary bg-primary"
        />
        {t('exam.nav.legendAnswered')}
      </li>
      <li className="flex items-center gap-2">
        <span
          aria-hidden="true"
          className="h-3 w-3 shrink-0 rounded-xs border border-warning bg-warning-soft"
        />
        {t('exam.nav.legendFlagged')}
      </li>
      <li className="flex items-center gap-2">
        <span
          aria-hidden="true"
          className="relative h-3 w-3 shrink-0 rounded-xs border border-warning bg-warning-soft"
        >
          <span className="absolute inset-x-0 bottom-px mx-auto h-1 w-1 rounded-full bg-warning-foreground" />
        </span>
        {t('exam.nav.legendFlaggedAnswered')}
      </li>
      <li className="flex items-center gap-2">
        <span
          aria-hidden="true"
          className="h-3 w-3 shrink-0 rounded-xs border border-border bg-surface"
        />
        {t('exam.nav.legendUnanswered')}
      </li>
      <li className="flex items-center gap-2">
        <span aria-hidden="true" className="flex h-3 w-3 shrink-0 items-center justify-center">
          <span className="h-2 w-2 rounded-full bg-accent" />
        </span>
        {t('exam.nav.legendUnsynced')}
      </li>
    </ul>
  )
}
