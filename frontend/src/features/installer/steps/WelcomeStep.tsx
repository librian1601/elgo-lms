import type { FormEvent } from 'react'
import { Button, Input, RadioGroup } from '../../../components/ui/index.ts'
import type { RadioOption } from '../../../components/ui/index.ts'
import { getLocaleDescriptor, useI18n } from '../../../core/i18n/index.ts'
import type { SiteLocale } from '../types.ts'

export interface WelcomeStepProps {
  readonly supportedLocales: readonly SiteLocale[]
  readonly locale: SiteLocale
  readonly token: string
  readonly isVerifying: boolean
  readonly errorMessage: string | null
  readonly fieldError?: string
  readonly onLocaleChange: (locale: SiteLocale) => void
  readonly onTokenChange: (token: string) => void
  readonly onSubmit: () => void
}

export function WelcomeStep({
  supportedLocales,
  locale,
  token,
  isVerifying,
  errorMessage,
  fieldError,
  onLocaleChange,
  onTokenChange,
  onSubmit,
}: WelcomeStepProps) {
  const { t } = useI18n()

  const localeOptions: readonly RadioOption<SiteLocale>[] = supportedLocales.map((code) => {
    const descriptor = getLocaleDescriptor(code)
    return {
      value: code,
      label: descriptor.nativeName,
      hint: descriptor.shortCode,
    }
  })

  const handleSubmit = (event: FormEvent<HTMLFormElement>): void => {
    event.preventDefault()
    onSubmit()
  }

  return (
    <form onSubmit={handleSubmit} noValidate>
      <div className="space-y-6 px-6 py-6 sm:px-8 sm:py-7">
        <div className="space-y-2">
          <RadioGroup
            legend={t('install.welcome.languageLegend')}
            name="install-locale"
            value={locale}
            options={localeOptions}
            onChange={onLocaleChange}
          />
          <p className="text-xs leading-relaxed text-text-muted">
            {t('install.welcome.languageHint')}
          </p>
        </div>

        <div className="space-y-4 border-t border-border pt-6">
          {errorMessage !== null && (
            <div
              role="alert"
              className="rounded-sm border border-danger bg-danger-soft px-3.5 py-2.5 text-sm text-danger-foreground"
            >
              {errorMessage}
            </div>
          )}

          <Input
            label={t('install.welcome.tokenLabel')}
            name="setup_token"
            type="password"
            mono
            value={token}
            onChange={(event) => onTokenChange(event.target.value)}
            hint={t('install.welcome.tokenHint')}
            error={fieldError}
            autoComplete="off"
            spellCheck={false}
            required
            autoFocus
          />

          <p className="text-xs text-text-muted">{t('install.welcome.restartNote')}</p>
        </div>
      </div>

      <div className="flex items-center justify-end border-t border-border bg-surface-muted/40 px-6 py-4 sm:px-8">
        <Button type="submit" variant="primary" loading={isVerifying}>
          {isVerifying ? t('install.welcome.verifying') : t('install.welcome.verify')}
        </Button>
      </div>
    </form>
  )
}
