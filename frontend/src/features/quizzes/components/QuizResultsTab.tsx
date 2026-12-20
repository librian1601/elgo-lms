import { useI18n } from '../../../core/i18n/index.ts'
import { ExtensionSlot } from '../../../core/plugins/index.ts'
import { formatScore } from '../../activities/utils/format.ts'
import { ErrorNotice } from '../../courses/components/Feedback.tsx'
import { CourseGroupFilter } from '../../courses/groups/components/CourseGroupFilter.tsx'
import { useCourseGroupFilter } from '../../courses/groups/hooks.ts'
import { toFormError } from '../../courses/utils/format.ts'
import { useQuizAttemptStatsQuery } from '../hooks/useQuizQueries.ts'
import type { QuizAttemptStats, QuizDetail } from '../types.ts'
import { QuizAttemptsPanel } from './QuizAttemptsPanel.tsx'

function Stat({ label, value, note }: { readonly label: string; readonly value: string; readonly note?: string }) {
  return (
    <div className="space-y-1 px-5 py-4">
      <dt className="text-xs text-text-muted">{label}</dt>
      <dd className="font-mono text-2xl text-foreground tabular-nums">{value}</dd>
      {note !== undefined && <dd className="text-xs text-text-muted tabular-nums">{note}</dd>}
    </div>
  )
}

function StatsSummary({ stats }: { readonly stats: QuizAttemptStats | undefined }) {
  const { t, locale, formatNumber } = useI18n()
  const finished = stats !== undefined && stats.finished_attempts > 0
  const score = (value: number | undefined) =>
    value === undefined || !finished ? '–' : formatScore(value, locale)
  const scale =
    stats !== undefined ? t('quiz.results.outOf', { max: formatScore(stats.max_score, locale) }) : undefined

  return (
    <dl className="grid divide-y divide-border rounded-md border border-border bg-surface shadow-card sm:grid-cols-2 sm:divide-y-0 lg:grid-cols-4 lg:divide-x">
      <Stat
        label={t('quiz.results.finishedParticipants')}
        value={stats === undefined ? '–' : formatNumber(stats.finished_participants)}
        note={
          stats !== undefined && stats.in_progress_attempts + stats.grading_attempts > 0
            ? t('quiz.results.pendingNote', {
                running: formatNumber(stats.in_progress_attempts),
                grading: formatNumber(stats.grading_attempts),
              })
            : undefined
        }
      />
      <Stat label={t('quiz.results.average')} value={score(stats?.average_score)} note={scale} />
      <Stat label={t('quiz.results.highest')} value={score(stats?.highest_score)} note={scale} />
      <Stat label={t('quiz.results.lowest')} value={score(stats?.lowest_score)} note={scale} />
    </dl>
  )
}

export interface QuizResultsTabProps {
  readonly quiz: QuizDetail
  readonly courseId: string
}

/** How the participants did: summary figures, then every attempt to review or grade. */
export function QuizResultsTab({ quiz, courseId }: QuizResultsTabProps) {
  const { t, locale } = useI18n()
  const groupFilter = useCourseGroupFilter(courseId)
  const groupId = groupFilter.groupId
  const stats = useQuizAttemptStatsQuery(quiz.id, groupId)

  return (
    <div className="space-y-6">
      <p className="text-sm text-text-muted">{t('quiz.results.desc')}</p>
      {stats.isError ? (
        <ErrorNotice
          message={toFormError(stats.error, undefined, undefined, locale).message}
          onRetry={() => void stats.refetch()}
        />
      ) : (
        <StatsSummary stats={stats.data} />
      )}
      <ExtensionSlot name="quiz.results" context={{ quizId: quiz.id, courseId, groupId }} />
      <QuizAttemptsPanel
        quiz={quiz}
        {...(groupId !== undefined ? { groupId } : {})}
        filters={<CourseGroupFilter filter={groupFilter} compact className="w-56" />}
      />
    </div>
  )
}
