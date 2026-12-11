import { StatusIndicator } from '../../../components/ui/index.ts'
import type { StatusTone } from '../../../components/ui/index.ts'
import { SafeContent } from '../../../components/ui/SafeContent.tsx'
import { useI18n } from '../../../core/i18n/index.ts'
import type {
  AnswerPayload,
  AttemptQuestion,
  AttemptResponse,
  QuestionOption,
  QuestionPayload,
} from '../types.ts'
import { isAnswered, optionLetter } from '../utils/format.ts'

function OptionLine({
  options,
  id,
}: {
  readonly options: readonly QuestionOption[]
  readonly id: string
}) {
  const { t } = useI18n()
  const index = options.findIndex((option) => option.id === id)
  const option = options[index]
  if (option === undefined) {
    return <p className="text-sm text-text-muted">{t('quiz.answer.optionUnavailable')}</p>
  }
  return (
    <div className="flex items-start gap-2">
      <span aria-hidden="true" className="w-5 shrink-0 pt-0.5 font-mono text-sm text-text-muted">
        {optionLetter(index)}
      </span>
      <SafeContent content={option.text} format="markdown" className="min-w-0 flex-1 text-base" />
    </div>
  )
}

function OptionList({
  options,
  ids,
}: {
  readonly options: readonly QuestionOption[]
  readonly ids: readonly string[]
}) {
  // In the order the student saw the options.
  const chosen = options.filter((option) => ids.includes(option.id))
  return (
    <ul className="space-y-1.5">
      {chosen.map((option) => (
        <li key={option.id}>
          <OptionLine options={options} id={option.id} />
        </li>
      ))}
    </ul>
  )
}

/** A student's answer, written out for reading. */
export function AnswerText({
  question,
  answer,
}: {
  readonly question: AttemptQuestion
  readonly answer: AnswerPayload | undefined
}) {
  const { t } = useI18n()
  if (answer === undefined || !isAnswered(answer)) {
    return <p className="text-sm text-text-muted">{t('quiz.answer.unanswered')}</p>
  }
  const options = question.options ?? []
  switch (question.kind) {
    case 'mcq':
      return answer.option_id !== undefined ? (
        <OptionLine options={options} id={answer.option_id} />
      ) : null
    case 'multi_select':
      return <OptionList options={options} ids={answer.option_ids ?? []} />
    case 'true_false':
      return (
        <p className="text-base text-foreground">
          {answer.value === true ? t('quiz.true') : t('quiz.false')}
        </p>
      )
    case 'short_answer':
    case 'essay':
      return <SafeContent content={answer.text ?? ''} format="text" className="text-base" />
  }
}

/** The answer key of a question, as far as the server revealed it. */
export function AnswerKeyText({
  question,
  answerKey,
}: {
  readonly question: AttemptQuestion
  readonly answerKey: QuestionPayload
}) {
  const { t } = useI18n()
  const options = question.options ?? []
  switch (question.kind) {
    case 'mcq':
      return answerKey.correct_option_id !== undefined ? (
        <OptionLine options={options} id={answerKey.correct_option_id} />
      ) : null
    case 'multi_select':
      return (
        <div className="space-y-1.5">
          <OptionList options={options} ids={answerKey.correct_option_ids ?? []} />
          <p className="text-xs text-text-muted">
            {answerKey.scoring === 'partial'
              ? t('quiz.answer.partialScoringHint')
              : t('quiz.answer.allOrNothingHint')}
          </p>
        </div>
      )
    case 'true_false':
      return answerKey.correct_answer === undefined ? null : (
        <p className="text-base text-foreground">
          {answerKey.correct_answer ? t('quiz.true') : t('quiz.false')}
        </p>
      )
    case 'short_answer':
      return (
        <div className="space-y-1">
          <ul className="space-y-0.5 text-base text-foreground">
            {(answerKey.accepted_answers ?? []).map((accepted) => (
              <li key={accepted} className="wrap-anywhere">
                {accepted}
              </li>
            ))}
          </ul>
          <p className="text-xs text-text-muted">
            {answerKey.case_sensitive === true
              ? t('quiz.answer.caseSensitive')
              : t('quiz.answer.caseInsensitive')}
          </p>
        </div>
      )
    case 'essay':
      return null
  }
}

/** How a graded answer did, as quiet text. */
export function ResponseOutcome({
  question,
  response,
}: {
  readonly question: AttemptQuestion
  readonly response: AttemptResponse | undefined
}) {
  const { t } = useI18n()
  let label: string
  let tone: StatusTone
  if (question.kind === 'essay') {
    if (response === undefined || !isAnswered(response.answer_payload)) {
      label = t('quiz.outcome.unanswered')
      tone = 'neutral'
    } else if (response.points_awarded === undefined) {
      label = t('quiz.outcome.awaitingEssay')
      tone = 'warning'
    } else {
      label = t('quiz.outcome.graded')
      tone = 'success'
    }
  } else if (response?.is_correct === true) {
    label = t('quiz.outcome.correct')
    tone = 'success'
  } else if (response === undefined || !isAnswered(response.answer_payload)) {
    label = t('quiz.outcome.unanswered')
    tone = 'neutral'
  } else if (response.points_awarded !== undefined && response.points_awarded > 0) {
    label = t('quiz.outcome.partial')
    tone = 'warning'
  } else {
    label = t('quiz.outcome.incorrect')
    tone = 'danger'
  }
  return <StatusIndicator label={label} tone={tone} />
}
