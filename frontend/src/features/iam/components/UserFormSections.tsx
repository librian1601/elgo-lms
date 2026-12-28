import { KeyRound } from 'lucide-react'
import { useMemo, useState } from 'react'
import { isAuthMethod, isEmailVisibility, isSiteLocale } from '../../../api/types.ts'
import { RichTextEditor } from '../../../components/editor/RichTextEditor.tsx'
import {
  Button,
  Checkbox,
  Disclosure,
  Input,
  PasswordInput,
  Select,
} from '../../../components/ui/index.ts'
import type { SelectOption } from '../../../components/ui/index.ts'
import { getLocaleDescriptor, useI18n } from '../../../core/i18n/index.ts'
import type { TranslationKey } from '../../../core/i18n/index.ts'
import { countryOptions, timezoneOptions } from '../utils/regions.ts'
import { useAuthConfigQuery } from '../registration/hooks.ts'
import {
  canForcePasswordChange,
  forcesPasswordChange,
  isExternalAuthMethod,
  isStrictExternalAuthMethod,
} from '../utils/userDraft.ts'
import type { DraftChange, ProfileTextField, UserDraft } from '../utils/userDraft.ts'
import { InterestsInput } from './InterestsInput.tsx'

/** Who is editing: an administrator creating or editing, or the user themselves. */
export type UserFormMode = 'create' | 'edit' | 'account'

type FieldErrors = Readonly<Record<string, string>>

interface FieldsProps {
  readonly draft: UserDraft
  readonly change: DraftChange
  readonly errors: FieldErrors
}

/**
 * Sign-in methods this server does not have. They are listed, disabled, so
 * administrators see what is missing.
 */
const UNCONFIGURED_AUTH: readonly { readonly value: string; readonly label: TranslationKey }[] = [
  { value: 'db', label: 'userForm.authDb' },
  { value: 'lti', label: 'userForm.authLti' },
  { value: 'shibboleth', label: 'userForm.authShibboleth' },
  { value: 'webservice', label: 'userForm.authWebservice' },
]

/** Sets one text field of the profile, on the latest draft. */
function profileSetter(change: DraftChange) {
  return (field: ProfileTextField, value: string) =>
    change((current) => ({ profile: { ...current.profile, [field]: value } }))
}

function hasAny(errors: FieldErrors, fields: readonly string[]): boolean {
  return fields.some((field) => errors[field] !== undefined)
}

interface AccessFieldsProps extends FieldsProps {
  readonly mode: 'create' | 'edit'
  /** The account as saved, or null for a new one. */
  readonly initial: UserDraft | null
  /** An administrator editing their own account cannot lock themselves out. */
  readonly isSelf: boolean
}

/** Username, sign-in method, status and password: for administrators only. */
export function AccessFields({
  mode,
  initial,
  isSelf,
  draft,
  change,
  errors,
}: AccessFieldsProps) {
  const { t } = useI18n()
  const [editingPassword, setEditingPassword] = useState(false)
  const authConfig = useAuthConfigQuery().data
  const googleEnabled = authConfig?.google_oauth_enabled
  const smtpConfigured = authConfig?.smtp_configured
  const noLogin = draft.authMethod === 'nologin'
  const withGoogle = draft.authMethod === 'oauth2'
  const strictExternal = isStrictExternalAuthMethod(draft.authMethod)
  const external = isExternalAuthMethod(draft.authMethod)

  const authOptions: readonly SelectOption[] = [
    { value: 'manual', label: t('userForm.authManual') },
    { value: 'email', label: t('userForm.authEmail') },
    { value: 'oauth2', label: t('userForm.authOauth2') },
    { value: 'oidc', label: t('userForm.authOidc') },
    { value: 'ldap', label: t('userForm.authLdap') },
    { value: 'cas', label: t('userForm.authCas') },
    { value: 'nologin', label: t('userForm.authNoLogin') },
    ...UNCONFIGURED_AUTH.map((method) => ({
      value: method.value,
      label: t('userForm.notConfigured', { method: t(method.label) }),
      disabled: true,
    })),
  ]

  const authHint = (): string => {
    if (isSelf) {
      return t('userForm.cannotChangeOwnAuth')
    }
    if (strictExternal) {
      return t('userForm.authExternalHint')
    }
    if (!withGoogle) {
      return t('userForm.authHint')
    }
    // Without a new password, the switch takes the old one away.
    return mode === 'edit' && initial?.authMethod !== 'oauth2'
      ? t('userForm.authSwitchToOauth2Hint')
      : t('userForm.authOauth2Hint')
  }

  const passwordHint = (): string => {
    if (noLogin) {
      return t('userForm.passwordNotNeeded')
    }
    if (strictExternal) {
      return t('userForm.passwordExternalNotNeeded')
    }
    if (mode === 'edit') {
      return isSelf ? t('users.edit.selfPasswordHint') : t('users.edit.otherPasswordHint')
    }
    return withGoogle ? t('userForm.passwordOptionalOauth2') : t('users.create.passwordHint')
  }

  const forceHint = (): string => {
    if (draft.generatePassword) {
      return t('userForm.forcedByGeneratedPassword')
    }
    if (strictExternal) {
      return t('userForm.forceExternalDisabled')
    }
    return withGoogle && !canForcePasswordChange(draft, initial)
      ? t('userForm.forceNeedsPassword')
      : t('userForm.forcePasswordChangeHint')
  }

  const passwordField = (
    <PasswordInput
      label={mode === 'create' ? t('userForm.password') : t('userForm.newPassword')}
      name="password"
      value={draft.password}
      onChange={(event) => change({ password: event.target.value })}
      showLabel={t('auth.showPassword')}
      hideLabel={t('auth.hidePassword')}
      hint={passwordHint()}
      error={errors['password']}
      required={mode === 'create' && !noLogin && !external}
      autoComplete="new-password"
      autoFocus={mode === 'edit'}
    />
  )

  return (
    <>
      <div className="grid gap-4 sm:grid-cols-2">
        <Input
          label={t('users.colUsername')}
          name="username"
          value={draft.username}
          onChange={(event) => change({ username: event.target.value })}
          placeholder={mode === 'create' ? t('users.create.usernamePlaceholder') : undefined}
          hint={mode === 'create' ? t('users.create.usernameHint') : t('userForm.usernameReadOnly')}
          error={errors['username']}
          readOnly={mode === 'edit'}
          disabled={mode === 'edit'}
          spellCheck={false}
          required
          autoComplete="off"
        />
        <Select
          label={t('userForm.authMethod')}
          name="auth_method"
          value={draft.authMethod}
          options={authOptions}
          disabled={isSelf}
          onChange={(event) => {
            const method = event.target.value
            if (isAuthMethod(method)) {
              change({ authMethod: method })
            }
          }}
          hint={authHint()}
          error={errors['auth_method']}
        />
      </div>

      {withGoogle && googleEnabled === false && (
        <p
          role="status"
          className="rounded-sm border border-warning bg-warning-soft px-3.5 py-2.5 text-sm text-warning-foreground"
        >
          {t('userForm.oauth2Inactive')}
        </p>
      )}

      <Checkbox
        label={t('userForm.suspended')}
        hint={isSelf ? t('userForm.cannotSuspendSelf') : t('userForm.suspendedHint')}
        checked={draft.suspended}
        disabled={isSelf}
        onChange={(event) => change({ suspended: event.target.checked })}
      />

      {mode === 'create' && !strictExternal && (
        <div className="space-y-3">
          <Checkbox
            label={t('userForm.generatePassword')}
            hint={t('userForm.generatePasswordHint')}
            checked={draft.generatePassword}
            onChange={(event) =>
              change({ generatePassword: event.target.checked, password: '', notifyUser: false })
            }
          />
          {draft.generatePassword && (
            <div className="ps-6.5">
              <Checkbox
                label={t('userForm.notifyUser')}
                hint={
                  smtpConfigured === false
                    ? t('userForm.notifyUserHintSmtpOff')
                    : t('userForm.notifyUserHint')
                }
                checked={draft.notifyUser}
                onChange={(event) => change({ notifyUser: event.target.checked })}
              />
            </div>
          )}
        </div>
      )}

      {mode === 'create' && !draft.generatePassword && !strictExternal && (
        <div className="sm:w-96">{passwordField}</div>
      )}

      {mode === 'create' && strictExternal && (
        <p className="text-xs text-text-muted">{t('userForm.passwordExternalNotNeeded')}</p>
      )}

      {mode === 'edit' &&
        !strictExternal &&
        (editingPassword ? (
          <div className="space-y-2 sm:w-96">
            {passwordField}
            <Button
              variant="ghost"
              size="sm"
              onClick={() => {
                change({ password: '' })
                setEditingPassword(false)
              }}
            >
              {t('userForm.keepPassword')}
            </Button>
          </div>
        ) : (
          <div className="space-y-1.5">
            <p className="text-sm font-medium text-foreground">{t('userForm.newPassword')}</p>
            <Button variant="secondary" onClick={() => setEditingPassword(true)}>
              <KeyRound className="h-4 w-4" aria-hidden="true" />
              {t('userForm.clickToEditPassword')}
            </Button>
            {errors['password'] !== undefined && (
              <p role="alert" className="text-xs text-danger">
                {errors['password']}
              </p>
            )}
          </div>
        ))}

      <Checkbox
        label={t('userForm.forcePasswordChange')}
        hint={forceHint()}
        checked={forcesPasswordChange(draft, initial) || draft.generatePassword}
        disabled={draft.generatePassword || !canForcePasswordChange(draft, initial)}
        onChange={(event) => change({ forcePasswordChange: event.target.checked })}
      />
    </>
  )
}

interface PersonalFieldsProps extends FieldsProps {
  readonly mode: UserFormMode
}

/** Names, email, where the user is and what they say about themselves. */
export function PersonalFields({ mode, draft, change, errors }: PersonalFieldsProps) {
  const { t, locale, siteSettings } = useI18n()
  const setProfile = profileSetter(change)
  const countries = useMemo(() => countryOptions(locale), [locale])
  const timezone = draft.profile.timezone
  const timezones = useMemo(() => timezoneOptions(timezone), [timezone])

  const visibilityOptions: readonly SelectOption[] = [
    { value: 'course_participants', label: t('userForm.visibilityCourse') },
    { value: 'everyone', label: t('userForm.visibilityEveryone') },
    { value: 'hidden', label: t('userForm.visibilityHidden') },
  ]
  const hasSavedPreferred = siteSettings.supported_locales.some(
    (item) => item.code === draft.preferredLanguage,
  )
  const languageOptions: readonly SelectOption[] = [
    ...siteSettings.supported_locales.map((item) => ({
      value: item.code,
      label: `${item.native_name} (${item.code})`,
    })),
    ...(!hasSavedPreferred && draft.preferredLanguage !== ''
      ? [
          {
            value: draft.preferredLanguage,
            label: `${getLocaleDescriptor(draft.preferredLanguage, siteSettings).nativeName} (${draft.preferredLanguage})`,
          },
        ]
      : []),
  ]

  return (
    <>
      <div className="grid gap-4 sm:grid-cols-2">
        <Input
          label={t('userForm.firstName')}
          name="first_name"
          value={draft.firstName}
          onChange={(event) => change({ firstName: event.target.value })}
          error={errors['first_name']}
          required
          maxLength={100}
          autoComplete={mode === 'account' ? 'given-name' : 'off'}
        />
        <Input
          label={t('userForm.lastName')}
          name="last_name"
          value={draft.lastName}
          onChange={(event) => change({ lastName: event.target.value })}
          error={errors['last_name']}
          required
          maxLength={100}
          autoComplete={mode === 'account' ? 'family-name' : 'off'}
        />
      </div>

      <div className="grid gap-4 sm:grid-cols-2">
        {mode !== 'account' && (
          <Input
            label={t('users.create.emailLabel')}
            name="email"
            type="email"
            value={draft.email}
            onChange={(event) => change({ email: event.target.value })}
            placeholder={mode === 'create' ? t('users.create.emailPlaceholder') : undefined}
            error={errors['email']}
            spellCheck={false}
            required
            autoComplete="off"
          />
        )}
        <Select
          label={t('userForm.emailVisibility')}
          name="email_visibility"
          value={draft.emailVisibility}
          options={visibilityOptions}
          onChange={(event) => {
            const visibility = event.target.value
            if (isEmailVisibility(visibility)) {
              change({ emailVisibility: visibility })
            }
          }}
          error={errors['email_visibility']}
        />
      </div>

      <div className="grid gap-4 sm:grid-cols-2">
        <Input
          label={t('userForm.city')}
          name="city"
          value={draft.profile.city}
          onChange={(event) => setProfile('city', event.target.value)}
          error={errors['city']}
          maxLength={120}
          autoComplete={mode === 'account' ? 'address-level2' : 'off'}
        />
        <Select
          label={t('userForm.country')}
          name="country"
          value={draft.profile.country}
          options={countries}
          placeholder={t('userForm.countryNone')}
          onChange={(event) => setProfile('country', event.target.value)}
          error={errors['country']}
        />
        <Select
          label={t('userForm.timezone')}
          name="timezone"
          value={timezone}
          options={timezones}
          onChange={(event) => setProfile('timezone', event.target.value)}
          error={errors['timezone']}
        />
        <Select
          label={t('userForm.language')}
          name="preferred_language"
          value={draft.preferredLanguage}
          options={languageOptions}
          onChange={(event) => {
            const language = event.target.value
            if (isSiteLocale(language)) {
              change({ preferredLanguage: language })
            }
          }}
          hint={t('userForm.languageHint')}
          error={errors['preferred_language']}
        />
      </div>

      <RichTextEditor
        label={t('userForm.description')}
        value={draft.profile.description}
        onChange={(html) => setProfile('description', html)}
        placeholder={t('userForm.descriptionPlaceholder')}
        error={errors['description']}
      />
    </>
  )
}

const ADDITIONAL_NAMES: readonly { readonly field: ProfileTextField; readonly label: TranslationKey }[] =
  [
    { field: 'first_name_phonetic', label: 'userForm.firstNamePhonetic' },
    { field: 'last_name_phonetic', label: 'userForm.lastNamePhonetic' },
    { field: 'middle_name', label: 'userForm.middleName' },
    { field: 'alternate_name', label: 'userForm.alternateName' },
  ]

export function AdditionalNamesSection({ draft, change, errors }: FieldsProps) {
  const { t } = useI18n()
  const setProfile = profileSetter(change)
  return (
    <Disclosure
      title={t('userForm.sectionAdditionalNames')}
      forceOpen={hasAny(
        errors,
        ADDITIONAL_NAMES.map((name) => name.field),
      )}
      divided
    >
      <div className="grid gap-4 sm:grid-cols-2">
        {ADDITIONAL_NAMES.map(({ field, label }) => (
          <Input
            key={field}
            label={t(label)}
            name={field}
            value={draft.profile[field]}
            onChange={(event) => setProfile(field, event.target.value)}
            error={errors[field]}
            maxLength={100}
            autoComplete="off"
          />
        ))}
      </div>
    </Disclosure>
  )
}

export function InterestsSection({ draft, change, errors }: FieldsProps) {
  const { t } = useI18n()
  return (
    <Disclosure
      title={t('userForm.sectionInterests')}
      forceOpen={errors['interests'] !== undefined}
      divided
    >
      <InterestsInput
        label={t('userForm.interests')}
        value={draft.interests}
        onChange={(interests) => change({ interests })}
        error={errors['interests']}
      />
    </Disclosure>
  )
}

const OPTIONAL_FIELDS: readonly {
  readonly field: ProfileTextField
  readonly label: TranslationKey
  readonly maxLength: number
  readonly autoComplete: string
  readonly type?: 'tel'
}[] = [
  { field: 'institution', label: 'userForm.institution', maxLength: 255, autoComplete: 'organization' },
  { field: 'department', label: 'userForm.department', maxLength: 255, autoComplete: 'off' },
  { field: 'phone', label: 'userForm.phone', maxLength: 40, autoComplete: 'tel', type: 'tel' },
  { field: 'mobile_phone', label: 'userForm.mobilePhone', maxLength: 40, autoComplete: 'tel', type: 'tel' },
  { field: 'address', label: 'userForm.address', maxLength: 255, autoComplete: 'street-address' },
]

interface OptionalSectionProps extends FieldsProps {
  readonly mode: UserFormMode
}

export function OptionalSection({ mode, draft, change, errors }: OptionalSectionProps) {
  const { t } = useI18n()
  const setProfile = profileSetter(change)
  const isAdmin = mode !== 'account'
  return (
    <Disclosure
      title={t('userForm.sectionOptional')}
      forceOpen={hasAny(errors, ['id_number', ...OPTIONAL_FIELDS.map((item) => item.field)])}
      divided
    >
      <div className="grid gap-4 sm:grid-cols-2">
        {isAdmin && (
          <Input
            label={t('userForm.idNumber')}
            name="id_number"
            value={draft.idNumber}
            onChange={(event) => change({ idNumber: event.target.value })}
            hint={t('userForm.idNumberHint')}
            error={errors['id_number']}
            maxLength={255}
            autoComplete="off"
          />
        )}
        {OPTIONAL_FIELDS.map(({ field, label, maxLength, autoComplete, type }) => (
          <Input
            key={field}
            label={t(label)}
            name={field}
            type={type}
            value={draft.profile[field]}
            onChange={(event) => setProfile(field, event.target.value)}
            error={errors[field]}
            maxLength={maxLength}
            autoComplete={isAdmin ? 'off' : autoComplete}
          />
        ))}
      </div>
    </Disclosure>
  )
}
