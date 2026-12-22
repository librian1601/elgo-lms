import { AlertTriangle, Check, Copy, Download, FileJson, RotateCcw, Upload } from 'lucide-react'
import { useMemo, useState } from 'react'
import type { FormEvent } from 'react'
import type { LanguageImportMode, TextDirection } from '../../../api/types.ts'
import { useFormPageNavigation } from '../../../components/layout/formPageNavigation.ts'
import { FormPageLayout } from '../../../components/layout/FormPageLayout.tsx'
import type { FormPageCrumb } from '../../../components/layout/FormPageLayout.tsx'
import {
  Button,
  Checkbox,
  FileDropzone,
  Input,
  RadioGroup,
  Select,
  cn,
} from '../../../components/ui/index.ts'
import type { RadioOption } from '../../../components/ui/index.ts'
import { loadEnDictionary, useI18n } from '../../../core/i18n/index.ts'
import { idMessages } from '../../../core/i18n/locales/id.ts'
import {
  buildAiTranslationPrompt,
  buildFullExportPack,
  detectLocaleDirection,
  isBuiltinLocaleCode,
  isValidBcp47Tag,
  isValidLocaleCode,
  MAX_LANGUAGE_PACK_BYTES,
  serializeLanguagePackJson,
  validateImportedPack,
} from '../../../core/i18n/packUtils.ts'
import type { ImportedPackValidation } from '../../../core/i18n/packUtils.ts'
import { ErrorNotice } from '../../courses/components/Feedback.tsx'
import { FormSection } from '../../courses/components/FormSection.tsx'
import { extractProblemError } from '../../iam/utils/formatters.ts'
import { formatBytesCompact } from '../../quizzes/utils/questionImport.ts'
import { downloadJsonFile } from './api.ts'
import { useAdminLanguagesQuery, useUpsertLanguagePackMutation } from './hooks.ts'

const LANGUAGES_LIST_ROUTE = '/admin/languages'

interface SummaryMetric {
  readonly label: string
  readonly value: string
  readonly tone?: 'default' | 'success' | 'warning' | 'danger'
}

const METRIC_TONE: Readonly<Record<NonNullable<SummaryMetric['tone']>, string>> = {
  default: 'text-foreground',
  success: 'text-success-foreground',
  warning: 'text-warning-foreground',
  danger: 'text-danger',
}

function ValidationSummaryStrip({ metrics }: { readonly metrics: readonly SummaryMetric[] }) {
  return (
    <dl className="grid grid-cols-2 divide-y divide-border rounded-sm border border-border bg-surface sm:grid-cols-5 sm:divide-x sm:divide-y-0">
      {metrics.map((metric) => (
        <div key={metric.label} className="px-4 py-3">
          <dt className="text-xs text-text-muted">{metric.label}</dt>
          <dd
            className={cn(
              'mt-1 font-mono text-xl font-semibold tabular-nums',
              METRIC_TONE[metric.tone ?? 'default'],
            )}
          >
            {metric.value}
          </dd>
        </div>
      ))}
    </dl>
  )
}

/** Dedicated full-page JSON language pack importer: /admin/languages/import. */
export function LanguageImportPage() {
  const { t, locale, formatNumber } = useI18n()
  const navigation = useFormPageNavigation(LANGUAGES_LIST_ROUTE)
  const existingPacksQuery = useAdminLanguagesQuery()
  const upsertMutation = useUpsertLanguagePackMutation()

  const [selectedFile, setSelectedFile] = useState<File | null>(null)
  const [validation, setValidation] = useState<ImportedPackValidation | null>(null)
  const [fileError, setFileError] = useState<string | null>(null)
  const [serverError, setServerError] = useState<string | null>(null)
  const [copiedPrompt, setCopiedPrompt] = useState(false)
  const [downloadingTpl, setDownloadingTpl] = useState<'id' | 'en' | null>(null)

  const [code, setCode] = useState('')
  const [name, setName] = useState('')
  const [nativeName, setNativeName] = useState('')
  const [bcp47, setBcp47] = useState('')
  const [dir, setDir] = useState<TextDirection>('ltr')
  const [dirTouched, setDirTouched] = useState(false)
  const [mode, setMode] = useState<LanguageImportMode>('merge')
  const [isEnabled, setIsEnabled] = useState(true)
  const [skipBrokenPlaceholders, setSkipBrokenPlaceholders] = useState(true)
  const [fieldErrors, setFieldErrors] = useState<Readonly<Record<string, string>>>({})

  const existingCodes = useMemo(
    () =>
      new Set(
        (existingPacksQuery.data?.items ?? [])
          .filter((item) => !item.is_builtin)
          .map((item) => item.code),
      ),
    [existingPacksQuery.data?.items],
  )

  const breadcrumbs: readonly FormPageCrumb[] = [
    { label: t('admin.hubTitle'), to: '/admin/general' },
    { label: t('admin.languages.title'), to: LANGUAGES_LIST_ROUTE },
    { label: t('admin.languages.import.title') },
  ]

  const isDirty = selectedFile !== null || code.trim() !== '' || name.trim() !== ''

  const handleCopyPrompt = async (): Promise<void> => {
    const prompt = buildAiTranslationPrompt(locale, name.trim() || undefined)
    try {
      await navigator.clipboard.writeText(prompt)
      setCopiedPrompt(true)
      window.setTimeout(() => setCopiedPrompt(false), 2500)
    } catch {
      // Clipboard API unavailable in restricted contexts; ignore silently.
    }
  }

  const handleDownloadTemplate = async (source: 'id' | 'en'): Promise<void> => {
    setDownloadingTpl(source)
    try {
      const catalog = source === 'en' ? await loadEnDictionary() : idMessages
      const exported = buildFullExportPack(catalog, source)
      downloadJsonFile(`elgo-lang-template-${source}.json`, serializeLanguagePackJson(exported))
    } finally {
      setDownloadingTpl(null)
    }
  }

  const handleReset = (): void => {
    setSelectedFile(null)
    setValidation(null)
    setFileError(null)
    setServerError(null)
    setFieldErrors({})
    setCode('')
    setName('')
    setNativeName('')
    setBcp47('')
    setDir('ltr')
    setDirTouched(false)
    setMode('merge')
    setIsEnabled(true)
    setSkipBrokenPlaceholders(true)
  }

  const handleFilePick = async (file: File): Promise<void> => {
    setFileError(null)
    setServerError(null)
    setFieldErrors({})

    if (file.size > MAX_LANGUAGE_PACK_BYTES) {
      setSelectedFile(null)
      setValidation(null)
      setFileError(t('admin.languages.import.errTooLarge'))
      return
    }

    const rawText = await file.text()
    const parsed = validateImportedPack(rawText, idMessages, file.size)
    if (!parsed.ok) {
      setSelectedFile(null)
      setValidation(null)
      switch (parsed.fileError) {
        case 'too_large':
          setFileError(t('admin.languages.import.errTooLarge'))
          break
        case 'invalid_json':
          setFileError(t('admin.languages.import.errInvalidJson'))
          break
        case 'missing_messages':
          setFileError(t('admin.languages.import.errMissingMessages'))
          break
        case 'too_many_keys':
          setFileError(t('admin.languages.import.errTooManyKeys'))
          break
        case 'non_string_values':
          setFileError(
            t('admin.languages.import.errNonString', {
              keys: parsed.nonStringKeys.slice(0, 5).join(', '),
            }),
          )
          break
      }
      return
    }

    setSelectedFile(file)
    setValidation(parsed)

    // Pre-fill metadata from file (skipping built-in id/en codes so admin chooses a custom code).
    const nextCode = isBuiltinLocaleCode(parsed.meta.code) ? '' : parsed.meta.code
    setCode(nextCode)
    setName(isBuiltinLocaleCode(parsed.meta.code) ? '' : parsed.meta.name)
    setNativeName(isBuiltinLocaleCode(parsed.meta.code) ? '' : parsed.meta.nativeName)
    setBcp47(isBuiltinLocaleCode(parsed.meta.code) ? '' : parsed.meta.bcp47)
    setDir(parsed.meta.dir)
    setDirTouched(false)
    setMode(nextCode !== '' && existingCodes.has(nextCode) ? 'merge' : 'replace')
  }

  const handleCodeChange = (raw: string): void => {
    const normalized = raw.toLowerCase().trim()
    setCode(normalized)
    if (!dirTouched) {
      setDir(detectLocaleDirection(normalized))
    }
    if (bcp47.trim() === '' || bcp47.trim().toLowerCase() === code) {
      setBcp47(normalized)
    }
  }

  const messagesToSend = useMemo<Readonly<Record<string, string>>>(() => {
    if (validation === null || !validation.ok) {
      return {}
    }
    return skipBrokenPlaceholders ? validation.safeMessages : validation.sanitizedMessages
  }, [skipBrokenPlaceholders, validation])

  const keysToSendCount = Object.keys(messagesToSend).length

  const modeOptions: readonly RadioOption<LanguageImportMode>[] = [
    {
      value: 'merge',
      label: t('admin.languages.import.modeMerge'),
      hint: t('admin.languages.import.modeMergeHint'),
    },
    {
      value: 'replace',
      label: t('admin.languages.import.modeReplace'),
      hint: t('admin.languages.import.modeReplaceHint'),
    },
  ]

  const handleSubmit = async (event: FormEvent<HTMLFormElement>): Promise<void> => {
    event.preventDefault()
    setServerError(null)
    const nextErrors: Record<string, string> = {}

    const trimmedCode = code.trim().toLowerCase()
    if (!isValidLocaleCode(trimmedCode)) {
      nextErrors['code'] = t('admin.languages.import.errInvalidCode')
    } else if (isBuiltinLocaleCode(trimmedCode)) {
      nextErrors['code'] = t('admin.languages.import.errBuiltinCode')
    }
    if (name.trim() === '') {
      nextErrors['name'] = t('admin.languages.import.errNameRequired')
    }
    if (nativeName.trim() === '') {
      nextErrors['native_name'] = t('admin.languages.import.errNativeNameRequired')
    }
    const resolvedBcp47 = bcp47.trim() || trimmedCode
    if (!isValidBcp47Tag(resolvedBcp47)) {
      nextErrors['bcp47'] = t('admin.languages.import.errInvalidBcp47')
    }
    if (keysToSendCount === 0) {
      setServerError(t('admin.languages.import.errNoValidKeys'))
      return
    }
    setFieldErrors(nextErrors)
    if (Object.keys(nextErrors).length > 0) {
      return
    }

    try {
      await upsertMutation.mutateAsync({
        code: trimmedCode,
        body: {
          name: name.trim(),
          native_name: nativeName.trim(),
          bcp47: resolvedBcp47,
          dir,
          is_enabled: isEnabled,
          mode,
          messages: { ...messagesToSend },
        },
      })
      navigation.finish(LANGUAGES_LIST_ROUTE)
    } catch (error: unknown) {
      const parsed = extractProblemError(error, t('admin.languages.import.saveError'))
      if (Object.keys(parsed.details).length > 0) {
        setFieldErrors(parsed.details)
      }
      setServerError(parsed.message)
    }
  }

  return (
    <FormPageLayout
      title={t('admin.languages.import.title')}
      description={t('admin.languages.import.desc')}
      breadcrumbs={breadcrumbs}
      backTo={navigation.backTo}
      backLabel={t('admin.languages.import.backToList')}
      onLeave={navigation.leave}
      isDirty={isDirty}
      width="wide"
    >
      <form
        onSubmit={(event) => {
          void handleSubmit(event)
        }}
        noValidate
        className="space-y-8"
      >
        {serverError !== null && <ErrorNotice message={serverError} />}

        {/* Concise AI Workflow Guide + One-Click Copy Prompt */}
        <section
          aria-labelledby="ai-guide-heading"
          className="space-y-4 rounded-sm border border-border bg-surface-muted/50 px-5 py-4"
        >
          <div className="space-y-2">
            <h2 id="ai-guide-heading" className="text-sm font-semibold text-foreground">
              {t('admin.languages.import.guideTitle')}
            </h2>
            <ol className="list-decimal space-y-1 ps-5 text-xs leading-relaxed text-text-muted">
              <li>{t('admin.languages.import.guideStep1')}</li>
              <li>{t('admin.languages.import.guideStep2')}</li>
              <li>{t('admin.languages.import.guideStep3')}</li>
            </ol>
          </div>
          <div className="flex flex-wrap items-center gap-2 pt-1">
            <Button type="button" variant="secondary" size="sm" onClick={() => void handleCopyPrompt()}>
              {copiedPrompt ? (
                <Check className="h-3.5 w-3.5 text-success" aria-hidden="true" />
              ) : (
                <Copy className="h-3.5 w-3.5" aria-hidden="true" />
              )}
              <span>
                {copiedPrompt
                  ? t('admin.languages.import.promptCopied')
                  : t('admin.languages.import.copyPrompt')}
              </span>
            </Button>
            <Button
              type="button"
              variant="ghost"
              size="sm"
              loading={downloadingTpl === 'id'}
              disabled={downloadingTpl !== null}
              onClick={() => void handleDownloadTemplate('id')}
            >
              <Download className="h-3.5 w-3.5" aria-hidden="true" />
              <span>{t('admin.languages.import.downloadTemplateId')}</span>
            </Button>
            <Button
              type="button"
              variant="ghost"
              size="sm"
              loading={downloadingTpl === 'en'}
              disabled={downloadingTpl !== null}
              onClick={() => void handleDownloadTemplate('en')}
            >
              <Download className="h-3.5 w-3.5" aria-hidden="true" />
              <span>{t('admin.languages.import.downloadTemplateEn')}</span>
            </Button>
          </div>
        </section>

        {/* Step 1: JSON Upload */}
        <FormSection title={t('admin.languages.import.fileSection')}>
          <FileDropzone
            label={t('admin.languages.import.fileLabel')}
            prompt={t('admin.languages.import.filePrompt')}
            chooseLabel={t('admin.languages.import.fileChoose')}
            accept=".json,application/json"
            hint={t('admin.languages.import.fileHint')}
            error={fileError ?? undefined}
            disabled={upsertMutation.isPending}
            onFile={(file) => {
              void handleFilePick(file)
            }}
          />

          {selectedFile !== null && (
            <div className="flex flex-wrap items-center justify-between gap-3 rounded-sm border border-border bg-surface-muted px-3.5 py-2.5 text-sm">
              <span className="flex min-w-0 items-center gap-2 text-foreground">
                <FileJson className="h-4 w-4 shrink-0 text-primary" aria-hidden="true" />
                <span className="truncate">
                  {t('admin.languages.import.selectedFile', {
                    name: selectedFile.name,
                    size: formatBytesCompact(selectedFile.size),
                  })}
                </span>
              </span>
              <Button
                type="button"
                variant="ghost"
                size="sm"
                disabled={upsertMutation.isPending}
                onClick={handleReset}
              >
                <RotateCcw className="h-3.5 w-3.5" aria-hidden="true" />
                <span>{t('admin.languages.import.chooseAnother')}</span>
              </Button>
            </div>
          )}
        </FormSection>

        {validation !== null && validation.ok && (
          <>
            {/* Step 2: Validation Summary & Placeholder Audit */}
            <FormSection title={t('admin.languages.import.previewSection')} divided>
              <ValidationSummaryStrip
                metrics={[
                  {
                    label: t('admin.languages.import.metricCoverage'),
                    value: `${formatNumber(validation.coveragePercent)}%`,
                    tone: validation.coveragePercent >= 90 ? 'success' : 'default',
                  },
                  {
                    label: t('admin.languages.import.metricTranslated'),
                    value: formatNumber(validation.translatedCount),
                    tone: 'success',
                  },
                  {
                    label: t('admin.languages.import.metricMissing'),
                    value: formatNumber(validation.missingCount),
                    tone: validation.missingCount > 0 ? 'warning' : 'default',
                  },
                  {
                    label: t('admin.languages.import.metricUnknown'),
                    value: formatNumber(validation.unknownKeyCount),
                  },
                  {
                    label: t('admin.languages.import.metricPlaceholderErrors'),
                    value: formatNumber(validation.placeholderErrorCount),
                    tone: validation.placeholderErrorCount > 0 ? 'danger' : 'success',
                  },
                ]}
              />

              {validation.placeholderIssues.length > 0 && (
                <div className="space-y-4">
                  <div
                    role="alert"
                    className="flex items-start gap-3 rounded-sm border border-warning/50 bg-warning-soft px-4 py-3 text-sm text-warning-foreground"
                  >
                    <AlertTriangle className="mt-0.5 h-4 w-4 shrink-0" aria-hidden="true" />
                    <div className="space-y-1">
                      <p className="font-medium">
                        {t('admin.languages.import.placeholderWarningTitle', {
                          count: formatNumber(validation.placeholderIssues.length),
                        })}
                      </p>
                      <p className="text-xs leading-relaxed">
                        {t('admin.languages.import.placeholderWarningBody')}
                      </p>
                    </div>
                  </div>

                  <Checkbox
                    label={t('admin.languages.import.skipBrokenLabel')}
                    checked={skipBrokenPlaceholders}
                    onChange={(event) => setSkipBrokenPlaceholders(event.target.checked)}
                  />

                  <div className="max-h-72 overflow-auto border-y border-border">
                    <table className="w-full text-start text-xs">
                      <thead className="border-b border-border text-text-muted">
                        <tr>
                          <th scope="col" className="py-2 pe-3 text-start font-medium">
                            {t('admin.languages.import.colKey')}
                          </th>
                          <th scope="col" className="py-2 pe-3 text-start font-medium">
                            {t('admin.languages.import.colExpected')}
                          </th>
                          <th scope="col" className="py-2 pe-3 text-start font-medium">
                            {t('admin.languages.import.colFound')}
                          </th>
                          <th scope="col" className="py-2 text-start font-medium">
                            {t('admin.languages.import.colTranslation')}
                          </th>
                        </tr>
                      </thead>
                      <tbody className="divide-y divide-border">
                        {validation.placeholderIssues.map((issue) => (
                          <tr key={issue.key}>
                            <td className="py-2 pe-3 align-top font-mono text-foreground">
                              {issue.key}
                            </td>
                            <td className="py-2 pe-3 align-top font-mono text-success-foreground">
                              {issue.expected.length > 0
                                ? issue.expected.map((tok) => `{${tok}}`).join(', ')
                                : '—'}
                            </td>
                            <td className="py-2 pe-3 align-top font-mono text-danger">
                              {issue.found.length > 0
                                ? issue.found.map((tok) => `{${tok}}`).join(', ')
                                : '—'}
                            </td>
                            <td className="max-w-xs py-2 align-top wrap-anywhere text-text-muted">
                              {issue.translatedText}
                            </td>
                          </tr>
                        ))}
                      </tbody>
                    </table>
                  </div>
                </div>
              )}
            </FormSection>

            {/* Step 3: Metadata & Storage Mode */}
            <FormSection title={t('admin.languages.import.metaSection')} divided>
              <div className="grid gap-4 sm:grid-cols-2">
                <Input
                  label={t('admin.languages.import.codeLabel')}
                  name="code"
                  mono
                  required
                  value={code}
                  placeholder={t('admin.languages.import.codePlaceholder')}
                  hint={t('admin.languages.import.codeHint')}
                  error={fieldErrors['code']}
                  maxLength={8}
                  autoComplete="off"
                  spellCheck={false}
                  onChange={(event) => handleCodeChange(event.target.value)}
                />
                <Input
                  label={t('admin.languages.import.bcp47Label')}
                  name="bcp47"
                  mono
                  required
                  value={bcp47}
                  placeholder={t('admin.languages.import.bcp47Placeholder')}
                  error={fieldErrors['bcp47']}
                  maxLength={32}
                  autoComplete="off"
                  spellCheck={false}
                  onChange={(event) => setBcp47(event.target.value)}
                />
              </div>

              <div className="grid gap-4 sm:grid-cols-2">
                <Input
                  label={t('admin.languages.import.nameLabel')}
                  name="name"
                  required
                  value={name}
                  placeholder={t('admin.languages.import.namePlaceholder')}
                  error={fieldErrors['name']}
                  maxLength={100}
                  autoComplete="off"
                  onChange={(event) => setName(event.target.value)}
                />
                <Input
                  label={t('admin.languages.import.nativeNameLabel')}
                  name="native_name"
                  required
                  value={nativeName}
                  placeholder={t('admin.languages.import.nativeNamePlaceholder')}
                  error={fieldErrors['native_name']}
                  maxLength={100}
                  autoComplete="off"
                  onChange={(event) => setNativeName(event.target.value)}
                />
              </div>

              <Select
                label={t('admin.languages.import.dirLabel')}
                name="dir"
                value={dir}
                options={[
                  { value: 'ltr', label: t('admin.languages.import.dirLtr') },
                  { value: 'rtl', label: t('admin.languages.import.dirRtl') },
                ]}
                error={fieldErrors['dir']}
                className="sm:max-w-xs"
                onChange={(event) => {
                  const next = event.target.value
                  if (next === 'ltr' || next === 'rtl') {
                    setDir(next)
                    setDirTouched(true)
                  }
                }}
              />

              <RadioGroup
                legend={t('admin.languages.import.modeLegend')}
                name="language-import-mode"
                value={mode}
                options={modeOptions}
                onChange={setMode}
              />

              <Checkbox
                label={t('admin.languages.import.enableLabel')}
                checked={isEnabled}
                onChange={(event) => setIsEnabled(event.target.checked)}
              />

              <div className="flex flex-wrap items-center justify-between gap-3 border-t border-border pt-5">
                <p className="font-mono text-xs text-text-muted tabular-nums">
                  {t('admin.languages.import.keysToSend', {
                    count: formatNumber(keysToSendCount),
                    mode,
                  })}
                </p>
                <div className="flex flex-wrap items-center gap-2">
                  <Button
                    type="button"
                    variant="secondary"
                    disabled={upsertMutation.isPending}
                    onClick={handleReset}
                  >
                    {t('common.cancel')}
                  </Button>
                  <Button
                    type="submit"
                    variant="primary"
                    loading={upsertMutation.isPending}
                    disabled={keysToSendCount === 0 || upsertMutation.isPending}
                  >
                    <Upload className="h-4 w-4" aria-hidden="true" />
                    <span>
                      {upsertMutation.isPending
                        ? t('admin.languages.import.submitting')
                        : t('admin.languages.import.submitAction')}
                    </span>
                  </Button>
                </div>
              </div>
            </FormSection>
          </>
        )}
      </form>
    </FormPageLayout>
  )
}
