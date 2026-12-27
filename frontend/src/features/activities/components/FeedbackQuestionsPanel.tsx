import { ChevronDown, ChevronUp, Pencil, Plus, Trash2 } from 'lucide-react'
import { useState } from 'react'
import { Link } from 'react-router'
import { useReturnToState } from '../../../components/layout/formPageNavigation.ts'
import { Button, buttonClassName } from '../../../components/ui/index.ts'
import { useI18n } from '../../../core/i18n/index.ts'
import { ConfirmDialog } from '../../courses/components/ConfirmDialog.tsx'
import { ErrorNotice } from '../../courses/components/Feedback.tsx'
import { DEFAULT_RATING_MAX, moveItem, questionNumbers } from '../feedback/guards.ts'
import type { Feedback, FeedbackQuestion } from '../feedback/types.ts'
import { useFeedbackQuestionMutations } from '../feedback/useFeedbackQueries.ts'
import { editFeedbackQuestionRoute, newFeedbackQuestionRoute } from '../utils/format.ts'

const MAX_NAME_LENGTH = 60

/** A prompt short enough to name a question in a button. */
function shortPrompt(prompt: string): string {
  const line = prompt.replace(/\s+/g, ' ')
  const characters = [...line]
  return characters.length <= MAX_NAME_LENGTH
    ? line
    : `${characters.slice(0, MAX_NAME_LENGTH - 1).join('')}…`
}

function QuestionMeta({ question }: { readonly question: FeedbackQuestion }) {
  const { t } = useI18n()
  const parts = [
    t(`activity.feedback.kind_${question.kind}`),
    ...(question.kind === 'rating'
      ? [t('activity.feedback.scaleMeta', { max: question.rating_max ?? DEFAULT_RATING_MAX })]
      : []),
    ...(question.required ? [t('activity.feedback.requiredMeta')] : []),
  ]
  return <p className="text-xs text-text-muted">{parts.join(' · ')}</p>
}

export interface FeedbackQuestionsPanelProps {
  readonly feedback: Feedback
  readonly courseId: string
}

/** The questions of a survey, to add, edit, reorder and delete. */
export function FeedbackQuestionsPanel({ feedback, courseId }: FeedbackQuestionsPanelProps) {
  const { t } = useI18n()
  const returnTo = useReturnToState()
  const activityId = feedback.activity.id
  const { reorder, remove } = useFeedbackQuestionMutations(activityId)
  const [deleting, setDeleting] = useState<FeedbackQuestion | null>(null)
  const { questions } = feedback
  const numbers = questionNumbers(questions)

  const move = (index: number, offset: -1 | 1) => {
    const ordered = moveItem(questions, index, offset)
    if (ordered !== null) {
      reorder.mutate(ordered)
    }
  }

  return (
    <section className="space-y-4 rounded-md border border-border bg-surface p-5 shadow-card">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <h2 className="font-display text-lg font-semibold text-foreground">
          {t('activity.feedback.tabQuestions')}
        </h2>
        <Link
          to={newFeedbackQuestionRoute(courseId, activityId)}
          state={returnTo}
          className={buttonClassName('primary', 'sm')}
        >
          <Plus className="h-4 w-4" aria-hidden="true" />
          <span>{t('activity.feedback.addQuestion')}</span>
        </Link>
      </div>

      {(feedback.response_count ?? 0) > 0 && (
        <p className="max-w-prose text-sm text-text-muted">
          {t('activity.feedback.answersLockNotice')}
        </p>
      )}

      {reorder.isError && <ErrorNotice message={t('activity.feedback.reorderFailed')} />}

      {questions.length === 0 ? (
        <p className="max-w-prose text-sm text-text-muted">
          {t('activity.feedback.emptyQuestions')}
        </p>
      ) : (
        <ol className="divide-y divide-border">
          {questions.map((question, index) => {
            const number = numbers.get(question.id)
            const prompt = shortPrompt(question.prompt)
            return (
              <li
                key={question.id}
                className="flex flex-col gap-3 py-4 first:pt-1 last:pb-1 sm:flex-row sm:items-start sm:justify-between"
              >
                <div className="min-w-0 space-y-1.5">
                  <h3
                    className={
                      number === undefined
                        ? 'text-sm wrap-anywhere whitespace-pre-line text-text-muted'
                        : 'text-sm font-semibold wrap-anywhere whitespace-pre-line text-foreground'
                    }
                  >
                    {number !== undefined && `${number}. `}
                    {question.prompt}
                  </h3>
                  <QuestionMeta question={question} />
                  {question.options.length > 0 && (
                    <ul className="list-disc space-y-0.5 ps-5 text-sm text-text-muted">
                      {question.options.map((option) => (
                        <li key={option.id} className="wrap-anywhere">
                          {option.label}
                        </li>
                      ))}
                    </ul>
                  )}
                </div>

                <div className="flex shrink-0 items-center gap-0.5">
                  <Button
                    variant="ghost"
                    size="sm"
                    disabled={index === 0 || reorder.isPending}
                    aria-label={t('activity.feedback.moveUp', { prompt })}
                    onClick={() => move(index, -1)}
                  >
                    <ChevronUp className="h-4 w-4" aria-hidden="true" />
                  </Button>
                  <Button
                    variant="ghost"
                    size="sm"
                    disabled={index === questions.length - 1 || reorder.isPending}
                    aria-label={t('activity.feedback.moveDown', { prompt })}
                    onClick={() => move(index, 1)}
                  >
                    <ChevronDown className="h-4 w-4" aria-hidden="true" />
                  </Button>
                  <Link
                    to={editFeedbackQuestionRoute(courseId, activityId, question.id)}
                    state={returnTo}
                    aria-label={t('activity.feedback.editQuestion', { prompt })}
                    className={buttonClassName('ghost', 'sm')}
                  >
                    <Pencil className="h-4 w-4" aria-hidden="true" />
                  </Link>
                  <Button
                    variant="ghost-danger"
                    size="sm"
                    aria-label={t('activity.feedback.deleteQuestion', { prompt })}
                    onClick={() => setDeleting(question)}
                  >
                    <Trash2 className="h-4 w-4" aria-hidden="true" />
                  </Button>
                </div>
              </li>
            )
          })}
        </ol>
      )}

      {deleting !== null && (
        <ConfirmDialog
          title={t('activity.feedback.deleteQuestionTitle')}
          confirmLabel={t('activity.feedback.deleteQuestionTitle')}
          pendingLabel={t('common.deleting')}
          errorByStatus={{ 403: t('activity.feedback.questionForbidden') }}
          errorByCode={{
            feedback_question_has_answers: t('activity.feedback.errQuestionAnswered'),
          }}
          onConfirm={async () => {
            await remove.mutateAsync(deleting.id)
          }}
          onClose={() => setDeleting(null)}
        >
          <p>{t('activity.feedback.deleteQuestionBody')}</p>
          <p className="font-medium wrap-anywhere">{shortPrompt(deleting.prompt)}</p>
        </ConfirmDialog>
      )}
    </section>
  )
}
