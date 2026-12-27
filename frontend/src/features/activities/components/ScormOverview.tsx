import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeaderCell,
  TableRow,
} from '../../../components/ui/index.ts'
import type { ReactNode } from 'react'
import { useI18n } from '../../../core/i18n/index.ts'
import { useNow } from '../hooks/useNow.ts'
import { formatDuration, progressOf, scormStartBlocker } from '../scorm/scormLogic.ts'
import type { ScormDetail } from '../scorm/types.ts'
import { formatDateTime, formatScore } from '../utils/format.ts'
import { LessonNotice } from './LessonNotice.tsx'
import { ScormProgressStatus } from './ScormProgress.tsx'

function AttemptHistory({ detail }: { readonly detail: ScormDetail }) {
  const { t, locale } = useI18n()
  return (
    <div className="space-y-3">
      <h3 className="text-sm font-semibold text-foreground">{t('activity.scorm.historyHeading')}</h3>
      <Table>
        <TableHead>
          <tr>
            <TableHeaderCell>{t('activity.scorm.colAttempt')}</TableHeaderCell>
            <TableHeaderCell>{t('activity.scorm.colStatus')}</TableHeaderCell>
            <TableHeaderCell>{t('activity.scorm.colScore')}</TableHeaderCell>
            <TableHeaderCell>{t('activity.scorm.colTime')}</TableHeaderCell>
            <TableHeaderCell>{t('activity.scorm.colLastAccess')}</TableHeaderCell>
          </tr>
        </TableHead>
        <TableBody>
          {[...detail.attempts].reverse().map((attempt) => (
            <TableRow key={attempt.id}>
              <TableCell mono>{attempt.attempt_number}</TableCell>
              <TableCell>
                <ScormProgressStatus progress={progressOf(attempt)} />
                {attempt.status === 'in_progress' && (
                  <p className="mt-0.5 text-xs text-text-muted">{t('activity.scorm.stillOpen')}</p>
                )}
              </TableCell>
              <TableCell mono>
                {attempt.score !== null
                  ? `${formatScore(attempt.score, locale)} / ${formatScore(detail.settings.max_score, locale)}`
                  : '–'}
              </TableCell>
              <TableCell className="whitespace-nowrap tabular-nums">
                {formatDuration(attempt.total_time_seconds, locale)}
              </TableCell>
              <TableCell className="whitespace-nowrap tabular-nums">
                {formatDateTime(attempt.last_accessed_at, locale)}
              </TableCell>
            </TableRow>
          ))}
        </TableBody>
      </Table>
    </div>
  )
}

export interface ScormOverviewProps {
  readonly detail: ScormDetail
  /** The way into the player. */
  readonly action: ReactNode
}

/** What a participant sees first: where they stand, and the way into the package. */
export function ScormOverview({ detail, action }: ScormOverviewProps) {
  const { t, locale, formatNumber } = useI18n()
  const { settings, attempts } = detail
  const blocker = scormStartBlocker(detail, useNow())
  const latest = attempts.at(-1)
  const maxScore = formatScore(settings.max_score, locale)

  const facts: readonly { readonly label: string; readonly value: ReactNode }[] = [
    {
      label: t('activity.scorm.lastStatus'),
      value: <ScormProgressStatus progress={progressOf(latest)} />,
    },
    {
      label: t('activity.scorm.finalScore'),
      value:
        detail.final_score !== null ? `${formatScore(detail.final_score, locale)} / ${maxScore}` : '–',
    },
    ...(settings.passing_score !== null
      ? [
          {
            label: t('activity.scorm.passingScore'),
            value: `${formatScore(settings.passing_score, locale)} / ${maxScore}`,
          },
        ]
      : []),
    {
      label: t('activity.scorm.attemptsLeft'),
      value:
        detail.attempts_left === null
          ? t('activity.scorm.unlimited')
          : t('activity.scorm.leftOf', {
              left: formatNumber(detail.attempts_left),
              max: formatNumber(settings.max_attempts ?? detail.attempts_left),
            }),
    },
  ]

  return (
    <section className="space-y-5 rounded-md border border-border bg-surface p-5 shadow-card sm:p-6">
      <h2 className="font-display text-lg font-semibold text-foreground">
        {t('activity.scorm.overviewHeading')}
      </h2>
      <dl className="grid grid-cols-2 gap-x-6 gap-y-3 sm:grid-cols-4">
        {facts.map((fact) => (
          <div key={fact.label}>
            <dt className="text-xs text-text-muted">{fact.label}</dt>
            <dd className="text-sm font-medium text-foreground tabular-nums">{fact.value}</dd>
          </div>
        ))}
      </dl>
      <p className="max-w-prose text-sm text-text-muted">
        {t(`activity.scorm.gradingExplain_${settings.grading_method}`)}
      </p>
      {blocker === null ? (
        action
      ) : (
        <LessonNotice
          tone={blocker === 'not_open' || blocker === 'closed' ? 'warning' : 'neutral'}
        >
          <p>{t(`activity.scorm.blocked_${blocker}`)}</p>
        </LessonNotice>
      )}
      {attempts.length > 0 && <AttemptHistory detail={detail} />}
    </section>
  )
}
