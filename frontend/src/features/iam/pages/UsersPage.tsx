import { ChevronLeft, ChevronRight, Upload, UserPlus } from 'lucide-react'
import { useState } from 'react'
import { Link, useSearchParams } from 'react-router'
import { ApiError } from '../../../api/types.ts'
import type { User, UserApprovalResponse } from '../../../api/types.ts'
import { useReturnToState } from '../../../components/layout/formPageNavigation.ts'
import {
  Button,
  buttonClassName,
  cn,
  Input,
  LinkTabs,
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
import type { TranslationKey } from '../../../core/i18n/index.ts'
import {
  usePageParam,
  useSearchParamInput,
  useUpdateParams,
} from '../../courses/hooks/useUrlState.ts'
import { ApproveUnverifiedDialog, RejectUserDialog } from '../components/ApprovalDialogs.tsx'
import { DeleteUserDialog } from '../components/DeleteUserDialog.tsx'
import { useApproveUserMutation, useUsersQuery } from '../hooks/useIamQueries.ts'
import { accountStatus, approvalFailureKey } from '../utils/accountStatus.ts'
import { extractProblemError } from '../utils/formatters.ts'
import {
  editUserRoute,
  IMPORT_USERS_ROUTE,
  NEW_USER_ROUTE,
  PENDING_USERS_ROUTE,
  userRolesRoute,
  USERS_ROUTE,
} from '../utils/routes.ts'

const PAGE_SIZE = 20

interface Notice {
  readonly tone: 'success' | 'warning' | 'danger'
  readonly message: string
}

const NOTICE_CLASSES: Readonly<Record<Notice['tone'], string>> = {
  success: 'border-success bg-success-soft text-success-foreground',
  warning: 'border-warning bg-warning-soft text-warning-foreground',
  danger: 'border-danger bg-danger-soft text-danger-foreground',
}

/** What the administrator is about to decide, in a dialog. */
interface Decision {
  readonly kind: 'approve' | 'reject'
  readonly user: User
}

export function UsersPage() {
  const { t, formatDate, formatNumber } = useI18n()
  const currentUser = useAuthStore((state) => state.user)
  const canManageUsers = useHasCapability('user:manage')
  const canAssignRoles = useHasCapability('role:assign')

  // In the address, so that a form page opened from here returns to the same
  // search and page.
  const search = useSearchParamInput('search')
  const [page, setPage] = usePageParam()
  const updateParams = useUpdateParams()
  const returnTo = useReturnToState()
  const offset = (page - 1) * PAGE_SIZE
  const committedSearch = search.committed.trim()

  // The registrations that wait for an administrator: the approval queue.
  const [params] = useSearchParams()
  const isQueue = params.get('approval') === 'pending'

  const [deletingUser, setDeletingUser] = useState<User | null>(null)
  const [deciding, setDeciding] = useState<Decision | null>(null)
  const [notice, setNotice] = useState<Notice | null>(null)
  const approveMutation = useApproveUserMutation()

  const usersQuery = useUsersQuery({
    search: committedSearch,
    ...(isQueue ? { approvalStatus: 'pending' as const } : {}),
    limit: PAGE_SIZE,
    offset,
  })

  const items = usersQuery.data?.items ?? []
  const total = usersQuery.data?.total ?? 0
  const pendingCount = usersQuery.data?.pending_approval_count ?? 0
  const hasPrevious = offset > 0
  const hasNext = offset + items.length < total
  const rangeStart = total === 0 ? 0 : offset + 1
  const rangeEnd = offset + items.length
  const showActionsColumn = canManageUsers || canAssignRoles

  const clearSearch = (): void => {
    search.clear()
    updateParams({ search: null, page: null })
  }

  /** The last row of a page has left the list, so show the page before. */
  const handleRowGone = (): void => {
    if (items.length === 1 && page > 1) {
      setPage(page - 1)
    }
  }

  const handleDecided = (kind: Decision['kind'], result: UserApprovalResponse): void => {
    const { user, email_notified: notified } = result
    const done: TranslationKey = notified ? `users.${kind}.done` : `users.${kind}.doneNoEmail`
    setDeciding(null)
    setNotice({
      // An approved user who was not told has to hear it from the administrator.
      tone: kind === 'approve' && !notified ? 'warning' : 'success',
      message: t(done, { name: user.full_name, email: user.email }),
    })
    if (isQueue) {
      handleRowGone()
    }
  }

  const handleOutdated = (messageKey: TranslationKey): void => {
    setDeciding(null)
    setNotice({ tone: 'warning', message: t(messageKey) })
  }

  const approve = async (user: User): Promise<void> => {
    setNotice(null)
    if (!user.email_verified) {
      setDeciding({ kind: 'approve', user })
      return
    }
    try {
      handleDecided('approve', await approveMutation.mutateAsync({ id: user.id, verifyEmail: false }))
    } catch (cause: unknown) {
      const outdated = cause instanceof ApiError ? approvalFailureKey(cause.code) : undefined
      if (outdated !== undefined) {
        handleOutdated(outdated)
      } else {
        setNotice({ tone: 'danger', message: t('users.approve.error') })
      }
    }
  }

  // Both tabs keep the search, and start at the first page.
  const searchSuffix = (separator: '?' | '&'): string =>
    committedSearch === '' ? '' : `${separator}search=${encodeURIComponent(committedSearch)}`

  return (
    <div className="space-y-6">
      <header className="flex flex-col justify-between gap-4 border-b border-border pb-5 sm:flex-row sm:items-end">
        <div className="space-y-1">
          <div className="flex items-baseline gap-3">
            <h1 className="font-display text-2xl font-medium tracking-tight text-foreground sm:text-3xl">
              {t('users.title')}
            </h1>
            {usersQuery.data !== undefined && (
              <span className="text-xs tabular-nums text-text-muted">
                {t(total === 1 ? 'users.accountOne' : 'users.accountMany', {
                  count: formatNumber(total),
                })}
              </span>
            )}
          </div>
          <p className="text-sm text-text-muted">{t('users.subtitle')}</p>
        </div>

        {canManageUsers && (
          <div className="flex flex-wrap items-center gap-2">
            <Link
              to={IMPORT_USERS_ROUTE}
              state={returnTo}
              className={buttonClassName('secondary')}
            >
              <Upload className="h-4 w-4" aria-hidden="true" />
              <span>{t('users.importCsv')}</span>
            </Link>
            <Link to={NEW_USER_ROUTE} state={returnTo} className={buttonClassName('primary')}>
              <UserPlus className="h-4 w-4" aria-hidden="true" />
              <span>{t('users.createUser')}</span>
            </Link>
          </div>
        )}
      </header>

      <LinkTabs
        ariaLabel={t('users.tabsAria')}
        activeId={isQueue ? 'pending' : 'all'}
        tabs={[
          { id: 'all', to: `${USERS_ROUTE}${searchSuffix('?')}`, label: t('users.tabAll') },
          {
            id: 'pending',
            to: `${PENDING_USERS_ROUTE}${searchSuffix('&')}`,
            label: t('users.tabPending'),
            ...(pendingCount > 0
              ? {
                  count: {
                    text: formatNumber(pendingCount),
                    ariaLabel: t('users.tabPendingCount', { count: formatNumber(pendingCount) }),
                  },
                }
              : {}),
          },
        ]}
      />

      {notice !== null && (
        <div
          role={notice.tone === 'danger' ? 'alert' : 'status'}
          className={cn('rounded-sm border px-4 py-3 text-sm', NOTICE_CLASSES[notice.tone])}
        >
          {notice.message}
        </div>
      )}

      <div className="flex flex-col justify-between gap-3 sm:flex-row sm:items-end">
        <div className="w-full sm:max-w-sm">
          <Input
            type="search"
            name="user-search"
            aria-label={t('users.searchLabel')}
            value={search.input}
            onChange={(event) => search.onChange(event.target.value)}
            placeholder={t('users.searchPlaceholder')}
            spellCheck={false}
          />
        </div>

        <div className="flex items-center gap-2 text-xs text-text-muted">
          {search.input.length > 0 && (
            <Button variant="ghost" size="sm" onClick={clearSearch}>
              {t('common.clearSearch')}
            </Button>
          )}
          {usersQuery.isFetching && !usersQuery.isPending && (
            <span aria-live="polite">{t('common.updating')}</span>
          )}
        </div>
      </div>

      {usersQuery.isError && (
        <div
          role="alert"
          className="flex flex-wrap items-center justify-between gap-3 rounded-sm border border-danger bg-danger-soft px-4 py-3 text-sm text-danger-foreground"
        >
          <span>{extractProblemError(usersQuery.error, t('users.loadError')).message}</span>
          <Button
            variant="secondary"
            size="sm"
            onClick={() => {
              void usersQuery.refetch()
            }}
          >
            {t('common.retry')}
          </Button>
        </div>
      )}

      <Table>
        <TableHead>
          <TableRow>
            <TableHeaderCell>{t('users.colFullName')}</TableHeaderCell>
            <TableHeaderCell>{t('users.colUsername')}</TableHeaderCell>
            <TableHeaderCell>{t('users.colEmail')}</TableHeaderCell>
            <TableHeaderCell>{t('users.colStatus')}</TableHeaderCell>
            <TableHeaderCell>{t('users.colCreated')}</TableHeaderCell>
            {showActionsColumn && (
              <TableHeaderCell className="text-end">{t('users.colActions')}</TableHeaderCell>
            )}
          </TableRow>
        </TableHead>
        <TableBody>
          {usersQuery.isPending ? (
            <TableEmpty colSpan={showActionsColumn ? 6 : 5} message={t('users.loading')} />
          ) : items.length === 0 ? (
            <TableEmpty
              colSpan={showActionsColumn ? 6 : 5}
              message={
                committedSearch.length > 0
                  ? t('users.emptySearch', { query: committedSearch })
                  : isQueue
                    ? t('users.emptyPending')
                    : t('users.empty')
              }
            />
          ) : (
            items.map((row) => {
              const isSelf = currentUser !== null && row.id === currentUser.id
              const status = accountStatus(row)
              const isPending = row.approval_status === 'pending'
              return (
                <TableRow key={row.id}>
                  <TableCell>
                    <span className="font-medium text-foreground">{row.full_name}</span>
                    {isSelf && (
                      <span className="ms-2 text-xs text-text-muted">{t('users.youTag')}</span>
                    )}
                  </TableCell>
                  <TableCell className="text-text-muted">@{row.username}</TableCell>
                  <TableCell className="text-text-muted">{row.email}</TableCell>
                  <TableCell>
                    <div className="flex flex-col items-start gap-1">
                      <StatusIndicator
                        label={t(status.labelKey)}
                        tone={status.tone}
                        variant={status.actionable ? 'badge' : 'quiet'}
                      />
                      {isPending && (
                        <StatusIndicator
                          label={
                            row.email_verified ? t('users.emailVerified') : t('users.emailUnverified')
                          }
                          tone={row.email_verified ? 'success' : 'neutral'}
                          variant="quiet"
                        />
                      )}
                      {row.approval_status === 'rejected' && row.rejection_reason !== undefined && (
                        <p
                          className="line-clamp-2 max-w-56 text-xs break-words text-text-muted"
                          title={row.rejection_reason}
                        >
                          {row.rejection_reason}
                        </p>
                      )}
                    </div>
                  </TableCell>
                  <TableCell className="text-text-muted">{formatDate(row.created_at)}</TableCell>
                  {showActionsColumn && (
                    <TableCell className="text-end">
                      <div className="inline-flex items-center justify-end gap-1">
                        {canManageUsers && isPending && (
                          <>
                            <Button
                              variant="secondary"
                              size="sm"
                              aria-label={t('users.approveAria', { name: row.full_name })}
                              loading={
                                approveMutation.isPending && approveMutation.variables.id === row.id
                              }
                              disabled={approveMutation.isPending}
                              onClick={() => void approve(row)}
                            >
                              {t('users.approve')}
                            </Button>
                            <Button
                              variant="ghost-danger"
                              size="sm"
                              aria-label={t('users.rejectAria', { name: row.full_name })}
                              disabled={approveMutation.isPending}
                              onClick={() => {
                                setNotice(null)
                                setDeciding({ kind: 'reject', user: row })
                              }}
                            >
                              {t('users.reject')}
                            </Button>
                          </>
                        )}
                        {canManageUsers && (
                          <Link
                            to={editUserRoute(row.id)}
                            state={returnTo}
                            aria-label={t('users.editAria', { name: row.full_name })}
                            className={buttonClassName('ghost', 'sm')}
                          >
                            {t('common.edit')}
                          </Link>
                        )}
                        {canAssignRoles && !isPending && (
                          <Link
                            to={userRolesRoute(row.id)}
                            state={returnTo}
                            aria-label={t('users.rolesAria', { name: row.full_name })}
                            className={buttonClassName('ghost', 'sm')}
                          >
                            {t('users.roles')}
                          </Link>
                        )}
                        {canManageUsers && (
                          <Button
                            variant="ghost-danger"
                            size="sm"
                            disabled={isSelf}
                            title={
                              isSelf
                                ? t('users.deleteSelfTooltip')
                                : t('users.deleteUserTooltip', { name: row.full_name })
                            }
                            onClick={() => setDeletingUser(row)}
                          >
                            {t('common.delete')}
                          </Button>
                        )}
                      </div>
                    </TableCell>
                  )}
                </TableRow>
              )
            })
          )}
        </TableBody>
      </Table>

      <div className="flex flex-col items-center justify-between gap-3 pt-1 text-xs text-text-muted sm:flex-row">
        <p className="tabular-nums">
          {total === 0
            ? t('common.showingEmpty')
            : t('common.showingRange', {
                start: formatNumber(rangeStart),
                end: formatNumber(rangeEnd),
                total: formatNumber(total),
              })}
        </p>

        <div className="flex items-center gap-2">
          <Button
            variant="secondary"
            size="sm"
            disabled={!hasPrevious || usersQuery.isFetching}
            onClick={() => setPage(page - 1)}
          >
            <ChevronLeft className="h-3.5 w-3.5" aria-hidden="true" />
            <span>{t('common.previous')}</span>
          </Button>
          <Button
            variant="secondary"
            size="sm"
            disabled={!hasNext || usersQuery.isFetching}
            onClick={() => setPage(page + 1)}
          >
            <span>{t('common.next')}</span>
            <ChevronRight className="h-3.5 w-3.5" aria-hidden="true" />
          </Button>
        </div>
      </div>

      {canManageUsers && (
        <DeleteUserDialog
          user={deletingUser}
          onClose={() => setDeletingUser(null)}
          onDeleted={handleRowGone}
        />
      )}
      {deciding?.kind === 'approve' && (
        <ApproveUnverifiedDialog
          key={deciding.user.id}
          user={deciding.user}
          onClose={() => setDeciding(null)}
          onDecided={(result) => handleDecided('approve', result)}
          onOutdated={handleOutdated}
        />
      )}
      {deciding?.kind === 'reject' && (
        <RejectUserDialog
          key={deciding.user.id}
          user={deciding.user}
          onClose={() => setDeciding(null)}
          onDecided={(result) => handleDecided('reject', result)}
          onOutdated={handleOutdated}
        />
      )}
    </div>
  )
}
