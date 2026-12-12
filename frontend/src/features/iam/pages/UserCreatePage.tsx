import { useMemo, useState } from 'react'
import type { CreateUserRequest } from '../../../api/types.ts'
import type { FormPageCrumb } from '../../../components/layout/FormPageLayout.tsx'
import { Input, Select } from '../../../components/ui/index.ts'
import type { SelectOption } from '../../../components/ui/index.ts'
import { useHasCapability } from '../../../core/auth/index.ts'
import { useI18n } from '../../../core/i18n/index.ts'
import { FormPage } from '../../courses/components/FormPage.tsx'
import { FormSection } from '../../courses/components/FormSection.tsx'
import { hasChanges } from '../../courses/utils/changes.ts'
import { useCreateUserMutation, useRolesQuery } from '../hooks/useIamQueries.ts'
import { ADMIN_ROUTE, USERS_ROUTE } from '../utils/routes.ts'

interface UserDraft {
  readonly fullName: string
  readonly username: string
  readonly email: string
  readonly password: string
  readonly roleSlug: string
}

const EMPTY_DRAFT: UserDraft = {
  fullName: '',
  username: '',
  email: '',
  password: '',
  roleSlug: '',
}

/** Adds an account to the portal: /admin/users/new. */
export function UserCreatePage() {
  const { t } = useI18n()
  const canAssignRoles = useHasCapability('role:assign')
  const rolesQuery = useRolesQuery(canAssignRoles)
  const create = useCreateUserMutation()
  const [draft, setDraft] = useState(EMPTY_DRAFT)
  const change = (changes: Partial<UserDraft>) =>
    setDraft((current) => ({ ...current, ...changes }))

  const roleOptions = useMemo<readonly SelectOption[]>(
    () =>
      (rolesQuery.data?.items ?? []).map((role) => ({
        value: role.slug,
        label: `${role.name} (${role.slug})`,
      })),
    [rolesQuery.data],
  )

  const breadcrumbs: readonly FormPageCrumb[] = [
    { label: t('admin.hubTitle'), to: ADMIN_ROUTE },
    { label: t('users.title'), to: USERS_ROUTE },
    { label: t('users.create.title') },
  ]

  const submit = async (): Promise<string> => {
    const payload: CreateUserRequest = {
      full_name: draft.fullName.trim(),
      username: draft.username.trim(),
      email: draft.email.trim(),
      password: draft.password,
      ...(canAssignRoles && draft.roleSlug !== '' ? { role_slug: draft.roleSlug } : {}),
    }
    await create.mutateAsync(payload)
    return USERS_ROUTE
  }

  return (
    <FormPage
      title={t('users.create.title')}
      description={t('users.create.description')}
      breadcrumbs={breadcrumbs}
      fallbackPath={USERS_ROUTE}
      isDirty={hasChanges(draft, EMPTY_DRAFT)}
      submitLabel={t('users.create.submit')}
      pendingLabel={t('users.create.creating')}
      errorByStatus={{
        403: t('users.create.forbidden'),
        409: t('users.create.conflict'),
      }}
      onSubmit={submit}
    >
      {(errors) => (
        <>
          <FormSection title={t('users.form.sectionAccount')}>
            <Input
              label={t('users.colFullName')}
              name="full_name"
              value={draft.fullName}
              onChange={(event) => change({ fullName: event.target.value })}
              placeholder={t('users.create.fullNamePlaceholder')}
              error={errors['full_name']}
              required
              autoComplete="name"
            />
            <div className="grid gap-4 sm:grid-cols-2">
              <Input
                label={t('users.colUsername')}
                name="username"
                value={draft.username}
                onChange={(event) => change({ username: event.target.value })}
                placeholder={t('users.create.usernamePlaceholder')}
                hint={t('users.create.usernameHint')}
                error={errors['username']}
                spellCheck={false}
                required
                autoComplete="username"
              />
              <Input
                label={t('users.create.emailLabel')}
                name="email"
                type="email"
                value={draft.email}
                onChange={(event) => change({ email: event.target.value })}
                placeholder={t('users.create.emailPlaceholder')}
                error={errors['email']}
                spellCheck={false}
                required
                autoComplete="email"
              />
            </div>
          </FormSection>

          <FormSection title={t('users.form.sectionAccess')} divided>
            <div className="sm:w-80">
              <Input
                label={t('users.create.passwordLabel')}
                name="password"
                type="password"
                value={draft.password}
                onChange={(event) => change({ password: event.target.value })}
                placeholder={t('users.create.passwordPlaceholder')}
                hint={t('users.create.passwordHint')}
                error={errors['password']}
                required
                autoComplete="new-password"
              />
            </div>
            <Select
              label={t('users.create.initialRoleLabel')}
              name="role_slug"
              value={draft.roleSlug}
              onChange={(event) => change({ roleSlug: event.target.value })}
              options={roleOptions}
              placeholder={
                !canAssignRoles
                  ? t('users.create.initialRoleNoCap')
                  : rolesQuery.isPending
                    ? t('users.create.initialRoleLoading')
                    : t('users.create.initialRoleNone')
              }
              disabled={!canAssignRoles || rolesQuery.isPending || rolesQuery.isError}
              hint={
                !canAssignRoles
                  ? t('users.create.initialRoleNoCapHint')
                  : rolesQuery.isError
                    ? t('users.create.initialRoleLoadError')
                    : t('users.create.initialRoleHint')
              }
              error={errors['role_slug']}
            />
          </FormSection>
        </>
      )}
    </FormPage>
  )
}
