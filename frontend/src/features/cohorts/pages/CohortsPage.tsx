import { Plus, Search, Users, X } from 'lucide-react'
import { useMemo, useState } from 'react'
import { Link } from 'react-router'
import { useReturnToState } from '../../../components/layout/formPageNavigation.ts'
import {
  Button,
  buttonClassName,
  Checkbox,
  cn,
  StatusIndicator,
  Table,
  TableBody,
  TableCell,
  TableEmpty,
  TableHead,
  TableHeaderCell,
  TableRow,
} from '../../../components/ui/index.ts'
import { useAuthStore, useHasCapability } from '../../../core/auth/index.ts'
import { useI18n } from '../../../core/i18n/index.ts'
import { ExtensionSlot } from '../../../core/plugins/index.ts'
import { ConfirmDialog } from '../../courses/components/ConfirmDialog.tsx'
import { ErrorNotice } from '../../courses/components/Feedback.tsx'
import { Pagination } from '../../courses/components/Pagination.tsx'
import { useCategoriesQuery } from '../../courses/hooks/useCourseQueries.ts'
import { buildCategoryTree } from '../../courses/utils/categoryTree.ts'
import { toFormError } from '../../courses/utils/format.ts'
import { useDebouncedValue } from '../../iam/hooks/useDebouncedValue.ts'
import {
  COHORTS_PAGE_SIZE,
  useCohortMutations,
  useCohortsQuery,
} from '../hooks/useCohortQueries.ts'
import type { Cohort, CohortScope } from '../types.ts'
import { cohortMembersRoute, editCohortRoute, NEW_COHORT_ROUTE } from '../utils/routes.ts'

type ScopeFilter = 'all' | CohortScope

export function CohortsPage() {
  const { t, locale, formatNumber } = useI18n()
  const user = useAuthStore((state) => state.user)
  const canManageCohorts = useHasCapability('cohort:manage')
  const canManageCategories = useHasCapability('category:manage')
  const returnTo = useReturnToState()

  const [scopeFilter, setScopeFilter] = useState<ScopeFilter>('all')
  const [search, setSearch] = useState('')
  const [includeHidden, setIncludeHidden] = useState(true)
  const [page, setPage] = useState(1)
  const [deleting, setDeleting] = useState<Cohort | null>(null)

  const debouncedSearch = useDebouncedValue(search, 300)
  const trimmedSearch = debouncedSearch.trim()

  const cohortsQuery = useCohortsQuery({
    ...(scopeFilter !== 'all' ? { scope: scopeFilter } : {}),
    includeHidden: canManageCohorts && includeHidden,
    q: trimmedSearch,
    limit: COHORTS_PAGE_SIZE,
    offset: (page - 1) * COHORTS_PAGE_SIZE,
  })
  const { remove } = useCohortMutations()

  const categoriesQuery = useCategoriesQuery(canManageCategories)
  const categoryPathById = useMemo(() => {
    const map = new Map<string, string>()
    for (const node of buildCategoryTree(categoriesQuery.data?.items ?? [])) {
      map.set(node.category.id, node.path)
    }
    return map
  }, [categoriesQuery.data])

  const slotContext = useMemo(
    () => ({
      section: 'admin-cohorts',
      userId: user?.id ?? null,
    }),
    [user?.id],
  )

  const items = cohortsQuery.data?.items ?? []
  const total = cohortsQuery.data?.total ?? 0

  const handleScopeChange = (next: ScopeFilter): void => {
    setScopeFilter(next)
    setPage(1)
  }

  const scopeOptions: readonly { readonly value: ScopeFilter; readonly label: string }[] = [
    { value: 'all', label: t('cohorts.filterAll') },
    { value: 'system', label: t('cohorts.filterSystem') },
    { value: 'category', label: t('cohorts.filterCategory') },
  ]

  return (
    <div className="space-y-6">
      <header className="flex flex-wrap items-end justify-between gap-4 border-b border-border pb-5">
        <div className="space-y-1">
          <h1 className="font-display text-2xl font-medium tracking-tight text-foreground sm:text-3xl">
            {t('cohorts.title')}
          </h1>
          <p className="max-w-prose text-sm text-text-muted">{t('cohorts.subtitle')}</p>
        </div>
        <div className="flex flex-wrap items-center gap-2.5">
          <ExtensionSlot name="admin.cohorts.header" context={slotContext} />
          {canManageCohorts && (
            <Link to={NEW_COHORT_ROUTE} state={returnTo} className={buttonClassName('primary')}>
              <Plus className="h-4 w-4" aria-hidden="true" />
              <span>{t('cohorts.create')}</span>
            </Link>
          )}
        </div>
      </header>

      {/* Filter & search bar */}
      <div className="flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between">
        <div className="flex flex-wrap items-center gap-3">
          <div className="flex items-center gap-1 rounded-sm border border-border bg-surface p-0.5" role="group">
            {scopeOptions.map((option) => {
              const active = option.value === scopeFilter
              return (
                <button
                  key={option.value}
                  type="button"
                  aria-pressed={active}
                  onClick={() => handleScopeChange(option.value)}
                  className={cn(
                    'rounded-sm px-3 py-1.5 text-xs font-medium transition-colors',
                    'focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-primary',
                    active
                      ? 'bg-primary text-primary-foreground'
                      : 'text-text-muted hover:bg-surface-muted hover:text-foreground',
                  )}
                >
                  {option.label}
                </button>
              )
            })}
          </div>

          {canManageCohorts && (
            <Checkbox
              label={t('cohorts.includeHidden')}
              checked={includeHidden}
              onChange={(event) => {
                setIncludeHidden(event.target.checked)
                setPage(1)
              }}
            />
          )}
        </div>

        <div className="relative w-full sm:max-w-xs">
          <Search
            className="pointer-events-none absolute start-3 top-1/2 h-4 w-4 -translate-y-1/2 text-text-muted"
            aria-hidden="true"
          />
          <input
            type="search"
            aria-label={t('cohorts.searchLabel')}
            value={search}
            onChange={(event) => {
              setSearch(event.target.value)
              setPage(1)
            }}
            placeholder={t('cohorts.searchPlaceholder')}
            className="block w-full rounded-sm border border-border bg-surface py-2 ps-9 pe-8 text-sm text-foreground placeholder:text-text-muted focus:border-primary focus:outline-2 focus:outline-offset-0 focus:outline-primary/25"
          />
          {search !== '' && (
            <button
              type="button"
              onClick={() => {
                setSearch('')
                setPage(1)
              }}
              aria-label={t('common.clearSearch')}
              className="absolute end-2 top-1/2 -translate-y-1/2 rounded-sm p-1 text-text-muted transition-colors hover:bg-surface-muted hover:text-foreground"
            >
              <X className="h-3.5 w-3.5" aria-hidden="true" />
            </button>
          )}
        </div>
      </div>

      {cohortsQuery.data !== undefined && (
        <p className="text-xs text-text-muted tabular-nums">
          {total === 1
            ? t('cohorts.countOne', { count: formatNumber(total) })
            : t('cohorts.countMany', { count: formatNumber(total) })}
        </p>
      )}

      {cohortsQuery.isError && (
        <ErrorNotice
          message={toFormError(cohortsQuery.error, undefined, undefined, locale).message}
          onRetry={() => void cohortsQuery.refetch()}
        />
      )}

      <Table>
        <TableHead>
          <TableRow>
            <TableHeaderCell>{t('cohorts.colName')}</TableHeaderCell>
            <TableHeaderCell>{t('cohorts.colIdNumber')}</TableHeaderCell>
            <TableHeaderCell>{t('cohorts.colScope')}</TableHeaderCell>
            <TableHeaderCell>{t('cohorts.colMembers')}</TableHeaderCell>
            <TableHeaderCell>{t('cohorts.colVisibility')}</TableHeaderCell>
            <TableHeaderCell className="text-end">{t('cohorts.colActions')}</TableHeaderCell>
          </TableRow>
        </TableHead>
        <TableBody>
          {cohortsQuery.isPending ? (
            <TableEmpty colSpan={6} message={t('cohorts.loading')} />
          ) : items.length === 0 ? (
            <TableEmpty
              colSpan={6}
              message={
                trimmedSearch !== ''
                  ? t('cohorts.emptySearch', { query: trimmedSearch })
                  : scopeFilter !== 'all'
                    ? t('cohorts.emptyFilter')
                    : t('cohorts.empty')
              }
            />
          ) : (
            items.map((cohort) => {
              const categoryLabel =
                cohort.category_id !== undefined
                  ? (categoryPathById.get(cohort.category_id) ?? t('cohorts.scopeCategory'))
                  : null
              return (
                <TableRow key={cohort.id}>
                  <TableCell>
                    <Link
                      to={cohortMembersRoute(cohort.id)}
                      state={returnTo}
                      className="font-medium text-foreground underline-offset-4 hover:text-primary hover:underline focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-primary"
                    >
                      {cohort.name}
                    </Link>
                  </TableCell>
                  <TableCell mono className="text-xs text-text-muted">
                    {cohort.id_number !== undefined && cohort.id_number !== ''
                      ? cohort.id_number
                      : '—'}
                  </TableCell>
                  <TableCell className="text-sm text-text-muted">
                    {cohort.scope === 'system' ? (
                      t('cohorts.scopeSystem')
                    ) : (
                      <span className="block max-w-56 truncate" title={categoryLabel ?? undefined}>
                        {categoryLabel}
                      </span>
                    )}
                  </TableCell>
                  <TableCell mono className="text-text-muted tabular-nums">
                    {formatNumber(cohort.member_count)}
                  </TableCell>
                  <TableCell>
                    <StatusIndicator
                      label={cohort.visible ? t('cohorts.visible') : t('cohorts.hidden')}
                      tone={cohort.visible ? 'success' : 'neutral'}
                    />
                  </TableCell>
                  <TableCell className="text-end whitespace-nowrap">
                    <Link
                      to={cohortMembersRoute(cohort.id)}
                      state={returnTo}
                      aria-label={t('cohorts.membersAria', { name: cohort.name })}
                      className={buttonClassName('ghost', 'sm')}
                    >
                      <Users className="h-3.5 w-3.5" aria-hidden="true" />
                      <span>{t('cohorts.membersAction')}</span>
                    </Link>
                    {canManageCohorts && (
                      <>
                        <Link
                          to={editCohortRoute(cohort.id)}
                          state={returnTo}
                          aria-label={t('cohorts.editAria', { name: cohort.name })}
                          className={buttonClassName('ghost', 'sm')}
                        >
                          {t('common.edit')}
                        </Link>
                        <Button
                          variant="ghost-danger"
                          size="sm"
                          onClick={() => setDeleting(cohort)}
                          aria-label={t('cohorts.deleteAria', { name: cohort.name })}
                        >
                          {t('common.delete')}
                        </Button>
                      </>
                    )}
                  </TableCell>
                </TableRow>
              )
            })
          )}
        </TableBody>
      </Table>

      <Pagination
        page={page}
        pageSize={COHORTS_PAGE_SIZE}
        total={total}
        busy={cohortsQuery.isFetching}
        onPageChange={setPage}
      />

      {deleting !== null && (
        <ConfirmDialog
          title={t('cohorts.deleteTitle')}
          confirmLabel={t('cohorts.deleteConfirm')}
          pendingLabel={t('common.deleting')}
          errorByStatus={{ 403: t('cohorts.deleteForbidden') }}
          onConfirm={() => remove.mutateAsync(deleting.id)}
          onClose={() => setDeleting(null)}
        >
          <p>
            {t('cohorts.deleteBodyPrefix')}{' '}
            <span className="font-semibold">{deleting.name}</span>?
          </p>
          <p className="text-text-muted">{t('cohorts.deleteBodyWarning')}</p>
        </ConfirmDialog>
      )}
    </div>
  )
}
