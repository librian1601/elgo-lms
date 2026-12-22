import { ArrowDown, ArrowUp, CornerDownRight, Dices, X } from 'lucide-react'
import { useState } from 'react'
import type { KeyboardEvent } from 'react'
import { Button, cn, DropdownMenu, Input } from '../../../components/ui/index.ts'
import { SafeContent } from '../../../components/ui/SafeContent.tsx'
import { useI18n } from '../../../core/i18n/index.ts'
import { formatScore } from '../../activities/utils/format.ts'
import type { QuizQuestion, QuizSection } from '../types.ts'
import { getQuestionKindLabel, MAX_POINTS, parsePoints } from '../utils/format.ts'
import type { Indexed } from '../utils/quizSections.ts'
import { canMoveSlot } from '../utils/quizSlots.ts'
import { weightsById } from '../utils/weightedOptions.ts'
import { QuestionOptionsPreview } from './QuestionOptionsPreview.tsx'
import { QuestionPreviewButton } from './QuestionPreviewButton.tsx'

/** Points typed in place, saved on Enter or when the field loses focus. */
function PointsField({
  value,
  label,
  disabled,
  onCommit,
}: {
  readonly value: number
  readonly label: string
  readonly disabled: boolean
  readonly onCommit: (points: number) => void
}) {
  const { locale } = useI18n()
  const [text, setText] = useState(String(value))
  const [bad, setBad] = useState(false)

  const commit = () => {
    const points = parsePoints(text)
    if (points === null) {
      setBad(true)
      return
    }
    setBad(false)
    if (points !== value) {
      onCommit(points)
    }
  }

  return (
    <Input
      aria-label={label}
      inputMode="decimal"
      mono
      value={text}
      disabled={disabled}
      onChange={(event) => setText(event.target.value)}
      onBlur={commit}
      onKeyDown={(event: KeyboardEvent<HTMLInputElement>) => {
        if (event.key === 'Enter') {
          event.preventDefault()
          commit()
        } else if (event.key === 'Escape') {
          setText(String(value))
          setBad(false)
        }
      }}
      error={bad ? `${formatScore(0.01, locale)}–${formatScore(MAX_POINTS, locale)}` : undefined}
      autoComplete="off"
    />
  )
}

function SlotSummary({ slot }: { readonly slot: QuizQuestion }) {
  const { t, locale, formatNumber } = useI18n()
  if (slot.slot_type === 'random') {
    const name = slot.random_category?.name ?? t('quiz.questionsTab.unknownCategory')
    return (
      <div className="min-w-0 space-y-1">
        <p className="flex items-center gap-2 text-sm font-medium text-foreground">
          <Dices className="h-4 w-4 shrink-0 text-text-muted" aria-hidden="true" />
          <span className="wrap-anywhere">{t('quiz.questionsTab.randomSlot', { category: name })}</span>
        </p>
        <p className="text-xs text-text-muted tabular-nums">
          {slot.random_include_subcategories
            ? t('quiz.questionsTab.randomWithSubcategories')
            : t('quiz.questionsTab.randomCategoryOnly')}
          {slot.available_count !== undefined &&
            ` · ${t('quiz.random.available', { count: formatNumber(slot.available_count) })}`}
        </p>
      </div>
    )
  }
  if (slot.question === undefined) {
    return <p className="text-sm text-text-muted">{t('quiz.questionsTab.questionMissing')}</p>
  }
  return (
    <div className="min-w-0 space-y-1">
      <SafeContent
        content={slot.question.prompt}
        format="markdown"
        className="line-clamp-2 text-sm [&_img]:max-h-16"
      />
      <p className="text-xs text-text-muted">{getQuestionKindLabel(slot.question.kind, locale)}</p>
      {slot.question.kind === 'weighted_mcq' && slot.question.payload.options !== undefined && (
        <QuestionOptionsPreview
          options={slot.question.payload.options}
          weights={weightsById(slot.question.payload.options)}
          className="mt-1"
        />
      )}
    </div>
  )
}

/** What can be done with a slot, by its index in the whole quiz. */
export interface SlotActions {
  readonly setPoints: (index: number, points: number) => void
  readonly move: (index: number, step: -1 | 1) => void
  readonly moveToSection: (index: number, sectionId: string | null) => void
  readonly remove: (index: number) => void
  readonly toggle: (index: number) => void
}

/** The state every row of the tab shares. */
export interface SlotListContext {
  readonly courseId: string
  /** Every slot of the quiz, in order. */
  readonly slots: readonly QuizQuestion[]
  /** The quiz's sub-tests, in order; without any, rows offer no move between them. */
  readonly sections: readonly QuizSection[]
  readonly locked: boolean
  readonly busy: boolean
  /** Null while questions are not being selected. */
  readonly selected: ReadonlySet<number> | null
  readonly actions: SlotActions
}

/** Moves one slot to another sub-test, or out of its own. */
function SectionMenu({
  slot,
  index,
  context,
}: {
  readonly slot: QuizQuestion
  readonly index: number
  readonly context: SlotListContext
}) {
  const { t } = useI18n()
  const current = slot.section_id ?? null
  return (
    <DropdownMenu
      variant="ghost"
      size="sm"
      disabled={context.busy}
      label={
        <>
          <CornerDownRight className="h-3.5 w-3.5" aria-hidden="true" />
          <span className="sr-only">{t('quiz.sections.moveSlotAria', { number: index + 1 })}</span>
        </>
      }
      items={[
        ...context.sections.map((section) => ({ id: section.id, label: section.title })),
        { id: '', label: t('quiz.sections.outside') },
      ].map(({ id, label }) => {
        const target = id === '' ? null : id
        return {
          id,
          label,
          disabled: target === current,
          onSelect: () => context.actions.moveToSection(index, target),
        }
      })}
    />
  )
}

export interface QuizSlotListProps {
  readonly items: readonly Indexed<QuizQuestion>[]
  readonly context: SlotListContext
}

/** Rows of quiz slots: what each asks, its points, and ways to move or remove it. */
export function QuizSlotList({ items, context }: QuizSlotListProps) {
  const { t } = useI18n()
  const { courseId, slots, sections, locked, busy, selected, actions } = context

  return (
    <ol className="divide-y divide-border">
      {items.map(({ item: slot, index }) => {
        const number = index + 1
        return (
          <li
            key={`${slot.position}-${slot.question_id ?? slot.random_category_id ?? ''}`}
            className={cn(
              'grid items-start gap-3 px-5 py-4',
              selected !== null
                ? 'sm:grid-cols-[1rem_2rem_minmax(0,1fr)_6.5rem_auto]'
                : 'sm:grid-cols-[2rem_minmax(0,1fr)_6.5rem_auto]',
            )}
          >
            {selected !== null && (
              <input
                type="checkbox"
                aria-label={t('quiz.questionsTab.selectAria', { number })}
                checked={selected.has(index)}
                onChange={() => actions.toggle(index)}
                className="mt-1 h-4 w-4 cursor-pointer accent-primary"
              />
            )}
            <span className="pt-0.5 font-mono text-sm text-text-muted tabular-nums">{number}.</span>
            <SlotSummary slot={slot} />
            <PointsField
              key={slot.points}
              value={slot.points}
              label={t('quiz.editor.pointsAria', { number })}
              disabled={locked || busy}
              onCommit={(points) => actions.setPoints(index, points)}
            />
            <div className="flex gap-1">
              {slot.slot_type === 'fixed' && slot.question_id !== undefined && (
                <QuestionPreviewButton courseId={courseId} questionId={slot.question_id} />
              )}
              {!locked && (
                <>
                  <Button
                    variant="ghost"
                    size="sm"
                    aria-label={t('quiz.editor.moveUpAria', { number })}
                    title={t('quiz.editor.moveUp')}
                    disabled={busy || !canMoveSlot(slots, index, -1)}
                    onClick={() => actions.move(index, -1)}
                  >
                    <ArrowUp className="h-3.5 w-3.5" aria-hidden="true" />
                  </Button>
                  <Button
                    variant="ghost"
                    size="sm"
                    aria-label={t('quiz.editor.moveDownAria', { number })}
                    title={t('quiz.editor.moveDown')}
                    disabled={busy || !canMoveSlot(slots, index, 1)}
                    onClick={() => actions.move(index, 1)}
                  >
                    <ArrowDown className="h-3.5 w-3.5" aria-hidden="true" />
                  </Button>
                  {sections.length > 0 && (
                    <SectionMenu slot={slot} index={index} context={context} />
                  )}
                  <Button
                    variant="ghost-danger"
                    size="sm"
                    aria-label={t('quiz.editor.removeAria', { number })}
                    title={t('quiz.editor.remove')}
                    disabled={busy}
                    onClick={() => actions.remove(index)}
                  >
                    <X className="h-3.5 w-3.5" aria-hidden="true" />
                  </Button>
                </>
              )}
            </div>
          </li>
        )
      })}
    </ol>
  )
}
