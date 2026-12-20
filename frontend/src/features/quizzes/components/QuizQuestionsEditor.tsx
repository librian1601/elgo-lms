import { ArrowDown, ArrowUp, Plus, X } from 'lucide-react'
import { useId, useState } from 'react'
import { ApiError } from '../../../api/types.ts'
import { Button, Input } from '../../../components/ui/index.ts'
import { SafeContent } from '../../../components/ui/SafeContent.tsx'
import { useI18n } from '../../../core/i18n/index.ts'
import { formatScore } from '../../activities/utils/format.ts'
import { ErrorNotice } from '../../courses/components/Feedback.tsx'
import { toFormError } from '../../courses/utils/format.ts'
import { useQuizMutations } from '../hooks/useQuizQueries.ts'
import type { Question, QuizDetail, QuizQuestion } from '../types.ts'
import { getQuestionKindLabel, MAX_POINTS, parsePoints } from '../utils/format.ts'
import { correctOptionIdSet } from '../utils/questionImport.ts'
import { QuestionOptionsPreview } from './QuestionOptionsPreview.tsx'
import { QuestionPickerDialog } from './QuestionPickerDialog.tsx'

/** The server's limit on the questions of one quiz. */
const MAX_QUESTIONS = 500

interface Entry {
  readonly question: Question
  readonly points: string
}

function entriesOf(questions: readonly QuizQuestion[]): readonly Entry[] {
  return [...questions]
    .sort((a, b) => a.position - b.position)
    .map((item) => ({ question: item.question, points: String(item.points) }))
}

function move<T>(items: readonly T[], from: number, to: number): readonly T[] {
  const next = [...items]
  const [item] = next.splice(from, 1)
  if (item === undefined) {
    return items
  }
  next.splice(to, 0, item)
  return next
}

export interface QuizQuestionsEditorProps {
  readonly quiz: QuizDetail
  readonly questions: readonly QuizQuestion[]
  readonly courseId: string
}

/** Which bank questions the quiz asks, in which order, for how many points. */
export function QuizQuestionsEditor({ quiz, questions, courseId }: QuizQuestionsEditorProps) {
  const { t, locale, formatNumber } = useI18n()
  const formId = useId()
  const { setQuestions } = useQuizMutations(quiz.id, courseId)
  // Null while the list on screen is the saved one.
  const [draft, setDraft] = useState<readonly Entry[] | null>(null)
  const [invalid, setInvalid] = useState<ReadonlySet<string>>(new Set())
  const [error, setError] = useState<string | null>(null)
  const [locked, setLocked] = useState(false)
  const [picking, setPicking] = useState(false)
  const [saved, setSaved] = useState(false)
  const entries = draft ?? entriesOf(questions)
  const dirty = draft !== null
  const total = entries.reduce((sum, entry) => sum + (parsePoints(entry.points) ?? 0), 0)

  const change = (next: readonly Entry[]) => {
    setDraft(next)
    setSaved(false)
  }

  const save = async () => {
    setError(null)
    const wrong = new Set(
      entries
        .filter((entry) => parsePoints(entry.points) === null)
        .map((entry) => entry.question.id),
    )
    setInvalid(wrong)
    if (wrong.size > 0) {
      setError(t('quiz.editor.checkPoints'))
      document
        .querySelector<HTMLElement>(`#${CSS.escape(formId)} [aria-invalid="true"]`)
        ?.focus()
      return
    }
    try {
      await setQuestions.mutateAsync({
        questions: entries.map((entry) => ({
          question_id: entry.question.id,
          points: parsePoints(entry.points) ?? entry.question.default_points,
        })),
      })
      setDraft(null)
      setSaved(true)
    } catch (cause: unknown) {
      if (cause instanceof ApiError && cause.code === 'quiz_has_attempts') {
        setLocked(true)
        setDraft(null)
        return
      }
      setError(
        toFormError(
          cause,
          { 403: t('quiz.settings.forbidden') },
          {
            quiz_has_attempts: t('quiz.editor.lockedMessage'),
            question_removed: t('quiz.editor.questionRemoved'),
          },
          locale,
        ).message,
      )
    }
  }

  const minPointStr = formatScore(0.01, locale)

  return (
    <section
      aria-labelledby="quiz-questions-heading"
      className="space-y-4 border-t border-border pt-6"
    >
      <div className="flex flex-wrap items-end justify-between gap-3">
        <div>
          <h2
            id="quiz-questions-heading"
            className="font-display text-xl font-semibold text-foreground"
          >
            {t('quiz.editor.title')}
          </h2>
          <p className="text-sm text-text-muted tabular-nums">
            {t('quiz.editor.summary', {
              count: formatNumber(entries.length),
              points: formatScore(total, locale),
              maxScore: formatScore(quiz.max_score, locale),
            })}
          </p>
        </div>
        {!locked && (
          <Button
            onClick={() => setPicking(true)}
            disabled={entries.length >= MAX_QUESTIONS || setQuestions.isPending}
          >
            <Plus className="h-4 w-4" aria-hidden="true" />
            <span>{t('quiz.editor.addFromBank')}</span>
          </Button>
        )}
      </div>

      {locked && (
        <p
          role="alert"
          className="border-s-2 border-warning bg-surface-muted px-4 py-3 text-sm text-foreground"
        >
          {t('quiz.editor.lockedMessage')}
        </p>
      )}
      {error !== null && <ErrorNotice message={error} />}
      {saved && (
        <p role="status" className="text-sm font-medium text-success-foreground">
          {t('quiz.editor.savedNotice')}
        </p>
      )}

      {entries.length === 0 ? (
        <p className="border-y border-border py-8 text-center text-sm text-text-muted">
          {t('quiz.editor.empty')}
        </p>
      ) : (
        <ol id={formId} className="divide-y divide-border border-y border-border">
          {entries.map((entry, index) => {
            const number = index + 1
            const bad = invalid.has(entry.question.id)
            return (
              <li
                key={entry.question.id}
                className="grid gap-3 py-4 sm:grid-cols-[2rem_minmax(0,1fr)_7rem_auto] sm:items-start"
              >
                <span className="pt-1 font-mono text-sm text-text-muted tabular-nums">
                  {number}.
                </span>
                <div className="min-w-0 space-y-1">
                  <SafeContent
                    content={entry.question.prompt}
                    format="markdown"
                    className="line-clamp-3 text-sm [&_img]:max-h-20"
                  />
                  {entry.question.payload.options !== undefined &&
                    entry.question.payload.options.length > 0 && (
                      <QuestionOptionsPreview
                        options={entry.question.payload.options}
                        correctIds={correctOptionIdSet(entry.question)}
                      />
                    )}
                  <p className="text-xs text-text-muted">
                    {getQuestionKindLabel(entry.question.kind, locale)}
                  </p>
                </div>
                <Input
                  aria-label={t('quiz.editor.pointsAria', { number })}
                  name={`points-${entry.question.id}`}
                  inputMode="decimal"
                  mono
                  value={entry.points}
                  disabled={locked}
                  onChange={(event) => {
                    change(
                      entries.map((item, at) =>
                        at === index ? { ...item, points: event.target.value } : item,
                      ),
                    )
                  }}
                  error={bad ? `${minPointStr}–${formatScore(MAX_POINTS, locale)}` : undefined}
                  autoComplete="off"
                />
                {!locked && (
                  <div className="flex gap-1 sm:pt-0.5">
                    <Button
                      variant="ghost"
                      size="sm"
                      aria-label={t('quiz.editor.moveUpAria', { number })}
                      title={t('quiz.editor.moveUp')}
                      disabled={index === 0}
                      onClick={() => change(move(entries, index, index - 1))}
                    >
                      <ArrowUp className="h-3.5 w-3.5" aria-hidden="true" />
                    </Button>
                    <Button
                      variant="ghost"
                      size="sm"
                      aria-label={t('quiz.editor.moveDownAria', { number })}
                      title={t('quiz.editor.moveDown')}
                      disabled={index === entries.length - 1}
                      onClick={() => change(move(entries, index, index + 1))}
                    >
                      <ArrowDown className="h-3.5 w-3.5" aria-hidden="true" />
                    </Button>
                    <Button
                      variant="ghost-danger"
                      size="sm"
                      aria-label={t('quiz.editor.removeAria', { number })}
                      title={t('quiz.editor.remove')}
                      onClick={() => change(entries.filter((_, at) => at !== index))}
                    >
                      <X className="h-3.5 w-3.5" aria-hidden="true" />
                    </Button>
                  </div>
                )}
              </li>
            )
          })}
        </ol>
      )}

      {dirty && !locked && (
        <div className="flex flex-wrap items-center gap-3">
          <Button variant="primary" loading={setQuestions.isPending} onClick={() => void save()}>
            {setQuestions.isPending ? t('common.saving') : t('quiz.editor.saveQuestions')}
          </Button>
          <Button
            variant="ghost"
            disabled={setQuestions.isPending}
            onClick={() => {
              setDraft(null)
              setInvalid(new Set())
              setError(null)
            }}
          >
            {t('quiz.editor.discardChanges')}
          </Button>
          <p className="text-sm text-text-muted">{t('quiz.editor.unsavedNote')}</p>
        </div>
      )}

      {picking && (
        <QuestionPickerDialog
          courseId={courseId}
          included={new Set(entries.map((entry) => entry.question.id))}
          onAdd={(picked) =>
            change([
              ...entries,
              ...picked
                .slice(0, MAX_QUESTIONS - entries.length)
                .map((question) => ({ question, points: String(question.default_points) })),
            ])
          }
          onClose={() => setPicking(false)}
        />
      )}
    </section>
  )
}
