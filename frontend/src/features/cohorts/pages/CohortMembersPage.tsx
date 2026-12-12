import { ArrowLeft, ChevronRight, Pencil, Search, Trash2, UserPlus, X } from 'lucide-react'
import { useMemo, useState } from 'react'
import { Link, useParams } from 'react-router'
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
import { SafeContent } from '../../../components/ui/SafeContent.tsx'
import { useHasCapability } from '../../../core/auth/index.ts'
import { useI18n } from '../../../core/i18n/index.ts'
import { ConfirmDialog } from '../../courses/components/ConfirmDialog.tsx'
import { ErrorNotice } from '../../courses/components/Feedback.tsx'
import { FormPageUnavailable } from '../../courses/components/FormPageUnavailable.tsx'
import { Pagination } from '../../courses/components/Pagination.tsx'
import { useCategoriesQuery } from '../../courses/hooks/useCourseQueries.ts'
import { buildCategoryTree } from '../../courses/utils/categoryTree.ts'
import { toFormError } from '../../courses/utils/format.ts'
import { useDebouncedValue } from '../../iam/hooks/useDebouncedValue.ts'
import { ADMIN_ROUTE } from '../../iam/utils/routes.ts'
import {
  CandidateAvatar,
  MultiCandidateAutocomplete,
} from '../components/CandidateAutocomplete.tsx'
import {
  COHORT_MEMBERS_PAGE_SIZE,
  useCohortCandidatesQuery,
  useCohortMemberMutations,
  useCohortMembersQuery,
  useCohortQuery,
} from '../hooks/useCohortQueries.ts'
import type { Cohort, CohortMember, UserCandidate } from '../types.ts'
import { COHORTS_ROUTE, editCohortRoute } from '../utils/routes.ts'

type RemovalTarget =
  | { readonly kind: 'one'; readonly member: CohortMember }
  | { readonly kind: 'many'; readonly userIds: readonly string[] }

function CohortMembersWorkspace({ cohort }: { readonly cohort: Cohort }) {
  const { t, locale, formatDate, formatNumber } = useI18n()
  const canManageCohorts = useHasCapability('cohort:manage')
  const canManageCategories = useHasCapability('category:manage')
  const returnTo = useReturnToState()

  const [candidateSearch, setCandidateSearch] = useState('')
  const debouncedCandidateSearch = useDebouncedValue(candidateSearch, 250)
  const [staged, setStaged] = useState<readonly UserCandidate[]>([])
  const [feedback, setFeedback] = useState<string | null>(null)
  const [addError, setAddError] = useState<string | null>(null)

  const [memberSearch, setMemberSearch] = useState('')
  const debouncedMemberSearch = useDebouncedValue(memberSearch, 300)
  const trimmedMemberSearch = debouncedMemberSearch.trim()
  const [page, setPage] = useState(1)
  const [selectedIds, setSelectedIds] = useState<ReadonlySet<string>>(() => new Set())
  const [removing, setRemoving] = useState<RemovalTarget | null>(null)

  const candidatesQuery = useCohortCandidatesQuery(
    cohort.id,
    debouncedCandidateSearch,
    canManageCohorts,
  )
  const membersQuery = useCohortMembersQuery(cohort.id, {
    q: trimmedMemberSearch,
    limit: COHORT_MEMBERS_PAGE_SIZE,
    offset: (page - 1) * COHORT_MEMBERS_PAGE_SIZE,
  })
  const { addMany, removeMany, removeOne } = useCohortMemberMutations(cohort.id)

  const categoriesQuery = useCategoriesQuery(canManageCategories)
  const categoryPath = useMemo(() => {
    if (cohort.category_id === undefined) {
      return null
    }
    const found = buildCategoryTree(categoriesQuery.data?.items ?? []).find(
      (node) => node.category.id === cohort.category_id,
    )
    return found?.path ?? t('cohorts.scopeCategory')
  }, [categoriesQuery.data, cohort.category_id, t])

  const members = membersQuery.data?.items ?? []
  const totalMembers = membersQuery.data?.total ?? 0
  const pageMemberIds = members.map((m) => m.user_id)
  const allOnPageSelected =
    pageMemberIds.length > 0 && pageMemberIds.every((id) => selectedIds.has(id))

  const handleToggleStage = (candidate: UserCandidate): void => {
    setAddError(null)
    setStaged((prev) => {
      if (prev.some((item) => item.id === candidate.id)) {
        return prev.filter((item) => item.id !== candidate.id)
      }
      return [...prev, candidate]
    })
  }

  const handleAddStaged = async (): Promise<void> => {
    if (staged.length === 0 || addMany.isPending) {
      return
    }
    setAddError(null)
    setFeedback(null)
    try {
      const res = await addMany.mutateAsync(staged.map((item) => item.id))
      setStaged([])
      setCandidateSearch('')
      setFeedback(
        res.already_member_count > 0
          ? t('cohorts.members.addedWithSkippedFeedback', {
              added: formatNumber(res.added_count),
              skipped: formatNumber(res.already_member_count),
            })
          : t('cohorts.members.addedFeedback', { added: formatNumber(res.added_count) }),
      )
    } catch (cause: unknown) {
      setAddError(
        toFormError(cause, { 403: t('cohorts.form.forbidden') }, undefined, locale).message ||
          t('cohorts.members.addError'),
      )
    }
  }

  const handleToggleSelectAll = (): void => {
    setSelectedIds((prev) => {
      const next = new Set(prev)
      if (allOnPageSelected) {
        for (const id of pageMemberIds) {
          next.delete(id)
        }
      } else {
        for (const id of pageMemberIds) {
          next.add(id)
        }
      }
      return next
    })
  }

  const handleToggleSelectOne = (userId: string): void => {
    setSelectedIds((prev) => {
      const next = new Set(prev)
      if (next.has(userId)) {
        next.delete(userId)
      } else {
        next.add(userId)
      }
      return next
    })
  }

  const handleConfirmRemoval = async (): Promise<void> => {
    if (removing === null) {
      return
    }
    setFeedback(null)
    if (removing.kind === 'one') {
      await removeOne.mutateAsync(removing.member.user_id)
      setSelectedIds((prev) => {
        const next = new Set(prev)
        next.delete(removing.member.user_id)
        return next
      })
      setFeedback(t('cohorts.members.removedFeedback', { count: formatNumber(1) }))
    } else {
      const res = await removeMany.mutateAsync(removing.userIds)
      setSelectedIds(new Set())
      setFeedback(t('cohorts.members.removedFeedback', { count: formatNumber(res.removed_count) }))
    }
  }

  return (
    <div className="space-y-6">
      {/* Top navigation & breadcrumbs */}
      <div className="space-y-4">
        <div className="flex flex-wrap items-center gap-x-3 gap-y-2">
          <Link
            to={COHORTS_ROUTE}
            className={buttonClassName('ghost', 'sm', '-ms-2.5 shrink-0')}
          >
            <ArrowLeft className="h-3.5 w-3.5 rtl:rotate-180" aria-hidden="true" />
            <span>{t('formPage.back')}</span>
          </Link>
          <span aria-hidden="true" className="hidden h-4 w-px bg-border sm:block" />
          <nav aria-label={t('formPage.breadcrumbAria')} className="min-w-0">
            <ol className="flex flex-wrap items-center gap-x-1.5 gap-y-1 text-sm text-text-muted">
              <li className="flex items-center gap-1.5">
                <Link
                  to={ADMIN_ROUTE}
                  className="rounded-sm underline-offset-4 hover:text-foreground hover:underline"
                >
                  {t('admin.hubTitle')}
                </Link>
              </li>
              <li className="flex items-center gap-1.5">
                <ChevronRight className="h-3.5 w-3.5 shrink-0 rtl:rotate-180" aria-hidden="true" />
                <Link
                  to={COHORTS_ROUTE}
                  className="rounded-sm underline-offset-4 hover:text-foreground hover:underline"
                >
                  {t('cohorts.title')}
                </Link>
              </li>
              <li className="flex items-center gap-1.5">
                <ChevronRight className="h-3.5 w-3.5 shrink-0 rtl:rotate-180" aria-hidden="true" />
                <span aria-current="page" className="text-foreground">
                  {cohort.name}
                </span>
              </li>
            </ol>
          </nav>
        </div>

        <header className="flex flex-wrap items-end justify-between gap-4 border-b border-border pb-5">
          <div className="space-y-1.5">
            <h1 className="font-display text-2xl font-medium tracking-tight text-foreground sm:text-3xl">
              {cohort.name}
            </h1>
            <div className="flex flex-wrap items-center gap-x-4 gap-y-1 text-xs text-text-muted">
              <span>
                {cohort.scope === 'system'
                  ? t('cohorts.scopeSystem')
                  : `${t('cohorts.scopeCategory')}: ${categoryPath ?? ''}`}
              </span>
              {cohort.id_number !== undefined && cohort.id_number !== '' && (
                <span className="font-mono">{cohort.id_number}</span>
              )}
              <StatusIndicator
                label={cohort.visible ? t('cohorts.visible') : t('cohorts.hidden')}
                tone={cohort.visible ? 'success' : 'neutral'}
              />
              <span className="tabular-nums">
                {t('cohorts.members.count', { count: formatNumber(cohort.member_count) })}
              </span>
            </div>
            {cohort.description.trim() !== '' && (
              <SafeContent
                content={cohort.description}
                format="html"
                className="pt-1 text-sm text-text-muted"
              />
            )}
          </div>

          {canManageCohorts && (
            <Link
              to={editCohortRoute(cohort.id)}
              state={returnTo}
              className={buttonClassName('secondary')}
            >
              <Pencil className="h-4 w-4" aria-hidden="true" />
              <span>{t('cohorts.members.editCohort')}</span>
            </Link>
          )}
        </header>
      </div>

      {feedback !== null && (
        <div
          role="status"
          aria-live="polite"
          className="rounded-sm border border-success bg-success-soft px-4 py-2.5 text-sm text-success-foreground"
        >
          {feedback}
        </div>
      )}

      {/* Bulk add members panel */}
      {canManageCohorts && (
        <section className="space-y-4 rounded-md border border-border bg-surface p-5 shadow-card sm:p-6">
          <div className="space-y-1">
            <h2 className="font-display text-lg font-medium text-foreground">
              {t('cohorts.members.addSectionTitle')}
            </h2>
            <p className="max-w-prose text-xs leading-relaxed text-text-muted">
              {t('cohorts.members.addSectionDesc')}
            </p>
          </div>

          {addError !== null && <ErrorNotice message={addError} />}

          <MultiCandidateAutocomplete
            label={t('candidates.searchLabel')}
            query={candidateSearch}
            onQueryChange={setCandidateSearch}
            candidates={candidatesQuery.data?.items ?? []}
            total={candidatesQuery.data?.total ?? 0}
            isFetching={candidatesQuery.isFetching}
            error={candidatesQuery.isError ? candidatesQuery.error : null}
            staged={staged}
            onToggleStage={handleToggleStage}
            onRemoveStaged={(uid) => setStaged((prev) => prev.filter((item) => item.id !== uid))}
            disabled={addMany.isPending}
          />

          <div className="flex justify-end">
            <Button
              variant="primary"
              disabled={staged.length === 0}
              loading={addMany.isPending}
              onClick={() => void handleAddStaged()}
            >
              <UserPlus className="h-4 w-4" aria-hidden="true" />
              <span>
                {addMany.isPending
                  ? t('cohorts.members.adding')
                  : staged.length <= 1
                    ? t('cohorts.members.addSubmitOne')
                    : t('cohorts.members.addSubmitMany', { count: formatNumber(staged.length) })}
              </span>
            </Button>
          </div>
        </section>
      )}

      {/* Current members list */}
      <section className="space-y-4">
        <div className="flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between">
          <div className="flex flex-wrap items-center gap-3">
            <h2 className="font-display text-lg font-medium text-foreground">
              {t('cohorts.members.title')}
            </h2>
            {canManageCohorts && selectedIds.size > 0 && (
              <Button
                variant="danger"
                size="sm"
                onClick={() => setRemoving({ kind: 'many', userIds: [...selectedIds] })}
              >
                <Trash2 className="h-3.5 w-3.5" aria-hidden="true" />
                <span>
                  {t('cohorts.members.removeSelected', { count: formatNumber(selectedIds.size) })}
                </span>
              </Button>
            )}
          </div>

          <div className="relative w-full sm:max-w-xs">
            <Search
              className="pointer-events-none absolute start-3 top-1/2 h-4 w-4 -translate-y-1/2 text-text-muted"
              aria-hidden="true"
            />
            <input
              type="search"
              aria-label={t('cohorts.members.searchLabel')}
              value={memberSearch}
              onChange={(event) => {
                setMemberSearch(event.target.value)
                setPage(1)
              }}
              placeholder={t('cohorts.members.searchPlaceholder')}
              className="block w-full rounded-sm border border-border bg-surface py-2 ps-9 pe-8 text-sm text-foreground placeholder:text-text-muted focus:border-primary focus:outline-2 focus:outline-offset-0 focus:outline-primary/25"
            />
            {memberSearch !== '' && (
              <button
                type="button"
                onClick={() => {
                  setMemberSearch('')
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

        {membersQuery.isError && (
          <ErrorNotice
            message={toFormError(membersQuery.error, undefined, undefined, locale).message}
            onRetry={() => void membersQuery.refetch()}
          />
        )}

        <Table>
          <TableHead>
            <TableRow>
              {canManageCohorts && (
                <TableHeaderCell className="w-10">
                  <input
                    type="checkbox"
                    checked={allOnPageSelected}
                    onChange={handleToggleSelectAll}
                    aria-label={t('cohorts.members.selectAllAria')}
                    className="h-4 w-4 rounded-sm border-border accent-primary"
                  />
                </TableHeaderCell>
              )}
              <TableHeaderCell>{t('cohorts.members.colMember')}</TableHeaderCell>
              <TableHeaderCell>{t('cohorts.members.colStatus')}</TableHeaderCell>
              <TableHeaderCell>{t('cohorts.members.colAddedAt')}</TableHeaderCell>
              {canManageCohorts && (
                <TableHeaderCell className="text-end">{t('cohorts.members.colActions')}</TableHeaderCell>
              )}
            </TableRow>
          </TableHead>
          <TableBody>
            {membersQuery.isPending ? (
              <TableEmpty colSpan={canManageCohorts ? 5 : 3} message={t('cohorts.members.loading')} />
            ) : members.length === 0 ? (
              <TableEmpty
                colSpan={canManageCohorts ? 5 : 3}
                message={
                  trimmedMemberSearch !== ''
                    ? t('cohorts.members.emptySearch', { query: trimmedMemberSearch })
                    : t('cohorts.members.empty')
                }
              />
            ) : (
              members.map((member) => {
                const checked = selectedIds.has(member.user_id)
                return (
                  <TableRow key={member.user_id}>
                    {canManageCohorts && (
                      <TableCell>
                        <input
                          type="checkbox"
                          checked={checked}
                          onChange={() => handleToggleSelectOne(member.user_id)}
                          aria-label={t('cohorts.members.selectOneAria', { name: member.full_name })}
                          className="h-4 w-4 rounded-sm border-border accent-primary"
                        />
                      </TableCell>
                    )}
                    <TableCell>
                      <div className="flex min-w-44 items-center gap-2.5">
                        <CandidateAvatar
                          fullName={member.full_name}
                          username={member.username}
                          avatarUrl={member.avatar_url}
                        />
                        <div className="min-w-0">
                          <p className="truncate font-medium text-foreground">{member.full_name}</p>
                          <p className="truncate text-xs text-text-muted">
                            <span className="font-mono">@{member.username}</span>
                            {member.email !== undefined && member.email !== '' && (
                              <> · {member.email}</>
                            )}
                          </p>
                        </div>
                      </div>
                    </TableCell>
                    <TableCell>
                      <StatusIndicator
                        label={member.is_active ? t('common.active') : t('common.inactive')}
                        tone={member.is_active ? 'success' : 'neutral'}
                      />
                    </TableCell>
                    <TableCell className="text-xs whitespace-nowrap text-text-muted tabular-nums">
                      {formatDate(member.added_at, {
                        day: 'numeric',
                        month: 'short',
                        year: 'numeric',
                      })}
                    </TableCell>
                    {canManageCohorts && (
                      <TableCell className="text-end whitespace-nowrap">
                        <Button
                          variant="ghost-danger"
                          size="sm"
                          aria-label={t('cohorts.members.removeAria', { name: member.full_name })}
                          onClick={() => setRemoving({ kind: 'one', member })}
                        >
                          {t('cohorts.members.removeAction')}
                        </Button>
                      </TableCell>
                    )}
                  </TableRow>
                )
              })
            )}
          </TableBody>
        </Table>

        <Pagination
          page={page}
          pageSize={COHORT_MEMBERS_PAGE_SIZE}
          total={totalMembers}
          busy={membersQuery.isFetching}
          onPageChange={setPage}
        />
      </section>

      {removing !== null && (
        <ConfirmDialog
          title={
            removing.kind === 'one'
              ? t('cohorts.members.removeOneTitle')
              : t('cohorts.members.removeManyTitle', {
                  count: formatNumber(removing.userIds.length),
                })
          }
          confirmLabel={t('cohorts.members.removeConfirm')}
          pendingLabel={t('cohorts.members.removing')}
          errorByStatus={{ 403: t('cohorts.members.removeForbidden') }}
          onConfirm={handleConfirmRemoval}
          onClose={() => setRemoving(null)}
        >
          <p>
            {removing.kind === 'one'
              ? t('cohorts.members.removeOneBody', { name: removing.member.full_name })
              : t('cohorts.members.removeManyBody', {
                  count: formatNumber(removing.userIds.length),
                })}
          </p>
          <p className="text-text-muted">{t('cohorts.members.removeSyncNote')}</p>
        </ConfirmDialog>
      )}
    </div>
  )
}

export function CohortMembersPage() {
  const { t } = useI18n()
  const { cohortId = '' } = useParams()
  const cohortQuery = useCohortQuery(cohortId)

  if (cohortQuery.data !== undefined) {
    return <CohortMembersWorkspace key={cohortQuery.data.id} cohort={cohortQuery.data} />
  }

  return (
    <FormPageUnavailable
      title={t('cohorts.members.title')}
      breadcrumbs={[
        { label: t('admin.hubTitle'), to: ADMIN_ROUTE },
        { label: t('cohorts.title'), to: COHORTS_ROUTE },
        { label: t('cohorts.members.title') },
      ]}
      fallbackPath={COHORTS_ROUTE}
      error={cohortQuery.isError ? cohortQuery.error : undefined}
      onRetry={() => void cohortQuery.refetch()}
      loadingLabel={t('cohorts.form.loading')}
      forbidden={{ title: t('formPage.forbiddenTitle'), body: t('cohorts.form.forbidden') }}
      notFound={{
        title: t('cohorts.form.notFoundTitle'),
        body: t('cohorts.form.notFoundBody'),
      }}
    />
  )
}
