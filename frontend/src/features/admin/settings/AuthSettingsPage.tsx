import { TriangleAlert } from 'lucide-react'
import { useState } from 'react'
import type { FormEvent } from 'react'
import { Link } from 'react-router'
import { UnsavedChangesDialog } from '../../../components/layout/UnsavedChangesDialog.tsx'
import { useUnsavedChangesGuard } from '../../../components/layout/useUnsavedChangesGuard.ts'
import { RadioGroup, Textarea } from '../../../components/ui/index.ts'
import { useHasCapability } from '../../../core/auth/index.ts'
import { useI18n } from '../../../core/i18n/index.ts'
import { NO_FIELD_ERRORS, revealFormError, toFormError } from '../../courses/utils/format.ts'
import type { RegistrationMode } from '../../iam/registration/types.ts'
import { PENDING_USERS_ROUTE } from '../../iam/utils/routes.ts'
import { SMTP_ROUTE } from '../utils/routes.ts'
import { useAuthSettingsQuery, useUpdateAuthSettingsMutation } from './hooks.ts'
import { SettingsFormFooter } from './SettingsFormFooter.tsx'
import { SettingsNotice, SettingsPage, SettingsPending } from './SettingsPage.tsx'
import type { SettingsNoticeState } from './SettingsPage.tsx'
import { isRegistrationBlocked, parseDomains } from './settingsLogic.ts'
import type { AuthSettings } from './types.ts'

const FORM_ID = 'auth-settings-form'

interface AuthDraft {
  readonly mode: RegistrationMode
  readonly domains: string
}

function draftOf(settings: AuthSettings): AuthDraft {
  return {
    mode: settings.registration_mode,
    domains: settings.allowed_email_domains.join('\n'),
  }
}

function AuthSettingsForm({ settings }: { readonly settings: AuthSettings }) {
  const { t, locale } = useI18n()
  const canReadUsers = useHasCapability('user:read')
  const save = useUpdateAuthSettingsMutation()
  const [edited, setEdited] = useState<AuthDraft | null>(null)
  const [notice, setNotice] = useState<SettingsNoticeState | null>(null)
  const [fields, setFields] = useState<Readonly<Record<string, string>>>(NO_FIELD_ERRORS)

  const draft = edited ?? draftOf(settings)
  const domains = parseDomains(draft.domains)
  const isDirty =
    draft.mode !== settings.registration_mode ||
    domains.join('\n') !== settings.allowed_email_domains.join('\n')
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
    setFields(NO_FIELD_ERRORS)
    try {
      await save.mutateAsync({ registration_mode: draft.mode, allowed_email_domains: domains })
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
          <div
            role="status"
            className="flex items-start gap-2.5 rounded-sm border border-warning bg-warning-soft px-3.5 py-2.5 text-sm text-warning-foreground"
          >
            <TriangleAlert className="mt-0.5 h-4 w-4 shrink-0" aria-hidden="true" />
            <div className="min-w-0 space-y-1">
              <p>{t('admin.auth.smtpWarning')}</p>
              <Link
                to={SMTP_ROUTE}
                className="inline-block rounded-sm font-medium underline underline-offset-4 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-primary"
              >
                {t('admin.auth.smtpLink')}
              </Link>
            </div>
          </div>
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
