import { useEffect, useId, useMemo, useState } from 'react'
import { Link } from 'react-router'
import { Button, Checkbox, Dialog, Input, Select } from '../../../components/ui/index.ts'
import { SafeContent } from '../../../components/ui/SafeContent.tsx'
import { useI18n } from '../../../core/i18n/index.ts'
import { formatScore } from '../../activities/utils/format.ts'
import { ErrorNotice } from '../../courses/components/Feedback.tsx'
import { Pagination } from '../../courses/components/Pagination.tsx'
import { toFormError } from '../../courses/utils/format.ts'
import { isQuestionKind } from '../guards.ts'
import { useQuestionCategoriesQuery, useQuestionsQuery } from '../hooks/useQuizQueries.ts'
import type { Question, QuestionKind, QuizSection } from '../types.ts'
import { getQuestionKindLabel } from '../utils/format.ts'
import {
  flattenQuestionCategories,
  questionCategorySelectOptions,
} from '../utils/questionCategories.ts'
import { QuestionPreviewButton } from './QuestionPreviewButton.tsx'
import { SectionSelect } from './SectionSelect.tsx'

const PAGE_SIZE = 10
const SHOW_ALL_LIMIT = 500
const QUESTION_KINDS: readonly QuestionKind[] = [
  'mcq',
  'weighted_mcq',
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
  /** The quiz's sub-tests, in order; without any, there is no target to choose. */
  readonly sections: readonly QuizSection[]
  readonly initialSectionId: string | null
  readonly onAdd: (questions: readonly Question[], sectionId: string | null) => void
  readonly onClose: () => void
}

/** Picks questions from the course's bank, across pages, categories, and filters. */
export function QuestionPickerDialog({
  courseId,
  included,
  sections,
  initialSectionId,
  onAdd,
  onClose,
}: QuestionPickerDialogProps) {
  const { t, locale, formatNumber } = useI18n()
  const listId = useId()
  const selectAllId = useId()
  const [search, setSearch] = useState('')
  const [kind, setKind] = useState('')
  const [categoryId, setCategoryId] = useState('')
  const [includeSubcategories, setIncludeSubcategories] = useState(true)
  const [page, setPage] = useState(1)
  const [showAll, setShowAll] = useState(false)
  const settledSearch = useSettled(search.trim())
  const [sectionId, setSectionId] = useState(initialSectionId)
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
    limit: showAll ? SHOW_ALL_LIMIT : PAGE_SIZE,
    offset: showAll ? 0 : (page - 1) * PAGE_SIZE,
    ...(isQuestionKind(kind) ? { kind } : {}),
    ...(settledSearch !== '' ? { search: settledSearch } : {}),
    ...(categoryId !== '' ? { category_id: categoryId } : {}),
    ...(categoryId !== '' && includeSubcategories ? { include_subcategories: true } : {}),
  })
  const items = useMemo(() => query.data?.items ?? [], [query.data?.items])
  const total = query.data?.total ?? 0
  const filtered = kind !== '' || settledSearch !== '' || categoryId !== ''

  const selectableItems = useMemo(
    () => items.filter((question) => !included.has(question.id)),
    [included, items],
  )
  const selectedVisibleCount = useMemo(
    () => selectableItems.filter((question) => picked.has(question.id)).length,
    [picked, selectableItems],
  )
  const allVisibleSelected =
    selectableItems.length > 0 && selectedVisibleCount === selectableItems.length
  const someVisibleSelected =
    selectedVisibleCount > 0 && selectedVisibleCount < selectableItems.length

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

  const toggleSelectAllVisible = () => {
    if (selectableItems.length === 0) {
      return
    }
    setPicked((current) => {
      const next = new Map(current)
      if (allVisibleSelected) {
        for (const question of selectableItems) {
          next.delete(question.id)
        }
      } else {
        for (const question of selectableItems) {
          if (!next.has(question.id)) {
            next.set(question.id, question)
          }
        }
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
              onAdd([...picked.values()], sectionId)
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
        {sections.length > 0 && (
          <SectionSelect sections={sections} value={sectionId} onChange={setSectionId} />
        )}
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
          <div className="space-y-2">
            <div className="flex flex-wrap items-center justify-between gap-2 px-1">
              <label
                htmlFor={selectAllId}
                className="inline-flex cursor-pointer items-center gap-2.5 text-xs font-medium text-foreground has-disabled:cursor-not-allowed has-disabled:text-text-muted"
              >
                <input
                  id={selectAllId}
                  ref={(node) => {
                    if (node !== null) {
                      node.indeterminate = someVisibleSelected
                    }
                  }}
                  type="checkbox"
                  checked={allVisibleSelected}
                  disabled={selectableItems.length === 0}
                  onChange={toggleSelectAllVisible}
                  className="h-4 w-4 cursor-pointer accent-primary disabled:cursor-not-allowed disabled:opacity-50"
                />
                <span>{t('quiz.picker.selectAllVisible')}</span>
              </label>
              {picked.size > 0 && (
                <span className="font-mono text-xs text-text-muted tabular-nums">
                  {t('quiz.picker.selectedCount', { count: formatNumber(picked.size) })}
                </span>
              )}
            </div>

            <ul
              id={listId}
              aria-label={t('quiz.picker.listAria')}
              className="max-h-96 divide-y divide-border overflow-y-auto border-y border-border"
            >
              {items.map((question) => {
                const already = included.has(question.id)
                const inputId = `${listId}-${question.id}`
                const catName =
                  question.category_id !== undefined
                    ? categoryNameById.get(question.category_id)
                    : undefined
                return (
                  <li key={question.id} className="flex items-start gap-2 px-1 py-3">
                    <label
                      htmlFor={inputId}
                      className="flex min-w-0 flex-1 cursor-pointer items-start gap-3 has-disabled:cursor-not-allowed"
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
                        <SafeContent
                          content={question.prompt}
                          format="markdown"
                          className="line-clamp-2 max-w-none text-sm [&_img]:max-h-12 [&_p]:m-0"
                        />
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
                            <span translate="no">
                              {question.tags.map((tag) => `#${tag}`).join(' ')}
                            </span>
                          )}
                        </span>
                      </span>
                    </label>
                    <QuestionPreviewButton courseId={courseId} questionId={question.id} />
                  </li>
                )
              })}
            </ul>

            {showAll && total > SHOW_ALL_LIMIT && (
              <p className="text-xs text-text-muted">
                {t('quiz.picker.showAllCapNote', {
                  shown: formatNumber(items.length),
                  total: formatNumber(total),
                })}
              </p>
            )}
          </div>
        )}

        <div className="flex flex-wrap items-center justify-between gap-3">
          <div className="min-w-0 flex-1">
            {!showAll && (
              <Pagination
                page={page}
                pageSize={PAGE_SIZE}
                total={total}
                busy={query.isFetching}
                onPageChange={setPage}
              />
            )}
          </div>
          {(total > PAGE_SIZE || showAll) && (
            <Button
              variant="ghost"
              size="sm"
              disabled={query.isFetching}
              onClick={() => {
                setShowAll((current) => !current)
                setPage(1)
              }}
            >
              {showAll
                ? t('quiz.picker.showPaginated')
                : t('quiz.picker.showAll', { total: formatNumber(total) })}
            </Button>
          )}
        </div>
      </div>
    </Dialog>
  )
}
