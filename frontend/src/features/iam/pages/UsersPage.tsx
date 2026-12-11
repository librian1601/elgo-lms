import { ChevronLeft, ChevronRight, UserPlus } from 'lucide-react'
import { useState } from 'react'
import type { User } from '../../../api/types.ts'
import {
  Button,
  Input,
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
import { CreateUserDialog } from '../components/CreateUserDialog.tsx'
import { DeleteUserDialog } from '../components/DeleteUserDialog.tsx'
import { EditUserDialog } from '../components/EditUserDialog.tsx'
import { ManageRolesDialog } from '../components/ManageRolesDialog.tsx'
import { useDebouncedValue } from '../hooks/useDebouncedValue.ts'
import { useUsersQuery } from '../hooks/useIamQueries.ts'
import { extractProblemError } from '../utils/formatters.ts'

const PAGE_SIZE = 20

export function UsersPage() {
  const { t, formatDate, formatNumber } = useI18n()
  const currentUser = useAuthStore((state) => state.user)
  const canManageUsers = useHasCapability('user:manage')
  const canAssignRoles = useHasCapability('role:assign')

  const [searchInput, setSearchInput] = useState('')
  const [offset, setOffset] = useState(0)
  const debouncedSearch = useDebouncedValue(searchInput, 300)

  const [createOpen, setCreateOpen] = useState(false)
  const [editingUser, setEditingUser] = useState<User | null>(null)
  const [rolesUser, setRolesUser] = useState<User | null>(null)
  const [deletingUser, setDeletingUser] = useState<User | null>(null)

  const usersQuery = useUsersQuery({
    search: debouncedSearch,
    limit: PAGE_SIZE,
    offset,
  })

  const items = usersQuery.data?.items ?? []
  const total = usersQuery.data?.total ?? 0
  const hasPrevious = offset > 0
  const hasNext = offset + items.length < total
  const rangeStart = total === 0 ? 0 : offset + 1
  const rangeEnd = offset + items.length
  const showActionsColumn = canManageUsers || canAssignRoles

  const handleSearchChange = (nextValue: string): void => {
    setSearchInput(nextValue)
    setOffset(0)
  }

  const handleUserDeleted = (): void => {
    if (items.length === 1 && offset > 0) {
      setOffset((current) => Math.max(0, current - PAGE_SIZE))
    }
  }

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
          <Button variant="primary" onClick={() => setCreateOpen(true)}>
            <UserPlus className="h-4 w-4" aria-hidden="true" />
            <span>{t('users.createUser')}</span>
          </Button>
        )}
      </header>

      <div className="flex flex-col justify-between gap-3 sm:flex-row sm:items-end">
        <div className="w-full sm:max-w-sm">
          <Input
            type="search"
            name="user-search"
            aria-label={t('users.searchLabel')}
            value={searchInput}
            onChange={(event) => handleSearchChange(event.target.value)}
            placeholder={t('users.searchPlaceholder')}
            spellCheck={false}
          />
        </div>

        <div className="flex items-center gap-2 text-xs text-text-muted">
          {searchInput.length > 0 && (
            <Button variant="ghost" size="sm" onClick={() => handleSearchChange('')}>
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
                debouncedSearch.trim().length > 0
                  ? t('users.emptySearch', { query: debouncedSearch.trim() })
                  : t('users.empty')
              }
            />
          ) : (
            items.map((row) => {
              const isSelf = currentUser !== null && row.id === currentUser.id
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
                    <StatusIndicator
                      label={row.is_active ? t('common.active') : t('common.inactive')}
                      tone={row.is_active ? 'success' : 'neutral'}
                      variant="quiet"
                    />
                  </TableCell>
                  <TableCell className="text-text-muted">{formatDate(row.created_at)}</TableCell>
                  {showActionsColumn && (
                    <TableCell className="text-end">
                      <div className="inline-flex items-center justify-end gap-1">
                        {canManageUsers && (
                          <Button variant="ghost" size="sm" onClick={() => setEditingUser(row)}>
                            {t('common.edit')}
                          </Button>
                        )}
                        {canAssignRoles && (
                          <Button variant="ghost" size="sm" onClick={() => setRolesUser(row)}>
                            {t('users.roles')}
                          </Button>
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
            onClick={() => setOffset((current) => Math.max(0, current - PAGE_SIZE))}
          >
            <ChevronLeft className="h-3.5 w-3.5" aria-hidden="true" />
            <span>{t('common.previous')}</span>
          </Button>
          <Button
            variant="secondary"
            size="sm"
            disabled={!hasNext || usersQuery.isFetching}
            onClick={() => setOffset((current) => current + PAGE_SIZE)}
          >
            <span>{t('common.next')}</span>
            <ChevronRight className="h-3.5 w-3.5" aria-hidden="true" />
          </Button>
        </div>
      </div>

      {canManageUsers && (
        <CreateUserDialog
          open={createOpen}
          onClose={() => setCreateOpen(false)}
          onCreated={() => setOffset(0)}
        />
      )}

      {canManageUsers && (
        <EditUserDialog user={editingUser} onClose={() => setEditingUser(null)} />
      )}

      {canAssignRoles && (
        <ManageRolesDialog user={rolesUser} onClose={() => setRolesUser(null)} />
      )}

      {canManageUsers && (
        <DeleteUserDialog
          user={deletingUser}
          onClose={() => setDeletingUser(null)}
          onDeleted={handleUserDeleted}
        />
      )}
    </div>
  )
}
