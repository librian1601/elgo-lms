import { useId, useMemo, useState } from 'react'
import type { FormEvent } from 'react'
import { useParams } from 'react-router'
import type { AssignRoleRequest, ContextType, UserDetail } from '../../../api/types.ts'
import { FormPageLayout } from '../../../components/layout/FormPageLayout.tsx'
import type { FormPageCrumb } from '../../../components/layout/FormPageLayout.tsx'
import { useFormPageNavigation } from '../../../components/layout/formPageNavigation.ts'
import {
  Button,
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
import { useAuthStore } from '../../../core/auth/index.ts'
import { useI18n } from '../../../core/i18n/index.ts'
import type { TranslationKey } from '../../../core/i18n/index.ts'
import { ErrorNotice } from '../../courses/components/Feedback.tsx'
import { FormPageUnavailable } from '../../courses/components/FormPageUnavailable.tsx'
import { FormSection } from '../../courses/components/FormSection.tsx'
import { focusFirstInvalid, NO_FIELD_ERRORS, toFormError } from '../../courses/utils/format.ts'
import type { FormError } from '../../courses/utils/format.ts'
import { getMeApi } from '../api.ts'
import {
  useAssignRoleMutation,
  useRevokeRoleMutation,
  useRolesQuery,
  useUserDetailQuery,
} from '../hooks/useIamQueries.ts'
import { ADMIN_ROUTE, USERS_ROUTE } from '../utils/routes.ts'

const SCOPE_KEYS: Readonly<Record<ContextType, TranslationKey>> = {
  system: 'users.rolesDialog.scopeSystem',
  category: 'users.rolesDialog.scopeCategory',
  course: 'users.rolesDialog.scopeCourse',
  activity: 'users.rolesDialog.scopeActivity',
}

const CONTEXT_TYPES: readonly ContextType[] = ['system', 'category', 'course', 'activity']

function isContextType(value: string): value is ContextType {
  return CONTEXT_TYPES.some((type) => type === value)
}

interface RolesManagerProps {
  /** The account as last read: every assignment or revocation reloads it. */
  readonly user: UserDetail
  /** Why the latest reload failed, while an older read is shown. */
  readonly refreshError: unknown
  readonly onRetry: () => void
  readonly breadcrumbs: readonly FormPageCrumb[]
}

/**
 * An account's role assignments. Each assignment and revocation is saved at
 * once, so the page ends with Done; leaving warns only while the assignment
 * form holds a choice not yet sent.
 */
function RolesManager({ user, refreshError, onRetry, breadcrumbs }: RolesManagerProps) {
  const { t, locale, formatDate, formatNumber } = useI18n()
  const formId = useId()
  const navigation = useFormPageNavigation(USERS_ROUTE)
  const currentUser = useAuthStore((state) => state.user)
  const setCurrentUser = useAuthStore((state) => state.setUser)
  const rolesQuery = useRolesQuery(true)
  const assign = useAssignRoleMutation(user.id)
  const revoke = useRevokeRoleMutation(user.id)
  const [roleSlug, setRoleSlug] = useState('')
  const [contextType, setContextType] = useState<ContextType>('system')
  const [contextId, setContextId] = useState('')
  const [revokingId, setRevokingId] = useState<string | null>(null)
  const [assignError, setAssignError] = useState<FormError | null>(null)
  const [revokeError, setRevokeError] = useState<string | null>(null)
  const isSelf = currentUser !== null && user.id === currentUser.id
  const busy = assign.isPending || revoke.isPending
  const fields = assignError?.fields ?? NO_FIELD_ERRORS
  const assignments = user.roles
  const isDirty = roleSlug !== '' || contextType !== 'system' || contextId.trim() !== ''

  const roleOptions = useMemo<readonly SelectOption[]>(
    () =>
      (rolesQuery.data?.items ?? []).map((role) => ({
        value: role.slug,
        label: `${role.name} (${role.slug})`,
      })),
    [rolesQuery.data],
  )
  const scopeOptions = CONTEXT_TYPES.map((type) => ({ value: type, label: t(SCOPE_KEYS[type]) }))
  const errorByStatus = {
    403: t('users.rolesDialog.forbidden'),
    404: t('users.edit.notFoundBody'),
  }

  // A change to one's own roles changes what this session may do.
  const syncSelf = async (): Promise<void> => {
    if (!isSelf) {
      return
    }
    try {
      setCurrentUser(await getMeApi())
    } catch {
      // Non-fatal: capabilities catch up on the next refresh.
    }
  }

  const submitAssign = async (event: FormEvent<HTMLFormElement>): Promise<void> => {
    event.preventDefault()
    setAssignError(null)
    setRevokeError(null)
    const payload: AssignRoleRequest = {
      role_slug: roleSlug,
      context_type: contextType,
      ...(contextType !== 'system' ? { context_id: contextId.trim() } : {}),
    }
    try {
      await assign.mutateAsync(payload)
      setRoleSlug('')
      setContextType('system')
      setContextId('')
      await syncSelf()
    } catch (cause: unknown) {
      setAssignError(
        toFormError(
          cause,
          { ...errorByStatus, 409: t('users.rolesDialog.assignConflict') },
          undefined,
          locale,
        ),
      )
      focusFirstInvalid(formId)
    }
  }

  const submitRevoke = async (assignmentId: string): Promise<void> => {
    setAssignError(null)
    setRevokeError(null)
    setRevokingId(assignmentId)
    try {
      await revoke.mutateAsync(assignmentId)
      await syncSelf()
    } catch (cause: unknown) {
      setRevokeError(toFormError(cause, errorByStatus, undefined, locale).message)
    } finally {
      setRevokingId(null)
    }
  }

  return (
    <FormPageLayout
      title={t('users.rolesDialog.title')}
      description={t('users.rolesDialog.description', {
        name: user.full_name,
        username: user.username,
      })}
      breadcrumbs={breadcrumbs}
      backTo={navigation.backTo}
      backLabel={t('formPage.back')}
      onLeave={navigation.leave}
      isDirty={isDirty}
      width="wide"
      doneLabel={t('common.done')}
    >
      <div className="space-y-8">
        {refreshError !== undefined && (
          <ErrorNotice
            message={toFormError(refreshError, errorByStatus, undefined, locale).message}
            onRetry={onRetry}
          />
        )}

        <FormSection
          title={t('users.rolesDialog.currentAssignments')}
          description={t(
            assignments.length === 1 ? 'dashboard.roleCountOne' : 'dashboard.roleCountMany',
            { count: formatNumber(assignments.length) },
          )}
        >
          {revokeError !== null && <ErrorNotice message={revokeError} />}
          <Table>
            <TableHead>
              <TableRow>
                <TableHeaderCell>{t('users.rolesDialog.colRole')}</TableHeaderCell>
                <TableHeaderCell>{t('users.rolesDialog.colScope')}</TableHeaderCell>
                <TableHeaderCell>{t('users.rolesDialog.colAssigned')}</TableHeaderCell>
                <TableHeaderCell className="text-end">
                  {t('users.rolesDialog.colAction')}
                </TableHeaderCell>
              </TableRow>
            </TableHead>
            <TableBody>
              {assignments.length === 0 ? (
                <TableEmpty colSpan={4} message={t('users.rolesDialog.empty')} />
              ) : (
                assignments.map((assignment) => (
                  <TableRow key={assignment.id}>
                    <TableCell>
                      <span className="block font-medium text-foreground">
                        {assignment.role_name}
                      </span>
                      <span translate="no" className="block text-xs text-text-muted">
                        {assignment.role_slug}
                      </span>
                    </TableCell>
                    <TableCell>
                      <span>{t(SCOPE_KEYS[assignment.context_type])}</span>
                      {assignment.context_id !== undefined && (
                        <span
                          translate="no"
                          className="block font-mono text-xs break-all text-text-muted"
                        >
                          {assignment.context_id}
                        </span>
                      )}
                    </TableCell>
                    <TableCell className="text-text-muted">
                      {formatDate(assignment.created_at)}
                    </TableCell>
                    <TableCell className="text-end">
                      <Button
                        variant="ghost-danger"
                        size="sm"
                        disabled={busy}
                        loading={revokingId === assignment.id}
                        onClick={() => void submitRevoke(assignment.id)}
                      >
                        {revokingId === assignment.id
                          ? t('users.rolesDialog.revoking')
                          : t('users.rolesDialog.revoke')}
                      </Button>
                    </TableCell>
                  </TableRow>
                ))
              )}
            </TableBody>
          </Table>
        </FormSection>

        <FormSection
          title={t('users.rolesDialog.assignNew')}
          description={isSelf ? t('users.rolesDialog.selfRoleHint') : undefined}
          divided
        >
          <form
            id={formId}
            noValidate
            onSubmit={(event) => void submitAssign(event)}
            className="space-y-4"
          >
            {assignError !== null && <ErrorNotice message={assignError.message} />}
            <div className="grid gap-4 sm:grid-cols-2">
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
                hint={rolesQuery.isError ? t('users.create.initialRoleLoadError') : undefined}
                error={fields['role_slug']}
                required
              />
              <Select
                label={t('users.rolesDialog.scopeLabel')}
                name="context_type"
                value={contextType}
                onChange={(event) => {
                  const next = event.target.value
                  if (isContextType(next)) {
                    setContextType(next)
                    if (next === 'system') {
                      setContextId('')
                    }
                  }
                }}
                options={scopeOptions}
                error={fields['context_type']}
              />
            </div>
            {contextType !== 'system' && (
              <Input
                label={t('users.rolesDialog.contextUuidLabel')}
                name="context_id"
                value={contextId}
                onChange={(event) => setContextId(event.target.value)}
                placeholder={t('users.rolesDialog.contextUuidPlaceholder')}
                hint={t('users.rolesDialog.contextUuidHint', {
                  context: t(SCOPE_KEYS[contextType]).toLowerCase(),
                })}
                error={fields['context_id']}
                mono
                spellCheck={false}
                autoComplete="off"
                required
              />
            )}
            <div className="flex justify-end">
              <Button
                type="submit"
                variant="primary"
                loading={assign.isPending}
                disabled={
                  revoke.isPending ||
                  roleSlug === '' ||
                  (contextType !== 'system' && contextId.trim() === '')
                }
              >
                {assign.isPending
                  ? t('users.rolesDialog.assigning')
                  : t('users.rolesDialog.assignSubmit')}
              </Button>
            </div>
          </form>
        </FormSection>
      </div>
    </FormPageLayout>
  )
}

function UserRolesLoader({ userId }: { readonly userId: string }) {
  const { t } = useI18n()
  const query = useUserDetailQuery(userId, userId !== '')
  const title = t('users.rolesDialog.title')
  const crumbs: readonly FormPageCrumb[] = [
    { label: t('admin.hubTitle'), to: ADMIN_ROUTE },
    { label: t('users.title'), to: USERS_ROUTE },
  ]

  // Once read, the page stays: a failed reload is reported above the table.
  if (query.data === undefined) {
    return (
      <FormPageUnavailable
        title={title}
        breadcrumbs={[...crumbs, { label: title }]}
        fallbackPath={USERS_ROUTE}
        width="wide"
        error={query.isError ? query.error : undefined}
        onRetry={() => void query.refetch()}
        loadingLabel={t('users.rolesDialog.loading')}
        forbidden={{ title: t('formPage.forbiddenTitle'), body: t('users.rolesDialog.forbidden') }}
        notFound={{ title: t('users.edit.notFoundTitle'), body: t('users.edit.notFoundBody') }}
      />
    )
  }

  return (
    <RolesManager
      user={query.data}
      refreshError={query.isError ? query.error : undefined}
      onRetry={() => void query.refetch()}
      breadcrumbs={[...crumbs, { label: query.data.full_name }]}
    />
  )
}

/** An account's role assignments: /admin/users/:userId/roles. */
export function UserRolesPage() {
  const { userId = '' } = useParams()
  // Keyed so that a half-filled assignment never carries over between accounts.
  return <UserRolesLoader key={userId} userId={userId} />
}
