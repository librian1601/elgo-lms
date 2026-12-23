import { Check, Copy, TriangleAlert } from 'lucide-react'
import { useRef, useState } from 'react'
import type { FormEvent, ReactNode } from 'react'
import { Link } from 'react-router'
import { API_BASE_URL } from '../../../api/types.ts'
import { UnsavedChangesDialog } from '../../../components/layout/UnsavedChangesDialog.tsx'
import { useUnsavedChangesGuard } from '../../../components/layout/useUnsavedChangesGuard.ts'
import { Button, Checkbox, Input, RadioGroup, Textarea } from '../../../components/ui/index.ts'
import { useHasCapability } from '../../../core/auth/index.ts'
import { useI18n } from '../../../core/i18n/index.ts'
import {
  focusFirstInvalid,
  NO_FIELD_ERRORS,
  revealFormError,
  toFormError,
} from '../../courses/utils/format.ts'
import { googleRedirectUri, isOtherRedirectUri } from '../../iam/oauth/oauthLogic.ts'
import type { RegistrationMode } from '../../iam/registration/types.ts'
import { PENDING_USERS_ROUTE } from '../../iam/utils/routes.ts'
import { SMTP_ROUTE } from '../utils/routes.ts'
import { useAuthSettingsQuery, useUpdateAuthSettingsMutation } from './hooks.ts'
import { FormGroup, StoredSecretField } from './SettingsFields.tsx'
import { SettingsFormFooter } from './SettingsFormFooter.tsx'
import { SettingsNotice, SettingsPage, SettingsPending } from './SettingsPage.tsx'
import type { SettingsNoticeState } from './SettingsPage.tsx'
import {
  authDraftOf,
  authRequestOf,
  isAuthDraftDirty,
  isGoogleSecretUnreadable,
  isRegistrationBlocked,
  validateGoogle,
} from './settingsLogic.ts'
import type { AuthDraft } from './settingsLogic.ts'
import type { AuthSettings } from './types.ts'

const FORM_ID = 'auth-settings-form'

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

/** The address to register at Google, exactly as the server will send it. */
function RedirectUriField({ uri }: { readonly uri: string }) {
  const { t } = useI18n()
  const field = useRef<HTMLDivElement>(null)
  const [copy, setCopy] = useState<'idle' | 'copied' | 'failed'>('idle')
  const browserUri = googleRedirectUri(API_BASE_URL, window.location.origin)

  const copyUri = async (): Promise<void> => {
    try {
      await navigator.clipboard.writeText(uri)
      setCopy('copied')
    } catch {
      // Browsers offer the clipboard only over HTTPS and on localhost.
      field.current?.querySelector('input')?.select()
      setCopy('failed')
    }
  }

  return (
    <div className="space-y-3">
      <div ref={field} className="flex items-start gap-2">
        <div className="min-w-0 flex-1">
          <Input
            label={t('admin.auth.googleRedirectUri')}
            name="google_redirect_uri"
            value={uri}
            hint={
              copy === 'failed'
                ? t('admin.auth.googleCopyFailed')
                : t('admin.auth.googleRedirectHint')
            }
            readOnly
            translate="no"
            mono
          />
        </div>
        {/* Level with the input, below its label. */}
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
          <p>{t('admin.auth.googleRedirectMismatch', { address: new URL(browserUri).origin })}</p>
        </WarningNote>
      )}
    </div>
  )
}

function AuthSettingsForm({ settings }: { readonly settings: AuthSettings }) {
  const { t, locale } = useI18n()
  const canReadUsers = useHasCapability('user:read')
  const save = useUpdateAuthSettingsMutation()
  const [edited, setEdited] = useState<AuthDraft | null>(null)
  const [notice, setNotice] = useState<SettingsNoticeState | null>(null)
  const [fields, setFields] = useState<Readonly<Record<string, string>>>(NO_FIELD_ERRORS)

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

  const submit = async (event: FormEvent<HTMLFormElement>): Promise<void> => {
    event.preventDefault()
    setNotice(null)
    const problems = Object.entries(validateGoogle(draft, settings.has_google_client_secret))
    setFields(Object.fromEntries(problems.map(([field, key]) => [field, t(key)])))
    if (problems.length > 0) {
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
      revealFormError(FORM_ID)
    }
  }

  return (
    <>
      <form
        id={FORM_ID}
        onSubmit={(event) => void submit(event)}
        className="max-w-3xl space-y-6 rounded-md border border-border bg-surface p-6 shadow-card"
        noValidate
      >
        <SettingsNotice notice={notice} savedText={t('admin.auth.saved')} />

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
            { value: 'open', label: t('admin.auth.modeOpen'), hint: t('admin.auth.modeOpenHint') },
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

        <FormGroup title={t('admin.auth.googleHeading')} description={t('admin.auth.googleModes')}>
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
          <RedirectUriField uri={settings.google_redirect_uri} />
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
        </FormGroup>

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
