import { Fragment } from 'react'
import {
  StatusIndicator,
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeaderCell,
  TableRow,
} from '../../../components/ui/index.ts'
import type { StatusVariant } from '../../../components/ui/index.ts'
import { useI18n } from '../../../core/i18n/index.ts'
import { formatScore } from '../../activities/utils/format.ts'
import type { AttemptSectionScore, AttemptSummary } from '../types.ts'
import { passOutcome, scoreSummary } from '../utils/quizSections.ts'

/** Whether the passing scores were met; nothing where there are none to meet. */
export function PassStatus({
  passed,
  variant,
}: {
  readonly passed: boolean | null
  readonly variant?: StatusVariant
}) {
  const { t } = useI18n()
  const outcome = passOutcome(passed)
  return outcome === null ? null : (
    <StatusIndicator
      label={t(outcome.label)}
      tone={outcome.tone}
      variant={variant}
      className="font-sans"
    />
  )
}

/** One line such as "TWK 115/150 · TIU 140/175" for a list of attempts. */
export function SectionScoresLine({
  attempt,
}: {
  readonly attempt: Pick<AttemptSummary, 'section_scores'>
}) {
  const { t, locale } = useI18n()
  if (attempt.section_scores.length === 0) {
    return null
  }
  const parts = scoreSummary(attempt.section_scores, t('quiz.sections.outsideShort'), (value) =>
    formatScore(value, locale),
  )
  return (
    <span className="block font-mono text-xs whitespace-normal text-text-muted tabular-nums">
      {parts.map((part, at) => (
        // Lines break between sub-tests, never inside a score.
        <Fragment key={attempt.section_scores[at]?.section_id ?? 'outside'}>
          {at > 0 && ' · '}
          <span className="whitespace-nowrap">{part}</span>
        </Fragment>
      ))}
    </span>
  )
}

/** The score of every sub-test of an attempt, with what it takes to pass. */
export function SectionScoresTable({ scores }: { readonly scores: readonly AttemptSectionScore[] }) {
  const { t, locale } = useI18n()
  return (
    <Table>
      <TableHead>
        <TableRow>
          <TableHeaderCell>{t('quiz.sections.colSection')}</TableHeaderCell>
          <TableHeaderCell className="text-end">{t('quiz.sections.colScore')}</TableHeaderCell>
          <TableHeaderCell className="text-end">{t('quiz.sections.colMaxScore')}</TableHeaderCell>
          <TableHeaderCell className="text-end">{t('quiz.sections.colPassing')}</TableHeaderCell>
          <TableHeaderCell>{t('quiz.sections.colStatus')}</TableHeaderCell>
        </TableRow>
      </TableHead>
      <TableBody>
        {scores.map((entry) => (
          <TableRow key={entry.section_id ?? 'outside'}>
            <TableCell className="min-w-40 font-medium wrap-anywhere">
              {entry.section_id === null ? t('quiz.sections.outsideShort') : entry.title}
            </TableCell>
            <TableCell mono className="text-end">
              {formatScore(entry.score, locale)}
            </TableCell>
            <TableCell mono className="text-end">
              {formatScore(entry.max_score, locale)}
            </TableCell>
            <TableCell mono className="text-end">
              {entry.passing_score === null ? '–' : formatScore(entry.passing_score, locale)}
            </TableCell>
            <TableCell className="whitespace-nowrap">
              {entry.passed === null ? '–' : <PassStatus passed={entry.passed} />}
            </TableCell>
          </TableRow>
        ))}
      </TableBody>
    </Table>
  )
}
