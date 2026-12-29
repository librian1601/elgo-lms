import { useQueryClient } from '@tanstack/react-query'
import { Bell, KeyRound, ShieldCheck } from 'lucide-react'
import { useState } from 'react'
import { Link, useLocation } from 'react-router'
import type { AuthMethod, UserDetail } from '../../../api/types.ts'
import type { FormPageCrumb } from '../../../components/layout/FormPageLayout.tsx'
import { buttonClassName } from '../../../components/ui/index.ts'
import { useAuthStore } from '../../../core/auth/index.ts'
import {
  findSupportedLocale,
  preloadLocaleDictionary,
  resolveSiteLocale,
  useI18n,
} from '../../../core/i18n/index.ts'
import type { TranslationKey } from '../../../core/i18n/index.ts'
import { FormPage } from '../../courses/components/FormPage.tsx'
import { FormPageUnavailable } from '../../courses/components/FormPageUnavailable.tsx'
import { FormSection } from '../../courses/components/FormSection.tsx'
import {
  deleteAccountAvatarApi,
  getMeApi,
  updateAccountProfileApi,
  uploadAccountAvatarApi,
} from '../api.ts'
import { AvatarField } from '../components/AvatarField.tsx'
import {
  AdditionalNamesSection,
  InterestsSection,
  OptionalSection,
  PersonalFields,
} from '../components/UserFormSections.tsx'
import { iamQueryKeys, useAccountProfileQuery } from '../hooks/useIamQueries.ts'
import { useUserDraft } from '../hooks/useUserDraft.ts'
import { GoogleIcon } from '../oauth/GoogleSignIn.tsx'
import { ACCOUNT_PROFILE_ROUTE, CHANGE_PASSWORD_ROUTE } from '../utils/routes.ts'
import { accountRequest, draftOf, isDraftDirty, isEmptyRequest } from '../utils/userDraft.ts'
import type { UserDraft } from '../utils/userDraft.ts'

const DASHBOARD_ROUTE = '/dashboard'

interface AccountFormProps {
  readonly user: UserDetail
  readonly initial: UserDraft
  readonly serverInitial: UserDraft
  readonly breadcrumbs: readonly FormPageCrumb[]
}

const AUTH_METHOD_LABELS: Readonly<Record<AuthMethod, TranslationKey>> = {
  manual: 'userForm.authManual',
  email: 'userForm.authEmail',
  oauth2: 'userForm.authOauth2',
  oidc: 'userForm.authOidc',
  ldap: 'userForm.authLdap',
  cas: 'userForm.authCas',
  nologin: 'userForm.authNoLogin',
}

const EXTERNAL_PASSWORD_NOTES: Readonly<Partial<Record<AuthMethod, TranslationKey>>> = {
  oauth2: 'account.profile.googlePassword',
  oidc: 'account.profile.oidcPassword',
  ldap: 'account.profile.ldapPassword',
  cas: 'account.profile.casPassword',
}

/** What only an administrator changes, shown so the user knows it. */
function AccountFacts({ user }: { readonly user: UserDetail }) {
  const { t } = useI18n()
  const roles = [...new Set(user.roles.map((role) => role.role_name))]
  const facts: readonly { readonly label: string; readonly value: string; readonly mono?: boolean }[] = [
    { label: t('users.colUsername'), value: `@${user.username}` },
    { label: t('users.create.emailLabel'), value: user.email },
    {
      label: t('userForm.authMethod'),
      value: t(AUTH_METHOD_LABELS[user.auth_method]),
    },
    { label: t('userForm.idNumber'), value: user.profile.id_number || '—', mono: true },
    { label: t('account.profile.roles'), value: roles.length > 0 ? roles.join(', ') : t('account.profile.noRole') },
  ]

  return (
    <div className="space-y-4">
      <dl className="grid gap-x-6 gap-y-3 sm:grid-cols-2">
        {facts.map((fact) => (
          <div key={fact.label} className="min-w-0 space-y-0.5">
            <dt className="text-xs font-medium text-text-muted">{fact.label}</dt>
            <dd className={fact.mono === true ? 'truncate font-mono text-sm tabular-nums text-foreground' : 'truncate text-sm text-foreground'}>
              {fact.value}
            </dd>
          </div>
        ))}
      </dl>
      {EXTERNAL_PASSWORD_NOTES[user.auth_method] !== undefined ? (
        <div className="space-y-0.5 border-t border-border pt-4">
          <p className="text-xs font-medium text-text-muted">{t('auth.password')}</p>
          <p className="flex items-start gap-2 text-sm text-foreground">
            {user.auth_method === 'oauth2' ? (
              <GoogleIcon className="mt-0.5 h-4 w-4 shrink-0 text-text-muted" />
            ) : (
              <ShieldCheck className="mt-0.5 h-4 w-4 shrink-0 text-text-muted" aria-hidden="true" />
            )}
            {t(EXTERNAL_PASSWORD_NOTES[user.auth_method] ?? 'account.profile.googlePassword')}
          </p>
        </div>
      ) : (
        <Link to={CHANGE_PASSWORD_ROUTE} className={buttonClassName('secondary', 'md')}>
          <KeyRound className="h-4 w-4" aria-hidden="true" />
          {t('account.profile.changePassword')}
        </Link>
      )}
    </div>
  )
}

function AccountForm({ user, initial, serverInitial, breadcrumbs }: AccountFormProps) {
  const { t, siteSettings } = useI18n()
  const client = useQueryClient()
  const setCurrentUser = useAuthStore((state) => state.setUser)
  const [draft, change] = useUserDraft(initial)

  const submit = async (): Promise<string> => {
    // The picture first: a refused file then leaves everything else unsaved.
    if (draft.avatarFile !== null) {
      await uploadAccountAvatarApi(draft.avatarFile)
    } else if (draft.deleteAvatar && user.avatar_url !== undefined) {
      await deleteAccountAvatarApi()
    }
    const changes = accountRequest(draft, serverInitial)
    // When the user explicitly chose the locale matching serverInitial's default
    // (e.g., choosing 'id' on an English-default site before any profile row exists),
    // still send preferred_language so the preference is persisted.
    const nextChanges =
      changes.preferred_language === undefined && draft.preferredLanguage !== initial.preferredLanguage
        ? { ...changes, preferred_language: draft.preferredLanguage }
        : changes
    let savedDetail: UserDetail | null = null
    if (!isEmptyRequest(nextChanges)) {
      savedDetail = await updateAccountProfileApi(nextChanges)
      const savedLocale = savedDetail.profile.preferred_language
      const matched = findSupportedLocale(siteSettings, savedLocale)
      await preloadLocaleDictionary(savedLocale, matched?.version).catch(() => undefined)
    }
    void client.invalidateQueries({ queryKey: iamQueryKeys.account() })
    try {
      // The header shows the new name and picture, and I18nProvider reacts
      // immediately to preferred_language without a full reload.
      setCurrentUser(await getMeApi())
    } catch {
      // Fallback: reflect the saved preferred_language and name in authStore right away.
      const current = useAuthStore.getState().user
      if (current !== null && savedDetail !== null) {
        setCurrentUser({
          ...current,
          first_name: savedDetail.first_name,
          last_name: savedDetail.last_name,
          full_name: savedDetail.full_name,
          email_visibility: savedDetail.email_visibility,
          avatar_url: savedDetail.avatar_url,
          avatar_description: savedDetail.avatar_description,
          updated_at: savedDetail.updated_at,
          preferred_language: savedDetail.profile.preferred_language,
        })
      }
    }
    // Opens the profile again, as saved.
    return ACCOUNT_PROFILE_ROUTE
  }

  return (
    <FormPage
      title={t('account.profile.title')}
      description={t('account.profile.description')}
      breadcrumbs={breadcrumbs}
      fallbackPath={DASHBOARD_ROUTE}
      isDirty={isDraftDirty(draft, initial)}
      submitLabel={t('common.saveChanges')}
      onSubmit={submit}
    >
      {(errors) => (
        <>
          <FormSection
            title={t('account.profile.sectionAccount')}
            description={t('account.profile.readOnlyHint')}
          >
            <AccountFacts user={user} />
          </FormSection>

          <FormSection
            title={t('notifications.profileSectionTitle')}
            description={t('notifications.profileSectionDesc')}
            divided
          >
            <Link
              to="/notifications?tab=preferences"
              className={buttonClassName('secondary', 'md')}
            >
              <Bell className="h-4 w-4" aria-hidden="true" />
              <span>{t('notifications.manageFromProfile')}</span>
            </Link>
          </FormSection>

          <FormSection title={t('userForm.sectionGeneral')} divided>
            <PersonalFields mode="account" draft={draft} change={change} errors={errors} />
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
          <OptionalSection mode="account" draft={draft} change={change} errors={errors} />
        </>
      )}
    </FormPage>
  )
}

/**
 * Reads the profile when the page opens, so that an old cached copy is never
 * saved back. Later refetches leave the open form alone.
 */
function AccountEditor() {
  const { t, siteSettings } = useI18n()
  const savedPreferredLanguage = useAuthStore((state) => state.user?.preferred_language)
  const query = useAccountProfileQuery()
  const [taken, setTaken] = useState<{
    readonly user: UserDetail
    readonly initial: UserDraft
    readonly serverInitial: UserDraft
  } | null>(null)
  const title = t('account.profile.title')
  const crumbs: readonly FormPageCrumb[] = [
    { label: t('nav.dashboard'), to: DASHBOARD_ROUTE },
    { label: title },
  ]

  if (taken === null && query.isFetchedAfterMount && !query.isError && query.data !== undefined) {
    const serverInitial = draftOf(query.data)
    const initial: UserDraft =
      savedPreferredLanguage === undefined
        ? { ...serverInitial, preferredLanguage: resolveSiteLocale(siteSettings) }
        : serverInitial
    setTaken({ user: query.data, initial, serverInitial })
  }

  if (taken !== null) {
    return (
      <AccountForm
        user={taken.user}
        initial={taken.initial}
        serverInitial={taken.serverInitial}
        breadcrumbs={crumbs}
      />
    )
  }

  return (
    <FormPageUnavailable
      title={title}
      breadcrumbs={crumbs}
      fallbackPath={DASHBOARD_ROUTE}
      error={query.isError ? query.error : undefined}
      onRetry={() => void query.refetch()}
      loadingLabel={t('account.profile.loading')}
    />
  )
}

/** The signed-in user's own profile: /account/profile. */
export function AccountProfilePage() {
  // A new location after a save opens the form again, from what was saved.
  const { key } = useLocation()
  return <AccountEditor key={key} />
}
