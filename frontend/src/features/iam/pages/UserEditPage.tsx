import { useQueryClient } from '@tanstack/react-query'
import { useState } from 'react'
import { useParams } from 'react-router'
import type { UserDetail } from '../../../api/types.ts'
import type { FormPageCrumb } from '../../../components/layout/FormPageLayout.tsx'
import { endSessionAfterSelfPasswordChange, useAuthStore } from '../../../core/auth/index.ts'
import { useI18n } from '../../../core/i18n/index.ts'
import { useAdminParentCrumbs } from '../../admin/navigation/useAdminNav.ts'
import { FormPage } from '../../courses/components/FormPage.tsx'
import { FormPageUnavailable } from '../../courses/components/FormPageUnavailable.tsx'
import { FormSection } from '../../courses/components/FormSection.tsx'
import { deleteUserAvatarApi, getMeApi, uploadUserAvatarApi } from '../api.ts'
import { AvatarField } from '../components/AvatarField.tsx'
import {
  AccessFields,
  AdditionalNamesSection,
  InterestsSection,
  OptionalSection,
  PersonalFields,
} from '../components/UserFormSections.tsx'
import { iamQueryKeys, useUpdateUserMutation, useUserDetailQuery } from '../hooks/useIamQueries.ts'
import { useUserDraft } from '../hooks/useUserDraft.ts'
import { USERS_ROUTE } from '../utils/routes.ts'
import { draftOf, isDraftDirty, isEmptyRequest, updateRequest } from '../utils/userDraft.ts'
import type { UserDraft } from '../utils/userDraft.ts'

interface UserEditFormProps {
  readonly user: UserDetail
  readonly initial: UserDraft
  readonly breadcrumbs: readonly FormPageCrumb[]
}

function UserEditForm({ user, initial, breadcrumbs }: UserEditFormProps) {
  const { t } = useI18n()
  const client = useQueryClient()
  const currentUser = useAuthStore((state) => state.user)
  const setCurrentUser = useAuthStore((state) => state.setUser)
  const update = useUpdateUserMutation()
  const [draft, change] = useUserDraft(initial)
  const isSelf = currentUser !== null && user.id === currentUser.id

  const submit = async (): Promise<string> => {
    // The picture first: a refused file then leaves everything else unsaved.
    if (draft.avatarFile !== null) {
      await uploadUserAvatarApi(user.id, draft.avatarFile)
    } else if (draft.deleteAvatar && user.avatar_url !== undefined) {
      await deleteUserAvatarApi(user.id)
    }

    const changes = updateRequest(draft, initial)
    if (!isEmptyRequest(changes)) {
      await update.mutateAsync({ id: user.id, body: changes })
    }

    if (isSelf && changes.password !== undefined) {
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
      isDirty={isDraftDirty(draft, initial)}
      submitLabel={t('common.saveChanges')}
      errorByStatus={{
        403: t('users.edit.forbidden'),
        404: t('users.edit.notFoundBody'),
        409: t('users.edit.conflict'),
      }}
      errorByCode={{
        cannot_suspend_self: t('userForm.cannotSuspendSelf'),
        cannot_disable_own_login: t('userForm.cannotChangeOwnAuth'),
      }}
      onSubmit={submit}
    >
      {(errors) => (
        <>
          <FormSection title={t('userForm.sectionGeneral')}>
            <AccessFields
              mode="edit"
              initial={initial}
              isSelf={isSelf}
              draft={draft}
              change={change}
              errors={errors}
            />
            <PersonalFields mode="edit" draft={draft} change={change} errors={errors} />
          </FormSection>

          <FormSection title={t('userForm.sectionPicture')} divided>
            <AvatarField
              draft={draft}
              change={change}
              currentUrl={user.avatar_url}
              name={user.full_name}
              errors={errors}
            />
          </FormSection>

          <AdditionalNamesSection draft={draft} change={change} errors={errors} />
          <InterestsSection draft={draft} change={change} errors={errors} />
          <OptionalSection mode="edit" draft={draft} change={change} errors={errors} />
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
  const [taken, setTaken] = useState<{ readonly user: UserDetail; readonly initial: UserDraft } | null>(
    null,
  )
  const title = t('users.edit.title')
  const crumbs = useAdminParentCrumbs()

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
