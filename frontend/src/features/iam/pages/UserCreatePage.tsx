import { useMemo, useRef, useState } from 'react'
import { ApiError } from '../../../api/types.ts'
import type { FormPageCrumb } from '../../../components/layout/FormPageLayout.tsx'
import { Select } from '../../../components/ui/index.ts'
import type { SelectOption } from '../../../components/ui/index.ts'
import { useHasCapability } from '../../../core/auth/index.ts'
import { useI18n } from '../../../core/i18n/index.ts'
import { useAdminParentCrumbs } from '../../admin/navigation/useAdminNav.ts'
import { FormPage } from '../../courses/components/FormPage.tsx'
import { FormSection } from '../../courses/components/FormSection.tsx'
import { uploadUserAvatarApi } from '../api.ts'
import { AvatarField } from '../components/AvatarField.tsx'
import { UserCreatedDialog } from '../components/UserCreatedDialog.tsx'
import type { CreatedAccount } from '../components/UserCreatedDialog.tsx'
import {
  AccessFields,
  AdditionalNamesSection,
  InterestsSection,
  OptionalSection,
  PersonalFields,
} from '../components/UserFormSections.tsx'
import { useCreateUserMutation, useRolesQuery } from '../hooks/useIamQueries.ts'
import { useUserDraft } from '../hooks/useUserDraft.ts'
import { editUserRoute, USERS_ROUTE } from '../utils/routes.ts'
import { createRequest, emptyDraft, isDraftDirty } from '../utils/userDraft.ts'

/** The server's reason a picture was refused, as plainly as it gives one. */
function pictureErrorOf(error: unknown, fallback: string): string {
  if (error instanceof ApiError) {
    return error.details?.['file'] ?? error.message
  }
  return error instanceof Error && error.message !== '' ? error.message : fallback
}

/** Adds an account to the portal: /admin/users/new. */
export function UserCreatePage() {
  const { t, locale } = useI18n()
  const canAssignRoles = useHasCapability('role:assign')
  const rolesQuery = useRolesQuery(canAssignRoles)
  const create = useCreateUserMutation()
  const [initial] = useState(() => emptyDraft(locale))
  const [draft, change] = useUserDraft(initial)
  const [created, setCreated] = useState<CreatedAccount | null>(null)
  // Resolves the save once the administrator has read the dialog.
  const acknowledge = useRef<(() => void) | null>(null)

  const roleOptions = useMemo<readonly SelectOption[]>(
    () =>
      (rolesQuery.data?.items ?? []).map((role) => ({
        value: role.slug,
        label: `${role.name} (${role.slug})`,
      })),
    [rolesQuery.data],
  )

  const breadcrumbs: readonly FormPageCrumb[] = [
    ...useAdminParentCrumbs(),
    { label: t('users.create.title') },
  ]

  const submit = async (): Promise<string> => {
    const user = await create.mutateAsync(createRequest(draft, canAssignRoles))
    let pictureError: string | undefined
    if (draft.avatarFile !== null) {
      try {
        await uploadUserAvatarApi(user.id, draft.avatarFile)
      } catch (error: unknown) {
        pictureError = pictureErrorOf(error, t('userForm.pictureUploadFailed'))
      }
    }
    if (user.generated_password !== undefined || pictureError !== undefined) {
      await new Promise<void>((resolve) => {
        acknowledge.current = resolve
        setCreated({
          username: user.username,
          email: user.email,
          notifyRequested: draft.generatePassword && draft.notifyUser,
          emailNotified: user.email_notified,
          ...(user.generated_password !== undefined ? { password: user.generated_password } : {}),
          ...(pictureError !== undefined ? { pictureError } : {}),
        })
      })
    }
    // Without its picture, the new account opens so that it can be added again.
    return pictureError !== undefined ? editUserRoute(user.id) : USERS_ROUTE
  }

  return (
    <>
      <FormPage
        title={t('users.create.title')}
        description={t('users.create.description')}
        breadcrumbs={breadcrumbs}
        fallbackPath={USERS_ROUTE}
        isDirty={isDraftDirty(draft, initial)}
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
            <FormSection title={t('userForm.sectionGeneral')}>
              <AccessFields
                mode="create"
                initial={null}
                isSelf={false}
                draft={draft}
                change={change}
                errors={errors}
              />
              <PersonalFields mode="create" draft={draft} change={change} errors={errors} />
            </FormSection>

            <FormSection title={t('userForm.sectionPicture')} divided>
              <AvatarField
                draft={draft}
                change={change}
                currentUrl={undefined}
                name={`${draft.firstName} ${draft.lastName}`.trim()}
                errors={errors}
              />
            </FormSection>

            <AdditionalNamesSection draft={draft} change={change} errors={errors} />
            <InterestsSection draft={draft} change={change} errors={errors} />
            <OptionalSection mode="create" draft={draft} change={change} errors={errors} />

            <FormSection title={t('userForm.sectionRole')} divided>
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

      <UserCreatedDialog
        account={created}
        onDone={() => {
          setCreated(null)
          // The mutation's result holds the generated password: drop it too.
          create.reset()
          acknowledge.current?.()
          acknowledge.current = null
        }}
      />
    </>
  )
}
