import { Fragment, useState } from 'react'
import {
  Button,
  Table,
  TableBody,
  TableCell,
  TableEmpty,
  TableHead,
  TableHeaderCell,
  TableRow,
} from '../../../components/ui/index.ts'
import { useI18n } from '../../../core/i18n/index.ts'
import { ErrorNotice } from '../../courses/components/Feedback.tsx'
import { Pagination } from '../../courses/components/Pagination.tsx'
import { toFormError } from '../../courses/utils/format.ts'
import { answerText } from '../feedback/guards.ts'
import type { FeedbackQuestion, FeedbackSubmission } from '../feedback/types.ts'
import { useFeedbackSubmissionsQuery } from '../feedback/useFeedbackQueries.ts'
import { formatDateTime } from '../utils/format.ts'

const PAGE_SIZE = 20

interface ResponseRowProps {
  readonly submission: FeedbackSubmission
  readonly number: number
  readonly anonymous: boolean
  readonly questions: readonly FeedbackQuestion[]
}

function ResponseRow({ submission, number, anonymous, questions }: ResponseRowProps) {
  const { t, locale } = useI18n()
  const [expanded, setExpanded] = useState(false)
  const detailId = `feedback-response-${submission.id}`
  const name = anonymous
    ? t('activity.feedback.responseNumber', { number })
    : (submission.respondent?.full_name ?? t('activity.feedback.respondentGone'))
  const rows = questions.map((question) => ({
    question,
    text: answerText(question, submission.answers),
  }))

  return (
    <Fragment>
      <TableRow>
        <TableCell>
          <p className="font-medium text-foreground">{name}</p>
          {!anonymous && submission.respondent?.email !== undefined && (
            <p className="text-xs text-text-muted">{submission.respondent.email}</p>
          )}
        </TableCell>
        {!anonymous && (
          <TableCell mono>
            {submission.submitted_at !== null
              ? formatDateTime(submission.submitted_at, locale)
              : '–'}
          </TableCell>
        )}
        <TableCell mono>
          {t('activity.feedback.answeredOf', {
            answered: rows.filter((row) => row.text !== null).length,
            total: rows.length,
          })}
        </TableCell>
        <TableCell className="text-end">
          <Button
            variant="ghost"
            size="sm"
            aria-expanded={expanded}
            aria-controls={expanded ? detailId : undefined}
            aria-label={`${
              expanded ? t('activity.feedback.hideAnswers') : t('activity.feedback.showAnswers')
            }: ${name}`}
            onClick={() => setExpanded((open) => !open)}
          >
            {expanded ? t('activity.feedback.hideAnswers') : t('activity.feedback.showAnswers')}
          </Button>
        </TableCell>
      </TableRow>
      {expanded && (
        <tr id={detailId}>
          <td colSpan={anonymous ? 3 : 4} className="bg-bg px-4 py-4">
            <dl
              aria-label={t('activity.feedback.answersOf', { name })}
              className="max-w-prose space-y-3 text-sm"
            >
              {rows.map(({ question, text }, index) => (
                <div key={question.id} className="space-y-0.5">
                  <dt className="wrap-anywhere whitespace-pre-line text-text-muted">
                    {index + 1}. {question.prompt}
                  </dt>
                  <dd
                    className={
                      text === null
                        ? 'text-text-muted italic'
                        : 'wrap-anywhere whitespace-pre-line text-foreground'
                    }
                  >
                    {text ?? t('activity.feedback.notAnswered')}
                  </dd>
                </div>
              ))}
            </dl>
          </td>
        </tr>
      )}
    </Fragment>
  )
}

export interface FeedbackResponsesPanelProps {
  readonly activityId: string
  readonly questions: readonly FeedbackQuestion[]
}

/** Every response, one row each. An anonymous survey has neither names nor times. */
export function FeedbackResponsesPanel({ activityId, questions }: FeedbackResponsesPanelProps) {
  const { t, locale } = useI18n()
  const [page, setPage] = useState(1)
  const query = useFeedbackSubmissionsQuery(activityId, {
    limit: PAGE_SIZE,
    offset: (page - 1) * PAGE_SIZE,
  })

  if (query.isPending) {
    return (
      <p role="status" aria-live="polite" className="text-sm text-text-muted">
        {t('activity.feedback.responsesLoading')}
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

  const { items, total, offset, anonymous } = query.data
  const asked = questions.filter((question) => question.kind !== 'label')

  return (
    <section className="space-y-4 rounded-md border border-border bg-surface p-5 shadow-card">
      <div className="space-y-1">
        <h2 className="font-display text-lg font-semibold text-foreground">
          {t('activity.feedback.responsesHeading')}
        </h2>
        {anonymous && (
          <p className="max-w-prose text-sm text-text-muted">
            {t('activity.feedback.responsesAnonymousNotice')}
          </p>
        )}
      </div>

      <Table>
        <TableHead>
          <tr>
            <TableHeaderCell>
              {anonymous
                ? t('activity.feedback.colResponse')
                : t('activity.feedback.colRespondent')}
            </TableHeaderCell>
            {!anonymous && (
              <TableHeaderCell>{t('activity.feedback.colSubmittedAt')}</TableHeaderCell>
            )}
            <TableHeaderCell>{t('activity.feedback.colAnswered')}</TableHeaderCell>
            <TableHeaderCell className="text-end">
              {t('activity.feedback.colDetail')}
            </TableHeaderCell>
          </tr>
        </TableHead>
        <TableBody>
          {items.length === 0 ? (
            <TableEmpty
              colSpan={anonymous ? 3 : 4}
              message={t('activity.feedback.responsesEmpty')}
            />
          ) : (
            items.map((submission, index) => (
              <ResponseRow
                key={submission.id}
                submission={submission}
                number={offset + index + 1}
                anonymous={anonymous}
                questions={asked}
              />
            ))
          )}
        </TableBody>
      </Table>

      <Pagination
        page={page}
        pageSize={PAGE_SIZE}
        total={total}
        busy={query.isPlaceholderData}
        onPageChange={setPage}
      />
    </section>
  )
}
