import { Plus, Upload } from 'lucide-react'
import { lazy, Suspense, useMemo, useState } from 'react'
import { Link } from 'react-router'
import { useReturnToState } from '../../../components/layout/formPageNavigation.ts'
import {
  Button,
  buttonClassName,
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
import { ConfirmDialog } from '../components/ConfirmDialog.tsx'
import { ErrorNotice } from '../components/Feedback.tsx'
import { useCanCreateCourse, useCreatableCategories } from '../hooks/useCoursePermissions.ts'
import { useCategoriesQuery, useCategoryMutations } from '../hooks/useCourseQueries.ts'
import type { Category } from '../types.ts'
import { buildCategoryTree } from '../utils/categoryTree.ts'
import { toFormError } from '../utils/format.ts'
import { editCategoryRoute, NEW_CATEGORY_ROUTE } from '../utils/routes.ts'

const RestoreCourseDialog = lazy(async () => {
  const module = await import('../components/RestoreCourseDialog.tsx')
  return { default: module.RestoreCourseDialog }
})

export function CategoriesPage() {
  const { t, formatNumber } = useI18n()
  const canCreateCourse = useCanCreateCourse()
  const categoriesQuery = useCategoriesQuery(true)
  const { remove } = useCategoryMutations()
  const returnTo = useReturnToState()
  const [deleting, setDeleting] = useState<Category | null>(null)
  const [restoreOpen, setRestoreOpen] = useState(false)
  const nodes = useMemo(
    () => buildCategoryTree(categoriesQuery.data?.items ?? []),
    [categoriesQuery.data],
  )
  const creatableCategories = useCreatableCategories(nodes)

  return (
    <div className="space-y-6">
      <header className="flex flex-wrap items-end justify-between gap-4 border-b border-border pb-5">
        <div className="space-y-1">
          <h1 className="font-display text-2xl font-medium tracking-tight text-foreground sm:text-3xl">
            {t('categories.title')}
          </h1>
          <p className="text-sm text-text-muted">{t('categories.subtitle')}</p>
        </div>
        <div className="flex flex-wrap items-center gap-2">
          {canCreateCourse && (
            <Button variant="secondary" onClick={() => setRestoreOpen(true)}>
              <Upload className="h-4 w-4" aria-hidden="true" />
              <span>{t('course.transfer.restoreAction')}</span>
            </Button>
          )}
          <Link to={NEW_CATEGORY_ROUTE} state={returnTo} className={buttonClassName('primary')}>
            <Plus className="h-4 w-4" aria-hidden="true" />
            <span>{t('categories.create')}</span>
          </Link>
        </div>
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
                  <Link
                    to={editCategoryRoute(category.id)}
                    state={returnTo}
                    aria-label={t('categories.editAria', { name: category.name })}
                    className={buttonClassName('ghost', 'sm')}
                  >
                    {t('common.edit')}
                  </Link>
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

      {restoreOpen && canCreateCourse && (
        <Suspense fallback={null}>
          <RestoreCourseDialog
            categories={creatableCategories}
            onClose={() => setRestoreOpen(false)}
          />
        </Suspense>
      )}
    </div>
  )
}
