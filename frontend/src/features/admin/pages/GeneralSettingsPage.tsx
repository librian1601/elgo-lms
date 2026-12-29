import { useMutation, useQueryClient } from '@tanstack/react-query'
import { ArrowRight, CalendarDays, Check, Globe, Info, Save } from 'lucide-react'
import { useState } from 'react'
import type { FormEvent } from 'react'
import { Link } from 'react-router'
import type {
  AcademicTermSettings,
  PatchAdminSiteSettingsRequest,
  SiteLocale,
  SiteSettings,
} from '../../../api/types.ts'
import { Button, Input, StatusIndicator, buttonClassName, cn } from '../../../components/ui/index.ts'
import {
  patchAdminSiteSettings,
  siteSettingsQueryKey,
  useI18n,
} from '../../../core/i18n/index.ts'
import { extractProblemError } from '../../iam/utils/formatters.ts'
import { LANGUAGES_ROUTE } from '../utils/routes.ts'

// The success notice is translated when it renders, so it appears in the
// language that was just saved rather than the one it replaced.
type NoticeState =
  | { readonly tone: 'success' }
  | { readonly tone: 'danger'; readonly message: string }

interface TermDraft {
  readonly name: string
  readonly startDate: string
  readonly endDate: string
  readonly isActive: boolean
  readonly isVisible: boolean
}

function termToDraft(term: AcademicTermSettings): TermDraft {
  return {
    name: term.name,
    startDate: term.start_date ?? '',
    endDate: term.end_date ?? '',
    isActive: term.is_active,
    isVisible: term.is_visible,
  }
}

function isTermDraftEqual(a: TermDraft, b: TermDraft): boolean {
  return (
    a.name.trim() === b.name.trim() &&
    a.startDate === b.startDate &&
    a.endDate === b.endDate &&
    a.isActive === b.isActive &&
    a.isVisible === b.isVisible
  )
}

/** General & Language tab of Site Administration: Institution Language + Academic Term. */
export function GeneralSettingsPage() {
  const { siteSettings, applySiteSettings, t, formatDate } = useI18n()
  const queryClient = useQueryClient()

  const [editedLocale, setEditedLocale] = useState<SiteLocale | null>(null)
  const [editedTerm, setEditedTerm] = useState<TermDraft | null>(null)
  const [fieldError, setFieldError] = useState<{
    readonly name?: string
    readonly endDate?: string
  }>({})
  const [notice, setNotice] = useState<NoticeState | null>(null)

  const saveMutation = useMutation<SiteSettings, Error, PatchAdminSiteSettingsRequest>({
    mutationFn: patchAdminSiteSettings,
    onSuccess: async (saved) => {
      await applySiteSettings(saved)
      await queryClient.invalidateQueries({ queryKey: siteSettingsQueryKey })
    },
  })

  const serverTermDraft = termToDraft(siteSettings.academic_term)
  const currentTerm = editedTerm ?? serverTermDraft
  const selectedLocale = editedLocale ?? siteSettings.default_locale

  const isLocaleDirty = editedLocale !== null && editedLocale !== siteSettings.default_locale
  const isTermDirty = editedTerm !== null && !isTermDraftEqual(editedTerm, serverTermDraft)
  const isDirty = isLocaleDirty || isTermDirty

  const updateTermField = (patch: Partial<TermDraft>): void => {
    setEditedTerm((current) => ({ ...(current ?? serverTermDraft), ...patch }))
    setFieldError({})
    setNotice(null)
  }

  const handleSave = async (event: FormEvent<HTMLFormElement>): Promise<void> => {
    event.preventDefault()
    setNotice(null)
    setFieldError({})

    const trimmedName = currentTerm.name.trim()
    if (trimmedName.length > 120) {
      setFieldError({ name: t('admin.term.nameTooLongError') })
      return
    }
    if (
      currentTerm.startDate !== '' &&
      currentTerm.endDate !== '' &&
      currentTerm.endDate < currentTerm.startDate
    ) {
      setFieldError({ endDate: t('admin.term.dateOrderError') })
      return
    }

    const payload: PatchAdminSiteSettingsRequest = {
      ...(isLocaleDirty ? { default_locale: selectedLocale } : {}),
      ...(isTermDirty
        ? {
            academic_term: {
              name: trimmedName,
              start_date: currentTerm.startDate !== '' ? currentTerm.startDate : null,
              end_date: currentTerm.endDate !== '' ? currentTerm.endDate : null,
              is_active: currentTerm.isActive,
              is_visible: currentTerm.isVisible,
            },
          }
        : {}),
    }

    try {
      await saveMutation.mutateAsync(payload)
      setEditedLocale(null)
      setEditedTerm(null)
      setNotice({ tone: 'success' })
    } catch (error: unknown) {
      const parsed = extractProblemError(error, t('admin.general.saveError'))
      setNotice({ tone: 'danger', message: parsed.message })
    }
  }

  const handleCancel = (): void => {
    setEditedLocale(null)
    setEditedTerm(null)
    setFieldError({})
    setNotice(null)
  }

  return (
    <div className="space-y-6">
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
          {notice.tone === 'success' ? t('admin.general.savedNotice') : notice.message}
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
          {/* Institution language */}
          <section aria-labelledby="site-locale-heading" className="space-y-3">
            <div className="space-y-0.5">
              <h2
                id="site-locale-heading"
                className="font-display text-lg font-medium tracking-tight text-foreground"
              >
                {t('admin.general.defaultLocaleTitle')}
              </h2>
              <p className="text-xs text-text-muted">{t('admin.general.defaultLocaleHint')}</p>
            </div>

            <div
              role="radiogroup"
              aria-label={t('admin.general.defaultLocaleGroupAria')}
              aria-describedby="site-locale-scope"
              className="grid grid-cols-1 gap-3 sm:grid-cols-2"
            >
              {siteSettings.supported_locales.map((item) => {
                const selected = selectedLocale === item.code
                return (
                  <button
                    key={item.code}
                    type="button"
                    role="radio"
                    aria-checked={selected}
                    onClick={() => {
                      setEditedLocale(item.code)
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
                      <p className="text-sm font-medium text-foreground" lang={item.code}>
                        {item.native_name}
                      </p>
                      <p className="text-xs text-text-muted">
                        <span translate="no" className="font-mono">
                          {item.code}
                        </span>{' '}
                        ·{' '}
                        {item.dir === 'rtl'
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

          {/* Dynamic Academic Term */}
          <section
            aria-labelledby="site-term-heading"
            className="space-y-4 border-t border-border pt-6"
          >
            <div className="flex items-start gap-2.5">
              <CalendarDays className="mt-0.5 h-4 w-4 shrink-0 text-accent" aria-hidden="true" />
              <div className="space-y-0.5">
                <h2
                  id="site-term-heading"
                  className="font-display text-lg font-medium tracking-tight text-foreground"
                >
                  {t('admin.term.title')}
                </h2>
                <p className="text-xs text-text-muted">{t('admin.term.hint')}</p>
              </div>
            </div>

            <div className="space-y-4">
              <Input
                id="academic-term-name"
                label={t('admin.term.nameLabel')}
                placeholder={t('admin.term.namePlaceholder')}
                hint={t('admin.term.nameHint')}
                maxLength={120}
                value={currentTerm.name}
                error={fieldError.name}
                onChange={(event) => updateTermField({ name: event.target.value })}
              />

              <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
                <Input
                  id="academic-term-start"
                  type="date"
                  label={t('admin.term.startDateLabel')}
                  value={currentTerm.startDate}
                  onChange={(event) => updateTermField({ startDate: event.target.value })}
                />
                <Input
                  id="academic-term-end"
                  type="date"
                  label={t('admin.term.endDateLabel')}
                  value={currentTerm.endDate}
                  error={fieldError.endDate}
                  onChange={(event) => updateTermField({ endDate: event.target.value })}
                />
              </div>

              <div className="space-y-3 pt-1">
                <label className="flex cursor-pointer items-start gap-3">
                  <input
                    type="checkbox"
                    checked={currentTerm.isActive}
                    onChange={(event) => updateTermField({ isActive: event.target.checked })}
                    className="mt-0.5 h-4 w-4 rounded-xs border-border accent-primary"
                  />
                  <span className="min-w-0 space-y-0.5">
                    <span className="block text-sm font-medium text-foreground">
                      {t('admin.term.activeLabel')}
                    </span>
                    <span className="block text-xs text-text-muted">
                      {t('admin.term.activeHint')}
                    </span>
                  </span>
                </label>

                <label className="flex cursor-pointer items-start gap-3">
                  <input
                    type="checkbox"
                    checked={currentTerm.isVisible}
                    onChange={(event) => updateTermField({ isVisible: event.target.checked })}
                    className="mt-0.5 h-4 w-4 rounded-xs border-border accent-primary"
                  />
                  <span className="min-w-0 space-y-0.5">
                    <span className="block text-sm font-medium text-foreground">
                      {t('admin.term.visibleLabel')}
                    </span>
                    <span className="block text-xs text-text-muted">
                      {t('admin.term.visibleHint')}
                    </span>
                  </span>
                </label>
              </div>
            </div>
          </section>

          {/* Global scope */}
          <p
            id="site-locale-scope"
            className="flex items-start gap-2.5 border-t border-border pt-6 text-sm text-text-muted"
          >
            <Info className="mt-0.5 h-4 w-4 shrink-0 text-primary" aria-hidden="true" />
            <span>{t('admin.general.scopeNotice')}</span>
          </p>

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
            {siteSettings.supported_locales.map((item) => {
              const isActive = siteSettings.default_locale === item.code
              return (
                <li
                  key={item.code}
                  className="flex items-center justify-between gap-3 py-3 first:pt-3 last:pb-0"
                >
                  <div className="min-w-0">
                    <p className="text-sm font-medium text-foreground" lang={item.code}>
                      {item.native_name}
                    </p>
                    <p className="text-xs text-text-muted">
                      <span translate="no" className="font-mono">
                        {item.bcp47}
                      </span>{' '}
                      ·{' '}
                      {item.dir === 'rtl'
                        ? t('admin.general.directionRtl')
                        : t('admin.general.directionLtr')}
                    </p>
                  </div>
                  {isActive && (
                    <span className="shrink-0 rounded-sm bg-accent-soft px-2 py-0.5 text-xs font-medium text-accent-foreground">
                      {t('admin.general.defaultBadge')}
                    </span>
                  )}
                </li>
              )
            })}
          </ul>

          <div className="border-t border-border pt-4">
            <Link
              to={LANGUAGES_ROUTE}
              className={buttonClassName('secondary', 'sm', 'w-full justify-between')}
            >
              <span>{t('admin.general.manageLanguagesLink')}</span>
              <ArrowRight className="h-3.5 w-3.5" aria-hidden="true" />
            </Link>
          </div>
        </aside>
      </div>
    </div>
  )
}
