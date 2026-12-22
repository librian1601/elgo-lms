import { Send } from 'lucide-react'
import { useState } from 'react'
import type { FormEvent, ReactNode } from 'react'
import { UnsavedChangesDialog } from '../../../components/layout/UnsavedChangesDialog.tsx'
import { useUnsavedChangesGuard } from '../../../components/layout/useUnsavedChangesGuard.ts'
import {
  Button,
  Checkbox,
  Input,
  PasswordInput,
  Select,
  StatusIndicator,
} from '../../../components/ui/index.ts'
import { useAuthStore } from '../../../core/auth/index.ts'
import { useI18n } from '../../../core/i18n/index.ts'
import type { TranslationKey } from '../../../core/i18n/index.ts'
import { NO_FIELD_ERRORS, revealFormError, toFormError } from '../../courses/utils/format.ts'
import {
  useSendSmtpTestMutation,
  useSmtpSettingsQuery,
  useUpdateSmtpSettingsMutation,
} from './hooks.ts'
import { SettingsFormFooter } from './SettingsFormFooter.tsx'
import { SettingsNotice, SettingsPage, SettingsPending } from './SettingsPage.tsx'
import type { SettingsNoticeState } from './SettingsPage.tsx'
import {
  canTestSmtp,
  isSmtpDraftDirty,
  isSmtpEncryption,
  SMTP_FAILURE_KEYS,
  smtpDraftOf,
  smtpRequestOf,
  withEncryption,
} from './settingsLogic.ts'
import type { SmtpDraft } from './settingsLogic.ts'
import type { SmtpEncryption, SmtpSettings } from './types.ts'

const FORM_ID = 'smtp-settings-form'

const ENCRYPTION_KEYS: Readonly<
  Record<SmtpEncryption, { readonly label: TranslationKey; readonly hint: TranslationKey }>
> = {
  starttls: {
    label: 'admin.smtp.encryptionStarttls',
    hint: 'admin.smtp.encryptionStarttlsHint',
  },
  tls: { label: 'admin.smtp.encryptionTls', hint: 'admin.smtp.encryptionTlsHint' },
  none: { label: 'admin.smtp.encryptionNone', hint: 'admin.smtp.encryptionNoneHint' },
}

function FormGroup({ title, children }: { readonly title: string; readonly children: ReactNode }) {
  return (
    <section className="space-y-4 border-t border-border pt-6">
      <h2 className="font-display text-lg font-medium tracking-tight text-foreground">{title}</h2>
      {children}
    </section>
  )
}

interface PasswordFieldProps {
  readonly draft: SmtpDraft
  readonly hasPassword: boolean
  readonly error: string | undefined
  readonly change: (changes: Partial<SmtpDraft>) => void
}

/** The stored password never comes back from the server: only that there is one. */
function PasswordField({ draft, hasPassword, error, change }: PasswordFieldProps) {
  const { t } = useI18n()

  if (draft.passwordAction !== 'replace') {
    const isRemoving = draft.passwordAction === 'clear'
    return (
      <div className="space-y-1.5">
        <p className="text-sm font-medium text-foreground">{t('admin.smtp.password')}</p>
        <div className="flex min-h-9 flex-wrap items-center gap-x-3 gap-y-1">
          <StatusIndicator
            label={isRemoving ? t('admin.smtp.passwordRemoving') : t('admin.smtp.passwordStored')}
            tone={isRemoving ? 'warning' : 'success'}
          />
          {isRemoving ? (
            <Button size="sm" variant="ghost" onClick={() => change({ passwordAction: 'keep' })}>
              {t('admin.smtp.passwordKeep')}
            </Button>
          ) : (
            <span className="inline-flex items-center gap-1">
              <Button
                size="sm"
                variant="secondary"
                onClick={() => change({ passwordAction: 'replace' })}
              >
                {t('admin.smtp.passwordChange')}
              </Button>
              <Button
                size="sm"
                variant="ghost-danger"
                onClick={() => change({ passwordAction: 'clear' })}
              >
                {t('admin.smtp.passwordRemove')}
              </Button>
            </span>
          )}
        </div>
      </div>
    )
  }

  return (
    <div className="space-y-1.5">
      <PasswordInput
        label={t('admin.smtp.password')}
        name="smtp_password"
        value={draft.password}
        onChange={(event) => change({ password: event.target.value })}
        showLabel={t('auth.showPassword')}
        hideLabel={t('auth.hidePassword')}
        hint={t('admin.smtp.passwordHint')}
        error={error}
        // Keeps browsers from filling in the administrator's own password.
        autoComplete="new-password"
        autoFocus={hasPassword}
      />
      {hasPassword && (
        <Button
          size="sm"
          variant="ghost"
          onClick={() => change({ passwordAction: 'keep', password: '' })}
        >
          {t('admin.smtp.passwordKeep')}
        </Button>
      )}
    </div>
  )
}

/** Sends with the stored settings, so it waits until the form is saved. */
function TestEmailPanel({
  settings,
  isDirty,
}: {
  readonly settings: SmtpSettings
  readonly isDirty: boolean
}) {
  const { t, locale } = useI18n()
  const ownEmail = useAuthStore((state) => state.user?.email ?? '')
  const test = useSendSmtpTestMutation()
  const [to, setTo] = useState(ownEmail)
  const [error, setError] = useState<{ readonly message: string; readonly field?: string } | null>(
    null,
  )

  const blocked = !canTestSmtp(settings)
    ? t('admin.smtp.testNeedsServer')
    : isDirty
      ? t('admin.smtp.testSaveFirst')
      : null

  const submit = async (event: FormEvent<HTMLFormElement>): Promise<void> => {
    event.preventDefault()
    setError(null)
    try {
      await test.mutateAsync(to.trim())
    } catch (cause: unknown) {
      const parsed = toFormError(
        cause,
        {},
        { smtp_not_configured: t('admin.smtp.testNeedsServer') },
        locale,
      )
      setError({ message: parsed.message, field: parsed.fields['to_email'] })
    }
  }

  const result = test.data
  return (
    <aside
      aria-labelledby="smtp-test-heading"
      className="space-y-4 rounded-md border border-border bg-surface p-6 shadow-card lg:col-span-5"
    >
      <div className="space-y-0.5">
        <h2
          id="smtp-test-heading"
          className="font-display text-lg font-medium tracking-tight text-foreground"
        >
          {t('admin.smtp.testTitle')}
        </h2>
        <p className="text-xs text-text-muted">{t('admin.smtp.testHint')}</p>
      </div>

      <form onSubmit={(event) => void submit(event)} className="space-y-4" noValidate>
        <Input
          label={t('admin.smtp.testTo')}
          name="to_email"
          type="email"
          value={to}
          onChange={(event) => setTo(event.target.value)}
          placeholder={t('users.create.emailPlaceholder')}
          error={error?.field}
          autoComplete="email"
          spellCheck={false}
          required
        />
        <Button
          type="submit"
          variant="secondary"
          loading={test.isPending}
          disabled={blocked !== null || to.trim() === ''}
        >
          <Send className="h-4 w-4" aria-hidden="true" />
          <span>{test.isPending ? t('admin.smtp.testSending') : t('admin.smtp.testSubmit')}</span>
        </Button>
        {blocked !== null && <p className="text-xs text-text-muted">{blocked}</p>}
      </form>

      <div aria-live="polite" className="text-sm">
        {error !== null && error.field === undefined && (
          <p className="text-danger">{error.message}</p>
        )}
        {result?.success === true && (
          <p className="break-words border-t border-border pt-4 text-foreground">
            {t('admin.smtp.testSuccess', { email: test.variables ?? '' })}
          </p>
        )}
        {result?.success === false && (
          <div className="space-y-2 border-t border-border pt-4">
            <p className="font-medium text-danger">{t('admin.smtp.testFailedTitle')}</p>
            <p className="text-foreground">
              {result.reason !== undefined
                ? t(SMTP_FAILURE_KEYS[result.reason])
                : t('admin.smtp.testError')}
            </p>
            {result.server_reply !== undefined && result.server_reply !== '' && (
              <div className="space-y-0.5">
                <p className="text-xs text-text-muted">{t('admin.smtp.testServerReply')}</p>
                <p translate="no" className="break-words font-mono text-xs text-foreground">
                  {result.server_reply}
                </p>
              </div>
            )}
          </div>
        )}
      </div>
    </aside>
  )
}

function SmtpSettingsForm({ settings }: { readonly settings: SmtpSettings }) {
  const { t, locale } = useI18n()
  const save = useUpdateSmtpSettingsMutation()
  const [edited, setEdited] = useState<SmtpDraft | null>(null)
  const [notice, setNotice] = useState<SettingsNoticeState | null>(null)
  const [fields, setFields] = useState<Readonly<Record<string, string>>>(NO_FIELD_ERRORS)

  const draft = edited ?? smtpDraftOf(settings)
  const isDirty = isSmtpDraftDirty(draft, settings)
  const guard = useUnsavedChangesGuard(isDirty)

  const change = (changes: Partial<SmtpDraft>): void => {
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
    setFields(NO_FIELD_ERRORS)
    try {
      await save.mutateAsync(smtpRequestOf(draft))
      setEdited(null)
      setNotice({ tone: 'success' })
    } catch (cause: unknown) {
      const error = toFormError(cause, { 500: t('admin.smtp.saveError') }, {}, locale)
      setNotice({ tone: 'danger', message: error.message })
      setFields(error.fields)
      revealFormError(FORM_ID)
    }
  }

  return (
    <div className="grid grid-cols-1 gap-8 lg:grid-cols-12 lg:items-start">
      <form
        id={FORM_ID}
        onSubmit={(event) => void submit(event)}
        className="space-y-6 rounded-md border border-border bg-surface p-6 shadow-card lg:col-span-7"
        noValidate
      >
        <SettingsNotice notice={notice} savedText={t('admin.smtp.saved')} />

        <Checkbox
          label={t('admin.smtp.enabled')}
          hint={t('admin.smtp.enabledHint')}
          name="enabled"
          checked={draft.enabled}
          onChange={(event) => change({ enabled: event.target.checked })}
        />

        <FormGroup title={t('admin.smtp.serverHeading')}>
          <div className="grid gap-4 sm:grid-cols-[1fr_7rem]">
            <Input
              label={t('admin.smtp.host')}
              name="host"
              value={draft.host}
              onChange={(event) => change({ host: event.target.value })}
              placeholder={t('admin.smtp.hostPlaceholder')}
              error={fields['host']}
              autoComplete="off"
              autoCapitalize="none"
              spellCheck={false}
              required={draft.enabled}
            />
            <Input
              label={t('admin.smtp.port')}
              name="port"
              inputMode="numeric"
              value={draft.port}
              onChange={(event) => change({ port: event.target.value })}
              error={fields['port']}
              autoComplete="off"
              mono
              required
            />
          </div>
          <Select
            label={t('admin.smtp.encryption')}
            name="encryption"
            value={draft.encryption}
            options={(['starttls', 'tls', 'none'] as const).map((value) => ({
              value,
              label: t(ENCRYPTION_KEYS[value].label),
            }))}
            onChange={(event) => {
              const encryption = event.target.value
              if (isSmtpEncryption(encryption)) {
                change(withEncryption(draft, encryption))
              }
            }}
            hint={t(ENCRYPTION_KEYS[draft.encryption].hint)}
            error={fields['encryption']}
          />
        </FormGroup>

        <FormGroup title={t('admin.smtp.signInHeading')}>
          <Input
            label={t('admin.smtp.username')}
            name="smtp_username"
            value={draft.username}
            onChange={(event) => change({ username: event.target.value })}
            hint={t('admin.smtp.usernameHint')}
            error={fields['username']}
            autoComplete="off"
            autoCapitalize="none"
            spellCheck={false}
          />
          <PasswordField
            draft={draft}
            hasPassword={settings.has_password}
            error={fields['password']}
            change={change}
          />
        </FormGroup>

        <FormGroup title={t('admin.smtp.senderHeading')}>
          <Input
            label={t('admin.smtp.fromName')}
            name="from_name"
            value={draft.fromName}
            onChange={(event) => change({ fromName: event.target.value })}
            placeholder={t('admin.smtp.fromNamePlaceholder')}
            hint={t('admin.smtp.fromNameHint')}
            error={fields['from_name']}
            autoComplete="off"
          />
          <Input
            label={t('admin.smtp.fromAddress')}
            name="from_address"
            type="email"
            value={draft.fromAddress}
            onChange={(event) => change({ fromAddress: event.target.value })}
            placeholder={t('admin.smtp.fromAddressPlaceholder')}
            error={fields['from_address']}
            autoComplete="off"
            spellCheck={false}
            required={draft.enabled}
          />
        </FormGroup>

        <SettingsFormFooter
          isDirty={isDirty}
          isSaving={save.isPending}
          updatedAt={settings.updated_at}
          onCancel={cancel}
        />
      </form>

      <TestEmailPanel settings={settings} isDirty={isDirty} />
      <UnsavedChangesDialog
        open={guard.isConfirming}
        onStay={guard.stay}
        onDiscard={guard.discard}
      />
    </div>
  )
}

/** Site Administration -> General -> Email (SMTP): /admin/general/smtp */
export function SmtpSettingsPage() {
  const { t } = useI18n()
  const query = useSmtpSettingsQuery()

  return (
    <SettingsPage title={t('admin.navSmtp')} description={t('admin.page.smtp.description')}>
      {query.data !== undefined ? (
        <SmtpSettingsForm settings={query.data} />
      ) : (
        <SettingsPending
          isError={query.isError}
          isFetching={query.isFetching}
          loadingText={t('admin.smtp.loading')}
          errorText={t('admin.smtp.loadError')}
          onRetry={() => void query.refetch()}
        />
      )}
    </SettingsPage>
  )
}
