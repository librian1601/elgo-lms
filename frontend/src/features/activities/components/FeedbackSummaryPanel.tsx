import { useState } from 'react'
import { Button } from '../../../components/ui/index.ts'
import { useI18n } from '../../../core/i18n/index.ts'
import { ErrorNotice } from '../../courses/components/Feedback.tsx'
import { toFormError } from '../../courses/utils/format.ts'
import { computeChoicePercent } from '../choice/guards.ts'
import { summaryBars } from '../feedback/guards.ts'
import type { FeedbackQuestionSummary } from '../feedback/types.ts'
import { useFeedbackSummaryQuery } from '../feedback/useFeedbackQueries.ts'
import { formatScore } from '../utils/format.ts'

const TEXTS_SHOWN = 5

function DistributionBars({ summary }: { readonly summary: FeedbackQuestionSummary }) {
  const { t } = useI18n()
  return (
    <ul className="space-y-3">
      {summaryBars(summary).map((bar) => {
        const percent = computeChoicePercent(bar.count, summary.answer_count)
        return (
          <li key={bar.key} className="space-y-1.5">
            <div className="flex items-baseline justify-between gap-3 text-sm">
              <span className="min-w-0 wrap-anywhere text-foreground">{bar.label}</span>
              <span className="shrink-0 font-mono text-xs tabular-nums text-text-muted">
                {t('activity.feedback.barCount', { count: bar.count, percent })}
              </span>
            </div>
            <div
              role="progressbar"
              aria-valuenow={percent}
              aria-valuemin={0}
              aria-valuemax={100}
              aria-label={bar.label}
              className="h-2.5 w-full overflow-hidden rounded-full bg-surface-muted"
            >
              <div
                className="h-full rounded-full bg-activity-feedback-fg transition-[width] duration-300 motion-reduce:transition-none"
                style={{ width: `${percent}%` }}
              />
            </div>
          </li>
        )
      })}
    </ul>
  )
}

function TextAnswers({
  texts,
  total,
  canExport,
}: {
  readonly texts: readonly string[]
  readonly total: number
  readonly canExport: boolean
}) {
  const { t } = useI18n()
  const [expanded, setExpanded] = useState(false)
  const shown = expanded ? texts : texts.slice(0, TEXTS_SHOWN)

  return (
    <div className="space-y-2">
      <ul className="max-w-prose divide-y divide-border">
        {shown.map((text, index) => (
          // Answers carry no id: naming one would tell which response it belongs to.
          <li
            key={index}
            className="py-2.5 text-sm wrap-anywhere whitespace-pre-line text-foreground first:pt-0"
          >
            {text}
          </li>
        ))}
      </ul>
      {expanded && total > texts.length && (
        <p className="text-xs text-text-muted">
          {t(
            canExport
              ? 'activity.feedback.textsTruncated'
              : 'activity.feedback.textsTruncatedShared',
            { shown: texts.length, total },
          )}
        </p>
      )}
      {texts.length > TEXTS_SHOWN && (
        <Button
          variant="ghost"
          size="sm"
          className="-ms-2.5"
          aria-expanded={expanded}
          onClick={() => setExpanded((open) => !open)}
        >
          {expanded
            ? t('activity.feedback.textsShowLess')
            : t('activity.feedback.textsShowAll', { count: texts.length })}
        </Button>
      )}
    </div>
  )
}

function QuestionSummary({
  summary,
  number,
  canExport,
}: {
  readonly summary: FeedbackQuestionSummary
  readonly number: number
  readonly canExport: boolean
}) {
  const { t, locale } = useI18n()
  return (
    <li className="space-y-3 py-5 first:pt-0 last:pb-0">
      <div className="flex flex-wrap items-baseline justify-between gap-x-4 gap-y-1">
        <h3 className="min-w-0 text-sm font-semibold wrap-anywhere whitespace-pre-line text-foreground">
          {number}. {summary.prompt}
        </h3>
        <span className="font-mono text-xs tabular-nums text-text-muted">
          {summary.answer_count === 1
            ? t('activity.feedback.answerCountOne')
            : t('activity.feedback.answerCount', { count: summary.answer_count })}
        </span>
      </div>

      {summary.answer_count === 0 ? (
        <p className="text-sm text-text-muted">{t('activity.feedback.noAnswers')}</p>
      ) : (
        <>
          {summary.average_rating !== undefined && (
            <p className="flex items-baseline gap-2 text-sm text-text-muted">
              <span>{t('activity.feedback.averageLabel')}</span>
              <span className="font-display text-2xl font-semibold tabular-nums text-foreground">
                {formatScore(summary.average_rating, locale)}
              </span>
              <span>
                {t('activity.feedback.averageOutOf', { max: summary.ratings?.length ?? 0 })}
              </span>
            </p>
          )}
          {summary.texts !== undefined ? (
            <TextAnswers texts={summary.texts} total={summary.answer_count} canExport={canExport} />
          ) : (
            <DistributionBars summary={summary} />
          )}
        </>
      )}
    </li>
  )
}

export interface FeedbackSummaryPanelProps {
  readonly activityId: string
  readonly canExport: boolean
}

/** Counts, distributions and averages; never who answered what. */
export function FeedbackSummaryPanel({ activityId, canExport }: FeedbackSummaryPanelProps) {
  const { t, locale } = useI18n()
  const query = useFeedbackSummaryQuery(activityId)

  if (query.isPending) {
    return (
      <p role="status" aria-live="polite" className="text-sm text-text-muted">
        {t('activity.feedback.summaryLoading')}
      </p>
    )
  }
  if (query.isError) {
    return (
      <ErrorNotice
        message={toFormError(query.error, undefined, undefined, locale).message}
        onRetry={() => void query.refetch()}
      />
    )
  }

  const summary = query.data
  return (
    <section className="space-y-5 rounded-md border border-border bg-surface p-5 shadow-card">
      <div className="flex flex-wrap items-baseline justify-between gap-2">
        <h2 className="font-display text-lg font-semibold text-foreground">
          {t('activity.feedback.summaryHeading')}
        </h2>
        <span className="font-mono text-xs tabular-nums text-text-muted">
          {summary.response_count === 1
            ? t('activity.feedback.responseCountOne')
            : t('activity.feedback.responseCount', { count: summary.response_count })}
        </span>
      </div>
      {summary.response_count === 0 ? (
        <p className="text-sm text-text-muted">{t('activity.feedback.summaryEmpty')}</p>
      ) : (
        <ol className="divide-y divide-border">
          {summary.questions.map((question, index) => (
            <QuestionSummary
              key={question.question_id}
              summary={question}
              number={index + 1}
              canExport={canExport}
            />
          ))}
        </ol>
      )}
    </section>
  )
}
