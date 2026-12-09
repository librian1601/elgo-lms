import { Plus } from 'lucide-react'
import { useMemo, useState } from 'react'
import {
  Button,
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
import { CategoryDialog } from '../components/CategoryDialog.tsx'
import { ConfirmDialog } from '../components/ConfirmDialog.tsx'
import { ErrorNotice } from '../components/Feedback.tsx'
import { useCategoriesQuery, useCategoryMutations } from '../hooks/useCourseQueries.ts'
import type { Category } from '../types.ts'
import { buildCategoryTree } from '../utils/categoryTree.ts'
import { toFormError } from '../utils/format.ts'

export function CategoriesPage() {
  const { t, formatNumber } = useI18n()
  const categoriesQuery = useCategoriesQuery(true)
  const { remove } = useCategoryMutations()
  // 'new' creates; a category edits it.
  const [editing, setEditing] = useState<Category | 'new' | null>(null)
  const [deleting, setDeleting] = useState<Category | null>(null)
  const nodes = useMemo(
    () => buildCategoryTree(categoriesQuery.data?.items ?? []),
    [categoriesQuery.data],
  )

  return (
    <div className="space-y-6">
      <header className="flex flex-wrap items-end justify-between gap-4 border-b border-border pb-5">
        <div className="space-y-1">
          <h1 className="font-display text-2xl font-medium tracking-tight text-foreground sm:text-3xl">
            {t('categories.title')}
          </h1>
          <p className="text-sm text-text-muted">{t('categories.subtitle')}</p>
        </div>
        <Button variant="primary" onClick={() => setEditing('new')}>
          <Plus className="h-4 w-4" aria-hidden="true" />
          <span>{t('categories.create')}</span>
        </Button>
      </header>

      {categoriesQuery.isError && (
        <ErrorNotice
          message={toFormError(categoriesQuery.error).message}
          onRetry={() => void categoriesQuery.refetch()}
        />
      )}

      <Table>
        <TableHead>
          <TableRow>
            <TableHeaderCell>{t('categories.colName')}</TableHeaderCell>
            <TableHeaderCell>{t('categories.colSlug')}</TableHeaderCell>
            <TableHeaderCell>{t('categories.colOrder')}</TableHeaderCell>
            <TableHeaderCell>{t('categories.colVisibility')}</TableHeaderCell>
            <TableHeaderCell className="text-end">{t('categories.colActions')}</TableHeaderCell>
          </TableRow>
        </TableHead>
        <TableBody>
          {categoriesQuery.isPending ? (
            <TableEmpty colSpan={5} message={t('categories.loading')} />
          ) : nodes.length === 0 ? (
            <TableEmpty colSpan={5} message={t('categories.empty')} />
          ) : (
            nodes.map(({ category, depth, path, hidden }) => (
              <TableRow key={category.id}>
                <TableCell>
                  <span
                    className="block min-w-40 break-words"
                    style={{ paddingInlineStart: `${depth * 1.25}rem` }}
                    title={path}
                  >
                    <span className={depth === 0 ? 'font-semibold' : 'font-medium'}>
                      {category.name}
                    </span>
                    {depth > 0 && (
                      <span className="sr-only">{t('categories.pathSrOnly', { path })}</span>
                    )}
                  </span>
                </TableCell>
                <TableCell className="text-text-muted">
                  <span translate="no">{category.slug}</span>
                </TableCell>
                <TableCell className="text-text-muted tabular-nums">
                  {formatNumber(category.sort_order)}
                </TableCell>
                <TableCell>
                  <StatusIndicator
                    label={
                      !hidden
                        ? t('categories.visible')
                        : category.is_visible
                          ? t('categories.inheritedHidden')
                          : t('categories.hidden')
                    }
                    tone={hidden ? 'neutral' : 'success'}
                  />
                </TableCell>
                <TableCell className="text-end whitespace-nowrap">
                  <Button
                    variant="ghost"
                    size="sm"
                    onClick={() => setEditing(category)}
                    aria-label={t('categories.editAria', { name: category.name })}
                  >
                    {t('common.edit')}
                  </Button>
                  <Button
                    variant="ghost-danger"
                    size="sm"
                    onClick={() => setDeleting(category)}
                    aria-label={t('categories.deleteAria', { name: category.name })}
                  >
                    {t('common.delete')}
                  </Button>
                </TableCell>
              </TableRow>
            ))
          )}
        </TableBody>
      </Table>

      {editing !== null && (
        <CategoryDialog
          category={editing === 'new' ? null : editing}
          nodes={nodes}
          onClose={() => setEditing(null)}
        />
      )}

      {deleting !== null && (
        <ConfirmDialog
          title={t('categories.deleteTitle')}
          confirmLabel={t('categories.deleteConfirm')}
          pendingLabel={t('common.deleting')}
          errorByStatus={{
            403: t('categories.deleteForbidden'),
            409: t('categories.deleteConflict'),
          }}
          onConfirm={() => remove.mutateAsync(deleting.id)}
          onClose={() => setDeleting(null)}
        >
          <p>
            {t('categories.deleteWarningPrefix')}{' '}
            <span className="font-semibold">{deleting.name}</span>?{' '}
            {t('categories.deleteWarningSuffix')}
          </p>
        </ConfirmDialog>
      )}
    </div>
  )
}
