import { Check, CheckCircle2, Copy, PlugZap, TriangleAlert, XCircle } from 'lucide-react'
import { useRef, useState } from 'react'
import type { FormEvent, ReactNode } from 'react'
import { Link } from 'react-router'
import { API_BASE_URL } from '../../../api/types.ts'
import { UnsavedChangesDialog } from '../../../components/layout/UnsavedChangesDialog.tsx'
import { useUnsavedChangesGuard } from '../../../components/layout/useUnsavedChangesGuard.ts'
import {
  Button,
  Checkbox,
  cn,
  Input,
  RadioGroup,
  Select,
  Textarea,
} from '../../../components/ui/index.ts'
import { useHasCapability } from '../../../core/auth/index.ts'
import { useI18n } from '../../../core/i18n/index.ts'
import type { TranslationKey } from '../../../core/i18n/index.ts'
import {
  focusFirstInvalid,
  NO_FIELD_ERRORS,
  revealFormError,
  toFormError,
} from '../../courses/utils/format.ts'
import {
  casCallbackUri,
  googleRedirectUri,
  isOtherRedirectUri,
  oidcRedirectUri,
} from '../../iam/oauth/oauthLogic.ts'
import type { RegistrationMode } from '../../iam/registration/types.ts'
import { PENDING_USERS_ROUTE } from '../../iam/utils/routes.ts'
import { SMTP_ROUTE } from '../utils/routes.ts'
import {
  useAuthSettingsQuery,
  useTestLdapSettingsMutation,
  useTestOidcSettingsMutation,
  useUpdateAuthSettingsMutation,
} from './hooks.ts'
import { FormGroup, StoredSecretField } from './SettingsFields.tsx'
import { SettingsFormFooter } from './SettingsFormFooter.tsx'
import { SettingsNotice, SettingsPage, SettingsPending } from './SettingsPage.tsx'
import type { SettingsNoticeState } from './SettingsPage.tsx'
import {
  authDraftOf,
  authRequestOf,
  canTestLdap,
  canTestOidc,
  isAuthDraftDirty,
  isCasVersion,
  isGoogleSecretUnreadable,
  isLdapEncryption,
  isLdapPasswordUnreadable,
  isOidcSecretUnreadable,
  isRegistrationBlocked,
  validateEnterpriseAuth,
  withLdapEncryption,
} from './settingsLogic.ts'
import type { AuthDraft } from './settingsLogic.ts'
import type { AuthProviderTestResponse, AuthSettings, CasVersion, LdapEncryption } from './types.ts'

const FORM_ID = 'auth-settings-form'

type AuthTab = 'registration' | 'google' | 'oidc' | 'ldap' | 'cas'

const TAB_FIELDS: Readonly<Record<AuthTab, readonly string[]>> = {
  registration: ['registration_mode', 'allowed_email_domains'],
  google: ['google_client_id', 'google_client_secret'],
  oidc: [
    'oidc_display_name',
    'oidc_issuer_url',
    'oidc_client_id',
    'oidc_client_secret',
    'oidc_scopes',
  ],
  ldap: [
    'ldap_display_name',
    'ldap_host',
    'ldap_port',
    'ldap_encryption',
    'ldap_bind_dn',
    'ldap_bind_password',
    'ldap_base_dn',
    'ldap_user_filter',
    'ldap_attr_id',
    'ldap_attr_username',
    'ldap_attr_email',
    'ldap_attr_first_name',
    'ldap_attr_last_name',
  ],
  cas: [
    'cas_display_name',
    'cas_base_url',
    'cas_version',
    'cas_attr_email',
    'cas_attr_first_name',
    'cas_attr_last_name',
    'cas_email_domain_fallback',
  ],
}

function tabOfField(field: string): AuthTab | null {
  for (const [tab, names] of Object.entries(TAB_FIELDS) as [AuthTab, readonly string[]][]) {
    if (names.includes(field)) {
      return tab
    }
  }
  return null
}

function WarningNote({ children }: { readonly children: ReactNode }) {
  return (
    <div
      role="status"
      className="flex items-start gap-2.5 rounded-sm border border-warning bg-warning-soft px-3.5 py-2.5 text-sm text-warning-foreground"
    >
      <TriangleAlert className="mt-0.5 h-4 w-4 shrink-0" aria-hidden="true" />
      <div className="min-w-0 space-y-1 break-words">{children}</div>
    </div>
  )
}

interface CopyableCallbackFieldProps {
  readonly name: string
  readonly provider: string
  readonly label: string
  readonly hint: string
  readonly uri: string
  readonly browserUri: string
}

/** Read-only callback / redirect URI with one-click copy and origin mismatch warning. */
function CopyableCallbackField({
  name,
  provider,
  label,
  hint,
  uri,
  browserUri,
}: CopyableCallbackFieldProps) {
  const { t } = useI18n()
  const field = useRef<HTMLDivElement>(null)
  const [copy, setCopy] = useState<'idle' | 'copied' | 'failed'>('idle')

  const copyUri = async (): Promise<void> => {
    try {
      await navigator.clipboard.writeText(uri)
      setCopy('copied')
    } catch {
      field.current?.querySelector('input')?.select()
      setCopy('failed')
    }
  }

  return (
    <div className="space-y-3">
      <div ref={field} className="flex items-start gap-2">
        <div className="min-w-0 flex-1">
          <Input
            label={label}
            name={name}
            value={uri}
            hint={copy === 'failed' ? t('admin.auth.googleCopyFailed') : hint}
            readOnly
            translate="no"
            mono
          />
        </div>
        <Button variant="secondary" className="mt-6.5" onClick={() => void copyUri()}>
          {copy === 'copied' ? (
            <Check className="h-4 w-4" aria-hidden="true" />
          ) : (
            <Copy className="h-4 w-4" aria-hidden="true" />
          )}
          <span aria-live="polite">
            {copy === 'copied' ? t('admin.auth.googleCopied') : t('admin.auth.googleCopy')}
          </span>
        </Button>
      </div>
      {isOtherRedirectUri(uri, browserUri) && (
        <WarningNote>
          <p>
            {t('admin.auth.redirectOriginMismatch', {
              address: new URL(browserUri).origin,
              provider,
            })}
          </p>
        </WarningNote>
      )}
    </div>
  )
}

interface ProviderTestBannerProps {
  readonly result: AuthProviderTestResponse | null
  readonly errorMessage: string | null
  readonly successTitle: string
  readonly failureTitle: string
}

function ProviderTestBanner({
  result,
  errorMessage,
  successTitle,
  failureTitle,
}: ProviderTestBannerProps) {
  if (errorMessage !== null) {
    return (
      <div
        role="alert"
        className="flex items-start gap-2.5 rounded-sm border border-danger bg-danger-soft px-3.5 py-2.5 text-sm text-danger-foreground"
      >
        <XCircle className="mt-0.5 h-4 w-4 shrink-0" aria-hidden="true" />
        <p className="min-w-0 break-words">{errorMessage}</p>
      </div>
    )
  }
  if (result === null) {
    return null
  }
  if (result.success) {
    return (
      <div
        role="status"
        aria-live="polite"
        className="flex items-start gap-2.5 rounded-sm border border-success bg-success-soft px-3.5 py-2.5 text-sm text-success-foreground"
      >
        <CheckCircle2 className="mt-0.5 h-4 w-4 shrink-0" aria-hidden="true" />
        <div className="min-w-0 space-y-0.5 break-words">
          <p className="font-medium">{successTitle}</p>
          {result.issuer !== undefined && result.issuer !== '' && (
            <p className="font-mono text-xs">{result.issuer}</p>
          )}
          {result.message !== undefined && result.message !== '' && (
            <p className="text-xs">{result.message}</p>
          )}
        </div>
      </div>
    )
  }
  return (
    <div
      role="alert"
      className="flex items-start gap-2.5 rounded-sm border border-danger bg-danger-soft px-3.5 py-2.5 text-sm text-danger-foreground"
    >
      <XCircle className="mt-0.5 h-4 w-4 shrink-0" aria-hidden="true" />
      <div className="min-w-0 space-y-0.5 break-words">
        <p className="font-medium">{failureTitle}</p>
        {result.message !== undefined && <p className="text-xs">{result.message}</p>}
        {result.detail !== undefined && <p className="font-mono text-xs">{result.detail}</p>}
      </div>
    </div>
  )
}

function AuthSettingsForm({ settings }: { readonly settings: AuthSettings }) {
  const { t, locale } = useI18n()
  const canReadUsers = useHasCapability('user:read')
  const save = useUpdateAuthSettingsMutation()
  const testOidc = useTestOidcSettingsMutation()
  const testLdap = useTestLdapSettingsMutation()

  const [activeTab, setActiveTab] = useState<AuthTab>('registration')
  const [edited, setEdited] = useState<AuthDraft | null>(null)
  const [notice, setNotice] = useState<SettingsNoticeState | null>(null)
  const [fields, setFields] = useState<Readonly<Record<string, string>>>(NO_FIELD_ERRORS)
  const [oidcTestResult, setOidcTestResult] = useState<AuthProviderTestResponse | null>(null)
  const [oidcTestError, setOidcTestError] = useState<string | null>(null)
  const [ldapTestResult, setLdapTestResult] = useState<AuthProviderTestResponse | null>(null)
  const [ldapTestError, setLdapTestError] = useState<string | null>(null)

  const draft = edited ?? authDraftOf(settings)
  const isDirty = isAuthDraftDirty(draft, settings)
  const guard = useUnsavedChangesGuard(isDirty)

  const change = (changes: Partial<AuthDraft>): void => {
    setEdited({ ...draft, ...changes })
    setNotice(null)
  }

  const cancel = (): void => {
    setEdited(null)
    setNotice(null)
    setFields(NO_FIELD_ERRORS)
  }

  const jumpToFirstErrorTab = (errorMap: Readonly<Record<string, string>>): void => {
    const firstKey = Object.keys(errorMap)[0]
    if (firstKey !== undefined) {
      const targetTab = tabOfField(firstKey)
      if (targetTab !== null && targetTab !== activeTab) {
        setActiveTab(targetTab)
      }
    }
  }

  const submit = async (event: FormEvent<HTMLFormElement>): Promise<void> => {
    event.preventDefault()
    setNotice(null)
    const problems = Object.entries(validateEnterpriseAuth(draft, settings))
    const mapped = Object.fromEntries(problems.map(([field, key]) => [field, t(key)]))
    setFields(mapped)
    if (problems.length > 0) {
      jumpToFirstErrorTab(mapped)
      setNotice({ tone: 'danger', message: t('admin.auth.validationError') })
      focusFirstInvalid(FORM_ID)
      return
    }
    try {
      await save.mutateAsync(authRequestOf(draft))
      setEdited(null)
      setNotice({ tone: 'success' })
    } catch (cause: unknown) {
      const error = toFormError(cause, { 500: t('admin.auth.saveError') }, {}, locale)
      setNotice({ tone: 'danger', message: error.message })
      setFields(error.fields)
      jumpToFirstErrorTab(error.fields)
      revealFormError(FORM_ID)
    }
  }

  const runOidcTest = async (): Promise<void> => {
    setOidcTestResult(null)
    setOidcTestError(null)
    try {
      const result = await testOidc.mutateAsync()
      setOidcTestResult(result)
    } catch (cause: unknown) {
      const error = toFormError(cause, {}, {}, locale)
      setOidcTestError(error.message)
    }
  }

  const runLdapTest = async (): Promise<void> => {
    setLdapTestResult(null)
    setLdapTestError(null)
    try {
      const result = await testLdap.mutateAsync()
      setLdapTestResult(result)
    } catch (cause: unknown) {
      const error = toFormError(cause, {}, {}, locale)
      setLdapTestError(error.message)
    }
  }

  const tabHasError = (tab: AuthTab): boolean =>
    TAB_FIELDS[tab].some((field) => fields[field] !== undefined)

  const tabs: readonly {
    readonly id: AuthTab
    readonly labelKey: TranslationKey
    readonly active?: boolean
  }[] = [
    { id: 'registration', labelKey: 'admin.auth.tabRegistration' },
    { id: 'google', labelKey: 'admin.auth.tabGoogle', active: settings.google_configured },
    { id: 'oidc', labelKey: 'admin.auth.tabOidc', active: settings.oidc_configured },
    { id: 'ldap', labelKey: 'admin.auth.tabLdap', active: settings.ldap_configured },
    { id: 'cas', labelKey: 'admin.auth.tabCas', active: settings.cas_configured },
  ]

  const ldapEncryptionOptions: readonly { readonly value: LdapEncryption; readonly label: string }[] =
    [
      { value: 'ldaps', label: t('admin.auth.ldapEncLdaps') },
      { value: 'starttls', label: t('admin.auth.ldapEncStarttls') },
      { value: 'none', label: t('admin.auth.ldapEncNone') },
    ]

  const casVersionOptions: readonly { readonly value: CasVersion; readonly label: string }[] = [
    { value: '3.0', label: t('admin.auth.casVersion30') },
    { value: '2.0', label: t('admin.auth.casVersion20') },
  ]

  return (
    <>
      <form
        id={FORM_ID}
        onSubmit={(event) => void submit(event)}
        className="max-w-3xl space-y-6 rounded-md border border-border bg-surface p-6 shadow-card"
        noValidate
      >
        <SettingsNotice notice={notice} savedText={t('admin.auth.saved')} />

        {/* Provider & policy tablist */}
        <div
          role="tablist"
          aria-label={t('admin.auth.tabsAria')}
          className="flex flex-wrap gap-1 border-b border-border pb-4"
        >
          {tabs.map((tab) => {
            const selected = activeTab === tab.id
            const errored = tabHasError(tab.id)
            return (
              <button
                key={tab.id}
                type="button"
                role="tab"
                aria-selected={selected}
                onClick={() => setActiveTab(tab.id)}
                className={cn(
                  'inline-flex cursor-pointer items-center gap-1.5 rounded-sm px-3 py-1.5 text-sm font-medium transition-colors',
                  'focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-primary',
                  selected
                    ? 'bg-primary text-primary-foreground'
                    : 'bg-bg text-text-muted hover:text-foreground',
                )}
              >
                <span>{t(tab.labelKey)}</span>
                {errored ? (
                  <span
                    aria-hidden="true"
                    className="h-1.5 w-1.5 rounded-full bg-danger"
                  />
                ) : tab.active === true ? (
                  <span
                    aria-hidden="true"
                    className={cn(
                      'h-1.5 w-1.5 rounded-full',
                      selected ? 'bg-primary-foreground' : 'bg-success',
                    )}
                  />
                ) : null}
              </button>
            )
          })}
        </div>

        {/* 1. Self-registration & global policy */}
        {activeTab === 'registration' && (
          <div className="space-y-6">
            <RadioGroup<RegistrationMode>
              legend={t('admin.auth.modeLegend')}
              name="registration_mode"
              value={draft.mode}
              columns={1}
              options={[
                {
                  value: 'closed',
                  label: t('admin.auth.modeClosed'),
                  hint: t('admin.auth.modeClosedHint'),
                },
                {
                  value: 'open',
                  label: t('admin.auth.modeOpen'),
                  hint: t('admin.auth.modeOpenHint'),
                },
                {
                  value: 'approval',
                  label: t('admin.auth.modeApproval'),
                  hint: t('admin.auth.modeApprovalHint'),
                },
              ]}
              onChange={(mode) => change({ mode })}
            />

            {isRegistrationBlocked(draft.mode, settings.smtp_configured) && (
              <WarningNote>
                <p>{t('admin.auth.smtpWarning')}</p>
                <Link
                  to={SMTP_ROUTE}
                  className="inline-block rounded-sm font-medium underline underline-offset-4 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-primary"
                >
                  {t('admin.auth.smtpLink')}
                </Link>
              </WarningNote>
            )}

            <Textarea
              label={t('admin.auth.domains')}
              name="allowed_email_domains"
              value={draft.domains}
              onChange={(event) => change({ domains: event.target.value })}
              placeholder={t('admin.auth.domainsPlaceholder')}
              hint={t('admin.auth.domainsHint')}
              error={fields['allowed_email_domains']}
              autoCapitalize="none"
              spellCheck={false}
              rows={4}
            />

            {settings.registration_mode === 'approval' && canReadUsers && (
              <Link
                to={PENDING_USERS_ROUTE}
                className="inline-block rounded-sm text-sm font-medium text-primary underline-offset-4 hover:underline focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-primary"
              >
                {t('admin.auth.queueLink')}
              </Link>
            )}
          </div>
        )}

        {/* 2. Google OAuth 2 */}
        {activeTab === 'google' && (
          <div className="space-y-4">
            <div className="space-y-1">
              <h2 className="font-display text-lg font-medium tracking-tight text-foreground">
                {t('admin.auth.googleHeading')}
              </h2>
              <p className="text-sm text-text-muted">{t('admin.auth.googleModes')}</p>
            </div>
            <Checkbox
              label={t('admin.auth.googleEnabled')}
              hint={t('admin.auth.googleEnabledHint')}
              name="google_oauth_enabled"
              checked={draft.googleEnabled}
              onChange={(event) => change({ googleEnabled: event.target.checked })}
            />
            {isGoogleSecretUnreadable(settings) && draft.googleSecretAction === 'keep' && (
              <WarningNote>
                <p>{t('admin.auth.googleSecretUnreadable')}</p>
              </WarningNote>
            )}
            <CopyableCallbackField
              name="google_redirect_uri"
              provider={t('admin.auth.tabGoogle')}
              label={t('admin.auth.googleRedirectUri')}
              hint={t('admin.auth.googleRedirectHint')}
              uri={settings.google_redirect_uri}
              browserUri={googleRedirectUri(API_BASE_URL, window.location.origin)}
            />
            <Input
              label={t('admin.auth.googleClientId')}
              name="google_client_id"
              value={draft.googleClientId}
              onChange={(event) => change({ googleClientId: event.target.value })}
              placeholder={t('admin.auth.googleClientIdPlaceholder')}
              error={fields['google_client_id']}
              autoComplete="off"
              autoCapitalize="none"
              spellCheck={false}
              required={draft.googleEnabled}
            />
            <StoredSecretField
              name="google_client_secret"
              label={t('admin.auth.googleClientSecret')}
              hint={t('admin.auth.googleSecretHint')}
              storedText={t('admin.auth.googleSecretStored')}
              removingText={t('admin.auth.googleSecretRemoving')}
              keepText={t('admin.auth.googleSecretKeep')}
              value={draft.googleSecret}
              action={draft.googleSecretAction}
              isStored={settings.has_google_client_secret}
              error={fields['google_client_secret']}
              onChange={(googleSecret, googleSecretAction) =>
                change({ googleSecret, googleSecretAction })
              }
            />
          </div>
        )}

        {/* 3. Generic OIDC */}
        {activeTab === 'oidc' && (
          <div className="space-y-4">
            <div className="space-y-1">
              <h2 className="font-display text-lg font-medium tracking-tight text-foreground">
                {t('admin.auth.oidcHeading')}
              </h2>
              <p className="text-sm text-text-muted">{t('admin.auth.oidcDesc')}</p>
            </div>
            <Checkbox
              label={t('admin.auth.oidcEnabled')}
              hint={t('admin.auth.oidcEnabledHint')}
              name="oidc_enabled"
              checked={draft.oidcEnabled}
              onChange={(event) => change({ oidcEnabled: event.target.checked })}
            />
            {isOidcSecretUnreadable(settings) && draft.oidcSecretAction === 'keep' && (
              <WarningNote>
                <p>{t('admin.auth.oidcSecretUnreadable')}</p>
              </WarningNote>
            )}
            <CopyableCallbackField
              name="oidc_redirect_uri"
              provider={t('admin.auth.tabOidc')}
              label={t('admin.auth.oidcRedirectUri')}
              hint={t('admin.auth.oidcRedirectHint')}
              uri={settings.oidc_redirect_uri}
              browserUri={oidcRedirectUri(API_BASE_URL, window.location.origin)}
            />
            <div className="grid gap-4 sm:grid-cols-2">
              <Input
                label={t('admin.auth.displayName')}
                name="oidc_display_name"
                value={draft.oidcDisplayName}
                onChange={(event) => change({ oidcDisplayName: event.target.value })}
                placeholder="Single Sign-On (OIDC)"
                error={fields['oidc_display_name']}
                maxLength={100}
              />
              <Input
                label={t('admin.auth.oidcScopes')}
                name="oidc_scopes"
                value={draft.oidcScopes}
                onChange={(event) => change({ oidcScopes: event.target.value })}
                placeholder="openid email profile"
                hint={t('admin.auth.oidcScopesHint')}
                error={fields['oidc_scopes']}
                autoCapitalize="none"
                spellCheck={false}
              />
            </div>
            <Input
              label={t('admin.auth.oidcIssuerUrl')}
              name="oidc_issuer_url"
              value={draft.oidcIssuerUrl}
              onChange={(event) => change({ oidcIssuerUrl: event.target.value })}
              placeholder="https://idp.example.edu/realms/main"
              hint={t('admin.auth.oidcIssuerHint')}
              error={fields['oidc_issuer_url']}
              autoCapitalize="none"
              spellCheck={false}
              required={draft.oidcEnabled}
            />
            <Input
              label={t('admin.auth.oidcClientId')}
              name="oidc_client_id"
              value={draft.oidcClientId}
              onChange={(event) => change({ oidcClientId: event.target.value })}
              error={fields['oidc_client_id']}
              autoComplete="off"
              autoCapitalize="none"
              spellCheck={false}
              required={draft.oidcEnabled}
            />
            <StoredSecretField
              name="oidc_client_secret"
              label={t('admin.auth.oidcClientSecret')}
              hint={t('admin.auth.oidcSecretHint')}
              storedText={t('admin.auth.googleSecretStored')}
              removingText={t('admin.auth.googleSecretRemoving')}
              keepText={t('admin.auth.googleSecretKeep')}
              value={draft.oidcSecret}
              action={draft.oidcSecretAction}
              isStored={settings.has_oidc_client_secret}
              error={fields['oidc_client_secret']}
              onChange={(oidcSecret, oidcSecretAction) => change({ oidcSecret, oidcSecretAction })}
            />

            <FormGroup
              title={t('admin.auth.oidcTestTitle')}
              description={t('admin.auth.oidcTestHint')}
            >
              <div className="flex flex-wrap items-center gap-3">
                <Button
                  type="button"
                  variant="secondary"
                  loading={testOidc.isPending}
                  disabled={isDirty || !canTestOidc(settings) || testOidc.isPending}
                  onClick={() => void runOidcTest()}
                >
                  <PlugZap className="h-4 w-4" aria-hidden="true" />
                  <span>{t('admin.auth.oidcTestAction')}</span>
                </Button>
                {(isDirty || !canTestOidc(settings)) && (
                  <span className="text-xs text-text-muted">
                    {isDirty ? t('admin.smtp.testSaveFirst') : t('admin.auth.oidcTestNeedsIssuer')}
                  </span>
                )}
              </div>
              <ProviderTestBanner
                result={oidcTestResult}
                errorMessage={oidcTestError}
                successTitle={t('admin.auth.oidcTestSuccess')}
                failureTitle={t('admin.auth.oidcTestFailed')}
              />
            </FormGroup>
          </div>
        )}

        {/* 4. LDAP / Active Directory */}
        {activeTab === 'ldap' && (
          <div className="space-y-4">
            <div className="space-y-1">
              <h2 className="font-display text-lg font-medium tracking-tight text-foreground">
                {t('admin.auth.ldapHeading')}
              </h2>
              <p className="text-sm text-text-muted">{t('admin.auth.ldapDesc')}</p>
            </div>
            <Checkbox
              label={t('admin.auth.ldapEnabled')}
              hint={t('admin.auth.ldapEnabledHint')}
              name="ldap_enabled"
              checked={draft.ldapEnabled}
              onChange={(event) => change({ ldapEnabled: event.target.checked })}
            />
            {isLdapPasswordUnreadable(settings) && draft.ldapPasswordAction === 'keep' && (
              <WarningNote>
                <p>{t('admin.auth.ldapPasswordUnreadable')}</p>
              </WarningNote>
            )}
            <Input
              label={t('admin.auth.displayName')}
              name="ldap_display_name"
              value={draft.ldapDisplayName}
              onChange={(event) => change({ ldapDisplayName: event.target.value })}
              placeholder="LDAP / Active Directory"
              error={fields['ldap_display_name']}
              maxLength={100}
            />
            <div className="grid gap-4 sm:grid-cols-3">
              <div className="sm:col-span-2">
                <Input
                  label={t('admin.auth.ldapHost')}
                  name="ldap_host"
                  value={draft.ldapHost}
                  onChange={(event) => change({ ldapHost: event.target.value })}
                  placeholder="ldap.campus.edu"
                  error={fields['ldap_host']}
                  autoCapitalize="none"
                  spellCheck={false}
                  required={draft.ldapEnabled}
                />
              </div>
              <Input
                label={t('admin.auth.ldapPort')}
                name="ldap_port"
                type="number"
                value={draft.ldapPort}
                onChange={(event) => change({ ldapPort: event.target.value })}
                error={fields['ldap_port']}
                min={1}
                max={65535}
                mono
              />
            </div>
            <Select
              label={t('admin.auth.ldapEncryption')}
              name="ldap_encryption"
              value={draft.ldapEncryption}
              options={ldapEncryptionOptions}
              onChange={(event) => {
                const value = event.target.value
                if (isLdapEncryption(value)) {
                  change(withLdapEncryption(draft, value))
                }
              }}
              error={fields['ldap_encryption']}
            />
            <Checkbox
              label={t('admin.auth.ldapTlsSkipVerify')}
              hint={t('admin.auth.ldapTlsSkipVerifyHint')}
              name="ldap_tls_skip_verify"
              checked={draft.ldapTlsSkipVerify}
              onChange={(event) => change({ ldapTlsSkipVerify: event.target.checked })}
            />
            {draft.ldapTlsSkipVerify && (
              <WarningNote>
                <p>{t('admin.auth.ldapTlsSkipVerifyWarning')}</p>
              </WarningNote>
            )}

            <FormGroup
              title={t('admin.auth.ldapDirectoryHeading')}
              description={t('admin.auth.ldapDirectoryDesc')}
            >
              <Input
                label={t('admin.auth.ldapBindDn')}
                name="ldap_bind_dn"
                value={draft.ldapBindDn}
                onChange={(event) => change({ ldapBindDn: event.target.value })}
                placeholder="cn=readonly,dc=campus,dc=edu"
                hint={t('admin.auth.ldapBindDnHint')}
                error={fields['ldap_bind_dn']}
                autoCapitalize="none"
                spellCheck={false}
              />
              <StoredSecretField
                name="ldap_bind_password"
                label={t('admin.auth.ldapBindPassword')}
                hint={t('admin.auth.googleSecretHint')}
                storedText={t('admin.smtp.passwordStored')}
                removingText={t('admin.smtp.passwordRemoving')}
                keepText={t('admin.smtp.passwordKeep')}
                value={draft.ldapPassword}
                action={draft.ldapPasswordAction}
                isStored={settings.has_ldap_bind_password}
                error={fields['ldap_bind_password']}
                onChange={(ldapPassword, ldapPasswordAction) =>
                  change({ ldapPassword, ldapPasswordAction })
                }
              />
              <Input
                label={t('admin.auth.ldapBaseDn')}
                name="ldap_base_dn"
                value={draft.ldapBaseDn}
                onChange={(event) => change({ ldapBaseDn: event.target.value })}
                placeholder="ou=users,dc=campus,dc=edu"
                error={fields['ldap_base_dn']}
                autoCapitalize="none"
                spellCheck={false}
                required={draft.ldapEnabled}
              />
              <Input
                label={t('admin.auth.ldapUserFilter')}
                name="ldap_user_filter"
                value={draft.ldapUserFilter}
                onChange={(event) => change({ ldapUserFilter: event.target.value })}
                hint={t('admin.auth.ldapUserFilterHint')}
                error={fields['ldap_user_filter']}
                autoCapitalize="none"
                spellCheck={false}
                mono
                required={draft.ldapEnabled}
              />
            </FormGroup>

            <FormGroup title={t('admin.auth.attrMappingHeading')}>
              <div className="grid gap-4 sm:grid-cols-2">
                <Input
                  label={t('admin.auth.ldapAttrId')}
                  name="ldap_attr_id"
                  value={draft.ldapAttrId}
                  onChange={(event) => change({ ldapAttrId: event.target.value })}
                  error={fields['ldap_attr_id']}
                  mono
                />
                <Input
                  label={t('admin.auth.ldapAttrUsername')}
                  name="ldap_attr_username"
                  value={draft.ldapAttrUsername}
                  onChange={(event) => change({ ldapAttrUsername: event.target.value })}
                  error={fields['ldap_attr_username']}
                  mono
                />
                <Input
                  label={t('admin.auth.attrEmail')}
                  name="ldap_attr_email"
                  value={draft.ldapAttrEmail}
                  onChange={(event) => change({ ldapAttrEmail: event.target.value })}
                  error={fields['ldap_attr_email']}
                  mono
                />
                <Input
                  label={t('admin.auth.attrFirstName')}
                  name="ldap_attr_first_name"
                  value={draft.ldapAttrFirstName}
                  onChange={(event) => change({ ldapAttrFirstName: event.target.value })}
                  error={fields['ldap_attr_first_name']}
                  mono
                />
                <Input
                  label={t('admin.auth.attrLastName')}
                  name="ldap_attr_last_name"
                  value={draft.ldapAttrLastName}
                  onChange={(event) => change({ ldapAttrLastName: event.target.value })}
                  error={fields['ldap_attr_last_name']}
                  mono
                />
              </div>
            </FormGroup>

            <FormGroup
              title={t('admin.auth.ldapTestTitle')}
              description={t('admin.auth.ldapTestHint')}
            >
              <div className="flex flex-wrap items-center gap-3">
                <Button
                  type="button"
                  variant="secondary"
                  loading={testLdap.isPending}
                  disabled={isDirty || !canTestLdap(settings) || testLdap.isPending}
                  onClick={() => void runLdapTest()}
                >
                  <PlugZap className="h-4 w-4" aria-hidden="true" />
                  <span>{t('admin.auth.ldapTestAction')}</span>
                </Button>
                {(isDirty || !canTestLdap(settings)) && (
                  <span className="text-xs text-text-muted">
                    {isDirty ? t('admin.smtp.testSaveFirst') : t('admin.auth.ldapTestNeedsConfig')}
                  </span>
                )}
              </div>
              <ProviderTestBanner
                result={ldapTestResult}
                errorMessage={ldapTestError}
                successTitle={t('admin.auth.ldapTestSuccess')}
                failureTitle={t('admin.auth.ldapTestFailed')}
              />
            </FormGroup>
          </div>
        )}

        {/* 5. CAS 2.0 / 3.0 */}
        {activeTab === 'cas' && (
          <div className="space-y-4">
            <div className="space-y-1">
              <h2 className="font-display text-lg font-medium tracking-tight text-foreground">
                {t('admin.auth.casHeading')}
              </h2>
              <p className="text-sm text-text-muted">{t('admin.auth.casDesc')}</p>
            </div>
            <Checkbox
              label={t('admin.auth.casEnabled')}
              hint={t('admin.auth.casEnabledHint')}
              name="cas_enabled"
              checked={draft.casEnabled}
              onChange={(event) => change({ casEnabled: event.target.checked })}
            />
            <CopyableCallbackField
              name="cas_callback_uri"
              provider={t('admin.auth.tabCas')}
              label={t('admin.auth.casCallbackUri')}
              hint={t('admin.auth.casCallbackHint')}
              uri={settings.cas_callback_uri}
              browserUri={casCallbackUri(API_BASE_URL, window.location.origin)}
            />
            <div className="grid gap-4 sm:grid-cols-2">
              <Input
                label={t('admin.auth.displayName')}
                name="cas_display_name"
                value={draft.casDisplayName}
                onChange={(event) => change({ casDisplayName: event.target.value })}
                placeholder="CAS SSO"
                error={fields['cas_display_name']}
                maxLength={100}
              />
              <Select
                label={t('admin.auth.casVersion')}
                name="cas_version"
                value={draft.casVersion}
                options={casVersionOptions}
                onChange={(event) => {
                  const value = event.target.value
                  if (isCasVersion(value)) {
                    change({ casVersion: value })
                  }
                }}
                error={fields['cas_version']}
              />
            </div>
            <Input
              label={t('admin.auth.casBaseUrl')}
              name="cas_base_url"
              value={draft.casBaseUrl}
              onChange={(event) => change({ casBaseUrl: event.target.value })}
              placeholder="https://sso.campus.edu/cas"
              hint={t('admin.auth.casBaseUrlHint')}
              error={fields['cas_base_url']}
              autoCapitalize="none"
              spellCheck={false}
              required={draft.casEnabled}
            />
            <Input
              label={t('admin.auth.casEmailFallback')}
              name="cas_email_domain_fallback"
              value={draft.casEmailDomainFallback}
              onChange={(event) => change({ casEmailDomainFallback: event.target.value })}
              placeholder="campus.edu"
              hint={t('admin.auth.casEmailFallbackHint')}
              error={fields['cas_email_domain_fallback']}
              autoCapitalize="none"
              spellCheck={false}
            />
            <FormGroup title={t('admin.auth.attrMappingHeading')}>
              <div className="grid gap-4 sm:grid-cols-3">
                <Input
                  label={t('admin.auth.attrEmail')}
                  name="cas_attr_email"
                  value={draft.casAttrEmail}
                  onChange={(event) => change({ casAttrEmail: event.target.value })}
                  error={fields['cas_attr_email']}
                  mono
                />
                <Input
                  label={t('admin.auth.attrFirstName')}
                  name="cas_attr_first_name"
                  value={draft.casAttrFirstName}
                  onChange={(event) => change({ casAttrFirstName: event.target.value })}
                  error={fields['cas_attr_first_name']}
                  mono
                />
                <Input
                  label={t('admin.auth.attrLastName')}
                  name="cas_attr_last_name"
                  value={draft.casAttrLastName}
                  onChange={(event) => change({ casAttrLastName: event.target.value })}
                  error={fields['cas_attr_last_name']}
                  mono
                />
              </div>
            </FormGroup>
          </div>
        )}

        <SettingsFormFooter
          isDirty={isDirty}
          isSaving={save.isPending}
          updatedAt={settings.updated_at}
          onCancel={cancel}
        />
      </form>
      <UnsavedChangesDialog
        open={guard.isConfirming}
        onStay={guard.stay}
        onDiscard={guard.discard}
      />
    </>
  )
}

/** Site Administration -> Users -> Authentication & Registration: /admin/people/auth */
export function AuthSettingsPage() {
  const { t } = useI18n()
  const query = useAuthSettingsQuery()

  return (
    <SettingsPage title={t('admin.navAuth')} description={t('admin.page.auth.description')}>
      {query.data !== undefined ? (
        <AuthSettingsForm settings={query.data} />
      ) : (
        <SettingsPending
          isError={query.isError}
          isFetching={query.isFetching}
          loadingText={t('admin.auth.loading')}
          errorText={t('admin.auth.loadError')}
          onRetry={() => void query.refetch()}
        />
      )}
    </SettingsPage>
  )
}
