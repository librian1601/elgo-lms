import { Folder, FolderOpen, Pencil, Plus, Trash2 } from 'lucide-react'
import { useState } from 'react'
import { Link } from 'react-router'
import { Button, buttonClassName, cn, Dialog, Select } from '../../../components/ui/index.ts'
import { useI18n } from '../../../core/i18n/index.ts'
import { ErrorNotice } from '../../courses/components/Feedback.tsx'
import { toFormError } from '../../courses/utils/format.ts'
import { useQuestionCategoryMutations } from '../hooks/useQuizQueries.ts'
import type { QuestionCategory } from '../types.ts'
import { bankMoveErrors } from '../utils/bankErrors.ts'
import {
  collectDescendantIds,
  questionCategorySelectOptions,
} from '../utils/questionCategories.ts'
import type { QuestionCategoryNode } from '../utils/questionCategories.ts'
import { editQuestionCategoryRoute, newQuestionCategoryRoute } from '../utils/routes.ts'

export interface QuestionCategoryTreeProps {
  readonly courseId: string
  readonly categories: readonly QuestionCategory[]
  readonly nodes: readonly QuestionCategoryNode[]
  readonly selectedCategoryId: string
  readonly includeSubcategories: boolean
  readonly loading: boolean
  readonly canEdit: boolean
  readonly onSelectCategory: (categoryId: string) => void
}

/**
 * Sidebar panel listing the hierarchical question bank categories with counts
 * and actions for managing categories.
 */
export function QuestionCategoryTree({
  courseId,
  categories,
  nodes,
  selectedCategoryId,
  includeSubcategories,
  loading,
  canEdit,
  onSelectCategory,
}: QuestionCategoryTreeProps) {
  const { t, formatNumber } = useI18n()
  const [deleting, setDeleting] = useState<QuestionCategoryNode | null>(null)
  const totalAll = categories.reduce((sum, cat) => sum + cat.question_count, 0)

  return (
    <aside
      aria-label={t('quiz.categories.title')}
      className="space-y-3 rounded-md border border-border bg-surface p-3.5"
    >
      <div className="flex items-center justify-between gap-2">
        <h3 className="text-xs font-semibold tracking-wider text-text-muted uppercase">
          {t('quiz.categories.title')}
        </h3>
        {canEdit && (
          <Link
            to={newQuestionCategoryRoute(courseId, selectedCategoryId || undefined)}
            className={buttonClassName('ghost', 'sm', 'px-2')}
          >
            <Plus className="h-3.5 w-3.5" aria-hidden="true" />
            <span>{t('quiz.categories.add')}</span>
          </Link>
        )}
      </div>

      {loading ? (
        <p aria-live="polite" className="py-4 text-xs text-text-muted">
          {t('quiz.categories.loading')}
        </p>
      ) : (
        <nav aria-label={t('quiz.categories.title')}>
          <ul className="space-y-0.5 text-sm">
            <li>
              <button
                type="button"
                onClick={() => onSelectCategory('')}
                aria-current={selectedCategoryId === '' ? 'true' : undefined}
                className={cn(
                  'flex w-full cursor-pointer items-center justify-between gap-2 rounded-sm px-2.5 py-1.5 text-start transition-colors',
                  selectedCategoryId === ''
                    ? 'bg-primary/10 font-medium text-primary'
                    : 'text-foreground hover:bg-surface-muted',
                )}
              >
                <span className="flex min-w-0 items-center gap-2">
                  {selectedCategoryId === '' ? (
                    <FolderOpen className="h-4 w-4 shrink-0" aria-hidden="true" />
                  ) : (
                    <Folder className="h-4 w-4 shrink-0 text-text-muted" aria-hidden="true" />
                  )}
                  <span className="truncate">{t('quiz.categories.all')}</span>
                </span>
                <span className="shrink-0 font-mono text-xs text-text-muted tabular-nums">
                  {formatNumber(totalAll)}
                </span>
              </button>
            </li>

            {nodes.map((node) => {
              const cat = node.category
              const selected = selectedCategoryId === cat.id
              const shownCount = includeSubcategories ? node.totalCount : cat.question_count
              const indentPx = Math.min(node.depth, 6) * 14
              return (
                <li key={cat.id} className="group flex items-center gap-1">
                  <button
                    type="button"
                    onClick={() => onSelectCategory(cat.id)}
                    aria-current={selected ? 'true' : undefined}
                    style={{ paddingInlineStart: `${10 + indentPx}px` }}
                    className={cn(
                      'flex min-w-0 flex-1 cursor-pointer items-center justify-between gap-2 rounded-sm py-1.5 pe-2 text-start transition-colors',
                      selected
                        ? 'bg-primary/10 font-medium text-primary'
                        : 'text-foreground hover:bg-surface-muted',
                    )}
                  >
                    <span className="flex min-w-0 items-center gap-1.5">
                      {selected ? (
                        <FolderOpen className="h-3.5 w-3.5 shrink-0" aria-hidden="true" />
                      ) : (
                        <Folder className="h-3.5 w-3.5 shrink-0 text-text-muted" aria-hidden="true" />
                      )}
                      <span className="truncate">{cat.name}</span>
                      {cat.is_default && (
                        <span className="shrink-0 rounded-sm border border-border bg-surface-muted px-1 py-0.5 text-[10px] font-medium text-text-muted">
                          {t('quiz.categories.defaultBadge')}
                        </span>
                      )}
                    </span>
                    <span className="shrink-0 font-mono text-xs text-text-muted tabular-nums">
                      {formatNumber(shownCount)}
                    </span>
                  </button>
                  {canEdit && (
                    <div className="flex shrink-0 items-center gap-0.5 opacity-80 transition-opacity group-hover:opacity-100 focus-within:opacity-100">
                      <Link
                        to={editQuestionCategoryRoute(courseId, cat.id)}
                        aria-label={t('quiz.categories.editAria', { name: cat.name })}
                        title={t('quiz.categories.editAria', { name: cat.name })}
                        className={buttonClassName('ghost', 'sm', 'h-7 w-7 px-0')}
                      >
                        <Pencil className="h-3 w-3" aria-hidden="true" />
                      </Link>
                      {!cat.is_default && (
                        <Button
                          variant="ghost"
                          size="sm"
                          className="h-7 w-7 px-0 text-danger hover:text-danger"
                          aria-label={t('quiz.categories.deleteAria', { name: cat.name })}
                          title={t('quiz.categories.deleteAria', { name: cat.name })}
                          onClick={() => setDeleting(node)}
                        >
                          <Trash2 className="h-3 w-3" aria-hidden="true" />
                        </Button>
                      )}
                    </div>
                  )}
                </li>
              )
            })}
          </ul>
        </nav>
      )}

      {deleting !== null && (
        <DeleteQuestionCategoryDialog
          key={deleting.category.id}
          courseId={courseId}
          node={deleting}
          categories={categories}
          nodes={nodes}
          onDeleted={(deletedId, targetId) => {
            if (selectedCategoryId === deletedId) {
              onSelectCategory(targetId ?? '')
            }
            setDeleting(null)
          }}
          onClose={() => setDeleting(null)}
        />
      )}
    </aside>
  )
}

interface DeleteQuestionCategoryDialogProps {
  readonly courseId: string
  readonly node: QuestionCategoryNode
  readonly categories: readonly QuestionCategory[]
  readonly nodes: readonly QuestionCategoryNode[]
  readonly onDeleted: (deletedId: string, migratedTo?: string) => void
  readonly onClose: () => void
}

function DeleteQuestionCategoryDialog({
  courseId,
  node,
  categories,
  nodes,
  onDeleted,
  onClose,
}: DeleteQuestionCategoryDialogProps) {
  const { t, locale, formatNumber } = useI18n()
  const { remove } = useQuestionCategoryMutations(courseId)
  const cat = node.category
  const needsMigration = cat.question_count > 0 || node.childCount > 0

  const blockedIds = collectDescendantIds(categories, cat.id)
  const targetOptions = questionCategorySelectOptions(nodes, {
    excludeIds: blockedIds,
    showCounts: true,
  })
  const defaultTarget =
    (cat.parent_id !== undefined && !blockedIds.has(cat.parent_id) ? cat.parent_id : undefined) ??
    categories.find((item) => item.is_default && !blockedIds.has(item.id))?.id ??
    targetOptions[0]?.value ??
    ''

  const [moveTargetId, setMoveTargetId] = useState(defaultTarget)
  const [error, setError] = useState<string | null>(null)

  const handleConfirm = async () => {
    setError(null)
    if (needsMigration && moveTargetId === '') {
      setError(t('quiz.categories.deleteMoveTargetRequired'))
      return
    }
    try {
      await remove.mutateAsync({
        categoryId: cat.id,
        ...(needsMigration ? { moveToCategoryId: moveTargetId } : {}),
      })
      onDeleted(cat.id, needsMigration ? moveTargetId : undefined)
    } catch (err) {
      setError(
        toFormError(
          err,
          { 403: t('quiz.categories.forbidden') },
          {
            question_category_default: t('quiz.categories.deleteDefaultError'),
            question_category_not_empty: t('quiz.categories.deleteNotEmptyError'),
            question_category_name_taken: t('quiz.categories.nameTaken'),
            ...bankMoveErrors('deleteCategory', t),
          },
          locale,
        ).message,
      )
    }
  }

  return (
    <Dialog
      open
      onClose={onClose}
      title={t('quiz.categories.deleteTitle')}
      size="sm"
      footer={
        <>
          <Button onClick={onClose} disabled={remove.isPending}>
            {t('common.cancel')}
          </Button>
          <Button
            variant="danger"
            disabled={remove.isPending || (needsMigration && targetOptions.length === 0)}
            onClick={() => void handleConfirm()}
          >
            {remove.isPending ? t('common.deleting') : t('quiz.categories.deleteAction')}
          </Button>
        </>
      }
    >
      <div className="space-y-4">
        {error !== null && <ErrorNotice message={error} />}
        <p className="text-sm text-foreground">
          {needsMigration
            ? t('quiz.categories.deleteConfirmMigrate', {
                name: cat.name,
                questions: formatNumber(cat.question_count),
                subcategories: formatNumber(node.childCount),
              })
            : t('quiz.categories.deleteConfirmEmpty', { name: cat.name })}
        </p>
        {needsMigration && (
          <Select
            label={t('quiz.categories.deleteMoveTargetLabel')}
            name="move_to_category_id"
            value={moveTargetId}
            options={targetOptions}
            onChange={(event) => setMoveTargetId(event.target.value)}
          />
        )}
      </div>
    </Dialog>
  )
}
