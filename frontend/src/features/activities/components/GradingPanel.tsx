import { Download } from 'lucide-react'
import { Link, useSearchParams } from 'react-router'
import { useReturnToState } from '../../../components/layout/formPageNavigation.ts'
import {
  buttonClassName,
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
import { useI18n } from '../../../core/i18n/index.ts'
import { ErrorNotice } from '../../courses/components/Feedback.tsx'
import { Pagination } from '../../courses/components/Pagination.tsx'
import { usePageParam, useUpdateParams } from '../../courses/hooks/useUrlState.ts'
import { toFormError } from '../../courses/utils/format.ts'
import { CourseGroupFilter } from '../../courses/groups/components/CourseGroupFilter.tsx'
import { useCourseGroupFilter } from '../../courses/groups/hooks.ts'
import { resolveDownloadUrl } from '../api.ts'
import { useSubmissionsQuery } from '../hooks/useSubmissionQueries.ts'
import type { AssignmentDetail } from '../types.ts'
import { formatDateTime, formatScore, participantName, submissionRoute } from '../utils/format.ts'

const PAGE_SIZE = 20

/** Every student's submission, oldest first, for whoever may grade. */
export function GradingPanel({ assignment }: { readonly assignment: AssignmentDetail }) {
  const { t, locale, formatNumber } = useI18n()
  const [params] = useSearchParams()
  const update = useUpdateParams()
  const [page, setPage] = usePageParam()
  const raw = params.get('status')
  const status = raw === 'submitted' || raw === 'graded' ? raw : undefined
  const groupFilter = useCourseGroupFilter(assignment.course_id)
  const query = useSubmissionsQuery(assignment.id, {
    limit: PAGE_SIZE,
    offset: (page - 1) * PAGE_SIZE,
    status,
    ...(groupFilter.groupId !== undefined ? { groupId: groupFilter.groupId } : {}),
  })
  // Carries ?status=…&page=…, so saving a grade lands back on this view of the list.
  const returnTo = useReturnToState()
  const items = query.data?.items ?? []

  const statusOptions = [
    { value: '', label: t('grading.filterAll') },
    { value: 'submitted', label: t('grading.filterSubmitted') },
    { value: 'graded', label: t('grading.filterGraded') },
  ]

  return (
    <section aria-labelledby="grading-heading" className="space-y-4 border-t border-border pt-6">
      <div className="flex flex-wrap items-end justify-between gap-3">
        <div>
          <h2 id="grading-heading" className="font-display text-xl font-semibold text-foreground">
            {t('grading.sectionTitle')}
          </h2>
          <p className="text-sm text-text-muted tabular-nums">
            {query.data !== undefined
              ? t('grading.count', { count: formatNumber(query.data.total) })
              : ''}
          </p>
        </div>
        <div className="flex flex-wrap items-end gap-2">
          <CourseGroupFilter className="w-52" filter={groupFilter} compact />
          <div className="w-52">
          <Select
            aria-label={t('grading.filterAria')}
            name="status"
            value={status ?? ''}
            options={statusOptions}
            onChange={(event) => update({ status: event.target.value, page: null })}
          />
          </div>
        </div>
      </div>

      {query.isError && (
        <ErrorNotice
          message={
            toFormError(query.error, { 403: t('grading.forbidden') }, undefined, locale).message
          }
          onRetry={() => void query.refetch()}
        />
      )}

      <Table>
        <TableHead>
          <TableRow>
            <TableHeaderCell>{t('grading.colStudent')}</TableHeaderCell>
            <TableHeaderCell>{t('grading.colSubmitted')}</TableHeaderCell>
            <TableHeaderCell>{t('grading.colAttachment')}</TableHeaderCell>
            <TableHeaderCell>{t('grading.colScore')}</TableHeaderCell>
            <TableHeaderCell className="text-end">{t('grading.colActions')}</TableHeaderCell>
          </TableRow>
        </TableHead>
        <TableBody>
          {query.isPending ? (
            <TableEmpty colSpan={5} message={t('grading.loading')} />
          ) : items.length === 0 ? (
            <TableEmpty
              colSpan={5}
              message={
                page > 1
                  ? t('catalog.emptyPage')
                  : status !== undefined || groupFilter.groupId !== undefined
                    ? t('grading.emptyFiltered')
                    : t('grading.emptyAll')
              }
            />
          ) : (
            items.map((submission) => {
              const name = participantName(submission, locale)
              const graded = submission.score !== undefined
              const actionLabel = graded ? t('grading.editGrade') : t('grading.giveGrade')
              return (
                <TableRow key={submission.id}>
                  <TableCell>
                    <span className="block max-w-56 min-w-36">
                      <span className="block truncate font-medium" title={name}>
                        {name}
                      </span>
                      <span className="block truncate text-xs text-text-muted">
                        {submission.user?.email ?? (submission.user !== undefined ? `@${submission.user.username}` : submission.user_id)}
                      </span>
                    </span>
                  </TableCell>
                  <TableCell>
                    <span className="flex min-w-36 flex-col items-start gap-1">
                      <span className="text-xs text-text-muted tabular-nums">
                        {formatDateTime(submission.submitted_at, locale)}
                      </span>
                      {submission.is_late && (
                        <StatusIndicator
                          label={t('submission.lateBadge')}
                          tone="warning"
                          variant="badge"
                        />
                      )}
                    </span>
                  </TableCell>
                  <TableCell>
                    {submission.download_url !== undefined ? (
                      <a
                        href={resolveDownloadUrl(submission.download_url)}
                        aria-label={t('grading.downloadAria', { name })}
                        title={submission.file_name}
                        className={buttonClassName('ghost', 'sm', '-ms-2.5')}
                      >
                        <Download className="h-3.5 w-3.5" aria-hidden="true" />
                        <span>{t('grading.download')}</span>
                      </a>
                    ) : (
                      <span className="text-xs text-text-muted">{t('grading.noAttachment')}</span>
                    )}
                  </TableCell>
                  <TableCell className="whitespace-nowrap">
                    {graded ? (
                      <span className="font-mono tabular-nums">
                        {formatScore(submission.score ?? 0, locale)} /{' '}
                        {formatScore(assignment.max_score, locale)}
                      </span>
                    ) : (
                      <StatusIndicator
                        label={t('grading.needsGrading')}
                        tone="warning"
                        variant="badge"
                      />
                    )}
                  </TableCell>
                  <TableCell className="text-end whitespace-nowrap">
                    <Link
                      to={submissionRoute(assignment, submission.id)}
                      state={returnTo}
                      aria-label={`${actionLabel} ${name}`}
                      className={buttonClassName(graded ? 'ghost' : 'secondary', 'sm')}
                    >
                      {actionLabel}
                    </Link>
                  </TableCell>
                </TableRow>
              )
            })
          )}
        </TableBody>
      </Table>

      <Pagination
        page={page}
        pageSize={PAGE_SIZE}
        total={query.data?.total ?? 0}
        busy={query.isFetching}
        onPageChange={setPage}
      />
    </section>
  )
}
