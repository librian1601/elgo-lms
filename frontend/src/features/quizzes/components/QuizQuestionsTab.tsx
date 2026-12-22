import { Dices, FilePlus2, Info, Library, ListChecks, Plus, Rows3 } from 'lucide-react'
import { useState } from 'react'
import { useNavigate } from 'react-router'
import { useReturnToState } from '../../../components/layout/formPageNavigation.ts'
import { Button, Checkbox, DropdownMenu, Input } from '../../../components/ui/index.ts'
import type { DropdownMenuItem } from '../../../components/ui/index.ts'
import { useI18n } from '../../../core/i18n/index.ts'
import { ExtensionSlot } from '../../../core/plugins/index.ts'
import { formatScore } from '../../activities/utils/format.ts'
import { ConfirmDialog } from '../../courses/components/ConfirmDialog.tsx'
import { ErrorNotice } from '../../courses/components/Feedback.tsx'
import { toFormError } from '../../courses/utils/format.ts'
import { useQuizMutations, useQuizSectionMutations } from '../hooks/useQuizQueries.ts'
import type { QuizDetail, QuizSection, QuizSlotInput, UpdateQuizRequest } from '../types.ts'
import { parsePoints } from '../utils/format.ts'
import {
  groupSlotsBySection,
  maxScoreSummary,
  orderedSections,
  shortSectionTitle,
} from '../utils/quizSections.ts'
import type { MaxScoreSummary } from '../utils/quizSections.ts'
import {
  appendSlots,
  fixedSlotInput,
  groupByPage,
  MAX_QUIZ_SLOTS,
  moveSlot,
  moveSlotsToSection,
  orderedSlots,
  removeSlots,
  toSlotInputs,
  totalPoints,
} from '../utils/quizSlots.ts'
import { newQuestionForQuizRoute } from '../utils/routes.ts'
import { hasWeightedQuestion } from '../utils/weightedOptions.ts'
import { MixSectionsField } from './MixSectionsField.tsx'
import { QuestionPickerDialog } from './QuestionPickerDialog.tsx'
import { QuizSectionBlock } from './QuizSectionBlock.tsx'
import type { SectionActions } from './QuizSectionBlock.tsx'
import { QuizSectionDialog } from './QuizSectionDialog.tsx'
import { QuizSlotList } from './QuizSlotList.tsx'
import type { SlotListContext } from './QuizSlotList.tsx'
import { RandomQuestionsDialog } from './RandomQuestionsDialog.tsx'
import { RepaginateDialog } from './RepaginateDialog.tsx'

/** The server's limit on the sub-tests of one quiz. */
const MAX_SECTIONS = 50

type Open =
  | { readonly kind: 'picker'; readonly sectionId: string | null }
  | { readonly kind: 'random'; readonly sectionId: string | null }
  | { readonly kind: 'repaginate' }
  | { readonly kind: 'remove'; readonly indexes: ReadonlySet<number> }
  /** Null adds a sub-test. */
  | { readonly kind: 'section'; readonly section: QuizSection | null }
  | { readonly kind: 'removeSection'; readonly section: QuizSection }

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

/** What the maximum score adds up from: "TWK 150 + TIU 175 + TKP 225 = 550". */
function MaxScoreTotal({ summary }: { readonly summary: MaxScoreSummary }) {
  const { t, locale } = useI18n()
  const total = formatScore(summary.total, locale)
  const terms = summary.terms.map(
    (term) =>
      `${term.sectionId === null ? t('quiz.sections.outsideShort') : shortSectionTitle(term.title)} ${formatScore(term.max, locale)}`,
  )
  return (
    <div className="min-w-0 space-y-1">
      <p className="text-sm font-medium text-foreground">{t('quiz.sections.totalMax')}</p>
      <p className="font-mono text-sm wrap-anywhere text-text-muted tabular-nums">
        {terms.length > 1 && `${terms.join(' + ')} = `}
        <span className="font-semibold text-foreground">{total}</span>
      </p>
    </div>
  )
}

export interface QuizQuestionsTabProps {
  readonly quiz: QuizDetail
  readonly courseId: string
}

/** The quiz's questions by page or sub-test: add, order, weigh, paginate and remove them. */
export function QuizQuestionsTab({ quiz, courseId }: QuizQuestionsTabProps) {
  const { t, locale, formatNumber } = useI18n()
  const navigate = useNavigate()
  const returnTo = useReturnToState()
  const { setQuestions, repaginate, update } = useQuizMutations(quiz.id, courseId)
  const sectionMutations = useQuizSectionMutations(quiz.id, courseId)
  const [open, setOpen] = useState<Open | null>(null)
  const [selecting, setSelecting] = useState(false)
  const [selected, setSelected] = useState<ReadonlySet<number>>(new Set())
  const [error, setError] = useState<string | null>(null)
  const [notice, setNotice] = useState<string | null>(null)

  const slots = orderedSlots(quiz.questions ?? [])
  const inputs = toSlotInputs(slots)
  const sections = orderedSections(quiz.sections)
  const sectioned = sections.length > 0
  const sectionOrder = sections.map((section) => section.id)
  const locked = quiz.questions_locked === true
  const busy =
    setQuestions.isPending ||
    repaginate.isPending ||
    sectionMutations.reorder.isPending ||
    sectionMutations.remove.isPending
  const total = totalPoints(slots)
  const room = MAX_QUIZ_SLOTS - slots.length
  const pages = groupByPage(slots, (slot) => slot.page_number)

  const errorByCode: Readonly<Record<string, string>> = {
    quiz_has_attempts: t('quiz.editor.lockedMessage'),
    question_removed: t('quiz.editor.questionRemoved'),
    random_questions_insufficient: t('quiz.questionsTab.errRandomShortage'),
  }
  const errorMessage = (cause: unknown) => {
    const failure = toFormError(cause, { 403: t('quiz.settings.forbidden') }, errorByCode, locale)
    // The points of the sub-tests may add up to more than a quiz can score.
    return failure.fields['max_score'] ?? failure.message
  }

  /** Runs a change and says how it went; a failure is left to the caller. */
  const run = async (change: () => Promise<unknown>, done: string) => {
    setError(null)
    setNotice(null)
    await change()
    setSelected(new Set())
    setNotice(done)
  }

  /** For changes made in a row, which have no dialog to show a failure. */
  const runInline = async (change: () => Promise<unknown>, done: string) => {
    try {
      await run(change, done)
    } catch (cause: unknown) {
      setError(errorMessage(cause))
    }
  }

  /** Saves a whole new list; the rows show the server's answer. */
  const save = (next: readonly QuizSlotInput[], done: string) =>
    run(() => setQuestions.mutateAsync({ questions: [...next] }), done)
  const saveInline = (next: readonly QuizSlotInput[], done: string) =>
    runInline(() => setQuestions.mutateAsync({ questions: [...next] }), done)

  const moveToSection = (indexes: ReadonlySet<number>, sectionId: string | null) => {
    const title = sections.find((section) => section.id === sectionId)?.title
    const count = formatNumber(indexes.size)
    void saveInline(
      moveSlotsToSection(inputs, indexes, { sectionId, order: sectionOrder }),
      title === undefined
        ? t('quiz.sections.movedOutside', { count })
        : t('quiz.sections.movedCount', { count, title }),
    )
  }

  /** Saves a setting of the exam at once. */
  const saveSetting = (changes: UpdateQuizRequest) => {
    setError(null)
    update.mutate(changes, { onError: (cause) => setError(errorMessage(cause)) })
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

  const context: SlotListContext = {
    courseId,
    slots,
    sections,
    locked,
    busy,
    selected: selecting ? selected : null,
    actions: {
      setPoints: (index, points) =>
        void saveInline(
          inputs.map((input, at) => (at === index ? { ...input, points } : input)),
          t('quiz.editor.savedNotice'),
        ),
      move: (index, step) =>
        void saveInline(moveSlot(inputs, index, step), t('quiz.editor.savedNotice')),
      moveToSection: (index, sectionId) => moveToSection(new Set([index]), sectionId),
      remove: (index) => setOpen({ kind: 'remove', indexes: new Set([index]) }),
      toggle,
    },
  }

  const sectionActions: SectionActions = {
    move: (section, step) => {
      const order = [...sectionOrder]
      const from = order.indexOf(section.id)
      order.splice(from, 1)
      order.splice(from + step, 0, section.id)
      void runInline(
        () => sectionMutations.reorder.mutateAsync(order),
        t('quiz.sections.reordered'),
      )
    },
    edit: (section) => setOpen({ kind: 'section', section }),
    remove: (section) => setOpen({ kind: 'removeSection', section }),
  }

  /** The ways to add questions: into a sub-test, or outside any for null. */
  const addItemsFor = (sectionId: string | null): readonly DropdownMenuItem[] => [
    {
      id: 'new',
      label: t('quiz.questionsTab.addNew'),
      hint: t('quiz.questionsTab.addNewHint'),
      icon: <FilePlus2 className="h-4 w-4" />,
      onSelect: () =>
        void navigate(newQuestionForQuizRoute(courseId, quiz.id, sectionId ?? undefined), {
          state: returnTo,
        }),
    },
    {
      id: 'bank',
      label: t('quiz.questionsTab.addFromBank'),
      hint: t('quiz.questionsTab.addFromBankHint'),
      icon: <Library className="h-4 w-4" />,
      onSelect: () => setOpen({ kind: 'picker', sectionId }),
    },
    {
      id: 'random',
      label: t('quiz.questionsTab.addRandom'),
      hint: t('quiz.questionsTab.addRandomHint'),
      icon: <Dices className="h-4 w-4" />,
      onSelect: () => setOpen({ kind: 'random', sectionId }),
    },
  ]

  const shuffleToggle = (
    <Checkbox
      label={t('quiz.settings.shuffleQuestions')}
      checked={quiz.shuffle_questions}
      disabled={update.isPending}
      onChange={(event) => saveSetting({ shuffle_questions: event.target.checked })}
    />
  )

  return (
    <section aria-labelledby="quiz-questions-heading" className="space-y-5">
      <h2 id="quiz-questions-heading" className="sr-only">
        {t('quiz.editor.title')}
      </h2>

      <div className="flex flex-wrap items-end justify-between gap-4 rounded-md border border-border bg-surface p-4 shadow-card">
        <div className="flex min-w-0 flex-wrap items-end gap-4">
          {sectioned ? (
            <MaxScoreTotal summary={maxScoreSummary(sections, slots)} />
          ) : (
            <>
              <MaxScoreField key={quiz.max_score} quiz={quiz} courseId={courseId} />
              <p className="pb-2 text-sm text-text-muted tabular-nums">
                {t('quiz.questionsTab.totals', {
                  count: formatNumber(slots.length),
                  points: formatScore(total, locale),
                })}
              </p>
            </>
          )}
        </div>
        <div className="flex flex-wrap items-center gap-2">
          {!sectioned && <div className="pe-2">{shuffleToggle}</div>}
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
          <Button
            variant={sectioned ? 'primary' : 'secondary'}
            disabled={locked || busy || sections.length >= MAX_SECTIONS}
            onClick={() => setOpen({ kind: 'section', section: null })}
          >
            <Plus className="h-4 w-4" aria-hidden="true" />
            <span>{t('quiz.sections.add')}</span>
          </Button>
          {/* With sub-tests, questions are added right into one of them. */}
          {!sectioned && (
            <DropdownMenu
              variant="primary"
              disabled={locked || busy || room <= 0}
              label={
                <>
                  <Plus className="h-4 w-4" aria-hidden="true" />
                  <span>{t('quiz.questionsTab.add')}</span>
                </>
              }
              items={addItemsFor(null)}
            />
          )}
        </div>
        {/* How the exam orders the sub-tests: the shuffle and the mix work together. */}
        {sectioned && (
          <div className="flex w-full flex-wrap items-start gap-x-8 gap-y-3 border-t border-border pt-4">
            {shuffleToggle}
            <div className="max-w-prose min-w-0 flex-1 basis-80">
              <MixSectionsField
                checked={quiz.mix_sections}
                shuffled={quiz.shuffle_questions}
                disabled={update.isPending}
                onChange={(mixed) => saveSetting({ mix_sections: mixed })}
              />
            </div>
          </div>
        )}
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
            {sectioned && (
              <DropdownMenu
                disabled={selected.size === 0 || busy}
                label={t('quiz.sections.moveSelected')}
                items={[
                  ...sections.map((section) => ({
                    id: section.id,
                    label: section.title,
                    onSelect: () => moveToSection(selected, section.id),
                  })),
                  {
                    id: 'outside',
                    label: t('quiz.sections.outside'),
                    onSelect: () => moveToSection(selected, null),
                  },
                ]}
              />
            )}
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

      {sectioned ? (
        <div className="space-y-6">
          {groupSlotsBySection(slots, sections).map((block, at) => (
            <QuizSectionBlock
              key={block.section?.id ?? 'outside'}
              block={block}
              at={at}
              context={context}
              actions={sectionActions}
              addItems={addItemsFor(block.section?.id ?? null)}
              canAdd={room > 0}
              showPages={pages.length > 1}
            />
          ))}
        </div>
      ) : slots.length === 0 ? (
        <p className="rounded-md border border-dashed border-border bg-surface py-10 text-center text-sm text-text-muted">
          {t('quiz.questionsTab.empty')}
        </p>
      ) : (
        <div className="space-y-6">
          {pages.map((group) => (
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
              <QuizSlotList items={group.items} context={context} />
            </section>
          ))}
        </div>
      )}

      {open?.kind === 'picker' && (
        <QuestionPickerDialog
          courseId={courseId}
          included={new Set(slots.flatMap((slot) => (slot.question_id !== undefined ? [slot.question_id] : [])))}
          sections={sections}
          initialSectionId={open.sectionId}
          onAdd={(picked, sectionId) =>
            void saveInline(
              appendSlots(
                inputs,
                picked
                  .slice(0, room)
                  .map((question) => fixedSlotInput(question.id, question.default_points)),
                { sectionId, order: sectionOrder },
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
          sections={sections}
          initialSectionId={open.sectionId}
          errorByCode={errorByCode}
          onAdd={(added, sectionId) =>
            save(
              appendSlots(inputs, added, { sectionId, order: sectionOrder }),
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
          onConfirm={(perPage) =>
            run(() => repaginate.mutateAsync(perPage), t('quiz.repaginate.done'))
          }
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
      {open?.kind === 'section' && (
        <QuizSectionDialog
          section={open.section}
          errorByCode={errorByCode}
          onSave={(body) => {
            const { section } = open
            const { title } = body
            return section === null
              ? run(
                  () => sectionMutations.create.mutateAsync(body),
                  t('quiz.sections.created', { title }),
                )
              : run(
                  () => sectionMutations.update.mutateAsync({ sectionId: section.id, body }),
                  t('quiz.sections.updated', { title }),
                )
          }}
          onClose={() => setOpen(null)}
        />
      )}
      {open?.kind === 'removeSection' && (
        <ConfirmDialog
          title={t('quiz.sections.deleteTitle', { title: open.section.title })}
          confirmLabel={t('quiz.sections.deleteSubmit')}
          pendingLabel={t('common.deleting')}
          errorByStatus={{ 403: t('quiz.settings.forbidden') }}
          errorByCode={errorByCode}
          onConfirm={() =>
            run(
              () => sectionMutations.remove.mutateAsync(open.section.id),
              t('quiz.sections.deleted', { title: open.section.title }),
            )
          }
          onClose={() => setOpen(null)}
        >
          <p>
            {open.section.question_count > 0
              ? t('quiz.sections.deleteBody', {
                  count: formatNumber(open.section.question_count),
                })
              : t('quiz.sections.deleteBodyEmpty')}
          </p>
        </ConfirmDialog>
      )}
    </section>
  )
}
