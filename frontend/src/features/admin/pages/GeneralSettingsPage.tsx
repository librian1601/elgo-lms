import { useMutation } from '@tanstack/react-query'
import { Check, Globe, Save } from 'lucide-react'
import { useState } from 'react'
import type { FormEvent } from 'react'
import type { SiteLocale, SiteSettings, UpdateSiteSettingsRequest } from '../../../api/types.ts'
import { Button, Checkbox, StatusIndicator, cn } from '../../../components/ui/index.ts'
import {
  LOCALE_DESCRIPTORS,
  getLocaleDirection,
  updateSiteSettings,
  useI18n,
} from '../../../core/i18n/index.ts'
import { extractProblemError } from '../../iam/utils/formatters.ts'

interface DraftSiteSettings {
  readonly default_locale: SiteLocale
  readonly allow_user_locale_override: boolean
}

interface NoticeState {
  readonly tone: 'success' | 'danger'
  readonly message: string
}

export function GeneralSettingsPage() {
  const { siteSettings, syncSiteSettings, t, formatDate } = useI18n()

  const [editedDraft, setEditedDraft] = useState<DraftSiteSettings | null>(null)
  const [notice, setNotice] = useState<NoticeState | null>(null)

  const saveMutation = useMutation<SiteSettings, Error, UpdateSiteSettingsRequest>({
    mutationFn: updateSiteSettings,
    onSuccess: (saved) => {
      syncSiteSettings(saved)
    },
  })

  const savedDraft: DraftSiteSettings = {
    default_locale: siteSettings.default_locale,
    allow_user_locale_override: siteSettings.allow_user_locale_override,
  }

  const draft = editedDraft ?? savedDraft
  const isDirty =
    editedDraft !== null &&
    (editedDraft.default_locale !== savedDraft.default_locale ||
      editedDraft.allow_user_locale_override !== savedDraft.allow_user_locale_override)

  const handleSave = async (event: FormEvent<HTMLFormElement>): Promise<void> => {
    event.preventDefault()
    setNotice(null)

    // Always submit the complete payload so the server never treats omitted booleans as false.
    const payload: UpdateSiteSettingsRequest = {
      default_locale: draft.default_locale,
      allow_user_locale_override: draft.allow_user_locale_override,
    }

    try {
      await saveMutation.mutateAsync(payload)
      setEditedDraft(null)
      setNotice({
        tone: 'success',
        message: t('admin.general.savedNotice'),
      })
    } catch (error: unknown) {
      const parsed = extractProblemError(error, t('admin.general.saveError'))
      setNotice({
        tone: 'danger',
        message: parsed.message,
      })
    }
  }

  const handleCancel = (): void => {
    setEditedDraft(null)
    setNotice(null)
  }

  return (
    <div className="space-y-6">
      <header className="space-y-1 border-b border-border pb-5">
        <h1 className="font-display text-2xl font-medium tracking-tight text-foreground sm:text-3xl">
          {t('admin.general.title')}
        </h1>
        <p className="max-w-2xl text-sm text-text-muted">{t('admin.general.subtitle')}</p>
      </header>

      {notice !== null && (
        <div
          role={notice.tone === 'danger' ? 'alert' : 'status'}
          aria-live="polite"
          className={cn(
            'rounded-sm border px-4 py-3 text-sm',
            notice.tone === 'success' && 'border-success bg-success-soft text-success-foreground',
            notice.tone === 'danger' && 'border-danger bg-danger-soft text-danger-foreground',
          )}
        >
          {notice.message}
        </div>
      )}

      <div className="grid grid-cols-1 gap-8 lg:grid-cols-12 lg:items-start">
        <form
          onSubmit={(event) => {
            void handleSave(event)
          }}
          noValidate
          className="space-y-7 rounded-md border border-border bg-surface p-6 shadow-card lg:col-span-7"
        >
          {/* Default institution locale */}
          <section aria-labelledby="default-locale-heading" className="space-y-3">
            <div className="space-y-0.5">
              <h2
                id="default-locale-heading"
                className="font-display text-lg font-medium tracking-tight text-foreground"
              >
                {t('admin.general.defaultLocaleTitle')}
              </h2>
              <p className="text-xs text-text-muted">{t('admin.general.defaultLocaleHint')}</p>
            </div>

            <div
              role="radiogroup"
              aria-label={t('admin.general.defaultLocaleGroupAria')}
              className="grid grid-cols-1 gap-3 sm:grid-cols-2"
            >
              {siteSettings.supported_locales.map((code) => {
                const descriptor = LOCALE_DESCRIPTORS[code]
                const selected = draft.default_locale === code
                const direction = getLocaleDirection(code)
                return (
                  <button
                    key={code}
                    type="button"
                    role="radio"
                    aria-checked={selected}
                    onClick={() => {
                      setEditedDraft({ ...draft, default_locale: code })
                      setNotice(null)
                    }}
                    className={cn(
                      'flex cursor-pointer items-start justify-between gap-3 rounded-sm border px-4 py-3.5 text-start transition-colors',
                      'focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-primary',
                      selected
                        ? 'border-primary bg-surface-muted'
                        : 'border-border bg-surface hover:bg-surface-muted',
                    )}
                  >
                    <div className="min-w-0 space-y-0.5">
                      <p className="text-sm font-medium text-foreground">{descriptor.nativeName}</p>
                      <p className="text-xs text-text-muted">
                        <span translate="no" className="font-mono">
                          {descriptor.code}
                        </span>{' '}
                        ·{' '}
                        {direction === 'rtl'
                          ? t('admin.general.directionRtl')
                          : t('admin.general.directionLtr')}
                      </p>
                    </div>
                    {selected && (
                      <Check className="mt-0.5 h-4 w-4 shrink-0 text-primary" aria-hidden="true" />
                    )}
                  </button>
                )
              })}
            </div>
          </section>

          {/* User override toggle */}
          <section
            aria-labelledby="locale-override-heading"
            className="space-y-3 border-t border-border pt-6"
          >
            <h2
              id="locale-override-heading"
              className="font-display text-lg font-medium tracking-tight text-foreground"
            >
              {t('admin.general.overrideSectionTitle')}
            </h2>

            <Checkbox
              label={t('admin.general.allowOverrideLabel')}
              hint={t('admin.general.allowOverrideHint')}
              checked={draft.allow_user_locale_override}
              onChange={(event) => {
                setEditedDraft({
                  ...draft,
                  allow_user_locale_override: event.target.checked,
                })
                setNotice(null)
              }}
            />
          </section>

          {/* Footer action bar */}
          <div className="flex flex-wrap items-center justify-between gap-3 border-t border-border pt-5">
            <div className="text-xs text-text-muted">
              {isDirty ? (
                <StatusIndicator
                  label={t('admin.general.statusUnsaved')}
                  tone="warning"
                  variant="quiet"
                />
              ) : siteSettings.updated_at !== undefined ? (
                <StatusIndicator
                  label={t('admin.general.statusSaved', {
                    date: formatDate(siteSettings.updated_at, {
                      day: 'numeric',
                      month: 'short',
                      year: 'numeric',
                      hour: '2-digit',
                      minute: '2-digit',
                    }),
                  })}
                  tone="success"
                  variant="quiet"
                />
              ) : (
                <StatusIndicator
                  label={t('admin.general.statusDefaults')}
                  tone="neutral"
                  variant="quiet"
                />
              )}
            </div>

            <div className="flex items-center gap-2">
              <Button
                type="button"
                variant="secondary"
                disabled={!isDirty || saveMutation.isPending}
                onClick={handleCancel}
              >
                {t('common.cancel')}
              </Button>
              <Button
                type="submit"
                variant="primary"
                loading={saveMutation.isPending}
                disabled={!isDirty || saveMutation.isPending}
              >
                <Save className="h-4 w-4" aria-hidden="true" />
                <span>
                  {saveMutation.isPending ? t('common.saving') : t('common.saveChanges')}
                </span>
              </Button>
            </div>
          </div>
        </form>

        {/* Supported locales summary */}
        <aside
          aria-labelledby="supported-locales-heading"
          className="space-y-4 rounded-md border border-border bg-surface p-6 shadow-card lg:col-span-5"
        >
          <div className="flex items-start gap-3">
            <span
              aria-hidden="true"
              className="inline-flex h-9 w-9 shrink-0 items-center justify-center rounded-sm bg-accent-soft text-accent-foreground"
            >
              <Globe className="h-4 w-4" />
            </span>
            <div className="min-w-0 space-y-0.5">
              <h2
                id="supported-locales-heading"
                className="font-display text-lg font-medium tracking-tight text-foreground"
              >
                {t('admin.general.supportedTitle')}
              </h2>
              <p className="text-xs text-text-muted">{t('admin.general.supportedHint')}</p>
            </div>
          </div>

          <ul className="divide-y divide-border border-t border-border">
            {siteSettings.supported_locales.map((code) => {
              const descriptor = LOCALE_DESCRIPTORS[code]
              const isDefault = siteSettings.default_locale === code
              const direction = getLocaleDirection(code)
              return (
                <li
                  key={code}
                  className="flex items-center justify-between gap-3 py-3 first:pt-3 last:pb-0"
                >
                  <div className="min-w-0">
                    <p className="text-sm font-medium text-foreground">{descriptor.nativeName}</p>
                    <p className="text-xs text-text-muted">
                      <span translate="no" className="font-mono">
                        {descriptor.bcp47}
                      </span>{' '}
                      ·{' '}
                      {direction === 'rtl'
                        ? t('admin.general.directionRtl')
                        : t('admin.general.directionLtr')}
                    </p>
                  </div>
                  {isDefault && (
                    <span className="shrink-0 rounded-sm bg-accent-soft px-2 py-0.5 text-xs font-medium text-accent-foreground">
                      {t('admin.general.defaultBadge')}
                    </span>
                  )}
                </li>
              )
            })}
          </ul>
        </aside>
      </div>
    </div>
  )
}
