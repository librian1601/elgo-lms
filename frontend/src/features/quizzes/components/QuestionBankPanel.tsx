import { Pencil, Plus, Trash2 } from 'lucide-react'
import { useState } from 'react'
import { Link, useSearchParams } from 'react-router'
import { useReturnToState } from '../../../components/layout/formPageNavigation.ts'
import {
  Button,
  buttonClassName,
  Input,
  Select,
  Table,
  TableBody,
  TableCell,
  TableEmpty,
  TableHead,
  TableHeaderCell,
  TableRow,
} from '../../../components/ui/index.ts'
import { SafeContent } from '../../../components/ui/SafeContent.tsx'
import { useI18n } from '../../../core/i18n/index.ts'
import { formatScore } from '../../activities/utils/format.ts'
import { ConfirmDialog } from '../../courses/components/ConfirmDialog.tsx'
import { ErrorNotice } from '../../courses/components/Feedback.tsx'
import { Pagination } from '../../courses/components/Pagination.tsx'
import {
  usePageParam,
  useSearchParamInput,
  useUpdateParams,
} from '../../courses/hooks/useUrlState.ts'
import { toFormError } from '../../courses/utils/format.ts'
import { isQuestionKind } from '../guards.ts'
import { useQuestionMutations, useQuestionsQuery } from '../hooks/useQuizQueries.ts'
import type { Question, QuestionKind } from '../types.ts'
import { getQuestionKindLabel } from '../utils/format.ts'
import { editQuestionRoute, newQuestionRoute } from '../utils/routes.ts'

const PAGE_SIZE = 20
const QUESTION_KINDS: readonly QuestionKind[] = [
  'mcq',
  'multi_select',
  'true_false',
  'short_answer',
  'essay',
]

export interface QuestionBankPanelProps {
  readonly courseId: string
  /** Authoring actions (add/edit/delete) appear only when Edit Mode is active. */
  readonly canEdit?: boolean
}

/** The question bank of a course: every question its quizzes can use. */
export function QuestionBankPanel({ courseId, canEdit = true }: QuestionBankPanelProps) {
  const { t, locale, formatDate, formatNumber } = useI18n()
  const [params] = useSearchParams()
  const update = useUpdateParams()
  const [page, setPage] = usePageParam()
  const search = useSearchParamInput('search')
  const tag = useSearchParamInput('tag')
  const rawKind = params.get('kind')
  const kind = isQuestionKind(rawKind) ? rawKind : undefined
  const query = useQuestionsQuery(courseId, {
    limit: PAGE_SIZE,
    offset: (page - 1) * PAGE_SIZE,
    ...(kind !== undefined ? { kind } : {}),
    ...(tag.committed.trim() !== '' ? { tag: tag.committed.trim() } : {}),
    ...(search.committed.trim() !== '' ? { search: search.committed.trim() } : {}),
  })
  const { remove } = useQuestionMutations(courseId)
  // The form page comes back here with the same search, filters and page.
  const returnTo = useReturnToState()
  const [deleting, setDeleting] = useState<Question | null>(null)
  const items = query.data?.items ?? []
  const filtered = kind !== undefined || tag.committed !== '' || search.committed !== ''

  const kindFilterOptions = [
    { value: '', label: t('quiz.bank.allKinds') },
    ...QUESTION_KINDS.map((value) => ({ value, label: getQuestionKindLabel(value, locale) })),
  ]

  return (
    <div className="space-y-4">
      <div className="flex flex-wrap items-end justify-between gap-3">
        <div>
          <h2 className="font-display text-xl font-semibold text-foreground">
            {t('quiz.bank.title')}
          </h2>
          <p className="text-sm text-text-muted tabular-nums">
            {query.data !== undefined
              ? t('quiz.bank.count', { count: formatNumber(query.data.total) })
              : ''}
          </p>
        </div>
        {canEdit && (
          <Link
            to={newQuestionRoute(courseId)}
            state={returnTo}
            className={buttonClassName('primary')}
          >
            <Plus className="h-4 w-4" aria-hidden="true" />
            <span>{t('quiz.bank.addQuestion')}</span>
          </Link>
        )}
      </div>

      <div role="search" className="grid gap-3 sm:grid-cols-[minmax(0,1fr)_12rem_12rem]">
        <Input
          aria-label={t('quiz.bank.searchAria')}
          name="search"
          type="search"
          placeholder={t('quiz.bank.searchPlaceholder')}
          value={search.input}
          onChange={(event) => search.onChange(event.target.value)}
          autoComplete="off"
          maxLength={200}
        />
        <Select
          aria-label={t('quiz.bank.filterKindAria')}
          name="kind"
          value={kind ?? ''}
          options={kindFilterOptions}
          onChange={(event) => update({ kind: event.target.value, page: null })}
        />
        <Input
          aria-label={t('quiz.bank.filterTagAria')}
          name="tag"
          placeholder={t('quiz.bank.tagPlaceholder')}
          value={tag.input}
          onChange={(event) => tag.onChange(event.target.value)}
          autoComplete="off"
          spellCheck={false}
          maxLength={50}
        />
      </div>

      {query.isError && (
        <ErrorNotice
          message={
            toFormError(query.error, { 403: t('quiz.bank.forbidden') }, undefined, locale).message
          }
          onRetry={() => void query.refetch()}
        />
      )}

      <Table>
        <TableHead>
          <TableRow>
            <TableHeaderCell>{t('quiz.bank.colQuestion')}</TableHeaderCell>
            <TableHeaderCell>{t('quiz.bank.colKind')}</TableHeaderCell>
            <TableHeaderCell className="text-end">{t('quiz.bank.colPoints')}</TableHeaderCell>
            <TableHeaderCell>{t('quiz.bank.colUpdated')}</TableHeaderCell>
            {canEdit && (
              <TableHeaderCell className="text-end">{t('quiz.bank.colActions')}</TableHeaderCell>
            )}
          </TableRow>
        </TableHead>
        <TableBody>
          {query.isPending ? (
            <TableEmpty colSpan={canEdit ? 5 : 4} message={t('quiz.bank.loading')} />
          ) : items.length === 0 ? (
            <TableEmpty
              colSpan={canEdit ? 5 : 4}
              message={
                page > 1
                  ? t('catalog.emptyPage')
                  : filtered
                    ? t('quiz.bank.emptyFiltered')
                    : t('quiz.bank.emptyAll')
              }
            />
          ) : (
            items.map((question) => (
              <TableRow key={question.id}>
                <TableCell className="min-w-64">
                  <SafeContent
                    content={question.prompt}
                    format="text"
                    className="line-clamp-2 max-w-md text-sm"
                  />
                  {question.tags.length > 0 && (
                    <p className="mt-1 truncate text-xs text-text-muted" translate="no">
                      {question.tags.map((item) => `#${item}`).join(' ')}
                    </p>
                  )}
                </TableCell>
                <TableCell className="whitespace-nowrap">
                  {getQuestionKindLabel(question.kind, locale)}
                </TableCell>
                <TableCell mono className="text-end">
                  {formatScore(question.default_points, locale)}
                </TableCell>
                <TableCell className="text-xs whitespace-nowrap text-text-muted tabular-nums">
                  {formatDate(question.updated_at, {
                    day: 'numeric',
                    month: 'short',
                    year: 'numeric',
                  })}
                </TableCell>
                {canEdit && (
                  <TableCell className="text-end whitespace-nowrap">
                    <Link
                      to={editQuestionRoute(courseId, question.id)}
                      state={returnTo}
                      aria-label={t('quiz.bank.editQuestion')}
                      title={t('quiz.bank.editQuestion')}
                      className={buttonClassName('ghost', 'sm')}
                    >
                      <Pencil className="h-3.5 w-3.5" aria-hidden="true" />
                    </Link>
                    <Button
                      variant="ghost-danger"
                      size="sm"
                      aria-label={t('quiz.bank.deleteQuestion')}
                      title={t('quiz.bank.deleteQuestion')}
                      onClick={() => setDeleting(question)}
                    >
                      <Trash2 className="h-3.5 w-3.5" aria-hidden="true" />
                    </Button>
                  </TableCell>
                )}
              </TableRow>
            ))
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

      {deleting !== null && (
        <ConfirmDialog
          title={t('quiz.bank.deleteQuestion')}
          confirmLabel={t('quiz.bank.deleteQuestion')}
          pendingLabel={t('common.deleting')}
          errorByStatus={{ 403: t('quiz.bank.deleteForbidden') }}
          errorByCode={{ question_in_use: t('quiz.bank.deleteInUse') }}
          onConfirm={() => remove.mutateAsync(deleting.id)}
          onClose={() => setDeleting(null)}
        >
          <SafeContent content={deleting.prompt} format="text" className="line-clamp-3 text-sm" />
          <p className="text-text-muted">{t('quiz.bank.deleteNote')}</p>
        </ConfirmDialog>
      )}
    </div>
  )
}
