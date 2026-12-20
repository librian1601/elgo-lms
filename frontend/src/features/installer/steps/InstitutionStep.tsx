import { Check, Trash2 } from 'lucide-react'
import { useCallback, useState } from 'react'
import type { FormEvent } from 'react'
import { Button, cn, FileInput, Input } from '../../../components/ui/index.ts'
import { useI18n } from '../../../core/i18n/index.ts'
import { useTheme } from '../../../core/theme/index.ts'
import { pickLocalizedText } from '../../theme/data/themePresets.ts'
import {
  formatFileSize,
  INSTALLER_THEME_PRESETS,
  MAX_INSTITUTION_NAME_LENGTH,
  validateLogoFile,
} from '../draft.ts'
import type { InstitutionDraft } from '../draft.ts'

export interface InstitutionStepProps {
  readonly institution: InstitutionDraft
  readonly fieldErrors: Readonly<Record<string, string>>
  readonly onChange: (changes: Partial<Omit<InstitutionDraft, 'logo'>>) => void
  readonly onLogoChange: (logo: File | null, error: string | null) => void
  readonly onBack: () => void
  readonly onNext: () => void
}

export function InstitutionStep({
  institution,
  fieldErrors,
  onChange,
  onLogoChange,
  onBack,
  onNext,
}: InstitutionStepProps) {
  const { locale, t } = useI18n()
  const { mode } = useTheme()
  const [fileInputKey, setFileInputKey] = useState(0)

  const logoImgRef = useCallback(
    (node: HTMLImageElement | null) => {
      if (node === null || institution.logo === null) {
        return
      }
      const objectUrl = URL.createObjectURL(institution.logo)
      node.src = objectUrl
      return () => {
        node.removeAttribute('src')
        URL.revokeObjectURL(objectUrl)
      }
    },
    [institution.logo],
  )

  const handleFileChange = (file: File | null): void => {
    if (file === null) {
      onLogoChange(null, null)
      return
    }
    const validationError = validateLogoFile(file, t)
    if (validationError !== null) {
      onLogoChange(null, validationError)
      setFileInputKey((count) => count + 1)
      return
    }
    onLogoChange(file, null)
  }

  const handleRemoveLogo = (): void => {
    onLogoChange(null, null)
    setFileInputKey((count) => count + 1)
  }

  const handleSubmit = (event: FormEvent<HTMLFormElement>): void => {
    event.preventDefault()
    onNext()
  }

  return (
    <form onSubmit={handleSubmit} noValidate>
      <div className="space-y-7 px-6 py-6 sm:px-8 sm:py-7">
        {/* Identity fields */}
        <div className="space-y-4">
          <Input
            label={t('install.institution.name')}
            name="institution.name"
            value={institution.name}
            onChange={(event) => onChange({ name: event.target.value })}
            placeholder={t('install.institution.namePlaceholder')}
            maxLength={MAX_INSTITUTION_NAME_LENGTH}
            error={fieldErrors['institution.name']}
            autoComplete="organization"
            required
            autoFocus
          />

          <Input
            label={t('install.institution.appUrl')}
            name="institution.app_url"
            type="url"
            mono
            value={institution.appUrl}
            onChange={(event) => onChange({ appUrl: event.target.value })}
            hint={t('install.institution.appUrlHint')}
            error={fieldErrors['institution.app_url']}
            autoComplete="url"
            spellCheck={false}
          />
        </div>

        {/* Optional logo upload */}
        <div className="space-y-3 border-t border-border pt-6">
          <FileInput
            key={fileInputKey}
            label={t('install.institution.logo')}
            name="logo"
            accept="image/png,image/jpeg,image/webp"
            hint={t('install.institution.logoHint')}
            error={fieldErrors['logo']}
            onFileChange={handleFileChange}
          />

          {institution.logo !== null && (
            <div className="flex flex-wrap items-center justify-between gap-3 border-t border-border pt-3">
              <div className="flex min-w-0 items-center gap-3">
                <div className="flex h-12 w-12 shrink-0 items-center justify-center overflow-hidden rounded-sm border border-border bg-surface p-1">
                  <img
                    ref={logoImgRef}
                    alt={t('install.institution.logoPreview')}
                    className="h-10 w-10 object-contain"
                  />
                </div>
                <div className="min-w-0">
                  <p className="truncate text-sm font-medium text-foreground">
                    {institution.logo.name}
                  </p>
                  <p className="font-mono text-xs text-text-muted tabular-nums">
                    {formatFileSize(institution.logo.size)}
                  </p>
                </div>
              </div>

              <Button
                type="button"
                variant="ghost-danger"
                size="sm"
                onClick={handleRemoveLogo}
              >
                <Trash2 className="h-3.5 w-3.5" aria-hidden="true" />
                <span>{t('install.institution.logoRemove')}</span>
              </Button>
            </div>
          )}
        </div>

        {/* Curated theme preset picker */}
        <fieldset className="space-y-3 border-t border-border pt-6">
          <div className="space-y-0.5">
            <legend className="text-sm font-medium text-foreground">
              {t('install.institution.presetLegend')}
            </legend>
            <p className="text-xs text-text-muted">{t('install.institution.presetHint')}</p>
          </div>

          <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
            {INSTALLER_THEME_PRESETS.map(({ presetId, preset }) => {
              const isSelected = institution.presetId === presetId
              const previewColors = mode === 'dark' ? preset.dark : preset.light

              return (
                <button
                  key={presetId}
                  type="button"
                  aria-pressed={isSelected}
                  onClick={() => onChange({ presetId })}
                  className={cn(
                    'flex cursor-pointer flex-col gap-2.5 rounded-sm border bg-surface p-3.5 text-start transition-colors',
                    'focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-primary',
                    isSelected
                      ? 'border-primary bg-surface-muted'
                      : 'border-border hover:bg-surface-muted',
                  )}
                >
                  <div className="flex w-full items-center justify-between gap-2">
                    <span className="text-sm font-medium text-foreground">{preset.name}</span>
                    {isSelected && (
                      <Check className="h-4 w-4 shrink-0 text-primary" aria-hidden="true" />
                    )}
                  </div>

                  <div
                    role="img"
                    aria-label={t('install.institution.paletteAria', { name: preset.name })}
                    className="grid h-4 w-full grid-cols-4 overflow-hidden rounded-sm border border-border"
                  >
                    <span style={{ backgroundColor: previewColors.bg }} />
                    <span style={{ backgroundColor: previewColors.surface }} />
                    <span style={{ backgroundColor: previewColors.primary }} />
                    <span style={{ backgroundColor: previewColors.accent }} />
                  </div>

                  <p className="text-xs leading-relaxed text-text-muted">
                    {pickLocalizedText(preset.description, locale)}
                  </p>
                </button>
              )
            })}
          </div>
        </fieldset>
      </div>

      <div className="flex items-center justify-between gap-3 border-t border-border bg-surface-muted/40 px-6 py-4 sm:px-8">
        <Button type="button" variant="ghost" onClick={onBack}>
          {t('install.back')}
        </Button>
        <Button type="submit" variant="primary">
          {t('install.next')}
        </Button>
      </div>
    </form>
  )
}
