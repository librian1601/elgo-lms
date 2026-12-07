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
import { CreateUserDialog } from '../components/CreateUserDialog.tsx'
import { DeleteUserDialog } from '../components/DeleteUserDialog.tsx'
import { EditUserDialog } from '../components/EditUserDialog.tsx'
import { ManageRolesDialog } from '../components/ManageRolesDialog.tsx'
import { useDebouncedValue } from '../hooks/useDebouncedValue.ts'
import { useUsersQuery } from '../hooks/useIamQueries.ts'
import { extractProblemError, formatReadableDate } from '../utils/formatters.ts'

const PAGE_SIZE = 20

export function UsersPage() {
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
              Users
            </h1>
            {usersQuery.data !== undefined && (
              <span className="text-xs tabular-nums text-text-muted">
                {total} {total === 1 ? 'account' : 'accounts'}
              </span>
            )}
          </div>
          <p className="text-sm text-text-muted">
            Manage institutional accounts, active status, and role assignments.
          </p>
        </div>

        {canManageUsers && (
          <Button variant="primary" onClick={() => setCreateOpen(true)}>
            <UserPlus className="h-4 w-4" aria-hidden="true" />
            <span>Create user</span>
          </Button>
        )}
      </header>

      <div className="flex flex-col justify-between gap-3 sm:flex-row sm:items-end">
        <div className="w-full sm:max-w-sm">
          <Input
            type="search"
            name="user-search"
            aria-label="Search users"
            value={searchInput}
            onChange={(event) => handleSearchChange(event.target.value)}
            placeholder="Search by name, username, or email…"
            spellCheck={false}
          />
        </div>

        <div className="flex items-center gap-2 text-xs text-text-muted">
          {searchInput.length > 0 && (
            <Button variant="ghost" size="sm" onClick={() => handleSearchChange('')}>
              Clear search
            </Button>
          )}
          {usersQuery.isFetching && !usersQuery.isPending && (
            <span aria-live="polite">Updating…</span>
          )}
        </div>
      </div>

      {usersQuery.isError && (
        <div
          role="alert"
          className="flex flex-wrap items-center justify-between gap-3 rounded-sm border border-danger bg-danger-soft px-4 py-3 text-sm text-danger-foreground"
        >
          <span>{extractProblemError(usersQuery.error, 'Could not load users.').message}</span>
          <Button
            variant="secondary"
            size="sm"
            onClick={() => {
              void usersQuery.refetch()
            }}
          >
            Retry
          </Button>
        </div>
      )}

      <Table>
        <TableHead>
          <TableRow>
            <TableHeaderCell>Full name</TableHeaderCell>
            <TableHeaderCell>Username</TableHeaderCell>
            <TableHeaderCell>Email</TableHeaderCell>
            <TableHeaderCell>Status</TableHeaderCell>
            <TableHeaderCell>Created</TableHeaderCell>
            {showActionsColumn && <TableHeaderCell className="text-right">Actions</TableHeaderCell>}
          </TableRow>
        </TableHead>
        <TableBody>
          {usersQuery.isPending ? (
            <TableEmpty colSpan={showActionsColumn ? 6 : 5} message="Loading users…" />
          ) : items.length === 0 ? (
            <TableEmpty
              colSpan={showActionsColumn ? 6 : 5}
              message={
                debouncedSearch.trim().length > 0
                  ? `No users match “${debouncedSearch.trim()}”.`
                  : 'No users found.'
              }
            />
          ) : (
            items.map((row) => {
              const isSelf = currentUser !== null && row.id === currentUser.id
              return (
                <TableRow key={row.id}>
                  <TableCell>
                    <span className="font-medium text-foreground">{row.full_name}</span>
                    {isSelf && <span className="ml-2 text-xs text-text-muted">(you)</span>}
                  </TableCell>
                  <TableCell className="text-text-muted">@{row.username}</TableCell>
                  <TableCell className="text-text-muted">{row.email}</TableCell>
                  <TableCell>
                    <StatusIndicator
                      label={row.is_active ? 'Active' : 'Inactive'}
                      tone={row.is_active ? 'success' : 'neutral'}
                      variant="quiet"
                    />
                  </TableCell>
                  <TableCell className="text-text-muted">
                    {formatReadableDate(row.created_at)}
                  </TableCell>
                  {showActionsColumn && (
                    <TableCell className="text-right">
                      <div className="inline-flex items-center justify-end gap-1">
                        {canManageUsers && (
                          <Button variant="ghost" size="sm" onClick={() => setEditingUser(row)}>
                            Edit
                          </Button>
                        )}
                        {canAssignRoles && (
                          <Button variant="ghost" size="sm" onClick={() => setRolesUser(row)}>
                            Roles
                          </Button>
                        )}
                        {canManageUsers && (
                          <Button
                            variant="ghost"
                            size="sm"
                            disabled={isSelf}
                            title={
                              isSelf
                                ? 'You cannot delete your own account.'
                                : `Delete ${row.full_name}`
                            }
                            onClick={() => setDeletingUser(row)}
                            className="text-danger hover:bg-danger-soft hover:text-danger-foreground"
                          >
                            Delete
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
          {total === 0 ? 'Showing 0 of 0' : `Showing ${rangeStart}–${rangeEnd} of ${total}`}
        </p>

        <div className="flex items-center gap-2">
          <Button
            variant="secondary"
            size="sm"
            disabled={!hasPrevious || usersQuery.isFetching}
            onClick={() => setOffset((current) => Math.max(0, current - PAGE_SIZE))}
          >
            <ChevronLeft className="h-3.5 w-3.5" aria-hidden="true" />
            <span>Previous</span>
          </Button>
          <Button
            variant="secondary"
            size="sm"
            disabled={!hasNext || usersQuery.isFetching}
            onClick={() => setOffset((current) => current + PAGE_SIZE)}
          >
            <span>Next</span>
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
