import { Download, FolderInput, Plus, Trash2, Upload } from 'lucide-react'
import { useCallback, useEffect, useMemo, useReducer, useState } from 'react'
import { Link, useSearchParams } from 'react-router'
import {
  Button,
  buttonClassName,
  Checkbox,
  Input,
  Select,
} from '../../../components/ui/index.ts'
import { SafeContent } from '../../../components/ui/SafeContent.tsx'
import { useI18n } from '../../../core/i18n/index.ts'
import { ExtensionSlot } from '../../../core/plugins/index.ts'
import { ApiError } from '../../../api/types.ts'
import { ConfirmDialog } from '../../courses/components/ConfirmDialog.tsx'
import { ErrorNotice } from '../../courses/components/Feedback.tsx'
import { Pagination } from '../../courses/components/Pagination.tsx'
import { toFormError } from '../../courses/utils/format.ts'
import { isQuestionKind } from '../guards.ts'
import {
  useQuestionCategoriesQuery,
  useQuestionMutations,
  useQuestionsQuery,
} from '../hooks/useQuizQueries.ts'
import type { Question, QuestionKind } from '../types.ts'
import { bankMoveErrors } from '../utils/bankErrors.ts'
import { getQuestionKindLabel } from '../utils/format.ts'
import {
  flattenQuestionCategories,
  questionCategorySelectOptions,
} from '../utils/questionCategories.ts'
import {
  BANK_BATCH_LIMIT,
  BANK_PAGE_SIZE,
  bankRange,
  bankScopeKey,
  bankViewReducer,
  canToggleShowAll,
  initialBankView,
  isShowAllCapped,
  lastBankPage,
  visibleSelection,
} from '../utils/questionBank.ts'
import {
  exportQuestionsRoute,
  importQuestionsRoute,
  newQuestionRoute,
} from '../utils/routes.ts'
import { QuestionBankNotice } from './QuestionBankNotice.tsx'
import { QuestionBankRow } from './QuestionBankRow.tsx'
import { QuestionCategoryTree } from './QuestionCategoryTree.tsx'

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

/** The course's question bank: category tree, filters, bulk move and delete, and add/edit/delete. */
export function QuestionBankPanel({ courseId, canEdit = true }: QuestionBankPanelProps) {
  const { t, locale, formatNumber } = useI18n()
  const [searchParams, setSearchParams] = useSearchParams()
  const selectedCategoryId = searchParams.get('category_id') ?? ''
  const includeSubcategories = searchParams.get('include_subcategories') === 'true'

  const [search, setSearch] = useState('')
  const [kind, setKind] = useState('')
  const [tag, setTag] = useState('')
  const [moveTargetId, setMoveTargetId] = useState('')
  const [moveError, setMoveError] = useState<string | null>(null)
  const [deleting, setDeleting] = useState<Question | null>(null)
  const [confirmingBulkDelete, setConfirmingBulkDelete] = useState(false)

  const settledSearch = useSettled(search.trim())
  const settledTag = useSettled(tag.trim())

  const scope = bankScopeKey({
    courseId,
    categoryId: selectedCategoryId,
    includeSubcategories,
    kind,
    search: settledSearch,
    tag: settledTag,
  })
  const [view, dispatch] = useReducer(bankViewReducer, scope, initialBankView)
  if (view.scope !== scope) {
    // Whatever changed the filters, the URL included, starts a fresh view.
    dispatch({ type: 'scopeChanged', scope })
    setMoveError(null)
  }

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
    ...bankRange(view),
    ...(isQuestionKind(kind) ? { kind } : {}),
    ...(settledTag !== '' ? { tag: settledTag } : {}),
    ...(settledSearch !== '' ? { search: settledSearch } : {}),
    ...(selectedCategoryId !== '' ? { category_id: selectedCategoryId } : {}),
    ...(selectedCategoryId !== '' && includeSubcategories
      ? { include_subcategories: true }
      : {}),
  })
  const { remove, move, bulkDelete } = useQuestionMutations(courseId)

  const items = query.data?.items ?? []
  const total = query.data?.total ?? 0
  const lastPage = lastBankPage(total)
  if (
    view.scope === scope &&
    query.isSuccess &&
    !query.isPlaceholderData &&
    view.page > lastPage
  ) {
    dispatch({ type: 'pageChanged', page: lastPage })
  }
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
  }

  const visibleIds = items.map((item) => item.id)
  const visible = visibleSelection(visibleIds, view.selected)
  // The list still shows the previous filters: what is picked now would be
  // out of sight a moment later.
  const selectDisabled = query.isPlaceholderData
  const selectionTooLarge = view.selected.size > BANK_BATCH_LIMIT

  const toggleQuestion = useCallback(
    (questionId: string) => dispatch({ type: 'questionToggled', id: questionId }),
    [dispatch],
  )

  const handleBulkMove = async () => {
    if (view.selected.size === 0 || moveTargetId === '') {
      return
    }
    setMoveError(null)
    try {
      const result = await move.mutateAsync({
        question_ids: [...view.selected],
        target_category_id: moveTargetId,
      })
      dispatch({
        type: 'bulkMoved',
        count: result.moved_count,
        category: categoryNameById.get(result.target_category_id) ?? '',
      })
      setMoveTargetId('')
    } catch (err) {
      setMoveError(
        toFormError(
          err,
          { 403: t('quiz.bank.deleteForbidden') },
          bankMoveErrors('moveQuestions', t),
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
                onChange={(event) => setSearch(event.target.value)}
                autoComplete="off"
                maxLength={200}
              />
              <Select
                aria-label={t('quiz.bank.filterKindAria')}
                name="bank-kind"
                value={kind}
                options={kindOptions}
                onChange={(event) => setKind(event.target.value)}
              />
              <Input
                aria-label={t('quiz.bank.filterTagAria')}
                name="bank-tag"
                placeholder={t('quiz.bank.tagPlaceholder')}
                value={tag}
                onChange={(event) => setTag(event.target.value)}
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

          {canEdit && view.selected.size > 0 && (
            <div
              role="region"
              aria-label={t('quiz.bank.bulkActionsAria')}
              className="space-y-2 rounded-md border border-primary/40 bg-primary/5 px-3.5 py-2.5"
            >
              <div className="flex flex-wrap items-center justify-between gap-3">
                <div className="flex flex-wrap items-center gap-3">
                  <span className="text-sm font-medium text-foreground">
                    {t('quiz.bank.selectedCount', { count: formatNumber(view.selected.size) })}
                  </span>
                  <Button
                    variant="ghost"
                    size="sm"
                    onClick={() => dispatch({ type: 'selectionCleared' })}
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
                    disabled={moveTargetId === '' || move.isPending || selectionTooLarge}
                    onClick={() => void handleBulkMove()}
                  >
                    <FolderInput className="h-3.5 w-3.5" aria-hidden="true" />
                    <span>
                      {move.isPending ? t('quiz.bank.moving') : t('quiz.bank.moveAction')}
                    </span>
                  </Button>
                  <Button
                    variant="danger"
                    size="sm"
                    disabled={move.isPending || selectionTooLarge}
                    onClick={() => setConfirmingBulkDelete(true)}
                  >
                    <Trash2 className="h-3.5 w-3.5" aria-hidden="true" />
                    <span>{t('quiz.bank.bulkDelete')}</span>
                  </Button>
                </div>
              </div>
              {selectionTooLarge && (
                <p className="text-xs text-warning-foreground">
                  {t('quiz.bank.selectionTooLarge', { max: formatNumber(BANK_BATCH_LIMIT) })}
                </p>
              )}
            </div>
          )}

          {view.notice !== null && <QuestionBankNotice notice={view.notice} />}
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
                      <th scope="col" className="w-10 py-2.5 pe-2 text-start font-medium">
                        <input
                          type="checkbox"
                          aria-label={t('quiz.bank.selectAllPage')}
                          ref={(node) => {
                            if (node !== null) {
                              node.indeterminate = visible.some
                            }
                          }}
                          checked={visible.all}
                          disabled={selectDisabled}
                          onChange={() => dispatch({ type: 'visibleToggled', visibleIds })}
                          className="h-4 w-4 cursor-pointer accent-primary disabled:cursor-not-allowed disabled:opacity-50"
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
                  {items.map((question) => (
                    <QuestionBankRow
                      key={question.id}
                      courseId={courseId}
                      question={question}
                      categoryName={
                        question.category_id !== undefined
                          ? categoryNameById.get(question.category_id)
                          : undefined
                      }
                      canEdit={canEdit}
                      checked={view.selected.has(question.id)}
                      selectDisabled={selectDisabled}
                      skipReason={view.skipped.get(question.id)}
                      onToggle={toggleQuestion}
                      onDelete={setDeleting}
                    />
                  ))}
                </tbody>
              </table>
            </div>
          )}

          {isShowAllCapped(view.showAll, total) && (
            <p className="text-xs text-text-muted">
              {t('quiz.bank.showAllCapNote', {
                shown: formatNumber(items.length),
                total: formatNumber(total),
              })}
            </p>
          )}

          <div className="flex flex-wrap items-center justify-between gap-3">
            <div className="min-w-0 flex-1">
              {!view.showAll && (
                <Pagination
                  page={view.page}
                  pageSize={BANK_PAGE_SIZE}
                  total={total}
                  busy={query.isFetching}
                  onPageChange={(page) => dispatch({ type: 'pageChanged', page })}
                />
              )}
            </div>
            {canToggleShowAll(view.showAll, total) && (
              <Button
                variant="ghost"
                size="sm"
                disabled={query.isFetching}
                onClick={() => dispatch({ type: 'showAllToggled' })}
              >
                {view.showAll ? t('quiz.bank.showPaginated') : t('quiz.bank.showAll')}
              </Button>
            )}
          </div>
        </div>
      </div>

      {deleting !== null && (
        <ConfirmDialog
          title={t('quiz.bank.deleteQuestion')}
          confirmLabel={t('common.delete')}
          pendingLabel={t('common.deleting')}
          errorByStatus={{ 403: t('quiz.bank.deleteForbidden') }}
          errorByCode={{
            question_in_use: t('quiz.bank.deleteInUse'),
            random_pool_shortage: t('quiz.bank.deleteRandomPool'),
          }}
          onConfirm={async () => {
            await remove.mutateAsync(deleting.id)
            dispatch({ type: 'questionDeleted', id: deleting.id })
          }}
          onClose={() => setDeleting(null)}
        >
          <SafeContent content={deleting.prompt} format="markdown" className="line-clamp-3 text-sm" />
          <p className="text-text-muted">{t('quiz.bank.deleteNote')}</p>
        </ConfirmDialog>
      )}

      {confirmingBulkDelete && (
        <ConfirmDialog
          title={t('quiz.bank.bulkDeleteTitle')}
          confirmLabel={t('quiz.bank.bulkDeleteConfirm', {
            count: formatNumber(view.selected.size),
          })}
          pendingLabel={t('common.deleting')}
          errorByStatus={{
            400: t('quiz.bank.bulkDeleteOutdated'),
            403: t('quiz.bank.deleteForbidden'),
          }}
          onConfirm={async () => {
            const result = await bulkDelete.mutateAsync({ question_ids: [...view.selected] })
            dispatch({ type: 'bulkDeleted', result })
          }}
          onClose={() => setConfirmingBulkDelete(false)}
        >
          <p>{t('quiz.bank.bulkDeleteCount', { count: formatNumber(view.selected.size) })}</p>
          <p className="text-text-muted">{t('quiz.bank.bulkDeleteNote')}</p>
        </ConfirmDialog>
      )}
    </section>
  )
}
