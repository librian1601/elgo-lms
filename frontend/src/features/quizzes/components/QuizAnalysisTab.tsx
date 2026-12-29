import {
  BarChart3,
  Check,
  ChevronDown,
  ChevronRight,
  Download,
  FileSpreadsheet,
  FileText,
  Printer,
  Search,
} from 'lucide-react'
import { Fragment, useMemo, useState } from 'react'
import {
  Button,
  cn,
  Input,
  Select,
  StatusIndicator,
  Table,
  TableBody,
  TableCell,
  TableEmpty,
  TableHead,
  TableHeaderCell,
  TableRow,
} from '../../../components/ui/index.ts'
import type { StatusTone } from '../../../components/ui/index.ts'
import { useI18n } from '../../../core/i18n/index.ts'
import type { TranslationKey } from '../../../core/i18n/index.ts'
import { formatDateTime, formatScore } from '../../activities/utils/format.ts'
import { ErrorNotice } from '../../courses/components/Feedback.tsx'
import { CourseGroupFilter } from '../../courses/groups/components/CourseGroupFilter.tsx'
import { useCourseGroupFilter } from '../../courses/groups/hooks.ts'
import { triggerBlobDownload } from '../../courses/utils/courseTransfer.ts'
import { slugify, toFormError } from '../../courses/utils/format.ts'
import { exportQuizReport } from '../api.ts'
import { useQuizAnalysisReportQuery } from '../hooks/useQuizQueries.ts'
import type {
  QuestionKind,
  QuizAnalysisReport,
  QuizDetail,
  QuizItemAnalysis,
  QuizReportAttemptScope,
  QuizReportExportFormat,
  QuizScoreBucket,
} from '../types.ts'
import { getQuestionKindLabel } from '../utils/format.ts'
import {
  classifyDiscrimination,
  classifyFacility,
  countReviewItems,
  filterAnalysisItems,
  formatReportDuration,
  needsItemReview,
  UNSECTIONED_FILTER,
} from '../utils/quizAnalysis.ts'
import type {
  DiscriminationBand,
  FacilityBand,
  ItemQualityFilter,
} from '../utils/quizAnalysis.ts'

const EMPTY_ITEMS: readonly QuizItemAnalysis[] = Object.freeze([])

const QUESTION_KINDS: readonly QuestionKind[] = [
  'mcq',
  'weighted_mcq',
  'multi_select',
  'true_false',
  'short_answer',
  'essay',
]

const FACILITY_TONES: Readonly<Record<FacilityBand, StatusTone>> = {
  none: 'neutral',
  very_easy: 'warning',
  easy: 'success',
  moderate: 'success',
  hard: 'warning',
  very_hard: 'danger',
}

const FACILITY_KEYS: Readonly<Record<FacilityBand, TranslationKey>> = {
  none: 'quiz.analysis.facility.none',
  very_easy: 'quiz.analysis.facility.very_easy',
  easy: 'quiz.analysis.facility.easy',
  moderate: 'quiz.analysis.facility.moderate',
  hard: 'quiz.analysis.facility.hard',
  very_hard: 'quiz.analysis.facility.very_hard',
}

const DISC_TONES: Readonly<Record<DiscriminationBand, StatusTone>> = {
  none: 'neutral',
  excellent: 'success',
  good: 'success',
  fair: 'neutral',
  weak: 'warning',
  review: 'danger',
}

const DISC_KEYS: Readonly<Record<DiscriminationBand, TranslationKey>> = {
  none: 'quiz.analysis.disc.none',
  excellent: 'quiz.analysis.disc.excellent',
  good: 'quiz.analysis.disc.good',
  fair: 'quiz.analysis.disc.fair',
  weak: 'quiz.analysis.disc.weak',
  review: 'quiz.analysis.disc.review',
}

function MetricCell({
  label,
  value,
  note,
}: {
  readonly label: string
  readonly value: string
  readonly note?: string
}) {
  return (
    <div className="space-y-1 px-5 py-4">
      <dt className="text-xs text-text-muted">{label}</dt>
      <dd className="font-mono text-2xl font-medium text-foreground tabular-nums">{value}</dd>
      {note !== undefined && <dd className="text-xs text-text-muted tabular-nums">{note}</dd>}
    </div>
  )
}

function ScoreHistogram({ buckets }: { readonly buckets: readonly QuizScoreBucket[] }) {
  const { t, locale, formatNumber } = useI18n()
  const peak = Math.max(1, ...buckets.map((b) => b.count))

  return (
    <section
      aria-labelledby="analysis-histogram-heading"
      className="space-y-4 rounded-md border border-border bg-surface p-5 shadow-card"
    >
      <div className="space-y-0.5">
        <h2
          id="analysis-histogram-heading"
          className="font-display text-lg font-medium text-foreground"
        >
          {t('quiz.analysis.histogramTitle')}
        </h2>
        <p className="text-xs text-text-muted">{t('quiz.analysis.histogramDesc')}</p>
      </div>

      <figure aria-label={t('quiz.analysis.histogramAria')} className="space-y-2">
        <div className="grid h-44 grid-cols-10 items-end gap-1.5 border-b border-border pb-2 sm:gap-2.5">
          {buckets.map((bucket) => {
            const pctHeight = bucket.count === 0 ? 0 : Math.max(8, Math.round((bucket.count / peak) * 100))
            const label = t('quiz.analysis.histogramBucketTitle', {
              minPct: bucket.min_pct,
              maxPct: bucket.max_pct,
              minScore: formatScore(bucket.min_score, locale),
              maxScore: formatScore(bucket.max_score, locale),
              count: formatNumber(bucket.count),
            })
            return (
              <div
                key={bucket.index}
                title={label}
                className="flex h-full flex-col items-center justify-end gap-1"
              >
                <span className="font-mono text-xs text-text-muted tabular-nums">
                  {bucket.count > 0 ? formatNumber(bucket.count) : ''}
                </span>
                <div className="flex w-full flex-1 items-end">
                  <div
                    style={{ height: `${pctHeight}%` }}
                    className={cn(
                      'w-full rounded-t-sm transition-[height] duration-200 motion-reduce:transition-none',
                      bucket.count > 0 ? 'bg-primary' : 'h-1 bg-surface-muted',
                    )}
                  />
                </div>
              </div>
            )
          })}
        </div>
        <div className="grid grid-cols-10 gap-1.5 text-center font-mono text-[11px] text-text-muted tabular-nums sm:gap-2.5">
          {buckets.map((bucket) => (
            <span key={bucket.index} className="truncate">
              {bucket.min_pct}–{bucket.max_pct}%
            </span>
          ))}
        </div>
      </figure>
    </section>
  )
}

function ItemDetailExpansion({ item }: { readonly item: QuizItemAnalysis }) {
  const { t, locale, formatNumber } = useI18n()

  if (item.options.length > 0) {
    return (
      <div className="space-y-3 py-1">
        <h4 className="text-xs font-semibold tracking-wide text-text-muted uppercase">
          {t('quiz.analysis.optionsHeading')}
        </h4>
        <ul className="space-y-2.5">
          {item.options.map((opt) => {
            const labelText =
              item.kind === 'true_false'
                ? opt.option_id === 'true'
                  ? t('quiz.analysis.trueLabel')
                  : t('quiz.analysis.falseLabel')
                : opt.text_preview
            const widthPct = Math.max(0, Math.min(100, opt.selected_pct))
            return (
              <li key={opt.option_id} className="space-y-1">
                <div className="flex flex-wrap items-baseline justify-between gap-x-4 gap-y-1 text-sm">
                  <div className="flex min-w-0 items-center gap-2">
                    <span
                      className={cn(
                        'inline-flex h-6 min-w-6 shrink-0 items-center justify-center rounded-sm px-1.5 font-mono text-xs font-semibold',
                        opt.is_correct
                          ? 'bg-success-soft text-success-foreground'
                          : 'bg-surface-muted text-foreground',
                      )}
                    >
                      {item.kind === 'true_false' ? labelText : opt.label}
                    </span>
                    {item.kind !== 'true_false' && (
                      <span className="min-w-0 break-words text-foreground">{labelText}</span>
                    )}
                    {opt.is_correct && (
                      <span className="inline-flex items-center gap-1 rounded-sm bg-success-soft px-1.5 py-0.5 text-xs font-medium text-success-foreground">
                        <Check className="h-3 w-3" aria-hidden="true" />
                        <span>{t('quiz.analysis.optionKeyBadge')}</span>
                      </span>
                    )}
                    {opt.weight !== null && (
                      <span className="rounded-sm bg-accent-soft px-1.5 py-0.5 font-mono text-xs text-accent-foreground tabular-nums">
                        {t('quiz.analysis.optionWeight', {
                          weight: formatScore(opt.weight, locale),
                        })}
                      </span>
                    )}
                  </div>
                  <div className="flex flex-wrap items-center gap-x-3 gap-y-0.5 font-mono text-xs text-text-muted tabular-nums">
                    <span className="font-semibold text-foreground">
                      {t('quiz.analysis.optionSelectedCount', {
                        count: formatNumber(opt.selected_count),
                        pct: formatScore(opt.selected_pct, locale),
                      })}
                    </span>
                    {opt.upper_pct !== null && opt.lower_pct !== null && (
                      <span>
                        {t('quiz.analysis.optionUpperLower', {
                          upper: formatScore(opt.upper_pct, locale),
                          lower: formatScore(opt.lower_pct, locale),
                        })}
                      </span>
                    )}
                    {opt.avg_total_score !== null && (
                      <span>
                        {t('quiz.analysis.optionAvgTotal', {
                          score: formatScore(opt.avg_total_score, locale),
                        })}
                      </span>
                    )}
                  </div>
                </div>
                <div className="h-2 w-full overflow-hidden rounded-sm bg-surface-muted">
                  <div
                    style={{ width: `${widthPct}%` }}
                    className={cn(
                      'h-full rounded-sm',
                      opt.is_correct ? 'bg-success' : 'bg-primary/60',
                    )}
                  />
                </div>
              </li>
            )
          })}
        </ul>
      </div>
    )
  }

  if (item.short_answer_stats !== null) {
    const sa = item.short_answer_stats
    return (
      <div className="space-y-2.5 py-1 text-sm">
        <h4 className="text-xs font-semibold tracking-wide text-text-muted uppercase">
          {t('quiz.analysis.shortAnswerHeading')}
        </h4>
        <p className="font-mono text-xs text-text-muted tabular-nums">
          {t('quiz.analysis.shortAnswerCounts', {
            correct: formatNumber(sa.correct_count),
            incorrect: formatNumber(sa.incorrect_count),
            unanswered: formatNumber(sa.unanswered_count),
          })}
        </p>
        {sa.top_answers.length === 0 ? (
          <p className="text-xs text-text-muted">{t('quiz.analysis.shortAnswerNone')}</p>
        ) : (
          <div className="space-y-1.5">
            <p className="text-xs font-medium text-foreground">
              {t('quiz.analysis.shortAnswerTopHeading')}
            </p>
            <ul className="flex flex-wrap gap-2">
              {sa.top_answers.map((entry) => (
                <li
                  key={entry.text}
                  className={cn(
                    'inline-flex items-center gap-1.5 rounded-sm border px-2.5 py-1 text-xs',
                    entry.is_correct
                      ? 'border-success bg-success-soft text-success-foreground'
                      : 'border-border bg-surface text-foreground',
                  )}
                >
                  <span className="font-medium">{entry.text}</span>
                  <span className="font-mono tabular-nums">×{formatNumber(entry.count)}</span>
                </li>
              ))}
            </ul>
          </div>
        )}
      </div>
    )
  }

  if (item.essay_stats !== null) {
    const es = item.essay_stats
    return (
      <div className="space-y-1.5 py-1 text-sm">
        <h4 className="text-xs font-semibold tracking-wide text-text-muted uppercase">
          {t('quiz.analysis.essayHeading')}
        </h4>
        <p className="font-mono text-xs text-text-muted tabular-nums">
          {t('quiz.analysis.essayCounts', {
            graded: formatNumber(es.graded_count),
            ungraded: formatNumber(es.ungraded_count),
          })}
        </p>
        {es.mean_score !== null && es.min_score !== null && es.max_score !== null && (
          <p className="font-mono text-xs text-foreground tabular-nums">
            {t('quiz.analysis.essayScoreStats', {
              mean: formatScore(es.mean_score, locale),
              min: formatScore(es.min_score, locale),
              max: formatScore(es.max_score, locale),
            })}
          </p>
        )}
      </div>
    )
  }

  return null
}

function AnalysisContent({
  report,
  scopeLabel,
}: {
  readonly report: QuizAnalysisReport
  readonly scopeLabel: string
}) {
  const { t, locale, formatNumber } = useI18n()
  const [search, setSearch] = useState('')
  const [sectionId, setSectionId] = useState('')
  const [kind, setKind] = useState<'' | QuestionKind>('')
  const [quality, setQuality] = useState<ItemQualityFilter>('all')
  const [expanded, setExpanded] = useState<ReadonlySet<string>>(() => new Set())

  const items = report.items ?? EMPTY_ITEMS
  const reviewCount = useMemo(() => countReviewItems(items), [items])
  const filteredItems = useMemo(
    () => filterAnalysisItems(items, { search, sectionId, kind, quality }),
    [items, search, sectionId, kind, quality],
  )

  const hasUnsectioned = useMemo(() => items.some((item) => item.section_id === null), [items])
  const sectionOptions = useMemo(() => {
    const opts = [{ value: '', label: t('quiz.analysis.filterSectionAll') }]
    for (const sec of report.sections) {
      if (sec.section_id !== null) {
        opts.push({ value: sec.section_id, label: sec.title })
      }
    }
    if (hasUnsectioned && report.sections.length > 0) {
      opts.push({ value: UNSECTIONED_FILTER, label: t('quiz.analysis.filterSectionNone') })
    }
    return opts
  }, [hasUnsectioned, report.sections, t])

  const kindOptions = useMemo(
    () => [
      { value: '', label: t('quiz.analysis.filterKindAll') },
      ...QUESTION_KINDS.map((k) => ({ value: k, label: getQuestionKindLabel(k, locale) })),
    ],
    [locale, t],
  )

  const qualityOptions = useMemo(
    () => [
      { value: 'all', label: t('quiz.analysis.filterQualityAll') },
      {
        value: 'review',
        label: t('quiz.analysis.filterQualityReview', { count: formatNumber(reviewCount) }),
      },
      { value: 'good', label: t('quiz.analysis.filterQualityGood') },
    ],
    [formatNumber, reviewCount, t],
  )

  const toggleExpand = (questionId: string) => {
    setExpanded((prev) => {
      const next = new Set(prev)
      if (next.has(questionId)) {
        next.delete(questionId)
      } else {
        next.add(questionId)
      }
      return next
    })
  }

  const { summary } = report
  const fmt = (value: number | null) => (value === null ? '–' : formatScore(value, locale))
  const scaleSuffix = t('quiz.results.outOf', { max: formatScore(summary.max_score, locale) })

  return (
    <div className="space-y-6">
      {/* Print-only header block */}
      <div className="hidden border-b border-border pb-3 print:block">
        <p className="text-xs font-semibold text-primary">{report.institution_name}</p>
        <h1 className="font-display text-2xl font-semibold text-foreground">{report.quiz_title}</h1>
        <p className="text-xs text-text-muted">
          {t('quiz.analysis.printSubtitle', {
            course: report.course_title,
            scope: scopeLabel,
            date: formatDateTime(report.generated_at, locale),
          })}
        </p>
      </div>

      {summary.analyzed_attempts === 0 ? (
        <div className="rounded-md border border-border bg-surface px-6 py-10 text-center shadow-card">
          <div className="mx-auto flex h-11 w-11 items-center justify-center rounded-sm bg-accent-soft text-accent-foreground">
            <BarChart3 className="h-5 w-5" aria-hidden="true" />
          </div>
          <h2 className="mt-4 font-display text-xl font-medium text-foreground">
            {t('quiz.analysis.emptyTitle')}
          </h2>
          <p className="mx-auto mt-1.5 max-w-md text-sm text-text-muted">
            {t('quiz.analysis.emptyBody')}
          </p>
        </div>
      ) : (
        <>
          {/* Summary Statistics Grid */}
          <dl className="grid divide-y divide-border rounded-md border border-border bg-surface shadow-card sm:grid-cols-2 sm:divide-y-0 lg:grid-cols-3 lg:divide-x">
            <MetricCell
              label={t('quiz.analysis.metricParticipants')}
              value={formatNumber(summary.unique_participants)}
              note={
                summary.pending_grading_attempts > 0
                  ? `${t('quiz.analysis.metricParticipantsNote', {
                      attempts: formatNumber(summary.analyzed_attempts),
                      graded: formatNumber(summary.graded_attempts),
                    })} · ${t('quiz.analysis.metricPendingNote', {
                      count: formatNumber(summary.pending_grading_attempts),
                    })}`
                  : t('quiz.analysis.metricParticipantsNote', {
                      attempts: formatNumber(summary.analyzed_attempts),
                      graded: formatNumber(summary.graded_attempts),
                    })
              }
            />
            <MetricCell
              label={t('quiz.analysis.metricMean')}
              value={fmt(summary.mean)}
              note={scaleSuffix}
            />
            <MetricCell
              label={t('quiz.analysis.metricMedian')}
              value={fmt(summary.median)}
              note={
                summary.p25 !== null && summary.p75 !== null
                  ? t('quiz.analysis.metricQuartiles', {
                      p25: formatScore(summary.p25, locale),
                      p75: formatScore(summary.p75, locale),
                    })
                  : undefined
              }
            />
            <MetricCell
              label={t('quiz.analysis.metricStdDev')}
              value={fmt(summary.std_dev)}
              note={t('quiz.analysis.metricDuration', {
                duration: formatReportDuration(summary.avg_duration_seconds),
              })}
            />
            <MetricCell
              label={t('quiz.analysis.metricRange')}
              value={
                summary.min_score !== null && summary.max_achieved_score !== null
                  ? `${formatScore(summary.min_score, locale)} – ${formatScore(summary.max_achieved_score, locale)}`
                  : '–'
              }
              note={scaleSuffix}
            />
            <MetricCell
              label={t('quiz.analysis.metricPassRate')}
              value={
                summary.all_sections_pass_rate !== null
                  ? `${formatScore(summary.all_sections_pass_rate, locale)}%`
                  : '–'
              }
              note={
                summary.all_sections_passed_count !== null
                  ? t('quiz.analysis.metricPassCount', {
                      passed: formatNumber(summary.all_sections_passed_count),
                      total: formatNumber(summary.graded_attempts),
                    })
                  : t('quiz.analysis.metricNoThreshold')
              }
            />
          </dl>

          {/* 10-Bucket Score Distribution Histogram */}
          <ScoreHistogram buckets={report.histogram} />

          {/* Sub-test / Section Breakdown */}
          {report.sections.length > 0 && (
            <section aria-labelledby="analysis-sections-heading" className="space-y-3">
              <div className="space-y-1">
                <h2
                  id="analysis-sections-heading"
                  className="font-display text-xl font-semibold text-foreground"
                >
                  {t('quiz.analysis.sectionsTitle')}
                </h2>
                {summary.all_sections_passed_count !== null &&
                  summary.all_sections_pass_rate !== null && (
                    <p className="text-sm text-text-muted tabular-nums">
                      {t('quiz.analysis.sectionsCombinedSummary', {
                        passed: formatNumber(summary.all_sections_passed_count),
                        rate: formatScore(summary.all_sections_pass_rate, locale),
                      })}
                    </p>
                  )}
              </div>

              <Table>
                <TableHead>
                  <TableRow>
                    <TableHeaderCell>{t('quiz.analysis.colSection')}</TableHeaderCell>
                    <TableHeaderCell className="text-end">
                      {t('quiz.analysis.colQuestions')}
                    </TableHeaderCell>
                    <TableHeaderCell className="text-end">
                      {t('quiz.analysis.colMaxPoints')}
                    </TableHeaderCell>
                    <TableHeaderCell className="text-end">
                      {t('quiz.analysis.colPassing')}
                    </TableHeaderCell>
                    <TableHeaderCell className="text-end">
                      {t('quiz.analysis.colMean')}
                    </TableHeaderCell>
                    <TableHeaderCell className="text-end">
                      {t('quiz.analysis.colMedian')}
                    </TableHeaderCell>
                    <TableHeaderCell className="text-end">
                      {t('quiz.analysis.colMinMax')}
                    </TableHeaderCell>
                    <TableHeaderCell className="text-end">
                      {t('quiz.analysis.colMeanPct')}
                    </TableHeaderCell>
                    <TableHeaderCell className="text-end">
                      {t('quiz.analysis.colPassRate')}
                    </TableHeaderCell>
                  </TableRow>
                </TableHead>
                <TableBody>
                  {report.sections.map((sec) => (
                    <TableRow key={sec.section_id ?? `outside-${sec.position}`}>
                      <TableCell className="font-medium">
                        {sec.section_id === null ? t('quiz.analysis.outsideSection') : sec.title}
                      </TableCell>
                      <TableCell mono className="text-end">
                        {formatNumber(sec.question_count)}
                      </TableCell>
                      <TableCell mono className="text-end">
                        {formatScore(sec.max_points, locale)}
                      </TableCell>
                      <TableCell mono className="text-end">
                        {fmt(sec.passing_score)}
                      </TableCell>
                      <TableCell mono className="text-end">
                        {fmt(sec.mean_score)}
                      </TableCell>
                      <TableCell mono className="text-end">
                        {fmt(sec.median_score)}
                      </TableCell>
                      <TableCell mono className="text-end whitespace-nowrap">
                        {sec.min_score !== null && sec.max_score !== null
                          ? `${formatScore(sec.min_score, locale)} – ${formatScore(sec.max_score, locale)}`
                          : '–'}
                      </TableCell>
                      <TableCell mono className="text-end">
                        {sec.mean_pct !== null ? `${formatScore(sec.mean_pct, locale)}%` : '–'}
                      </TableCell>
                      <TableCell mono className="text-end whitespace-nowrap">
                        {sec.pass_rate !== null && sec.passed_count !== null
                          ? `${formatScore(sec.pass_rate, locale)}% (${formatNumber(sec.passed_count)})`
                          : '–'}
                      </TableCell>
                    </TableRow>
                  ))}
                </TableBody>
              </Table>
            </section>
          )}

          {/* Question Bank Category Breakdown */}
          {report.categories.length > 0 && (
            <section aria-labelledby="analysis-categories-heading" className="space-y-3">
              <h2
                id="analysis-categories-heading"
                className="font-display text-xl font-semibold text-foreground"
              >
                {t('quiz.analysis.categoriesTitle')}
              </h2>
              <Table>
                <TableHead>
                  <TableRow>
                    <TableHeaderCell>{t('quiz.analysis.colCategory')}</TableHeaderCell>
                    <TableHeaderCell className="text-end">
                      {t('quiz.analysis.colQuestions')}
                    </TableHeaderCell>
                    <TableHeaderCell className="text-end">
                      {t('quiz.analysis.colResponses')}
                    </TableHeaderCell>
                    <TableHeaderCell className="text-end">
                      {t('quiz.analysis.colMeanPct')}
                    </TableHeaderCell>
                  </TableRow>
                </TableHead>
                <TableBody>
                  {report.categories.map((cat) => (
                    <TableRow key={cat.category_id ?? 'uncategorized'}>
                      <TableCell className="font-medium">
                        {cat.category_id === null || cat.name.trim() === ''
                          ? t('quiz.analysis.uncategorized')
                          : cat.name}
                      </TableCell>
                      <TableCell mono className="text-end">
                        {formatNumber(cat.question_count)}
                      </TableCell>
                      <TableCell mono className="text-end">
                        {formatNumber(cat.response_count)}
                      </TableCell>
                      <TableCell mono className="text-end">
                        {cat.mean_pct !== null ? `${formatScore(cat.mean_pct, locale)}%` : '–'}
                      </TableCell>
                    </TableRow>
                  ))}
                </TableBody>
              </Table>
            </section>
          )}

          {/* Psychometric Item Analysis & Distractor Table */}
          <section aria-labelledby="analysis-items-heading" className="space-y-4">
            <div className="flex flex-wrap items-baseline justify-between gap-2">
              <h2
                id="analysis-items-heading"
                className="font-display text-xl font-semibold text-foreground"
              >
                {t('quiz.analysis.itemsTitle')}
              </h2>
              <p className="text-sm text-text-muted tabular-nums">
                {t('quiz.analysis.itemsSummary', {
                  total: formatNumber(items.length),
                  review: formatNumber(reviewCount),
                })}
              </p>
            </div>

            <div className="flex flex-col gap-3 sm:flex-row sm:flex-wrap sm:items-end print:hidden">
              <div className="relative min-w-0 flex-1 sm:min-w-56">
                <Search
                  className="pointer-events-none absolute start-3 top-1/2 h-4 w-4 -translate-y-1/2 text-text-muted"
                  aria-hidden="true"
                />
                <Input
                  type="search"
                  name="item-search"
                  aria-label={t('quiz.analysis.searchAria')}
                  placeholder={t('quiz.analysis.searchPlaceholder')}
                  value={search}
                  onChange={(event) => setSearch(event.target.value)}
                  className="ps-9"
                />
              </div>
              {report.sections.length > 0 && (
                <div className="sm:w-48">
                  <Select
                    aria-label={t('quiz.analysis.filterSectionAria')}
                    name="section-filter"
                    value={sectionId}
                    options={sectionOptions}
                    onChange={(event) => setSectionId(event.target.value)}
                  />
                </div>
              )}
              <div className="sm:w-48">
                <Select
                  aria-label={t('quiz.analysis.filterKindAria')}
                  name="kind-filter"
                  value={kind}
                  options={kindOptions}
                  onChange={(event) => setKind(event.target.value as '' | QuestionKind)}
                />
              </div>
              <div className="sm:w-48">
                <Select
                  aria-label={t('quiz.analysis.filterQualityAria')}
                  name="quality-filter"
                  value={quality}
                  options={qualityOptions}
                  onChange={(event) => setQuality(event.target.value as ItemQualityFilter)}
                />
              </div>
            </div>

            <Table>
              <TableHead>
                <TableRow>
                  <TableHeaderCell className="w-12">{t('quiz.analysis.colNo')}</TableHeaderCell>
                  <TableHeaderCell>{t('quiz.analysis.colItem')}</TableHeaderCell>
                  <TableHeaderCell className="text-end">
                    {t('quiz.analysis.colShown')}
                  </TableHeaderCell>
                  <TableHeaderCell>{t('quiz.analysis.colFacility')}</TableHeaderCell>
                  <TableHeaderCell>{t('quiz.analysis.colDiscrimination')}</TableHeaderCell>
                  <TableHeaderCell className="w-16 text-end print:hidden">
                    {t('quiz.analysis.colDetails')}
                  </TableHeaderCell>
                </TableRow>
              </TableHead>
              <TableBody>
                {filteredItems.length === 0 ? (
                  <TableEmpty colSpan={6} message={t('quiz.analysis.itemsEmptyFiltered')} />
                ) : (
                  filteredItems.map((item) => {
                    const isOpen = expanded.has(item.question_id)
                    const facBand = classifyFacility(item.facility_index)
                    const discBand = classifyDiscrimination(item.discrimination_r)
                    const flagged = needsItemReview(item)
                    const hasDetail =
                      item.options.length > 0 ||
                      item.short_answer_stats !== null ||
                      item.essay_stats !== null
                    const catLabel =
                      item.category_id === null || item.category_name.trim() === ''
                        ? t('quiz.analysis.uncategorized')
                        : item.category_name

                    return (
                      <Fragment key={item.question_id}>
                        <TableRow
                          className={cn(
                            hasDetail && 'cursor-pointer',
                            flagged && 'bg-warning-soft/35',
                          )}
                          onClick={hasDetail ? () => toggleExpand(item.question_id) : undefined}
                        >
                          <TableCell mono className="align-top text-text-muted">
                            {formatNumber(item.position)}
                          </TableCell>
                          <TableCell className="align-top">
                            <div className="max-w-md space-y-1">
                              <p className="text-sm font-medium break-words text-foreground">
                                {item.prompt_preview}
                              </p>
                              <p className="text-xs text-text-muted">
                                {getQuestionKindLabel(item.kind, locale)}
                                {item.section_title !== null && ` · ${item.section_title}`}
                                {` · ${catLabel}`}
                              </p>
                              <p className="font-mono text-xs text-text-muted tabular-nums">
                                {t('quiz.analysis.itemMetaCorrect', {
                                  correct: formatNumber(item.correct_count),
                                  unanswered: formatNumber(item.unanswered_count),
                                  points: formatScore(item.max_points, locale),
                                })}
                              </p>
                            </div>
                          </TableCell>
                          <TableCell mono className="align-top text-end whitespace-nowrap">
                            {formatNumber(item.shown_count)} / {formatNumber(item.answered_count)}
                          </TableCell>
                          <TableCell className="align-top whitespace-nowrap">
                            <div className="space-y-1">
                              <p className="font-mono text-sm text-foreground tabular-nums">
                                {item.facility_index !== null
                                  ? `${formatScore(item.facility_index, locale)}%`
                                  : '–'}
                              </p>
                              <StatusIndicator
                                label={t(FACILITY_KEYS[facBand])}
                                tone={FACILITY_TONES[facBand]}
                              />
                            </div>
                          </TableCell>
                          <TableCell className="align-top whitespace-nowrap">
                            <div className="space-y-1">
                              <p className="font-mono text-sm text-foreground tabular-nums">
                                {item.discrimination_r !== null
                                  ? item.discrimination_r.toFixed(3)
                                  : '–'}
                              </p>
                              {item.discrimination_d27 !== null && (
                                <p className="font-mono text-xs text-text-muted tabular-nums">
                                  {t('quiz.analysis.d27Label', {
                                    value: item.discrimination_d27.toFixed(3),
                                  })}
                                </p>
                              )}
                              <StatusIndicator
                                label={t(DISC_KEYS[discBand])}
                                tone={DISC_TONES[discBand]}
                              />
                            </div>
                          </TableCell>
                          <TableCell className="align-top text-end print:hidden">
                            {hasDetail && (
                              <Button
                                variant="ghost"
                                size="sm"
                                aria-expanded={isOpen}
                                aria-label={
                                  isOpen
                                    ? t('quiz.analysis.collapseRowAria', {
                                        number: item.position,
                                      })
                                    : t('quiz.analysis.expandRowAria', {
                                        number: item.position,
                                      })
                                }
                                onClick={(event) => {
                                  event.stopPropagation()
                                  toggleExpand(item.question_id)
                                }}
                                className="px-2"
                              >
                                {isOpen ? (
                                  <ChevronDown className="h-4 w-4" aria-hidden="true" />
                                ) : (
                                  <ChevronRight className="h-4 w-4" aria-hidden="true" />
                                )}
                              </Button>
                            )}
                          </TableCell>
                        </TableRow>
                        {isOpen && hasDetail && (
                          <TableRow className="bg-surface-muted/40">
                            <TableCell colSpan={6} className="px-6 py-4">
                              <ItemDetailExpansion item={item} />
                            </TableCell>
                          </TableRow>
                        )}
                      </Fragment>
                    )
                  })
                )}
              </TableBody>
            </Table>
          </section>
        </>
      )}
    </div>
  )
}

export interface QuizAnalysisTabProps {
  readonly quiz: QuizDetail
  readonly courseId: string
}

/** Psychometric item analysis, score distribution, sub-test breakdown, and CSV/XLSX/PDF report exports. */
export function QuizAnalysisTab({ quiz, courseId }: QuizAnalysisTabProps) {
  const { t, locale } = useI18n()
  const [scope, setScope] = useState<QuizReportAttemptScope>('effective')
  const groupFilter = useCourseGroupFilter(courseId)
  const groupId = groupFilter.groupId

  const query = useQuizAnalysisReportQuery(quiz.id, {
    attempt_scope: scope,
    ...(groupId !== undefined ? { group_id: groupId } : {}),
  })

  const [exportingFormat, setExportingFormat] = useState<QuizReportExportFormat | null>(null)
  const [exportError, setExportError] = useState<string | null>(null)
  const [exportNotice, setExportNotice] = useState<string | null>(null)

  const scopeOptions: readonly { readonly value: QuizReportAttemptScope; readonly label: string }[] =
    useMemo(
      () => [
        { value: 'effective', label: t('quiz.analysis.scopeEffective') },
        { value: 'all', label: t('quiz.analysis.scopeAll') },
        { value: 'first', label: t('quiz.analysis.scopeFirst') },
        { value: 'last', label: t('quiz.analysis.scopeLast') },
      ],
      [t],
    )

  const activeScopeLabel =
    scopeOptions.find((option) => option.value === scope)?.label ?? scope

  const handleExport = async (format: QuizReportExportFormat) => {
    setExportingFormat(format)
    setExportError(null)
    setExportNotice(null)
    try {
      const file = await exportQuizReport(quiz.id, {
        format,
        attempt_scope: scope,
        ...(groupId !== undefined ? { group_id: groupId } : {}),
      })
      const base = slugify(quiz.title) || 'quiz'
      const filename = file.filename ?? `${base}-report.${format}`
      triggerBlobDownload(file.blob, filename)
      setExportNotice(t('quiz.analysis.exportSuccess', { filename }))
    } catch (cause: unknown) {
      setExportError(
        toFormError(cause, { 403: t('quiz.analysis.exportForbidden') }, undefined, locale).message,
      )
    } finally {
      setExportingFormat(null)
    }
  }

  return (
    <div className="space-y-6">
      {/* Top Controls & Export Bar (hidden on print) */}
      <div className="flex flex-wrap items-end justify-between gap-3 print:hidden">
        <div className="flex flex-wrap items-end gap-2.5">
          <div className="w-56">
            <Select
              aria-label={t('quiz.analysis.scopeAria')}
              name="attempt-scope"
              value={scope}
              options={scopeOptions}
              onChange={(event) => setScope(event.target.value as QuizReportAttemptScope)}
            />
          </div>
          <CourseGroupFilter filter={groupFilter} compact className="w-52" />
        </div>

        <div className="flex flex-wrap items-center gap-2">
          <Button
            variant="secondary"
            size="sm"
            loading={exportingFormat === 'csv'}
            disabled={exportingFormat !== null}
            onClick={() => void handleExport('csv')}
          >
            <Download className="h-4 w-4" aria-hidden="true" />
            <span>
              {exportingFormat === 'csv'
                ? t('quiz.analysis.exporting')
                : t('quiz.analysis.exportCsv')}
            </span>
          </Button>
          <Button
            variant="secondary"
            size="sm"
            loading={exportingFormat === 'xlsx'}
            disabled={exportingFormat !== null}
            onClick={() => void handleExport('xlsx')}
          >
            <FileSpreadsheet className="h-4 w-4" aria-hidden="true" />
            <span>
              {exportingFormat === 'xlsx'
                ? t('quiz.analysis.exporting')
                : t('quiz.analysis.exportXlsx')}
            </span>
          </Button>
          <Button
            variant="secondary"
            size="sm"
            loading={exportingFormat === 'pdf'}
            disabled={exportingFormat !== null}
            onClick={() => void handleExport('pdf')}
          >
            <FileText className="h-4 w-4" aria-hidden="true" />
            <span>
              {exportingFormat === 'pdf'
                ? t('quiz.analysis.exporting')
                : t('quiz.analysis.exportPdf')}
            </span>
          </Button>
          <Button variant="secondary" size="sm" onClick={() => window.print()}>
            <Printer className="h-4 w-4" aria-hidden="true" />
            <span>{t('quiz.analysis.print')}</span>
          </Button>
        </div>
      </div>

      {exportNotice !== null && (
        <p role="status" className="text-sm font-medium text-success-foreground print:hidden">
          {exportNotice}
        </p>
      )}
      {exportError !== null && <ErrorNotice message={exportError} />}

      {query.isPending ? (
        <p aria-live="polite" className="py-6 text-sm text-text-muted">
          {t('quiz.analysis.loading')}
        </p>
      ) : query.isError ? (
        <ErrorNotice
          message={
            toFormError(query.error, { 403: t('quiz.analysis.forbidden') }, undefined, locale)
              .message
          }
          onRetry={() => void query.refetch()}
        />
      ) : (
        <AnalysisContent report={query.data} scopeLabel={activeScopeLabel} />
      )}
    </div>
  )
}
