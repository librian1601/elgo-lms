import { ArrowDown, ArrowUp, Pencil, Plus, Shuffle, Trash2 } from 'lucide-react'
import { useId } from 'react'
import { Button, DropdownMenu } from '../../../components/ui/index.ts'
import type { DropdownMenuItem } from '../../../components/ui/index.ts'
import { useI18n } from '../../../core/i18n/index.ts'
import { formatScore } from '../../activities/utils/format.ts'
import type { QuizSection } from '../types.ts'
import type { SlotBlock } from '../utils/quizSections.ts'
import { groupByPage } from '../utils/quizSlots.ts'
import { QuizSlotList } from './QuizSlotList.tsx'
import type { SlotListContext } from './QuizSlotList.tsx'

/** Question count, scores and shuffling of a sub-test, on one line. */
function SectionFacts({ section }: { readonly section: QuizSection }) {
  const { t, locale, formatNumber } = useI18n()
  const facts = [
    t('quiz.questionsTab.pageCount', { count: formatNumber(section.question_count) }),
    t('quiz.sections.metaMaxScore', { max: formatScore(section.effective_max_score, locale) }),
    ...(section.passing_score !== null
      ? [t('quiz.sections.metaPassing', { score: formatScore(section.passing_score, locale) })]
      : []),
  ]
  return (
    <p className="flex flex-wrap items-center gap-x-3 gap-y-1 text-xs text-text-muted tabular-nums">
      <span>{facts.join(' · ')}</span>
      {section.shuffle_questions && (
        <span className="inline-flex items-center gap-1 rounded-sm border border-border bg-surface-muted px-1.5 py-0.5">
          <Shuffle className="h-3 w-3" aria-hidden="true" />
          {t('quiz.sections.metaShuffled')}
        </span>
      )}
    </p>
  )
}

export interface SectionActions {
  readonly move: (section: QuizSection, step: -1 | 1) => void
  readonly edit: (section: QuizSection) => void
  readonly remove: (section: QuizSection) => void
}

export interface QuizSectionBlockProps {
  readonly block: SlotBlock
  /** The place of the sub-test among those of the quiz. */
  readonly at: number
  readonly context: SlotListContext
  readonly actions: SectionActions
  /** Ways to add questions right into this sub-test. */
  readonly addItems: readonly DropdownMenuItem[]
  /** False once the quiz takes no more questions. */
  readonly canAdd: boolean
  /** Off for a quiz on a single page, where page names say nothing. */
  readonly showPages: boolean
}

/** One sub-test in the quiz's question list, or the questions outside any. */
export function QuizSectionBlock({
  block: { section, items },
  at,
  context,
  actions,
  addItems,
  canAdd,
  showPages,
}: QuizSectionBlockProps) {
  const { t, formatNumber } = useI18n()
  const headingId = useId()
  const { locked, busy, sections } = context
  const title = section?.title ?? t('quiz.sections.outside')
  const unreachable =
    section !== null &&
    section.passing_score !== null &&
    section.effective_max_score > 0 &&
    section.passing_score > section.effective_max_score

  return (
    <section
      aria-labelledby={headingId}
      className="rounded-md border border-border bg-surface shadow-card"
    >
      <header className="flex flex-wrap items-start justify-between gap-3 border-b border-border px-5 py-3">
        <div className="min-w-0 space-y-1">
          <h3
            id={headingId}
            className="font-display text-base font-semibold wrap-anywhere text-foreground"
          >
            {title}
          </h3>
          {section !== null ? (
            <SectionFacts section={section} />
          ) : (
            <p className="text-xs text-text-muted">{t('quiz.sections.outsideNote')}</p>
          )}
          {unreachable && (
            <p className="text-xs text-warning-foreground">{t('quiz.sections.unreachable')}</p>
          )}
        </div>
        <div className="flex items-center gap-1">
          {section !== null && (
            <>
              {!locked && (
                <>
                  <Button
                    variant="ghost"
                    size="sm"
                    aria-label={t('quiz.sections.moveUpAria', { title })}
                    title={t('quiz.editor.moveUp')}
                    disabled={busy || at === 0}
                    onClick={() => actions.move(section, -1)}
                  >
                    <ArrowUp className="h-3.5 w-3.5" aria-hidden="true" />
                  </Button>
                  <Button
                    variant="ghost"
                    size="sm"
                    aria-label={t('quiz.sections.moveDownAria', { title })}
                    title={t('quiz.editor.moveDown')}
                    disabled={busy || at === sections.length - 1}
                    onClick={() => actions.move(section, 1)}
                  >
                    <ArrowDown className="h-3.5 w-3.5" aria-hidden="true" />
                  </Button>
                </>
              )}
              <Button
                variant="ghost"
                size="sm"
                aria-label={t('quiz.sections.editAria', { title })}
                title={t('quiz.sections.editTitle')}
                disabled={busy}
                onClick={() => actions.edit(section)}
              >
                <Pencil className="h-3.5 w-3.5" aria-hidden="true" />
              </Button>
              {!locked && (
                <Button
                  variant="ghost-danger"
                  size="sm"
                  aria-label={t('quiz.sections.deleteAria', { title })}
                  title={t('quiz.sections.deleteSubmit')}
                  disabled={busy}
                  onClick={() => actions.remove(section)}
                >
                  <Trash2 className="h-3.5 w-3.5" aria-hidden="true" />
                </Button>
              )}
            </>
          )}
          {!locked && (
            <DropdownMenu
              size="sm"
              className="ms-1"
              disabled={busy || !canAdd}
              label={
                <>
                  <Plus className="h-3.5 w-3.5" aria-hidden="true" />
                  <span>
                    {t('quiz.questionsTab.add')}{' '}
                    <span className="sr-only">{t('quiz.sections.addToAria', { title })}</span>
                  </span>
                </>
              }
              items={addItems}
            />
          )}
        </div>
      </header>

      {items.length === 0 ? (
        <p className="px-5 py-8 text-center text-sm text-text-muted">{t('quiz.sections.empty')}</p>
      ) : (
        <div className="divide-y divide-border">
          {groupByPage(items, ({ item }) => item.page_number).map((group) => (
            <div key={group.page}>
              {showPages && (
                <p className="border-b border-border bg-surface-muted px-5 py-1.5 text-xs text-text-muted tabular-nums">
                  {t('quiz.questionsTab.page', { number: formatNumber(group.page) })}
                </p>
              )}
              <QuizSlotList items={group.items.map(({ item }) => item)} context={context} />
            </div>
          ))}
        </div>
      )}
    </section>
  )
}
