import { Download, FolderInput, Pencil, Plus, Trash2, Upload } from 'lucide-react'
import { useEffect, useMemo, useState } from 'react'
import { Link, useSearchParams } from 'react-router'
import {
  Button,
  buttonClassName,
  Checkbox,
  Dialog,
  Input,
  Select,
} from '../../../components/ui/index.ts'
import { SafeContent } from '../../../components/ui/SafeContent.tsx'
import { useI18n } from '../../../core/i18n/index.ts'
import { ExtensionSlot } from '../../../core/plugins/index.ts'
import { ApiError } from '../../../api/types.ts'
import { formatScore } from '../../activities/utils/format.ts'
import { ErrorNotice } from '../../courses/components/Feedback.tsx'
import { Pagination } from '../../courses/components/Pagination.tsx'
import { formatDate, toFormError } from '../../courses/utils/format.ts'
import { isQuestionKind } from '../guards.ts'
import {
  useQuestionCategoriesQuery,
  useQuestionMutations,
  useQuestionsQuery,
} from '../hooks/useQuizQueries.ts'
import type { Question, QuestionKind } from '../types.ts'
import { getQuestionKindLabel } from '../utils/format.ts'
import {
  flattenQuestionCategories,
  questionCategorySelectOptions,
} from '../utils/questionCategories.ts'
import { correctOptionIdSet } from '../utils/questionImport.ts'
import { weightsById } from '../utils/weightedOptions.ts'
import {
  editQuestionRoute,
  exportQuestionsRoute,
  importQuestionsRoute,
  newQuestionRoute,
} from '../utils/routes.ts'
import { QuestionCategoryTree } from './QuestionCategoryTree.tsx'
import { QuestionOptionsPreview } from './QuestionOptionsPreview.tsx'
import { QuestionPreviewButton } from './QuestionPreviewButton.tsx'

const PAGE_SIZE = 20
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

export interface QuestionBankPanelProps {
  readonly courseId: string
  /** When false (Edit Mode off), authoring mutations stay hidden. */
  readonly canEdit?: boolean
}

/** The course's question bank: category tree, filters, bulk move, and add/edit/delete. */
export function QuestionBankPanel({ courseId, canEdit = true }: QuestionBankPanelProps) {
  const { t, locale, formatNumber } = useI18n()
  const [searchParams, setSearchParams] = useSearchParams()
  const selectedCategoryId = searchParams.get('category_id') ?? ''
  const includeSubcategories = searchParams.get('include_subcategories') === 'true'

  const [search, setSearch] = useState('')
  const [kind, setKind] = useState('')
  const [tag, setTag] = useState('')
  const [page, setPage] = useState(1)
  const [selectedIds, setSelectedIds] = useState<ReadonlySet<string>>(new Set())
  const [moveTargetId, setMoveTargetId] = useState('')
  const [moveNotice, setMoveNotice] = useState<string | null>(null)
  const [moveError, setMoveError] = useState<string | null>(null)
  const [deleting, setDeleting] = useState<Question | null>(null)
  const [deleteError, setDeleteError] = useState<string | null>(null)

  const settledSearch = useSettled(search.trim())
  const settledTag = useSettled(tag.trim())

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
  const moveOptions = useMemo(
    () => [
      { value: '', label: t('quiz.bank.moveTargetPlaceholder') },
      ...questionCategorySelectOptions(categoryNodes, { showCounts: true }),
    ],
    [categoryNodes, t],
  )

  const query = useQuestionsQuery(courseId, {
    limit: PAGE_SIZE,
    offset: (page - 1) * PAGE_SIZE,
    ...(isQuestionKind(kind) ? { kind } : {}),
    ...(settledTag !== '' ? { tag: settledTag } : {}),
    ...(settledSearch !== '' ? { search: settledSearch } : {}),
    ...(selectedCategoryId !== '' ? { category_id: selectedCategoryId } : {}),
    ...(selectedCategoryId !== '' && includeSubcategories
      ? { include_subcategories: true }
      : {}),
  })
  const { remove, move } = useQuestionMutations(courseId)

  const items = query.data?.items ?? []
  const total = query.data?.total ?? 0
  const filtered =
    kind !== '' || settledTag !== '' || settledSearch !== '' || selectedCategoryId !== ''
  const forbidden =
    (query.error instanceof ApiError && query.error.status === 403) ||
    (categoriesQuery.error instanceof ApiError && categoriesQuery.error.status === 403)

  const updateCategoryParams = (nextCategoryId: string, nextIncludeSub: boolean) => {
    setSearchParams(
      (current) => {
        const next = new URLSearchParams(current)
        if (nextCategoryId !== '') {
          next.set('category_id', nextCategoryId)
          if (nextIncludeSub) {
            next.set('include_subcategories', 'true')
          } else {
            next.delete('include_subcategories')
          }
        } else {
          next.delete('category_id')
          next.delete('include_subcategories')
        }
        return next
      },
      { replace: true },
    )
    setPage(1)
    setSelectedIds(new Set())
    setMoveNotice(null)
    setMoveError(null)
  }

  const pageItemIds = items.map((item) => item.id)
  const allOnPageSelected =
    pageItemIds.length > 0 && pageItemIds.every((id) => selectedIds.has(id))

  const toggleSelectAllOnPage = () => {
    setMoveNotice(null)
    setSelectedIds((current) => {
      const next = new Set(current)
      if (allOnPageSelected) {
        for (const id of pageItemIds) {
          next.delete(id)
        }
      } else {
        for (const id of pageItemIds) {
          next.add(id)
        }
      }
      return next
    })
  }

  const toggleSelectOne = (questionId: string) => {
    setMoveNotice(null)
    setSelectedIds((current) => {
      const next = new Set(current)
      if (next.has(questionId)) {
        next.delete(questionId)
      } else {
        next.add(questionId)
      }
      return next
    })
  }

  const handleBulkMove = async () => {
    if (selectedIds.size === 0 || moveTargetId === '') {
      return
    }
    setMoveError(null)
    setMoveNotice(null)
    try {
      const result = await move.mutateAsync({
        question_ids: [...selectedIds],
        target_category_id: moveTargetId,
      })
      const targetName = categoryNameById.get(result.target_category_id) ?? ''
      setMoveNotice(
        t('quiz.bank.movedNotice', {
          count: formatNumber(result.moved_count),
          category: targetName,
        }),
      )
      setSelectedIds(new Set())
      setMoveTargetId('')
    } catch (err) {
      setMoveError(
        toFormError(err, { 403: t('quiz.bank.deleteForbidden') }, undefined, locale).message,
      )
    }
  }

  const confirmDelete = async () => {
    if (deleting === null) {
      return
    }
    setDeleteError(null)
    try {
      await remove.mutateAsync(deleting.id)
      setSelectedIds((current) => {
        if (!current.has(deleting.id)) {
          return current
        }
        const next = new Set(current)
        next.delete(deleting.id)
        return next
      })
      setDeleting(null)
    } catch (error) {
      setDeleteError(
        toFormError(
          error,
          { 403: t('quiz.bank.deleteForbidden') },
          { question_in_use: t('quiz.bank.deleteInUse') },
          locale,
        ).message,
      )
    }
  }

  const kindOptions = [
    { value: '', label: t('quiz.bank.allKinds') },
    ...QUESTION_KINDS.map((value) => ({ value, label: getQuestionKindLabel(value, locale) })),
  ]

  if (forbidden) {
    return (
      <section aria-labelledby="bank-heading" className="space-y-4">
        <h2 id="bank-heading" className="font-display text-xl font-semibold text-foreground">
          {t('quiz.bank.title')}
        </h2>
        <p className="border-y border-border py-10 text-center text-sm text-text-muted">
          {t('quiz.bank.forbidden')}
        </p>
      </section>
    )
  }

  return (
    <section aria-labelledby="bank-heading" className="space-y-5">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div className="flex flex-wrap items-baseline gap-3">
          <h2 id="bank-heading" className="font-display text-xl font-semibold text-foreground">
            {t('quiz.bank.title')}
          </h2>
          {query.data !== undefined && (
            <span className="font-mono text-xs text-text-muted tabular-nums">
              {t('quiz.bank.count', { count: formatNumber(total) })}
            </span>
          )}
        </div>
        <div className="flex flex-wrap items-center gap-2">
          <ExtensionSlot
            name="quiz.bank.toolbar"
            context={{ courseId, selectedCategoryId }}
          />
          <Link
            to={exportQuestionsRoute(courseId, selectedCategoryId || undefined)}
            className={buttonClassName('secondary', 'md')}
          >
            <Download className="h-4 w-4" aria-hidden="true" />
            <span>{t('quiz.bank.exportQuestions')}</span>
          </Link>
          {canEdit && (
            <>
              <Link
                to={importQuestionsRoute(courseId, selectedCategoryId || undefined)}
                className={buttonClassName('secondary', 'md')}
              >
                <Upload className="h-4 w-4" aria-hidden="true" />
                <span>{t('quiz.bank.importQuestions')}</span>
              </Link>
              <Link
                to={newQuestionRoute(courseId, selectedCategoryId || undefined)}
                className={buttonClassName('primary', 'md')}
              >
                <Plus className="h-4 w-4" aria-hidden="true" />
                <span>{t('quiz.bank.addQuestion')}</span>
              </Link>
            </>
          )}
        </div>
      </div>

      <div className="grid gap-6 lg:grid-cols-[17rem_minmax(0,1fr)] lg:items-start">
        <QuestionCategoryTree
          courseId={courseId}
          categories={categories}
          nodes={categoryNodes}
          selectedCategoryId={selectedCategoryId}
          includeSubcategories={includeSubcategories}
          loading={categoriesQuery.isPending}
          canEdit={canEdit}
          onSelectCategory={(nextId) => updateCategoryParams(nextId, includeSubcategories)}
        />

        <div className="min-w-0 space-y-4">
          <div className="space-y-3">
            <div
              role="search"
              className="grid gap-3 sm:grid-cols-[minmax(0,1fr)_11rem_10rem]"
            >
              <Input
                aria-label={t('quiz.bank.searchAria')}
                name="bank-search"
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
                aria-label={t('quiz.bank.filterKindAria')}
                name="bank-kind"
                value={kind}
                options={kindOptions}
                onChange={(event) => {
                  setKind(event.target.value)
                  setPage(1)
                }}
              />
              <Input
                aria-label={t('quiz.bank.filterTagAria')}
                name="bank-tag"
                placeholder={t('quiz.bank.tagPlaceholder')}
                value={tag}
                onChange={(event) => {
                  setTag(event.target.value)
                  setPage(1)
                }}
                autoComplete="off"
                maxLength={50}
              />
            </div>

            {selectedCategoryId !== '' && (
              <Checkbox
                label={t('quiz.bank.includeSubcategories')}
                checked={includeSubcategories}
                onChange={(event) =>
                  updateCategoryParams(selectedCategoryId, event.target.checked)
                }
              />
            )}
          </div>

          {canEdit && selectedIds.size > 0 && (
            <div
              role="region"
              aria-label={t('quiz.bank.moveTargetLabel')}
              className="flex flex-wrap items-center justify-between gap-3 rounded-md border border-primary/40 bg-primary/5 px-3.5 py-2.5"
            >
              <div className="flex flex-wrap items-center gap-3">
                <span className="text-sm font-medium text-foreground">
                  {t('quiz.bank.selectedCount', { count: formatNumber(selectedIds.size) })}
                </span>
                <Button
                  variant="ghost"
                  size="sm"
                  onClick={() => setSelectedIds(new Set())}
                  disabled={move.isPending}
                >
                  {t('quiz.bank.clearSelection')}
                </Button>
              </div>
              <div className="flex flex-wrap items-center gap-2">
                <Select
                  aria-label={t('quiz.bank.moveTargetLabel')}
                  name="bulk-move-target"
                  value={moveTargetId}
                  options={moveOptions}
                  onChange={(event) => setMoveTargetId(event.target.value)}
                  className="min-w-48"
                />
                <Button
                  variant="primary"
                  size="sm"
                  disabled={moveTargetId === '' || move.isPending}
                  onClick={() => void handleBulkMove()}
                >
                  <FolderInput className="h-3.5 w-3.5" aria-hidden="true" />
                  <span>{move.isPending ? t('quiz.bank.moving') : t('quiz.bank.moveAction')}</span>
                </Button>
              </div>
            </div>
          )}

          {moveNotice !== null && (
            <p
              role="status"
              className="rounded-sm border border-success/40 bg-success/10 px-3.5 py-2 text-sm text-success-foreground"
            >
              {moveNotice}
            </p>
          )}
          {moveError !== null && <ErrorNotice message={moveError} />}

          {query.isError && (
            <ErrorNotice
              message={toFormError(query.error, undefined, undefined, locale).message}
              onRetry={() => void query.refetch()}
            />
          )}

          {query.isPending ? (
            <p aria-live="polite" className="py-10 text-center text-sm text-text-muted">
              {t('quiz.bank.loading')}
            </p>
          ) : items.length === 0 ? (
            <p className="border-y border-border py-10 text-center text-sm text-text-muted">
              {filtered ? t('quiz.bank.emptyFiltered') : t('quiz.bank.emptyAll')}
            </p>
          ) : (
            <div className="overflow-x-auto border-y border-border">
              <table className="w-full text-start text-sm">
                <thead className="border-b border-border text-xs text-text-muted">
                  <tr>
                    {canEdit && (
                      <th scope="col" className="w-10 py-2.5 pe-2 font-medium">
                        <input
                          type="checkbox"
                          aria-label={t('quiz.bank.selectAllPage')}
                          checked={allOnPageSelected}
                          onChange={toggleSelectAllOnPage}
                          className="h-4 w-4 cursor-pointer accent-primary"
                        />
                      </th>
                    )}
                    <th scope="col" className="py-2.5 pe-4 text-start font-medium">
                      {t('quiz.bank.colQuestion')}
                    </th>
                    <th scope="col" className="py-2.5 pe-4 text-start font-medium">
                      {t('quiz.bank.colKind')}
                    </th>
                    <th scope="col" className="py-2.5 pe-4 text-end font-medium">
                      {t('quiz.bank.colPoints')}
                    </th>
                    <th
                      scope="col"
                      className="hidden py-2.5 pe-4 text-start font-medium md:table-cell"
                    >
                      {t('quiz.bank.colUpdated')}
                    </th>
                    {canEdit && (
                      <th scope="col" className="py-2.5 text-end font-medium">
                        <span className="sr-only">{t('quiz.bank.colActions')}</span>
                      </th>
                    )}
                  </tr>
                </thead>
                <tbody className="divide-y divide-border">
                  {items.map((question) => {
                    const checked = selectedIds.has(question.id)
                    const catName =
                      question.category_id !== undefined
                        ? categoryNameById.get(question.category_id)
                        : undefined
                    const options = question.payload.options ?? []
                    return (
                      <tr key={question.id} className={checked ? 'bg-primary/5' : undefined}>
                        {canEdit && (
                          <td className="py-3 pe-2 align-top">
                            <input
                              type="checkbox"
                              aria-label={t('quiz.bank.selectQuestionAria')}
                              checked={checked}
                              onChange={() => toggleSelectOne(question.id)}
                              className="mt-0.5 h-4 w-4 cursor-pointer accent-primary"
                            />
                          </td>
                        )}
                        <td className="max-w-md py-3 pe-4 align-top">
                          <SafeContent
                            content={question.prompt}
                            format="markdown"
                            className="line-clamp-3 max-w-none text-sm [&_img]:max-h-16 [&_p]:m-0"
                          />
                          {options.length > 0 && (
                            <QuestionOptionsPreview
                              options={options}
                              correctIds={correctOptionIdSet(question)}
                              {...(question.kind === 'weighted_mcq'
                                ? { weights: weightsById(question.payload.options) }
                                : {})}
                            />
                          )}
                          {(catName !== undefined || question.tags.length > 0) && (
                            <div className="mt-1.5 flex flex-wrap items-center gap-1.5">
                              {catName !== undefined && (
                                <span className="rounded-sm border border-border bg-surface-muted px-1.5 py-0.5 text-xs text-text-muted">
                                  {catName}
                                </span>
                              )}
                              {question.tags.map((item) => (
                                <span
                                  key={item}
                                  translate="no"
                                  className="rounded-sm bg-surface-muted px-1.5 py-0.5 text-xs text-text-muted"
                                >
                                  #{item}
                                </span>
                              ))}
                            </div>
                          )}
                        </td>
                        <td className="py-3 pe-4 align-top whitespace-nowrap text-text-muted">
                          {getQuestionKindLabel(question.kind, locale)}
                        </td>
                        <td className="py-3 pe-4 text-end align-top font-mono whitespace-nowrap text-foreground tabular-nums">
                          {formatScore(question.default_points, locale)}
                        </td>
                        <td className="hidden py-3 pe-4 align-top whitespace-nowrap text-text-muted tabular-nums md:table-cell">
                          {formatDate(question.updated_at, locale)}
                        </td>
                        {canEdit && (
                          <td className="py-3 text-end align-top whitespace-nowrap">
                            <div className="inline-flex items-center gap-1">
                              <QuestionPreviewButton
                                courseId={courseId}
                                questionId={question.id}
                              />
                              <Link
                                to={editQuestionRoute(courseId, question.id)}
                                aria-label={t('quiz.bank.editQuestion')}
                                title={t('quiz.bank.editQuestion')}
                                className={buttonClassName('ghost', 'sm')}
                              >
                                <Pencil className="h-3.5 w-3.5" aria-hidden="true" />
                              </Link>
                              <Button
                                variant="ghost"
                                size="sm"
                                className="text-danger hover:text-danger"
                                aria-label={t('quiz.bank.deleteQuestion')}
                                title={t('quiz.bank.deleteQuestion')}
                                onClick={() => {
                                  setDeleteError(null)
                                  setDeleting(question)
                                }}
                              >
                                <Trash2 className="h-3.5 w-3.5" aria-hidden="true" />
                              </Button>
                            </div>
                          </td>
                        )}
                      </tr>
                    )
                  })}
                </tbody>
              </table>
            </div>
          )}

          <Pagination
            page={page}
            pageSize={PAGE_SIZE}
            total={total}
            busy={query.isFetching}
            onPageChange={setPage}
          />
        </div>
      </div>

      {deleting !== null && (
        <Dialog
          open
          onClose={() => setDeleting(null)}
          title={t('quiz.bank.deleteQuestion')}
          size="sm"
          footer={
            <>
              <Button onClick={() => setDeleting(null)} disabled={remove.isPending}>
                {t('common.cancel')}
              </Button>
              <Button
                variant="danger"
                onClick={() => void confirmDelete()}
                disabled={remove.isPending}
              >
                {remove.isPending ? t('common.deleting') : t('common.delete')}
              </Button>
            </>
          }
        >
          <div className="space-y-3">
            {deleteError !== null && <ErrorNotice message={deleteError} />}
            <SafeContent
              content={deleting.prompt}
              format="markdown"
              className="line-clamp-3 text-sm"
            />
            <p className="text-sm text-text-muted">{t('quiz.bank.deleteNote')}</p>
          </div>
        </Dialog>
      )}
    </section>
  )
}
