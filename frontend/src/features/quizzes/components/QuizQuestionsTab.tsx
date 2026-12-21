import {
  ArrowDown,
  ArrowUp,
  Dices,
  FilePlus2,
  Info,
  Library,
  ListChecks,
  Plus,
  Rows3,
  X,
} from 'lucide-react'
import { useState } from 'react'
import type { KeyboardEvent } from 'react'
import { useNavigate } from 'react-router'
import { useReturnToState } from '../../../components/layout/formPageNavigation.ts'
import { Button, Checkbox, cn, DropdownMenu, Input } from '../../../components/ui/index.ts'
import { SafeContent } from '../../../components/ui/SafeContent.tsx'
import { useI18n } from '../../../core/i18n/index.ts'
import { ExtensionSlot } from '../../../core/plugins/index.ts'
import { formatScore } from '../../activities/utils/format.ts'
import { ConfirmDialog } from '../../courses/components/ConfirmDialog.tsx'
import { ErrorNotice } from '../../courses/components/Feedback.tsx'
import { toFormError } from '../../courses/utils/format.ts'
import { useQuizMutations } from '../hooks/useQuizQueries.ts'
import type { QuizDetail, QuizQuestion, QuizSlotInput } from '../types.ts'
import { getQuestionKindLabel, MAX_POINTS, parsePoints } from '../utils/format.ts'
import {
  appendSlots,
  fixedSlotInput,
  groupByPage,
  MAX_QUIZ_SLOTS,
  moveSlot,
  orderedSlots,
  removeSlots,
  toSlotInputs,
  totalPoints,
} from '../utils/quizSlots.ts'
import { newQuestionForQuizRoute } from '../utils/routes.ts'
import { hasWeightedQuestion, weightsById } from '../utils/weightedOptions.ts'
import { QuestionOptionsPreview } from './QuestionOptionsPreview.tsx'
import { QuestionPickerDialog } from './QuestionPickerDialog.tsx'
import { QuestionPreviewButton } from './QuestionPreviewButton.tsx'
import { RandomQuestionsDialog } from './RandomQuestionsDialog.tsx'
import { RepaginateDialog } from './RepaginateDialog.tsx'

type Open =
  | { readonly kind: 'picker' }
  | { readonly kind: 'random' }
  | { readonly kind: 'repaginate' }
  | { readonly kind: 'remove'; readonly indexes: ReadonlySet<number> }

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

/** The quiz's maximum score, edited in place beside the points the questions add up to. */
function MaxScoreField({ quiz, courseId }: { readonly quiz: QuizDetail; readonly courseId: string }) {
  const { t, locale } = useI18n()
  const { update } = useQuizMutations(quiz.id, courseId)
  const [text, setText] = useState(String(quiz.max_score))
  const [error, setError] = useState<string | null>(null)
  const parsed = parsePoints(text)
  const changed = parsed !== quiz.max_score

  const save = async () => {
    setError(null)
    if (parsed === null) {
      setError(t('quiz.questionsTab.maxScoreInvalid'))
      return
    }
    try {
      await update.mutateAsync({ max_score: parsed })
    } catch (cause: unknown) {
      setError(toFormError(cause, { 403: t('quiz.settings.forbidden') }, undefined, locale).message)
    }
  }

  return (
    <form
      noValidate
      className="flex items-end gap-2"
      onSubmit={(event) => {
        event.preventDefault()
        void save()
      }}
    >
      <div className="w-32">
        <Input
          label={t('quiz.questionsTab.maxScore')}
          name="max_score"
          inputMode="decimal"
          mono
          value={text}
          onChange={(event) => setText(event.target.value)}
          error={error ?? undefined}
          autoComplete="off"
        />
      </div>
      <Button type="submit" size="md" loading={update.isPending} disabled={!changed || update.isPending}>
        {t('common.save')}
      </Button>
    </form>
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

export interface QuizQuestionsTabProps {
  readonly quiz: QuizDetail
  readonly courseId: string
}

/** The quiz's questions by page: add, order, weigh, paginate and remove them. */
export function QuizQuestionsTab({ quiz, courseId }: QuizQuestionsTabProps) {
  const { t, locale, formatNumber } = useI18n()
  const navigate = useNavigate()
  const returnTo = useReturnToState()
  const { setQuestions, repaginate, update } = useQuizMutations(quiz.id, courseId)
  const [open, setOpen] = useState<Open | null>(null)
  const [selecting, setSelecting] = useState(false)
  const [selected, setSelected] = useState<ReadonlySet<number>>(new Set())
  const [error, setError] = useState<string | null>(null)
  const [notice, setNotice] = useState<string | null>(null)

  const slots = orderedSlots(quiz.questions ?? [])
  const inputs = toSlotInputs(slots)
  const locked = quiz.questions_locked === true
  const busy = setQuestions.isPending || repaginate.isPending
  const total = totalPoints(slots)
  const room = MAX_QUIZ_SLOTS - slots.length
  const groups = groupByPage(slots, (slot) => slot.page_number)

  const errorByCode: Readonly<Record<string, string>> = {
    quiz_has_attempts: t('quiz.editor.lockedMessage'),
    question_removed: t('quiz.editor.questionRemoved'),
    random_questions_insufficient: t('quiz.questionsTab.errRandomShortage'),
  }
  const errorMessage = (cause: unknown) =>
    toFormError(cause, { 403: t('quiz.settings.forbidden') }, errorByCode, locale).message

  /** Saves a whole new list; the rows show the server's answer. */
  const save = async (next: readonly QuizSlotInput[], done: string) => {
    setError(null)
    setNotice(null)
    await setQuestions.mutateAsync({ questions: [...next] })
    setSelected(new Set())
    setNotice(done)
  }

  /** For changes made in a row, which have no dialog to show a failure. */
  const saveInline = async (next: readonly QuizSlotInput[], done: string) => {
    try {
      await save(next, done)
    } catch (cause: unknown) {
      setError(errorMessage(cause))
    }
  }

  const toggle = (index: number) => {
    setSelected((current) => {
      const next = new Set(current)
      if (next.has(index)) {
        next.delete(index)
      } else {
        next.add(index)
      }
      return next
    })
  }

  const addItems = [
    {
      id: 'new',
      label: t('quiz.questionsTab.addNew'),
      hint: t('quiz.questionsTab.addNewHint'),
      icon: <FilePlus2 className="h-4 w-4" />,
      onSelect: () => void navigate(newQuestionForQuizRoute(courseId, quiz.id), { state: returnTo }),
    },
    {
      id: 'bank',
      label: t('quiz.questionsTab.addFromBank'),
      hint: t('quiz.questionsTab.addFromBankHint'),
      icon: <Library className="h-4 w-4" />,
      onSelect: () => setOpen({ kind: 'picker' }),
    },
    {
      id: 'random',
      label: t('quiz.questionsTab.addRandom'),
      hint: t('quiz.questionsTab.addRandomHint'),
      icon: <Dices className="h-4 w-4" />,
      onSelect: () => setOpen({ kind: 'random' }),
    },
  ]

  return (
    <section aria-labelledby="quiz-questions-heading" className="space-y-5">
      <h2 id="quiz-questions-heading" className="sr-only">
        {t('quiz.editor.title')}
      </h2>

      <div className="flex flex-wrap items-end justify-between gap-4 rounded-md border border-border bg-surface p-4 shadow-card">
        <div className="flex flex-wrap items-end gap-4">
          <MaxScoreField key={quiz.max_score} quiz={quiz} courseId={courseId} />
          <p className="pb-2 text-sm text-text-muted tabular-nums">
            {t('quiz.questionsTab.totals', {
              count: formatNumber(slots.length),
              points: formatScore(total, locale),
            })}
          </p>
        </div>
        <div className="flex flex-wrap items-center gap-2">
          <div className="pe-2">
            <Checkbox
              label={t('quiz.settings.shuffleQuestions')}
              checked={quiz.shuffle_questions}
              disabled={update.isPending}
              onChange={(event) => {
                setError(null)
                update.mutate(
                  { shuffle_questions: event.target.checked },
                  { onError: (cause) => setError(errorMessage(cause)) },
                )
              }}
            />
          </div>
          <Button
            disabled={locked || busy || slots.length === 0}
            onClick={() => setOpen({ kind: 'repaginate' })}
          >
            <Rows3 className="h-4 w-4" aria-hidden="true" />
            <span>{t('quiz.questionsTab.repaginate')}</span>
          </Button>
          <Button
            variant={selecting ? 'primary' : 'secondary'}
            aria-pressed={selecting}
            disabled={locked || slots.length === 0}
            onClick={() => {
              setSelecting((current) => !current)
              setSelected(new Set())
            }}
          >
            <ListChecks className="h-4 w-4" aria-hidden="true" />
            <span>{t('quiz.questionsTab.selectMany')}</span>
          </Button>
          <DropdownMenu
            variant="primary"
            disabled={locked || busy || room <= 0}
            label={
              <>
                <Plus className="h-4 w-4" aria-hidden="true" />
                <span>{t('quiz.questionsTab.add')}</span>
              </>
            }
            items={addItems}
          />
        </div>
      </div>

      <ExtensionSlot name="quiz.questions.toolbar" context={{ quizId: quiz.id, courseId }} />

      {!quiz.shuffle_options && hasWeightedQuestion(slots) && (
        <p className="flex items-start gap-2 text-sm text-text-muted">
          <Info className="mt-0.5 h-4 w-4 shrink-0" aria-hidden="true" />
          <span>{t('quiz.questionsTab.weightedShuffleOff')}</span>
        </p>
      )}

      {locked && (
        <p
          role="alert"
          className="border-s-2 border-warning bg-surface-muted px-4 py-3 text-sm text-foreground"
        >
          {t('quiz.editor.lockedMessage')}
        </p>
      )}
      {error !== null && <ErrorNotice message={error} />}
      {notice !== null && (
        <p role="status" className="text-sm font-medium text-success-foreground">
          {notice}
        </p>
      )}

      {selecting && (
        <div className="flex flex-wrap items-center justify-between gap-3 rounded-md border border-border bg-surface-muted px-4 py-2.5">
          <Checkbox
            label={t('quiz.questionsTab.selectAll')}
            checked={selected.size > 0 && selected.size === slots.length}
            onChange={(event) =>
              setSelected(event.target.checked ? new Set(slots.map((_, index) => index)) : new Set())
            }
          />
          <div className="flex items-center gap-2">
            <Button variant="ghost" onClick={() => setSelecting(false)}>
              {t('common.cancel')}
            </Button>
            <Button
              variant="danger"
              disabled={selected.size === 0 || busy}
              onClick={() => setOpen({ kind: 'remove', indexes: selected })}
            >
              {t('quiz.questionsTab.removeSelected', { count: formatNumber(selected.size) })}
            </Button>
          </div>
        </div>
      )}

      {slots.length === 0 ? (
        <p className="rounded-md border border-dashed border-border bg-surface py-10 text-center text-sm text-text-muted">
          {t('quiz.questionsTab.empty')}
        </p>
      ) : (
        <div className="space-y-6">
          {groups.map((group) => (
            <section
              key={group.page}
              aria-labelledby={`quiz-page-${group.page}`}
              className="rounded-md border border-border bg-surface shadow-card"
            >
              <header className="flex items-baseline justify-between gap-3 border-b border-border px-5 py-3">
                <h3
                  id={`quiz-page-${group.page}`}
                  className="font-display text-base font-semibold text-foreground"
                >
                  {t('quiz.questionsTab.page', { number: formatNumber(group.page) })}
                </h3>
                <span className="text-xs text-text-muted tabular-nums">
                  {t('quiz.questionsTab.pageCount', { count: formatNumber(group.items.length) })}
                </span>
              </header>
              <ol className="divide-y divide-border">
                {group.items.map(({ item: slot, index }) => {
                  const number = index + 1
                  return (
                    <li
                      key={`${slot.position}-${slot.question_id ?? slot.random_category_id ?? ''}`}
                      className={cn(
                        'grid items-start gap-3 px-5 py-4',
                        selecting
                          ? 'sm:grid-cols-[1rem_2rem_minmax(0,1fr)_6.5rem_auto]'
                          : 'sm:grid-cols-[2rem_minmax(0,1fr)_6.5rem_auto]',
                      )}
                    >
                      {selecting && (
                        <input
                          type="checkbox"
                          aria-label={t('quiz.questionsTab.selectAria', { number })}
                          checked={selected.has(index)}
                          onChange={() => toggle(index)}
                          className="mt-1 h-4 w-4 cursor-pointer accent-primary"
                        />
                      )}
                      <span className="pt-0.5 font-mono text-sm text-text-muted tabular-nums">
                        {number}.
                      </span>
                      <SlotSummary slot={slot} />
                      <PointsField
                        key={slot.points}
                        value={slot.points}
                        label={t('quiz.editor.pointsAria', { number })}
                        disabled={locked || busy}
                        onCommit={(points) =>
                          void saveInline(
                            inputs.map((input, at) => (at === index ? { ...input, points } : input)),
                            t('quiz.editor.savedNotice'),
                          )
                        }
                      />
                      <div className="flex gap-1">
                        {slot.slot_type === 'fixed' && slot.question_id !== undefined && (
                          <QuestionPreviewButton
                            courseId={courseId}
                            questionId={slot.question_id}
                          />
                        )}
                        {!locked && (
                          <>
                            <Button
                              variant="ghost"
                              size="sm"
                              aria-label={t('quiz.editor.moveUpAria', { number })}
                              title={t('quiz.editor.moveUp')}
                              disabled={index === 0 || busy}
                              onClick={() =>
                                void saveInline(moveSlot(inputs, index, -1), t('quiz.editor.savedNotice'))
                              }
                            >
                              <ArrowUp className="h-3.5 w-3.5" aria-hidden="true" />
                            </Button>
                            <Button
                              variant="ghost"
                              size="sm"
                              aria-label={t('quiz.editor.moveDownAria', { number })}
                              title={t('quiz.editor.moveDown')}
                              disabled={index === slots.length - 1 || busy}
                              onClick={() =>
                                void saveInline(moveSlot(inputs, index, 1), t('quiz.editor.savedNotice'))
                              }
                            >
                              <ArrowDown className="h-3.5 w-3.5" aria-hidden="true" />
                            </Button>
                            <Button
                              variant="ghost-danger"
                              size="sm"
                              aria-label={t('quiz.editor.removeAria', { number })}
                              title={t('quiz.editor.remove')}
                              disabled={busy}
                              onClick={() => setOpen({ kind: 'remove', indexes: new Set([index]) })}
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
            </section>
          ))}
        </div>
      )}

      {open?.kind === 'picker' && (
        <QuestionPickerDialog
          courseId={courseId}
          included={new Set(slots.flatMap((slot) => (slot.question_id !== undefined ? [slot.question_id] : [])))}
          onAdd={(picked) =>
            void saveInline(
              appendSlots(
                inputs,
                picked
                  .slice(0, room)
                  .map((question) => fixedSlotInput(question.id, question.default_points)),
              ),
              t('quiz.questionsTab.addedCount', { count: formatNumber(Math.min(picked.length, room)) }),
            )
          }
          onClose={() => setOpen(null)}
        />
      )}
      {open?.kind === 'random' && (
        <RandomQuestionsDialog
          courseId={courseId}
          slots={slots}
          room={room}
          errorByCode={errorByCode}
          onAdd={(added) =>
            save(
              appendSlots(inputs, added),
              t('quiz.questionsTab.addedCount', { count: formatNumber(added.length) }),
            )
          }
          onClose={() => setOpen(null)}
        />
      )}
      {open?.kind === 'repaginate' && (
        <RepaginateDialog
          slotCount={slots.length}
          errorByCode={errorByCode}
          onConfirm={async (perPage) => {
            setError(null)
            setNotice(null)
            await repaginate.mutateAsync(perPage)
            setNotice(t('quiz.repaginate.done'))
          }}
          onClose={() => setOpen(null)}
        />
      )}
      {open?.kind === 'remove' && (
        <ConfirmDialog
          title={
            open.indexes.size === 1
              ? t('quiz.questionsTab.removeOneTitle')
              : t('quiz.questionsTab.removeManyTitle', { count: formatNumber(open.indexes.size) })
          }
          confirmLabel={t('quiz.editor.remove')}
          pendingLabel={t('common.deleting')}
          errorByStatus={{ 403: t('quiz.settings.forbidden') }}
          errorByCode={errorByCode}
          onConfirm={async () => {
            await save(removeSlots(inputs, open.indexes), t('quiz.editor.savedNotice'))
            setSelecting(false)
          }}
          onClose={() => setOpen(null)}
        >
          <p>{t('quiz.questionsTab.removeBody')}</p>
        </ConfirmDialog>
      )}
    </section>
  )
}
