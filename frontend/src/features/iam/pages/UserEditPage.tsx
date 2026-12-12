import { useQueryClient } from '@tanstack/react-query'
import { useState } from 'react'
import { useParams } from 'react-router'
import type { UpdateUserRequest, User } from '../../../api/types.ts'
import type { FormPageCrumb } from '../../../components/layout/FormPageLayout.tsx'
import { Checkbox, Input } from '../../../components/ui/index.ts'
import { endSessionAfterSelfPasswordChange, useAuthStore } from '../../../core/auth/index.ts'
import { useI18n } from '../../../core/i18n/index.ts'
import { FormPage } from '../../courses/components/FormPage.tsx'
import { FormPageUnavailable } from '../../courses/components/FormPageUnavailable.tsx'
import { FormSection } from '../../courses/components/FormSection.tsx'
import { hasChanges } from '../../courses/utils/changes.ts'
import { getMeApi } from '../api.ts'
import { iamQueryKeys, useUpdateUserMutation, useUserDetailQuery } from '../hooks/useIamQueries.ts'
import { ADMIN_ROUTE, USERS_ROUTE } from '../utils/routes.ts'

interface UserDraft {
  readonly fullName: string
  readonly email: string
  readonly isActive: boolean
  /** Empty keeps the current password. */
  readonly password: string
}

function draftOf(user: User): UserDraft {
  return { fullName: user.full_name, email: user.email, isActive: user.is_active, password: '' }
}

interface UserEditFormProps {
  readonly user: User
  readonly initial: UserDraft
  readonly breadcrumbs: readonly FormPageCrumb[]
}

function UserEditForm({ user, initial, breadcrumbs }: UserEditFormProps) {
  const { t } = useI18n()
  const client = useQueryClient()
  const currentUser = useAuthStore((state) => state.user)
  const setCurrentUser = useAuthStore((state) => state.setUser)
  const update = useUpdateUserMutation()
  const [draft, setDraft] = useState(initial)
  const isSelf = currentUser !== null && user.id === currentUser.id
  const change = (changes: Partial<UserDraft>) =>
    setDraft((current) => ({ ...current, ...changes }))

  const submit = async (): Promise<string> => {
    const fullName = draft.fullName.trim()
    const email = draft.email.trim()
    const hasNewPassword = draft.password.length > 0
    // Only what changed: the account may have been edited elsewhere meanwhile.
    const changes: UpdateUserRequest = {
      ...(fullName !== initial.fullName ? { full_name: fullName } : {}),
      ...(email !== initial.email ? { email } : {}),
      ...(!isSelf && draft.isActive !== initial.isActive ? { is_active: draft.isActive } : {}),
      ...(hasNewPassword ? { password: draft.password } : {}),
    }
    if (Object.keys(changes).length === 0) {
      return USERS_ROUTE
    }

    await update.mutateAsync({ id: user.id, body: changes })

    if (isSelf && hasNewPassword) {
      // Every session ends, this one included: sign in again with the new password.
      await endSessionAfterSelfPasswordChange()
      return '/login'
    }

    void client.invalidateQueries({ queryKey: iamQueryKeys.users() })
    if (isSelf) {
      try {
        setCurrentUser(await getMeApi())
      } catch {
        // Non-fatal: the header catches up on the next refresh.
      }
    }
    return USERS_ROUTE
  }

  return (
    <FormPage
      title={t('users.edit.title')}
      description={t('users.edit.description', { username: user.username })}
      breadcrumbs={breadcrumbs}
      fallbackPath={USERS_ROUTE}
      isDirty={hasChanges(draft, initial)}
      submitLabel={t('common.saveChanges')}
      errorByStatus={{
        403: t('users.edit.forbidden'),
        404: t('users.edit.notFoundBody'),
        409: t('users.edit.conflict'),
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
              error={errors['full_name']}
              required
              autoComplete="name"
            />
            <Input
              label={t('users.create.emailLabel')}
              name="email"
              type="email"
              value={draft.email}
              onChange={(event) => change({ email: event.target.value })}
              error={errors['email']}
              spellCheck={false}
              required
              autoComplete="email"
            />
          </FormSection>

          <FormSection title={t('users.form.sectionSecurity')} divided>
            <Checkbox
              label={t('users.edit.accountActive')}
              hint={isSelf ? t('users.edit.cannotDeactivateSelf') : t('users.edit.deactivateHint')}
              checked={draft.isActive}
              disabled={isSelf}
              onChange={(event) => change({ isActive: event.target.checked })}
            />
            <div className="sm:w-96">
              <Input
                label={t('users.edit.newPasswordLabel')}
                name="password"
                type="password"
                value={draft.password}
                onChange={(event) => change({ password: event.target.value })}
                placeholder={t('users.edit.newPasswordPlaceholder')}
                hint={isSelf ? t('users.edit.selfPasswordHint') : t('users.edit.otherPasswordHint')}
                error={errors['password']}
                autoComplete="new-password"
              />
            </div>
          </FormSection>
        </>
      )}
    </FormPage>
  )
}

/**
 * Reads the account when the page opens, so that an old cached copy is never
 * saved back. Later refetches, failed ones included, leave the open form alone.
 */
function UserEditor({ userId }: { readonly userId: string }) {
  const { t } = useI18n()
  const query = useUserDetailQuery(userId, userId !== '')
  const [taken, setTaken] = useState<{ readonly user: User; readonly initial: UserDraft } | null>(
    null,
  )
  const title = t('users.edit.title')
  const crumbs: readonly FormPageCrumb[] = [
    { label: t('admin.hubTitle'), to: ADMIN_ROUTE },
    { label: t('users.title'), to: USERS_ROUTE },
  ]

  if (taken === null && query.isFetchedAfterMount && !query.isError && query.data !== undefined) {
    setTaken({ user: query.data, initial: draftOf(query.data) })
  }

  if (taken !== null) {
    return (
      <UserEditForm
        user={taken.user}
        initial={taken.initial}
        breadcrumbs={[...crumbs, { label: taken.user.full_name }]}
      />
    )
  }

  return (
    <FormPageUnavailable
      title={title}
      breadcrumbs={[...crumbs, { label: title }]}
      fallbackPath={USERS_ROUTE}
      error={query.isError ? query.error : undefined}
      onRetry={() => void query.refetch()}
      loadingLabel={t('users.edit.loading')}
      forbidden={{ title: t('formPage.forbiddenTitle'), body: t('users.edit.forbidden') }}
      notFound={{ title: t('users.edit.notFoundTitle'), body: t('users.edit.notFoundBody') }}
    />
  )
}

/** Edits an account: /admin/users/:userId/edit. */
export function UserEditPage() {
  const { userId = '' } = useParams()
  // Keyed so that the form never carries over between accounts.
  return <UserEditor key={userId} userId={userId} />
}
