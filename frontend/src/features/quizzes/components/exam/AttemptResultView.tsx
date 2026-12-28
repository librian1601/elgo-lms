import { ArrowLeft } from 'lucide-react'
import { Link } from 'react-router'
import { buttonClassName, StatusIndicator } from '../../../../components/ui/index.ts'
import { SafeContent } from '../../../../components/ui/SafeContent.tsx'
import { useI18n } from '../../../../core/i18n/index.ts'
import { formatDateTime, formatScore } from '../../../activities/utils/format.ts'
import type { LockReason } from '../../offline/examSession.ts'
import type { Attempt, QuizDetail } from '../../types.ts'
import {
  getAttemptStatusMeta,
  getQuestionKindLabel,
  getSubmitReasonLabel,
} from '../../utils/format.ts'
import { sectionTitleOf, shortSectionTitle } from '../../utils/quizSections.ts'
import { AnswerKeyText, AnswerText, ResponseOutcome } from '../AnswerSummary.tsx'
import { PassStatus, SectionScoresTable } from '../SectionScores.tsx'

export interface AttemptResultViewProps {
  readonly attempt: Attempt
  readonly quiz: QuizDetail | undefined
  readonly title: string | null
  /** Why the exam closed while open in this tab, if it did. */
  readonly lock: LockReason | null
  readonly backTo: string
}

/** The end of an attempt: the score and review when the quiz shows them. */
export function AttemptResultView({ attempt, quiz, title, lock, backTo }: AttemptResultViewProps) {
  const { t, locale } = useI18n()
  const status = getAttemptStatusMeta(attempt.status, locale)
  const responses = new Map(attempt.responses.map((response) => [response.question_id, response]))
  const visible = attempt.results_visible

  const endedNotice: Readonly<Record<LockReason, string>> = {
    time_expired: t('exam.result.endedTimeExpired'),
    instructor: t('exam.result.endedInstructor'),
    submitted: t('exam.result.endedSubmitted'),
    closed: t('exam.result.endedClosed'),
    deleted: t('exam.lock.deletedTitle'),
  }
  const notice = lock !== null ? endedNotice[lock] : null

  const hiddenResultsText =
    quiz?.show_results_mode === 'after_close' && quiz.close_at !== undefined
      ? t('exam.result.hiddenAfterClose', { date: formatDateTime(quiz.close_at, locale) })
      : quiz?.show_results_mode === 'never'
        ? t('exam.result.hiddenNever')
        : t('exam.result.hiddenDefault')

  return (
    <article className="space-y-8" data-attempt-status={attempt.status}>
      <div className="space-y-4">
        <Link to={backTo} className={buttonClassName('ghost', 'sm', '-ms-2.5')}>
          <ArrowLeft className="h-3.5 w-3.5" aria-hidden="true" />
          <span>{t('exam.backToQuiz')}</span>
        </Link>
        <header className="space-y-2">
          <h1 className="font-display text-3xl leading-tight font-medium tracking-tight wrap-anywhere text-foreground">
            {title ?? t('exam.result.defaultTitle')}
          </h1>
          <p className="flex flex-wrap items-center gap-x-4 gap-y-1 text-sm text-text-muted">
            <span>{t('quiz.attemptOrdinal', { number: attempt.attempt_number })}</span>
            <StatusIndicator label={status.label} tone={status.tone} />
            {attempt.submit_reason !== undefined && (
              <span>{getSubmitReasonLabel(attempt.submit_reason, locale)}</span>
            )}
            {attempt.submitted_at !== undefined && (
              <span className="tabular-nums">{formatDateTime(attempt.submitted_at, locale)}</span>
            )}
          </p>
        </header>
      </div>

      {notice !== null && (
        <p
          role="status"
          className="border-s-2 border-warning bg-surface-muted px-4 py-3 text-sm text-foreground"
        >
          {notice}
        </p>
      )}

      <section
        aria-labelledby="score-heading"
        className="space-y-2 rounded-md border border-border bg-surface p-6 shadow-card"
      >
        <h2 id="score-heading" className="text-sm text-text-muted">
          {t('exam.result.scoreTitle')}
        </h2>
        {!visible ? (
          <p className="max-w-prose text-base text-foreground">
            {t('exam.result.submittedHiddenPrefix')} {hiddenResultsText}
          </p>
        ) : attempt.score !== undefined ? (
          <>
            <p className="font-mono text-foreground tabular-nums" data-score={attempt.score}>
              <span className="text-5xl font-medium">{formatScore(attempt.score, locale)}</span>
              <span className="text-2xl text-text-muted">
                {' '}
                / {formatScore(attempt.max_score, locale)}
              </span>
            </p>
            <PassStatus passed={attempt.passed} variant="badge" />
          </>
        ) : (
          <p className="max-w-prose text-base text-foreground">{t('exam.result.awaitingEssay')}</p>
        )}
      </section>

      {visible && attempt.section_scores.length > 0 && (
        <section aria-labelledby="section-scores-heading" className="space-y-3">
          <h2
            id="section-scores-heading"
            className="font-display text-xl font-semibold text-foreground"
          >
            {t('quiz.sections.scoresTitle')}
          </h2>
          <SectionScoresTable scores={attempt.section_scores} />
        </section>
      )}

      {visible && (
        <section aria-labelledby="review-heading" className="space-y-3">
          <h2 id="review-heading" className="font-display text-xl font-semibold text-foreground">
            {t('exam.result.reviewTitle')}
          </h2>
          <ol className="divide-y divide-border rounded-md border border-border bg-surface shadow-card">
            {attempt.questions.map((question, index) => {
              const response = responses.get(question.question_id)
              const sectionTitle = sectionTitleOf(question)
              return (
                <li key={question.question_id} className="space-y-4 p-6">
                  <div className="flex flex-wrap items-baseline justify-between gap-x-4 gap-y-1">
                    <h3 className="font-display text-lg font-medium text-foreground">
                      {t('quiz.questionNumber', { number: index + 1 })}
                      <span className="ms-3 font-sans text-xs font-normal text-text-muted">
                        {sectionTitle !== null && `${shortSectionTitle(sectionTitle)} · `}
                        {getQuestionKindLabel(question.kind, locale)}
                      </span>
                    </h3>
                    <p className="font-mono text-sm text-foreground tabular-nums">
                      {response?.points_awarded !== undefined
                        ? formatScore(response.points_awarded, locale)
                        : '–'}
                      <span className="text-text-muted">
                        {' '}
                        / {formatScore(question.points, locale)} {t('quiz.pointsUnit')}
                      </span>
                    </p>
                  </div>
                  <SafeContent content={question.prompt} format="markdown" />
                  <dl className="grid gap-x-6 gap-y-3 text-sm sm:grid-cols-[9rem_minmax(0,1fr)]">
                    <dt className="text-text-muted">{t('exam.result.yourAnswer')}</dt>
                    <dd className="min-w-0">
                      <AnswerText question={question} answer={response?.answer_payload} />
                    </dd>
                    <dt className="text-text-muted">{t('quiz.review.outcome')}</dt>
                    <dd>
                      <ResponseOutcome question={question} response={response} />
                    </dd>
                    {question.answer_key !== undefined && question.kind !== 'essay' && (
                      <>
                        <dt className="text-text-muted">{t('quiz.review.answerKey')}</dt>
                        <dd className="min-w-0">
                          <AnswerKeyText
                            question={question}
                            answerKey={question.answer_key}
                            answer={response?.answer_payload}
                          />
                        </dd>
                      </>
                    )}
                    {question.answer_key?.explanation !== undefined &&
                      question.answer_key.explanation.trim() !== '' && (
                        <>
                          <dt className="text-text-muted">{t('quiz.review.explanation')}</dt>
                          <dd className="min-w-0">
                            <SafeContent
                              content={question.answer_key.explanation}
                              format="markdown"
                              className="text-sm"
                            />
                          </dd>
                        </>
                      )}
                    {response?.feedback !== undefined && response.feedback.trim() !== '' && (
                      <>
                        <dt className="text-text-muted">{t('gradebook.student.feedback')}</dt>
                        <dd className="min-w-0">
                          <SafeContent
                            content={response.feedback}
                            format="text"
                            className="text-base"
                          />
                        </dd>
                      </>
                    )}
                  </dl>
                </li>
              )
            })}
          </ol>
        </section>
      )}
    </article>
  )
}
