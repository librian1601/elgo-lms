import {
  Check,
  Download,
  ImagePlus,
  Moon,
  RotateCcw,
  Save,
  Sun,
  Trash2,
  Upload,
} from 'lucide-react'
import { useEffect, useMemo, useRef, useState } from 'react'
import type { ChangeEvent, FormEvent } from 'react'
import { DEFAULT_BRAND_ICON_SRC } from '../../../components/layout/BrandLogo.tsx'
import { Button, Dialog, Input, StatusIndicator, cn } from '../../../components/ui/index.ts'
import { useI18n } from '../../../core/i18n/index.ts'
import type { TranslationKey, TranslationParams } from '../../../core/i18n/index.ts'
import { ExtensionSlot } from '../../../core/plugins/index.ts'
import {
  DEFAULT_THEME_CONFIG,
  FONT_PRESET_TOKENS,
  RADIUS_PRESET_TOKENS,
  ensureFontPresetLoaded,
  isHexColor,
  isSafeThemeLogoUrl,
  normalizeHex,
  parseImportedThemeJson,
  resolveThemeLogoUrl,
  themeConfigToDraft,
  useTheme,
} from '../../../core/theme/index.ts'
import type {
  ThemeDraft,
  ThemeFontPreset,
  ThemeMode,
  ThemePalette,
  ThemeRadiusPreset,
} from '../../../core/theme/index.ts'
import { extractProblemError } from '../../iam/utils/formatters.ts'
import { ColorTokenInput } from '../components/ColorTokenInput.tsx'
import { ContrastAuditPanel } from '../components/ContrastAuditPanel.tsx'
import { ThemeLivePreview } from '../components/ThemeLivePreview.tsx'
import {
  CURATED_THEME_PRESETS,
  FONT_PRESET_OPTIONS,
  PALETTE_FIELD_META,
  RADIUS_PRESET_OPTIONS,
  pickLocalizedText,
} from '../data/themePresets.ts'
import type { CuratedThemePreset, PaletteColorKey } from '../data/themePresets.ts'
import { useThemeMutations } from '../hooks/useThemeMutations.ts'

const MAX_LOGO_BYTES = 2 * 1024 * 1024
const MAX_IMPORT_BYTES = 256 * 1024
const ALLOWED_LOGO_TYPES = new Set(['image/png', 'image/jpeg', 'image/webp'])

function palettesEqual(a: ThemePalette, b: ThemePalette): boolean {
  return (
    normalizeHex(a.primary) === normalizeHex(b.primary) &&
    normalizeHex(a.primary_hover) === normalizeHex(b.primary_hover) &&
    normalizeHex(a.accent) === normalizeHex(b.accent) &&
    normalizeHex(a.bg) === normalizeHex(b.bg) &&
    normalizeHex(a.surface) === normalizeHex(b.surface)
  )
}

function draftsEqual(a: ThemeDraft, b: ThemeDraft): boolean {
  return (
    a.institution_name.trim() === b.institution_name.trim() &&
    (a.institution_tagline ?? '').trim() === (b.institution_tagline ?? '').trim() &&
    (a.logo_url ?? '').trim() === (b.logo_url ?? '').trim() &&
    a.radius_preset === b.radius_preset &&
    a.font_preset === b.font_preset &&
    palettesEqual(a.light, b.light) &&
    palettesEqual(a.dark, b.dark)
  )
}

function validateDraftClient(
  draft: ThemeDraft,
  t: (key: TranslationKey, params?: TranslationParams) => string,
): Record<string, string> {
  const errors: Record<string, string> = {}
  const name = draft.institution_name.trim()
  if (name.length === 0) {
    errors['institution_name'] = t('theme.validationNameRequired')
  } else if (name.length > 80) {
    errors['institution_name'] = t('theme.validationNameMax')
  }

  const tagline = (draft.institution_tagline ?? '').trim()
  if (tagline.length > 160) {
    errors['institution_tagline'] = t('theme.validationTaglineMax')
  }

  const logo = (draft.logo_url ?? '').trim()
  if (logo.length > 0 && !isSafeThemeLogoUrl(logo)) {
    errors['logo_url'] = t('theme.validationLogoUrl')
  }

  const checkPalette = (prefix: 'light' | 'dark', pal: ThemePalette): void => {
    for (const meta of PALETTE_FIELD_META) {
      if (!isHexColor(pal[meta.key])) {
        errors[`${prefix}.${meta.key}`] = t('theme.validationHex')
      }
    }
  }
  checkPalette('light', draft.light)
  checkPalette('dark', draft.dark)

  return errors
}

interface NoticeState {
  readonly tone: 'success' | 'danger' | 'info'
  readonly message: string
}

export function ThemeCustomizerPage() {
  const { theme, mode: activeAppMode } = useTheme()
  const { locale, t, formatDate } = useI18n()
  const { save, reset, uploadLogo } = useThemeMutations()

  const savedDraft = useMemo(() => themeConfigToDraft(theme), [theme])
  const [editedDraft, setEditedDraft] = useState<ThemeDraft | null>(null)
  const [paletteEditorMode, setPaletteEditorMode] = useState<ThemeMode>(activeAppMode)
  const [previewMode, setPreviewMode] = useState<ThemeMode>(activeAppMode)
  const [resetDialogOpen, setResetDialogOpen] = useState(false)
  const [notice, setNotice] = useState<NoticeState | null>(null)
  const [fieldErrors, setFieldErrors] = useState<Readonly<Record<string, string>>>({})
  const [logoPreviewFailed, setLogoPreviewFailed] = useState<string | null>(null)

  const formRef = useRef<HTMLFormElement>(null)
  const logoFileInputRef = useRef<HTMLInputElement>(null)
  const importFileInputRef = useRef<HTMLInputElement>(null)

  const draft = editedDraft ?? savedDraft
  const isDirty = editedDraft !== null && !draftsEqual(editedDraft, savedDraft)
  const isBusy = save.isPending || reset.isPending || uploadLogo.isPending

  // Preload curated specimen fonts once when opening the Studio so all 3
  // typography cards and the live preview display genuine web fonts.
  useEffect(() => {
    for (const option of FONT_PRESET_OPTIONS) {
      ensureFontPresetLoaded(option.value)
    }
  }, [])

  // Warn before closing or refreshing the tab when unsaved edits exist.
  useEffect(() => {
    if (!isDirty) {
      return
    }
    const handleBeforeUnload = (event: BeforeUnloadEvent): void => {
      event.preventDefault()
    }
    window.addEventListener('beforeunload', handleBeforeUnload)
    return () => {
      window.removeEventListener('beforeunload', handleBeforeUnload)
    }
  }, [isDirty])

  const updateDraft = (updater: (current: ThemeDraft) => ThemeDraft): void => {
    setEditedDraft((current) => updater(current ?? savedDraft))
    setNotice(null)
  }

  const clearFieldError = (field: string): void => {
    setFieldErrors((current) => {
      if (!(field in current)) {
        return current
      }
      const next = { ...current }
      delete next[field]
      return next
    })
  }

  const handlePaletteColorChange = (key: PaletteColorKey, value: string): void => {
    updateDraft((current) => ({
      ...current,
      [paletteEditorMode]: {
        ...current[paletteEditorMode],
        [key]: value,
      },
    }))
    clearFieldError(`${paletteEditorMode}.${key}`)
  }

  const handleApplyPreset = (preset: CuratedThemePreset): void => {
    updateDraft((current) => ({
      ...current,
      radius_preset: preset.radius_preset,
      font_preset: preset.font_preset,
      light: { ...preset.light },
      dark: { ...preset.dark },
    }))
    setFieldErrors({})
    setNotice({
      tone: 'info',
      message: t('theme.presetLoaded', { name: preset.name }),
    })
  }

  const handleSelectPaletteEditorMode = (nextMode: ThemeMode): void => {
    setPaletteEditorMode(nextMode)
    setPreviewMode(nextMode)
  }

  const handleUploadLogoFile = async (event: ChangeEvent<HTMLInputElement>): Promise<void> => {
    const file = event.target.files?.[0] ?? null
    event.target.value = ''
    if (file === null) {
      return
    }
    if (!ALLOWED_LOGO_TYPES.has(file.type)) {
      setFieldErrors((current) => ({
        ...current,
        logo_url: t('theme.logoInvalidType'),
      }))
      return
    }
    if (file.size > MAX_LOGO_BYTES) {
      setFieldErrors((current) => ({
        ...current,
        logo_url: t('theme.logoTooLarge'),
      }))
      return
    }

    clearFieldError('logo_url')
    setNotice(null)
    try {
      const uploaded = await uploadLogo.mutateAsync(file)
      updateDraft((current) => ({
        ...current,
        logo_url: uploaded.logo_url,
      }))
      setNotice({
        tone: 'info',
        message: t('theme.logoUploaded'),
      })
    } catch (error: unknown) {
      const parsed = extractProblemError(error, t('theme.logoUploadError'))
      setFieldErrors((current) => ({
        ...current,
        logo_url: parsed.details['file'] ?? parsed.message,
      }))
    }
  }

  const handleExportJson = (): void => {
    const exportPayload: ThemeDraft = {
      institution_name: draft.institution_name.trim() || DEFAULT_THEME_CONFIG.institution_name,
      ...(draft.institution_tagline && draft.institution_tagline.trim().length > 0
        ? { institution_tagline: draft.institution_tagline.trim() }
        : {}),
      ...(draft.logo_url && draft.logo_url.trim().length > 0
        ? { logo_url: draft.logo_url.trim() }
        : {}),
      radius_preset: draft.radius_preset,
      font_preset: draft.font_preset,
      light: { ...draft.light },
      dark: { ...draft.dark },
    }
    const blob = new Blob([`${JSON.stringify(exportPayload, null, 2)}\n`], {
      type: 'application/json',
    })
    const url = URL.createObjectURL(blob)
    const link = document.createElement('a')
    link.href = url
    link.download = 'theme.json'
    document.body.appendChild(link)
    link.click()
    link.remove()
    URL.revokeObjectURL(url)
    setNotice({ tone: 'info', message: t('theme.exportSuccess') })
  }

  const handleImportJson = async (event: ChangeEvent<HTMLInputElement>): Promise<void> => {
    const file = event.target.files?.[0] ?? null
    event.target.value = ''
    if (file === null) {
      return
    }
    if (file.size > MAX_IMPORT_BYTES) {
      setNotice({ tone: 'danger', message: t('theme.importTooLarge') })
      return
    }

    try {
      const text = await file.text()
      const parsed: unknown = JSON.parse(text)
      const result = parseImportedThemeJson(parsed)
      if (!result.ok) {
        setNotice({ tone: 'danger', message: result.error })
        return
      }
      setEditedDraft(result.draft)
      setFieldErrors({})
      setNotice({
        tone: 'info',
        message: t('theme.importSuccess'),
      })
    } catch {
      setNotice({
        tone: 'danger',
        message: t('theme.importInvalid'),
      })
    }
  }

  const handleSave = async (event: FormEvent<HTMLFormElement>): Promise<void> => {
    event.preventDefault()
    const clientErrors = validateDraftClient(draft, t)
    if (Object.keys(clientErrors).length > 0) {
      setFieldErrors(clientErrors)
      setNotice({
        tone: 'danger',
        message: t('theme.validationCheckFields'),
      })
      window.requestAnimationFrame(() => {
        formRef.current?.querySelector<HTMLElement>('[aria-invalid="true"]')?.focus()
      })
      return
    }

    setFieldErrors({})
    setNotice(null)

    const payload: ThemeDraft = {
      institution_name: draft.institution_name.trim(),
      institution_tagline: (draft.institution_tagline ?? '').trim(),
      logo_url: (draft.logo_url ?? '').trim(),
      radius_preset: draft.radius_preset,
      font_preset: draft.font_preset,
      light: {
        primary: normalizeHex(draft.light.primary),
        primary_hover: normalizeHex(draft.light.primary_hover),
        accent: normalizeHex(draft.light.accent),
        bg: normalizeHex(draft.light.bg),
        surface: normalizeHex(draft.light.surface),
      },
      dark: {
        primary: normalizeHex(draft.dark.primary),
        primary_hover: normalizeHex(draft.dark.primary_hover),
        accent: normalizeHex(draft.dark.accent),
        bg: normalizeHex(draft.dark.bg),
        surface: normalizeHex(draft.dark.surface),
      },
    }

    try {
      await save.mutateAsync(payload)
      setEditedDraft(null)
      setNotice({
        tone: 'success',
        message: t('theme.savedSuccess'),
      })
    } catch (error: unknown) {
      const parsed = extractProblemError(error, t('theme.saveError'))
      setFieldErrors(parsed.details)
      const detailSummary = Object.values(parsed.details).at(0)
      setNotice({
        tone: 'danger',
        message:
          detailSummary !== undefined
            ? t('theme.validationRejected', { detail: detailSummary })
            : parsed.message,
      })
    }
  }

  const handleCancel = (): void => {
    setEditedDraft(null)
    setFieldErrors({})
    setNotice(null)
  }

  const handleConfirmReset = async (): Promise<void> => {
    setNotice(null)
    setFieldErrors({})
    try {
      await reset.mutateAsync()
      setEditedDraft(null)
      setResetDialogOpen(false)
      setNotice({
        tone: 'success',
        message: t('theme.resetSuccess'),
      })
    } catch (error: unknown) {
      const parsed = extractProblemError(error, t('theme.resetError'))
      setResetDialogOpen(false)
      setNotice({ tone: 'danger', message: parsed.message })
    }
  }

  const activePalette = draft[paletteEditorMode]
  const defaultPaletteForEditor = DEFAULT_THEME_CONFIG[paletteEditorMode]
  const resolvedLogoPreview = resolveThemeLogoUrl(draft.logo_url)
  const showLogoThumb =
    resolvedLogoPreview !== null && logoPreviewFailed !== resolvedLogoPreview

  const previewSlotContext = useMemo(
    () => ({
      institutionName: draft.institution_name,
      fontPreset: draft.font_preset,
      radiusPreset: draft.radius_preset,
      previewMode,
    }),
    [draft.font_preset, draft.institution_name, draft.radius_preset, previewMode],
  )

  return (
    <div className="space-y-6">
      {/* Editorial studio header */}
      <header className="flex flex-col justify-between gap-4 border-b border-border pb-5 sm:flex-row sm:items-end">
        <div className="space-y-1">
          <h1 className="font-display text-2xl font-medium tracking-tight text-foreground sm:text-3xl">
            {t('theme.title')}
          </h1>
          <p className="max-w-2xl text-sm text-text-muted">{t('theme.subtitle')}</p>
        </div>

        <div className="flex flex-wrap items-center gap-2">
          <input
            ref={importFileInputRef}
            type="file"
            accept="application/json,.json"
            aria-label={t('theme.importJsonAria')}
            onChange={(event) => {
              void handleImportJson(event)
            }}
            className="sr-only"
          />

          <Button
            type="button"
            variant="secondary"
            size="sm"
            onClick={() => importFileInputRef.current?.click()}
            disabled={isBusy}
          >
            <Upload className="h-3.5 w-3.5" aria-hidden="true" />
            <span>{t('theme.importJson')}</span>
          </Button>

          <Button
            type="button"
            variant="secondary"
            size="sm"
            onClick={handleExportJson}
            disabled={isBusy}
          >
            <Download className="h-3.5 w-3.5" aria-hidden="true" />
            <span>{t('theme.exportJson')}</span>
          </Button>

          <Button
            type="button"
            variant="ghost-danger"
            size="sm"
            onClick={() => setResetDialogOpen(true)}
            disabled={isBusy || (theme.is_default && !isDirty)}
          >
            <RotateCcw className="h-3.5 w-3.5" aria-hidden="true" />
            <span>{t('theme.resetDefault')}</span>
          </Button>
        </div>
      </header>

      {/* Feedback banner */}
      {notice !== null && (
        <div
          role={notice.tone === 'danger' ? 'alert' : 'status'}
          aria-live="polite"
          className={cn(
            'rounded-sm border px-4 py-3 text-sm',
            notice.tone === 'success' && 'border-success bg-success-soft text-success-foreground',
            notice.tone === 'danger' && 'border-danger bg-danger-soft text-danger-foreground',
            notice.tone === 'info' && 'border-border bg-surface-muted text-foreground',
          )}
        >
          {notice.message}
        </div>
      )}

      {/* Two-column editorial workbench */}
      <div className="grid grid-cols-1 gap-10 lg:grid-cols-12 lg:items-start">
        <form
          ref={formRef}
          onSubmit={(event) => {
            void handleSave(event)
          }}
          noValidate
          className="space-y-8 lg:col-span-7"
        >
          {/* 1. Institution identity */}
          <section aria-labelledby="section-identity" className="space-y-4">
            <div className="space-y-0.5">
              <h2
                id="section-identity"
                className="font-display text-lg font-medium tracking-tight text-foreground"
              >
                {t('theme.sectionIdentity')}
              </h2>
              <p className="text-xs text-text-muted">{t('theme.sectionIdentityHint')}</p>
            </div>

            <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
              <Input
                label={t('theme.portalNameLabel')}
                name="institution_name"
                type="text"
                value={draft.institution_name}
                maxLength={80}
                autoComplete="off"
                placeholder={t('theme.portalNamePlaceholder')}
                error={fieldErrors['institution_name']}
                required
                onChange={(event) => {
                  const value = event.target.value
                  updateDraft((current) => ({ ...current, institution_name: value }))
                  clearFieldError('institution_name')
                }}
              />

              <Input
                label={t('theme.taglineLabel')}
                name="institution_tagline"
                type="text"
                value={draft.institution_tagline ?? ''}
                maxLength={160}
                autoComplete="off"
                placeholder={t('theme.taglinePlaceholder')}
                error={fieldErrors['institution_tagline']}
                onChange={(event) => {
                  const value = event.target.value
                  updateDraft((current) => ({ ...current, institution_tagline: value }))
                  clearFieldError('institution_tagline')
                }}
              />
            </div>

            <div className="space-y-3 pt-1">
              <div className="flex flex-wrap items-center justify-between gap-3">
                <div className="flex items-center gap-3">
                  <div className="flex h-11 w-11 shrink-0 items-center justify-center overflow-hidden rounded-sm border border-border bg-surface p-1">
                    {showLogoThumb ? (
                      <img
                        src={resolvedLogoPreview}
                        alt={t('theme.logoPreviewAlt')}
                        width={36}
                        height={36}
                        onError={() => setLogoPreviewFailed(resolvedLogoPreview)}
                        className="h-9 w-9 object-contain"
                      />
                    ) : (
                      <img
                        src={DEFAULT_BRAND_ICON_SRC}
                        alt={t('theme.logoFallback')}
                        width={36}
                        height={36}
                        className="h-9 w-9 object-contain"
                      />
                    )}
                  </div>
                  <div className="space-y-0.5">
                    <p className="text-sm font-medium text-foreground">{t('theme.logoTitle')}</p>
                    <p className="text-xs text-text-muted">{t('theme.logoHint')}</p>
                  </div>
                </div>

                <div className="flex items-center gap-2">
                  <input
                    ref={logoFileInputRef}
                    type="file"
                    accept="image/png,image/jpeg,image/webp"
                    aria-label={t('theme.uploadLogoAria')}
                    onChange={(event) => {
                      void handleUploadLogoFile(event)
                    }}
                    className="sr-only"
                  />
                  <Button
                    type="button"
                    variant="secondary"
                    size="sm"
                    loading={uploadLogo.isPending}
                    onClick={() => logoFileInputRef.current?.click()}
                    disabled={isBusy}
                  >
                    <ImagePlus className="h-3.5 w-3.5" aria-hidden="true" />
                    <span>
                      {uploadLogo.isPending ? t('theme.uploadingLogo') : t('theme.uploadLogo')}
                    </span>
                  </Button>
                  {(draft.logo_url ?? '').trim().length > 0 && (
                    <Button
                      type="button"
                      variant="ghost-danger"
                      size="sm"
                      disabled={isBusy}
                      onClick={() => {
                        updateDraft((current) => ({ ...current, logo_url: '' }))
                        clearFieldError('logo_url')
                      }}
                    >
                      <Trash2 className="h-3.5 w-3.5" aria-hidden="true" />
                      <span>{t('common.delete')}</span>
                    </Button>
                  )}
                </div>
              </div>

              <Input
                label={t('theme.logoUrlLabel')}
                name="logo_url"
                type="url"
                value={draft.logo_url ?? ''}
                autoComplete="off"
                spellCheck={false}
                placeholder={t('theme.logoUrlPlaceholder')}
                hint={t('theme.logoUrlHint')}
                error={fieldErrors['logo_url']}
                onChange={(event) => {
                  const value = event.target.value
                  updateDraft((current) => ({ ...current, logo_url: value }))
                  clearFieldError('logo_url')
                }}
              />
            </div>
          </section>

          {/* 2. Curated academic presets */}
          <section
            aria-labelledby="section-presets"
            className="space-y-4 border-t border-border pt-7"
          >
            <div className="space-y-0.5">
              <h2
                id="section-presets"
                className="font-display text-lg font-medium tracking-tight text-foreground"
              >
                {t('theme.sectionPresets')}
              </h2>
              <p className="text-xs text-text-muted">{t('theme.sectionPresetsHint')}</p>
            </div>

            <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
              {CURATED_THEME_PRESETS.map((preset) => {
                const isSelected =
                  palettesEqual(draft.light, preset.light) &&
                  palettesEqual(draft.dark, preset.dark)
                const previewColors = paletteEditorMode === 'dark' ? preset.dark : preset.light

                return (
                  <button
                    key={preset.id}
                    type="button"
                    aria-pressed={isSelected}
                    onClick={() => handleApplyPreset(preset)}
                    className={cn(
                      'group flex cursor-pointer flex-col gap-2.5 rounded-sm border bg-surface p-3.5 text-start transition-colors',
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
                      aria-hidden="true"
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
          </section>

          {/* 3. Light & Dark colors */}
          <section
            aria-labelledby="section-colors"
            className="space-y-4 border-t border-border pt-7"
          >
            <div className="flex flex-wrap items-end justify-between gap-3">
              <div className="space-y-0.5">
                <h2
                  id="section-colors"
                  className="font-display text-lg font-medium tracking-tight text-foreground"
                >
                  {t('theme.sectionColors')}
                </h2>
                <p className="text-xs text-text-muted">{t('theme.sectionColorsHint')}</p>
              </div>

              <div
                role="tablist"
                aria-label={t('theme.colorModeTablistAria')}
                className="inline-flex rounded-sm border border-border bg-surface p-0.5"
              >
                <button
                  type="button"
                  role="tab"
                  aria-selected={paletteEditorMode === 'light'}
                  onClick={() => handleSelectPaletteEditorMode('light')}
                  className={cn(
                    'inline-flex cursor-pointer items-center gap-1.5 rounded-sm px-3 py-1 text-xs font-medium transition-colors',
                    'focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-primary',
                    paletteEditorMode === 'light'
                      ? 'bg-surface-muted text-foreground'
                      : 'text-text-muted hover:text-foreground',
                  )}
                >
                  <Sun className="h-3.5 w-3.5" aria-hidden="true" />
                  <span>{t('theme.modeLight')}</span>
                </button>
                <button
                  type="button"
                  role="tab"
                  aria-selected={paletteEditorMode === 'dark'}
                  onClick={() => handleSelectPaletteEditorMode('dark')}
                  className={cn(
                    'inline-flex cursor-pointer items-center gap-1.5 rounded-sm px-3 py-1 text-xs font-medium transition-colors',
                    'focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-primary',
                    paletteEditorMode === 'dark'
                      ? 'bg-surface-muted text-foreground'
                      : 'text-text-muted hover:text-foreground',
                  )}
                >
                  <Moon className="h-3.5 w-3.5" aria-hidden="true" />
                  <span>{t('theme.modeDark')}</span>
                </button>
              </div>
            </div>

            <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
              {PALETTE_FIELD_META.map((field) => (
                <ColorTokenInput
                  key={`${paletteEditorMode}-${field.key}`}
                  label={pickLocalizedText(field.label, locale)}
                  tokenName={field.tokenName}
                  hint={pickLocalizedText(field.hint, locale)}
                  name={`${paletteEditorMode}.${field.key}`}
                  value={activePalette[field.key]}
                  fallbackHex={defaultPaletteForEditor[field.key]}
                  error={fieldErrors[`${paletteEditorMode}.${field.key}`]}
                  onChange={(nextHex) => handlePaletteColorChange(field.key, nextHex)}
                />
              ))}
            </div>

            <ContrastAuditPanel palette={activePalette} mode={paletteEditorMode} />
          </section>

          {/* 4. Typography & corner geometry */}
          <section
            aria-labelledby="section-type-radius"
            className="space-y-6 border-t border-border pt-7"
          >
            <div className="space-y-3">
              <div className="space-y-0.5">
                <h2
                  id="section-type-radius"
                  className="font-display text-lg font-medium tracking-tight text-foreground"
                >
                  {t('theme.sectionTypography')}
                </h2>
                <p className="text-xs text-text-muted">{t('theme.sectionTypographyHint')}</p>
              </div>

              <div role="radiogroup" aria-label={t('theme.typographyGroupAria')} className="space-y-2.5">
                {FONT_PRESET_OPTIONS.map((option) => {
                  const selected = draft.font_preset === option.value
                  const tokens = FONT_PRESET_TOKENS[option.value]
                  return (
                    <button
                      key={option.value}
                      type="button"
                      role="radio"
                      aria-checked={selected}
                      onClick={() => {
                        updateDraft((current) => ({
                          ...current,
                          font_preset: option.value satisfies ThemeFontPreset,
                        }))
                        clearFieldError('font_preset')
                      }}
                      className={cn(
                        'flex w-full cursor-pointer items-start justify-between gap-4 rounded-sm border bg-surface px-4 py-3.5 text-start transition-colors',
                        'focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-primary',
                        selected
                          ? 'border-primary bg-surface-muted'
                          : 'border-border hover:bg-surface-muted',
                      )}
                    >
                      <div className="min-w-0 space-y-1">
                        <div className="flex flex-wrap items-baseline gap-2">
                          <span
                            className="text-base font-medium text-foreground"
                            style={{ fontFamily: tokens['--font-display'] }}
                          >
                            {option.label}
                          </span>
                          <span className="text-xs text-text-muted">{option.pairing}</span>
                        </div>
                        <p
                          className="text-xs text-text-muted"
                          style={{ fontFamily: tokens['--font-sans'] }}
                        >
                          {pickLocalizedText(option.summary, locale)}
                        </p>
                      </div>

                      <span
                        aria-hidden="true"
                        className="shrink-0 text-xl leading-none font-medium text-foreground"
                        style={{ fontFamily: tokens['--font-display'] }}
                      >
                        Aa
                      </span>
                    </button>
                  )
                })}
              </div>
              {fieldErrors['font_preset'] !== undefined && (
                <p role="alert" className="text-xs text-danger">
                  {fieldErrors['font_preset']}
                </p>
              )}
            </div>

            <div className="space-y-3">
              <div className="space-y-0.5">
                <h3 className="text-sm font-medium text-foreground">{t('theme.sectionRadius')}</h3>
                <p className="text-xs text-text-muted">{t('theme.sectionRadiusHint')}</p>
              </div>

              <div
                role="radiogroup"
                aria-label={t('theme.radiusGroupAria')}
                className="grid grid-cols-1 gap-3 sm:grid-cols-3"
              >
                {RADIUS_PRESET_OPTIONS.map((option) => {
                  const selected = draft.radius_preset === option.value
                  const radiusToken = RADIUS_PRESET_TOKENS[option.value]['--radius-md']
                  return (
                    <button
                      key={option.value}
                      type="button"
                      role="radio"
                      aria-checked={selected}
                      onClick={() => {
                        updateDraft((current) => ({
                          ...current,
                          radius_preset: option.value satisfies ThemeRadiusPreset,
                        }))
                        clearFieldError('radius_preset')
                      }}
                      className={cn(
                        'flex cursor-pointer flex-col gap-2 rounded-sm border bg-surface p-3.5 text-start transition-colors',
                        'focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-primary',
                        selected
                          ? 'border-primary bg-surface-muted'
                          : 'border-border hover:bg-surface-muted',
                      )}
                    >
                      <div className="flex items-center justify-between gap-2">
                        <span
                          aria-hidden="true"
                          className="h-6 w-6 border-2 border-primary bg-surface"
                          style={{ borderRadius: radiusToken }}
                        />
                        <span className="font-mono text-xs tabular-nums text-text-muted">
                          {option.scaleLabel}
                        </span>
                      </div>
                      <div>
                        <p className="text-sm font-medium text-foreground">{option.label}</p>
                        <p className="text-xs text-text-muted">
                          {pickLocalizedText(option.description, locale)}
                        </p>
                      </div>
                    </button>
                  )
                })}
              </div>
              {fieldErrors['radius_preset'] !== undefined && (
                <p role="alert" className="text-xs text-danger">
                  {fieldErrors['radius_preset']}
                </p>
              )}
            </div>
          </section>

          {/* Grounded save bar */}
          <div className="flex flex-wrap items-center justify-between gap-3 border-t border-border pt-5">
            <div className="space-y-0.5 text-xs text-text-muted">
              {isDirty ? (
                <StatusIndicator label={t('theme.statusUnsaved')} tone="warning" variant="quiet" />
              ) : theme.is_default ? (
                <StatusIndicator label={t('theme.statusDefault')} tone="neutral" variant="quiet" />
              ) : (
                <StatusIndicator
                  label={t('theme.statusSaved', {
                    date: formatDate(theme.updated_at, {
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
              )}
            </div>

            <div className="flex items-center gap-2">
              <Button
                type="button"
                variant="secondary"
                disabled={!isDirty || isBusy}
                onClick={handleCancel}
              >
                {t('common.cancel')}
              </Button>
              <Button
                type="submit"
                variant="primary"
                loading={save.isPending}
                disabled={!isDirty || isBusy}
              >
                <Save className="h-4 w-4" aria-hidden="true" />
                <span>{save.isPending ? t('common.saving') : t('common.saveChanges')}</span>
              </Button>
            </div>
          </div>
        </form>

        {/* Right column: sticky isolated live preview */}
        <aside
          aria-label={t('theme.livePreviewAsideAria')}
          className="space-y-5 lg:sticky lg:top-20 lg:col-span-5"
        >
          <ThemeLivePreview
            draft={draft}
            previewMode={previewMode}
            onChangePreviewMode={setPreviewMode}
          />

          <ExtensionSlot
            name="admin.theme.preview"
            context={previewSlotContext}
            className="border-t border-border pt-4"
          />
        </aside>
      </div>

      {/* Reset confirmation dialog */}
      <Dialog
        open={resetDialogOpen}
        onClose={() => setResetDialogOpen(false)}
        title={t('theme.resetDialogTitle')}
        description={t('theme.resetDialogDesc')}
        size="sm"
        preventClose={reset.isPending}
        footer={
          <>
            <Button
              type="button"
              variant="secondary"
              onClick={() => setResetDialogOpen(false)}
              disabled={reset.isPending}
            >
              {t('common.cancel')}
            </Button>
            <Button
              type="button"
              variant="danger"
              loading={reset.isPending}
              onClick={() => {
                void handleConfirmReset()
              }}
            >
              {reset.isPending ? t('theme.resetting') : t('theme.resetConfirm')}
            </Button>
          </>
        }
      >
        <p className="text-sm text-text-muted">
          {t('theme.resetDialogHintPrefix')}{' '}
          <strong className="font-medium text-foreground">{t('theme.exportJson')}</strong>{' '}
          {t('theme.resetDialogHintSuffix')}
        </p>
      </Dialog>
    </div>
  )
}
