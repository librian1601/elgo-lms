import { useMemo, useState } from 'react'
import type { FormEvent } from 'react'
import type { AssignRoleRequest, ContextType, User } from '../../../api/types.ts'
import {
  Button,
  Dialog,
  Input,
  Select,
  Table,
  TableBody,
  TableCell,
  TableEmpty,
  TableHead,
  TableHeaderCell,
  TableRow,
} from '../../../components/ui/index.ts'
import type { SelectOption } from '../../../components/ui/index.ts'
import { useAuthStore, useHasCapability } from '../../../core/auth/index.ts'
import { useI18n } from '../../../core/i18n/index.ts'
import { getMeApi } from '../api.ts'
import {
  useAssignRoleMutation,
  useRevokeRoleMutation,
  useRolesQuery,
  useUserDetailQuery,
} from '../hooks/useIamQueries.ts'
import { extractProblemError, formatContextTypeLabel } from '../utils/formatters.ts'

export interface ManageRolesDialogProps {
  readonly user: User | null
  readonly onClose: () => void
}

interface ManageRolesDialogContentProps {
  readonly user: User
  readonly onClose: () => void
}

function isContextTypeValue(value: string): value is ContextType {
  return value === 'system' || value === 'category' || value === 'course' || value === 'activity'
}

function ManageRolesDialogContent({ user, onClose }: ManageRolesDialogContentProps) {
  const { t, formatDate, formatNumber } = useI18n()
  const canAssignRoles = useHasCapability('role:assign')
  const currentUser = useAuthStore((state) => state.user)
  const setCurrentUser = useAuthStore((state) => state.setUser)

  const isSelf = currentUser !== null && user.id === currentUser.id

  const detailQuery = useUserDetailQuery(user.id, true)
  const rolesQuery = useRolesQuery(canAssignRoles)
  const assignMutation = useAssignRoleMutation(user.id)
  const revokeMutation = useRevokeRoleMutation(user.id)

  const [roleSlug, setRoleSlug] = useState('')
  const [contextType, setContextType] = useState<ContextType>('system')
  const [contextId, setContextId] = useState('')
  const [revokingId, setRevokingId] = useState<string | null>(null)
  const [formError, setFormError] = useState<string | null>(null)
  const [fieldErrors, setFieldErrors] = useState<Readonly<Record<string, string>>>({})

  const contextTypeOptions = useMemo<readonly SelectOption[]>(
    () => [
      { value: 'system', label: t('users.rolesDialog.scopeSystem') },
      { value: 'category', label: t('users.rolesDialog.scopeCategory') },
      { value: 'course', label: t('users.rolesDialog.scopeCourse') },
      { value: 'activity', label: t('users.rolesDialog.scopeActivity') },
    ],
    [t],
  )

  const roleOptions = useMemo<readonly SelectOption[]>(() => {
    const items = rolesQuery.data?.items ?? []
    return items.map((role) => ({
      value: role.slug,
      label: `${role.name} (${role.slug})`,
    }))
  }, [rolesQuery.data])

  const syncSelfIfNeeded = async (): Promise<void> => {
    if (!isSelf) {
      return
    }
    try {
      const freshMe = await getMeApi()
      setCurrentUser(freshMe)
    } catch {
      // Non-fatal: capabilities will update on next refresh.
    }
  }

  const handleAssign = async (event: FormEvent<HTMLFormElement>): Promise<void> => {
    event.preventDefault()
    if (!canAssignRoles) {
      return
    }

    setFormError(null)
    setFieldErrors({})

    const trimmedContextId = contextId.trim()
    const payload: AssignRoleRequest = {
      role_slug: roleSlug,
      context_type: contextType,
      ...(contextType !== 'system' ? { context_id: trimmedContextId } : {}),
    }

    try {
      await assignMutation.mutateAsync(payload)
      setRoleSlug('')
      setContextType('system')
      setContextId('')
      await syncSelfIfNeeded()
    } catch (error: unknown) {
      const parsed = extractProblemError(error, t('users.rolesDialog.assignError'))
      setFormError(parsed.message)
      setFieldErrors(parsed.details)
    }
  }

  const handleRevoke = async (assignmentId: string): Promise<void> => {
    if (!canAssignRoles) {
      return
    }
    setFormError(null)
    setFieldErrors({})
    setRevokingId(assignmentId)
    try {
      await revokeMutation.mutateAsync(assignmentId)
      await syncSelfIfNeeded()
    } catch (error: unknown) {
      const parsed = extractProblemError(error, t('users.rolesDialog.revokeError'))
      setFormError(parsed.message)
    } finally {
      setRevokingId(null)
    }
  }

  const assignments = detailQuery.data?.roles ?? []
  const isBusy = assignMutation.isPending || revokeMutation.isPending

  return (
    <Dialog
      open
      onClose={onClose}
      title={t('users.rolesDialog.title')}
      description={t('users.rolesDialog.description', {
        name: user.full_name,
        username: user.username,
      })}
      size="lg"
      preventClose={isBusy}
      footer={
        <Button variant="secondary" onClick={onClose} disabled={isBusy}>
          {t('common.done')}
        </Button>
      }
    >
      <div className="space-y-6">
        {formError !== null && (
          <div
            role="alert"
            className="rounded-sm border border-danger bg-danger-soft px-3.5 py-2.5 text-sm text-danger-foreground"
          >
            {formError}
          </div>
        )}

        <section className="space-y-3">
          <div className="flex items-center justify-between">
            <h3 className="text-sm font-semibold text-foreground">
              {t('users.rolesDialog.currentAssignments')}
            </h3>
            <span className="text-xs tabular-nums text-text-muted">
              {t(assignments.length === 1 ? 'dashboard.roleCountOne' : 'dashboard.roleCountMany', {
                count: formatNumber(assignments.length),
              })}
            </span>
          </div>

          {detailQuery.isPending ? (
            <p className="py-4 text-sm text-text-muted">{t('users.rolesDialog.loading')}</p>
          ) : detailQuery.isError ? (
            <div
              role="alert"
              className="rounded-sm border border-danger bg-danger-soft px-3.5 py-2.5 text-sm text-danger-foreground"
            >
              {extractProblemError(detailQuery.error, t('users.rolesDialog.loadError')).message}
            </div>
          ) : (
            <Table>
              <TableHead>
                <TableRow>
                  <TableHeaderCell>{t('users.rolesDialog.colRole')}</TableHeaderCell>
                  <TableHeaderCell>{t('users.rolesDialog.colScope')}</TableHeaderCell>
                  <TableHeaderCell>{t('users.rolesDialog.colAssigned')}</TableHeaderCell>
                  {canAssignRoles && (
                    <TableHeaderCell className="text-end">
                      {t('users.rolesDialog.colAction')}
                    </TableHeaderCell>
                  )}
                </TableRow>
              </TableHead>
              <TableBody>
                {assignments.length === 0 ? (
                  <TableEmpty
                    colSpan={canAssignRoles ? 4 : 3}
                    message={t('users.rolesDialog.empty')}
                  />
                ) : (
                  assignments.map((assignment) => (
                    <TableRow key={assignment.id}>
                      <TableCell>
                        <div className="font-medium text-foreground">{assignment.role_name}</div>
                        <div className="text-xs text-text-muted">{assignment.role_slug}</div>
                      </TableCell>
                      <TableCell>
                        <span>{formatContextTypeLabel(assignment.context_type)}</span>
                        {assignment.context_id !== undefined && (
                          <span className="block text-xs text-text-muted">
                            {assignment.context_id}
                          </span>
                        )}
                      </TableCell>
                      <TableCell className="text-text-muted">
                        {formatDate(assignment.created_at)}
                      </TableCell>
                      {canAssignRoles && (
                        <TableCell className="text-end">
                          <Button
                            variant="ghost-danger"
                            size="sm"
                            disabled={isBusy}
                            loading={revokingId === assignment.id}
                            onClick={() => {
                              void handleRevoke(assignment.id)
                            }}
                          >
                            {revokingId === assignment.id
                              ? t('users.rolesDialog.revoking')
                              : t('users.rolesDialog.revoke')}
                          </Button>
                        </TableCell>
                      )}
                    </TableRow>
                  ))
                )}
              </TableBody>
            </Table>
          )}
        </section>

        {canAssignRoles && (
          <section className="space-y-4 border-t border-border pt-5">
            <div className="space-y-1">
              <h3 className="text-sm font-semibold text-foreground">
                {t('users.rolesDialog.assignNew')}
              </h3>
              {isSelf && (
                <p className="text-xs text-text-muted">{t('users.rolesDialog.selfRoleHint')}</p>
              )}
            </div>

            <form
              onSubmit={(event) => {
                void handleAssign(event)
              }}
              className="space-y-4"
              noValidate
            >
              <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
                <Select
                  label={t('users.rolesDialog.roleLabel')}
                  name="role_slug"
                  value={roleSlug}
                  onChange={(event) => setRoleSlug(event.target.value)}
                  options={roleOptions}
                  placeholder={
                    rolesQuery.isPending
                      ? t('users.create.initialRoleLoading')
                      : t('users.rolesDialog.selectRole')
                  }
                  disabled={rolesQuery.isPending || rolesQuery.isError}
                  error={fieldErrors['role_slug']}
                  required
                />

                <Select
                  label={t('users.rolesDialog.scopeLabel')}
                  name="context_type"
                  value={contextType}
                  onChange={(event) => {
                    if (isContextTypeValue(event.target.value)) {
                      setContextType(event.target.value)
                      if (event.target.value === 'system') {
                        setContextId('')
                      }
                    }
                  }}
                  options={contextTypeOptions}
                  error={fieldErrors['context_type']}
                />
              </div>

              {contextType !== 'system' && (
                <Input
                  label={t('users.rolesDialog.contextUuidLabel')}
                  name="context_id"
                  value={contextId}
                  onChange={(event) => setContextId(event.target.value)}
                  placeholder="01900000-0000-7000-8000-000000000000…"
                  hint={t('users.rolesDialog.contextUuidHint', { context: contextType })}
                  error={fieldErrors['context_id']}
                  spellCheck={false}
                  required
                />
              )}

              <div className="flex justify-end">
                <Button
                  type="submit"
                  variant="primary"
                  size="sm"
                  loading={assignMutation.isPending}
                  disabled={
                    roleSlug.length === 0 ||
                    (contextType !== 'system' && contextId.trim().length === 0)
                  }
                >
                  {assignMutation.isPending
                    ? t('users.rolesDialog.assigning')
                    : t('users.rolesDialog.assignSubmit')}
                </Button>
              </div>
            </form>
          </section>
        )}
      </div>
    </Dialog>
  )
}

export function ManageRolesDialog({ user, onClose }: ManageRolesDialogProps) {
  if (user === null) {
    return null
  }
  return <ManageRolesDialogContent key={user.id} user={user} onClose={onClose} />
}
