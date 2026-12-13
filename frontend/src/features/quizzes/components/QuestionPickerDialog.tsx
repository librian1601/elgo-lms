import { useEffect, useId, useMemo, useState } from 'react'
import { Link } from 'react-router'
import { Button, Checkbox, Dialog, Input, Select } from '../../../components/ui/index.ts'
import { useI18n } from '../../../core/i18n/index.ts'
import { formatScore } from '../../activities/utils/format.ts'
import { ErrorNotice } from '../../courses/components/Feedback.tsx'
import { Pagination } from '../../courses/components/Pagination.tsx'
import { toFormError } from '../../courses/utils/format.ts'
import { isQuestionKind } from '../guards.ts'
import { useQuestionCategoriesQuery, useQuestionsQuery } from '../hooks/useQuizQueries.ts'
import type { Question, QuestionKind } from '../types.ts'
import { getQuestionKindLabel } from '../utils/format.ts'
import {
  flattenQuestionCategories,
  questionCategorySelectOptions,
  questionPromptPreview,
} from '../utils/questionCategories.ts'

const PAGE_SIZE = 10
const QUESTION_KINDS: readonly QuestionKind[] = [
  'mcq',
  'multi_select',
  'true_false',
  'short_answer',
  'essay',
]

/** The search text, once typing pauses. */
function useSettled(value: string, delayMs = 300): string {
  const [settled, setSettled] = useState(value)
  useEffect(() => {
    const timer = window.setTimeout(() => setSettled(value), delayMs)
    return () => window.clearTimeout(timer)
  }, [value, delayMs])
  return settled
}

export interface QuestionPickerDialogProps {
  readonly courseId: string
  /** Questions already in the quiz. */
  readonly included: ReadonlySet<string>
  readonly onAdd: (questions: readonly Question[]) => void
  readonly onClose: () => void
}

/** Picks questions from the course's bank, across pages, categories, and filters. */
export function QuestionPickerDialog({
  courseId,
  included,
  onAdd,
  onClose,
}: QuestionPickerDialogProps) {
  const { t, locale, formatNumber } = useI18n()
  const listId = useId()
  const [search, setSearch] = useState('')
  const [kind, setKind] = useState('')
  const [categoryId, setCategoryId] = useState('')
  const [includeSubcategories, setIncludeSubcategories] = useState(true)
  const [page, setPage] = useState(1)
  const settledSearch = useSettled(search.trim())
  // Kept in the order picked, whatever page each came from.
  const [picked, setPicked] = useState<ReadonlyMap<string, Question>>(new Map())

  const categoriesQuery = useQuestionCategoriesQuery(courseId)
  const categories = useMemo(
    () => categoriesQuery.data?.items ?? [],
    [categoriesQuery.data?.items],
  )
  const categoryNodes = useMemo(() => flattenQuestionCategories(categories), [categories])
  const categoryNameById = useMemo(
    () => new Map(categories.map((cat) => [cat.id, cat.name])),
    [categories],
  )
  const categoryOptions = useMemo(
    () => [
      { value: '', label: t('quiz.picker.allCategories') },
      ...questionCategorySelectOptions(categoryNodes, { showCounts: true }),
    ],
    [categoryNodes, t],
  )

  const query = useQuestionsQuery(courseId, {
    limit: PAGE_SIZE,
    offset: (page - 1) * PAGE_SIZE,
    ...(isQuestionKind(kind) ? { kind } : {}),
    ...(settledSearch !== '' ? { search: settledSearch } : {}),
    ...(categoryId !== '' ? { category_id: categoryId } : {}),
    ...(categoryId !== '' && includeSubcategories ? { include_subcategories: true } : {}),
  })
  const items = query.data?.items ?? []
  const filtered = kind !== '' || settledSearch !== '' || categoryId !== ''

  const kindOptions = [
    { value: '', label: t('quiz.bank.allKinds') },
    ...QUESTION_KINDS.map((value) => ({ value, label: getQuestionKindLabel(value, locale) })),
  ]

  const toggle = (question: Question) => {
    setPicked((current) => {
      const next = new Map(current)
      if (next.has(question.id)) {
        next.delete(question.id)
      } else {
        next.set(question.id, question)
      }
      return next
    })
  }

  return (
    <Dialog
      open
      onClose={onClose}
      title={t('quiz.picker.title')}
      description={t('quiz.picker.desc')}
      size="lg"
      footer={
        <>
          <Button onClick={onClose}>{t('common.cancel')}</Button>
          <Button
            variant="primary"
            disabled={picked.size === 0}
            onClick={() => {
              onAdd([...picked.values()])
              onClose()
            }}
          >
            {picked.size === 0
              ? t('quiz.picker.addEmpty')
              : t('quiz.picker.addCount', { count: formatNumber(picked.size) })}
          </Button>
        </>
      }
    >
      <div className="space-y-4">
        <div role="search" className="space-y-3">
          <div className="grid gap-3 sm:grid-cols-[minmax(0,1fr)_12rem_11rem]">
            <Input
              aria-label={t('quiz.bank.searchAria')}
              name="picker-search"
              type="search"
              placeholder={t('quiz.bank.searchPlaceholder')}
              value={search}
              onChange={(event) => {
                setSearch(event.target.value)
                setPage(1)
              }}
              autoComplete="off"
              maxLength={200}
            />
            <Select
              aria-label={t('quiz.picker.filterCategoryAria')}
              name="picker-category"
              value={categoryId}
              options={categoryOptions}
              onChange={(event) => {
                setCategoryId(event.target.value)
                setPage(1)
              }}
            />
            <Select
              aria-label={t('quiz.bank.filterKindAria')}
              name="picker-kind"
              value={kind}
              options={kindOptions}
              onChange={(event) => {
                setKind(event.target.value)
                setPage(1)
              }}
            />
          </div>
          {categoryId !== '' && (
            <Checkbox
              label={t('quiz.bank.includeSubcategories')}
              checked={includeSubcategories}
              onChange={(event) => {
                setIncludeSubcategories(event.target.checked)
                setPage(1)
              }}
            />
          )}
        </div>

        {query.isError && (
          <ErrorNotice
            message={toFormError(query.error, undefined, undefined, locale).message}
            onRetry={() => void query.refetch()}
          />
        )}

        {query.isPending ? (
          <p aria-live="polite" className="py-6 text-sm text-text-muted">
            {t('quiz.bank.loading')}
          </p>
        ) : items.length === 0 ? (
          <div className="space-y-2 py-6 text-sm text-text-muted">
            <p>{filtered ? t('quiz.bank.emptyFiltered') : t('quiz.picker.emptyBank')}</p>
            {!filtered && (
              <Link
                to={`/courses/${encodeURIComponent(courseId)}?tab=questions`}
                className="font-medium text-primary underline-offset-4 hover:underline"
              >
                {t('quiz.picker.openBankLink')}
              </Link>
            )}
          </div>
        ) : (
          <ul
            id={listId}
            aria-label={t('quiz.picker.listAria')}
            className="divide-y divide-border border-y border-border"
          >
            {items.map((question) => {
              const already = included.has(question.id)
              const inputId = `${listId}-${question.id}`
              const preview = questionPromptPreview(
                question.prompt,
                t('quiz.bank.imageOnlyPrompt'),
              )
              const catName =
                question.category_id !== undefined
                  ? categoryNameById.get(question.category_id)
                  : undefined
              return (
                <li key={question.id}>
                  <label
                    htmlFor={inputId}
                    className="flex cursor-pointer items-start gap-3 px-1 py-3 has-disabled:cursor-not-allowed"
                  >
                    <input
                      id={inputId}
                      type="checkbox"
                      className="mt-1 h-4 w-4 shrink-0 cursor-pointer accent-primary disabled:cursor-not-allowed disabled:opacity-50"
                      checked={already || picked.has(question.id)}
                      disabled={already}
                      onChange={() => toggle(question)}
                    />
                    <span className="min-w-0 flex-1 space-y-1">
                      <span className="line-clamp-2 text-sm wrap-anywhere text-foreground">
                        {preview}
                      </span>
                      <span className="flex flex-wrap items-center gap-x-3 gap-y-1 text-xs text-text-muted">
                        {catName !== undefined && (
                          <span className="rounded-sm border border-border bg-surface-muted px-1.5 py-0.5">
                            {catName}
                          </span>
                        )}
                        <span>{getQuestionKindLabel(question.kind, locale)}</span>
                        <span className="font-mono tabular-nums">
                          {formatScore(question.default_points, locale)} {t('quiz.pointsUnit')}
                        </span>
                        {already && <span>{t('quiz.picker.alreadyInQuiz')}</span>}
                        {question.tags.length > 0 && (
                          <span translate="no">{question.tags.map((tag) => `#${tag}`).join(' ')}</span>
                        )}
                      </span>
                    </span>
                  </label>
                </li>
              )
            })}
          </ul>
        )}

        <Pagination
          page={page}
          pageSize={PAGE_SIZE}
          total={query.data?.total ?? 0}
          busy={query.isFetching}
          onPageChange={setPage}
        />
      </div>
    </Dialog>
  )
}
