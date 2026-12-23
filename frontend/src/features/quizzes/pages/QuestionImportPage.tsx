import { CheckCircle2, FileText, Image as ImageIcon, RotateCcw, Upload } from 'lucide-react'
import { useMemo, useState } from 'react'
import { Link, Navigate, useParams, useSearchParams } from 'react-router'
import { ApiError } from '../../../api/types.ts'
import { useFormPageNavigation } from '../../../components/layout/formPageNavigation.ts'
import { FormPageLayout } from '../../../components/layout/FormPageLayout.tsx'
import type { FormPageCrumb } from '../../../components/layout/FormPageLayout.tsx'
import {
  Button,
  buttonClassName,
  Checkbox,
  cn,
  FileDropzone,
  RadioGroup,
  Select,
} from '../../../components/ui/index.ts'
import type { RadioOption } from '../../../components/ui/index.ts'
import { useI18n } from '../../../core/i18n/index.ts'
import type { SiteLocale, TranslationKey } from '../../../core/i18n/index.ts'
import { useTeachingCourse } from '../../activities/hooks/useActivityFormAccess.ts'
import { ErrorNotice } from '../../courses/components/Feedback.tsx'
import { FormPageUnavailable } from '../../courses/components/FormPageUnavailable.tsx'
import { FormSection } from '../../courses/components/FormSection.tsx'
import { toFormError } from '../../courses/utils/format.ts'
import { courseCrumb, courseRoute } from '../../courses/utils/routes.ts'
import { isQuestionKind } from '../guards.ts'
import {
  useImportQuestionsMutation,
  usePreviewQuestionImportMutation,
  useQuestionCategoriesQuery,
} from '../hooks/useQuizQueries.ts'
import type {
  QuestionCategory,
  QuestionImportExecuteResponse,
  QuestionImportExecuteStatus,
  QuestionImportFormat,
  QuestionImportMcqMapping,
  QuestionImportPreviewResponse,
  QuestionImportPreviewStatus,
} from '../types.ts'
import { getQuestionKindLabel } from '../utils/format.ts'
import {
  flattenQuestionCategories,
  questionCategorySelectOptions,
} from '../utils/questionCategories.ts'
import {
  acceptForImportFormat,
  explainedItemCount,
  formatBytesCompact,
  formatExampleSnippet,
  formatSupportsFileCategories,
  importableItemCount,
  importPreviewOptions,
  QUESTION_IMPORT_FORMATS,
  QUESTION_IMPORT_MCQ_MAPPINGS,
  validateQuestionImportFile,
} from '../utils/questionImport.ts'
import { QUESTIONS_TAB } from '../utils/routes.ts'
import { QuestionOptionsPreview } from '../components/QuestionOptionsPreview.tsx'

const SERVER_ERROR_KEYS: Readonly<Record<string, TranslationKey>> = {
  missing_file: 'quiz.import.errEmptyFile',
  empty_file: 'quiz.import.errEmptyFile',
  file_too_large: 'quiz.import.errTooLarge',
  too_many_items: 'quiz.import.errTooManyItems',
  unsafe_xml: 'quiz.import.errUnsafeXml',
  unsafe_zip: 'quiz.import.errUnsafeZip',
  zip_too_many_entries: 'quiz.import.errZipTooManyEntries',
  zip_too_large: 'quiz.import.errZipTooLarge',
}

function mapImportServerError(
  error: unknown,
  t: (key: TranslationKey) => string,
  locale: SiteLocale,
): string {
  if (error instanceof ApiError) {
    if (error.status === 403) {
      return t('quiz.import.errForbidden')
    }
    const key = SERVER_ERROR_KEYS[error.code]
    if (key !== undefined) {
      return t(key)
    }
    return error.details?.['file'] ?? error.details?.['format'] ?? error.message
  }
  return toFormError(error, undefined, undefined, locale).message
}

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

function SummaryStrip({ metrics }: { readonly metrics: readonly SummaryMetric[] }) {
  return (
    <dl className="grid grid-cols-2 divide-y divide-border rounded-sm border border-border bg-surface sm:grid-cols-4 sm:divide-x sm:divide-y-0">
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

const PREVIEW_BADGE_CLASSES: Readonly<Record<QuestionImportPreviewStatus, string>> = {
  valid: 'border-success/40 bg-success/10 text-success-foreground',
  warning: 'border-warning/40 bg-warning/10 text-warning-foreground',
  error: 'border-danger/40 bg-danger/10 text-danger',
}

const EXECUTE_BADGE_CLASSES: Readonly<Record<QuestionImportExecuteStatus, string>> = {
  created: 'border-success/40 bg-success/10 text-success-foreground',
  skipped: 'border-warning/40 bg-warning/10 text-warning-foreground',
  failed: 'border-danger/40 bg-danger/10 text-danger',
}

interface ImportBodyProps {
  readonly courseId: string
  readonly categories: readonly QuestionCategory[]
  readonly defaultCategoryId: string
  readonly breadcrumbs: readonly FormPageCrumb[]
}

function QuestionImportBody({
  courseId,
  categories,
  defaultCategoryId,
  breadcrumbs,
}: ImportBodyProps) {
  const { t, locale, formatNumber } = useI18n()
  const bankUrl = courseRoute(courseId, QUESTIONS_TAB)
  const navigation = useFormPageNavigation(bankUrl)
  const previewMutation = usePreviewQuestionImportMutation(courseId)
  const executeMutation = useImportQuestionsMutation(courseId)

  const [format, setFormat] = useState<QuestionImportFormat>('elgo_xml')
  const [categoryId, setCategoryId] = useState(defaultCategoryId)
  const [useFileCategories, setUseFileCategories] = useState(true)
  const [mcqMapping, setMcqMapping] = useState<QuestionImportMcqMapping>('standard')
  const [selectedFile, setSelectedFile] = useState<File | null>(null)
  const [fileError, setFileError] = useState<string | null>(null)
  const [serverError, setServerError] = useState<string | null>(null)
  const [preview, setPreview] = useState<QuestionImportPreviewResponse | null>(null)
  const [result, setResult] = useState<QuestionImportExecuteResponse | null>(null)

  const categoryOptions = useMemo(() => {
    const nodes = flattenQuestionCategories(categories)
    return questionCategorySelectOptions(nodes, { showCounts: true })
  }, [categories])

  const formatOptions: readonly RadioOption<QuestionImportFormat>[] = QUESTION_IMPORT_FORMATS.map(
    (value) => ({
      value,
      label: t(`quiz.import.format.${value}.label`),
      hint: t(`quiz.import.format.${value}.hint`),
    }),
  )

  const mappingOptions: readonly RadioOption<QuestionImportMcqMapping>[] =
    QUESTION_IMPORT_MCQ_MAPPINGS.map((value) => ({
      value,
      label: t(`quiz.import.mcqMapping.${value}.label`),
      hint: t(`quiz.import.mcqMapping.${value}.hint`),
    }))

  const supportsFileCats = formatSupportsFileCategories(format)
  const accept = acceptForImportFormat(format)
  const isDirty = (selectedFile !== null || preview !== null) && result === null

  const clearPreviewState = () => {
    setPreview(null)
    setResult(null)
    setServerError(null)
    previewMutation.reset()
    executeMutation.reset()
  }

  const handleFormatChange = (next: QuestionImportFormat) => {
    setFormat(next)
    setFileError(null)
    clearPreviewState()
    if (selectedFile !== null) {
      const check = validateQuestionImportFile(selectedFile, next)
      if (check !== null) {
        setSelectedFile(null)
      }
    }
  }

  const handleFilePick = (file: File) => {
    setFileError(null)
    clearPreviewState()
    const check = validateQuestionImportFile(file, format)
    if (check === 'empty') {
      setSelectedFile(null)
      setFileError(t('quiz.import.errEmptyFile'))
      return
    }
    if (check === 'too_large') {
      setSelectedFile(null)
      setFileError(t('quiz.import.errTooLarge'))
      return
    }
    if (check === 'invalid_extension') {
      setSelectedFile(null)
      setFileError(t('quiz.import.errInvalidExtension', { accept }))
      return
    }
    setSelectedFile(file)
  }

  const handlePreview = async () => {
    if (selectedFile === null) {
      setFileError(t('quiz.import.errEmptyFile'))
      return
    }
    setServerError(null)
    setResult(null)
    try {
      const data = await previewMutation.mutateAsync({
        file: selectedFile,
        format,
        ...(categoryId !== '' ? { categoryId } : {}),
        useFileCategories: supportsFileCats && useFileCategories,
        mcqMapping,
      })
      setPreview(data)
    } catch (err) {
      setPreview(null)
      setServerError(mapImportServerError(err, t, locale))
    }
  }

  const handleExecute = async () => {
    if (selectedFile === null || preview === null) {
      return
    }
    setServerError(null)
    try {
      const data = await executeMutation.mutateAsync({
        file: selectedFile,
        format,
        ...(categoryId !== '' ? { categoryId } : {}),
        useFileCategories: supportsFileCats && useFileCategories,
        mcqMapping,
      })
      setResult(data)
    } catch (err) {
      setServerError(mapImportServerError(err, t, locale))
    }
  }

  const handleReset = () => {
    setSelectedFile(null)
    setFileError(null)
    clearPreviewState()
  }

  const renderKind = (rawKind: string): string =>
    isQuestionKind(rawKind) ? getQuestionKindLabel(rawKind, locale) : rawKind || '—'

  /** The options of a preview or result row, with a weight summary for a weighted item. */
  const renderOptions = (
    item: {
      readonly item_number: number
      readonly options_preview?: readonly string[]
      readonly option_weights?: readonly number[]
    },
    prefix: string,
  ) => {
    const { options, weights } = importPreviewOptions(item, prefix)
    if (options.length === 0) {
      return null
    }
    return (
      <>
        <QuestionOptionsPreview options={options} {...(weights !== undefined ? { weights } : {})} />
        {weights !== undefined && (
          <p className="mt-1 font-mono text-xs text-text-muted tabular-nums">
            {t('quiz.import.weightSummary', {
              weights: [...weights.values()].map((weight) => formatNumber(weight)).join(' · '),
            })}
          </p>
        )}
      </>
    )
  }

  /** The explanation a row brings, as one line of text; images show as their file name. */
  const renderExplanation = (item: { readonly explanation_preview?: string }) => {
    const explanation = item.explanation_preview ?? ''
    if (explanation === '') {
      return null
    }
    return (
      <p className="mt-2 line-clamp-2 border-t border-border pt-1.5 text-xs wrap-anywhere text-text-muted">
        <span className="font-medium text-foreground">{t('quiz.import.explanationLabel')}</span>{' '}
        {explanation}
      </p>
    )
  }

  const renderPoints = (item: { readonly default_points?: number }): string =>
    item.default_points === undefined
      ? '—'
      : t('quiz.import.itemPoints', { points: formatNumber(item.default_points) })

  const explainedCount = preview !== null ? explainedItemCount(preview.items) : 0
  const importableCount = preview !== null ? importableItemCount(preview) : 0
  const returnBankUrl =
    categoryId !== '' ? `${bankUrl}&category_id=${encodeURIComponent(categoryId)}` : bankUrl

  return (
    <FormPageLayout
      title={t('quiz.import.title')}
      description={t('quiz.import.desc')}
      breadcrumbs={breadcrumbs}
      backTo={navigation.backTo}
      backLabel={t('quiz.import.backToBank')}
      onLeave={navigation.leave}
      isDirty={isDirty}
      width="wide"
      doneLabel={result !== null ? t('quiz.import.backToBank') : undefined}
    >
      <div className="space-y-8">
        {serverError !== null && <ErrorNotice message={serverError} />}

        {result !== null ? (
          <FormSection title={t('quiz.import.resultSection')}>
            <div className="flex items-start gap-3 rounded-sm border border-success/40 bg-success/10 px-4 py-3 text-sm text-success-foreground">
              <CheckCircle2 className="mt-0.5 h-4 w-4 shrink-0" aria-hidden="true" />
              <p>
                {(result.imported_media_count ?? 0) > 0
                  ? t('quiz.import.resultSuccessWithMediaBanner', {
                      count: formatNumber(result.created_count),
                      mediaCount: formatNumber(result.imported_media_count ?? 0),
                    })
                  : t('quiz.import.resultSuccessBanner', {
                      count: formatNumber(result.created_count),
                    })}
              </p>
            </div>

            <SummaryStrip
              metrics={[
                {
                  label: t('quiz.import.metricCreated'),
                  value: formatNumber(result.created_count),
                  tone: 'success',
                },
                {
                  label: t('quiz.import.metricSkipped'),
                  value: formatNumber(result.skipped_count),
                  tone: result.skipped_count > 0 ? 'warning' : 'default',
                },
                {
                  label: t('quiz.import.metricFailed'),
                  value: formatNumber(result.failed_count),
                  tone: result.failed_count > 0 ? 'danger' : 'default',
                },
                {
                  label: t('quiz.import.metricCategories'),
                  value: formatNumber(result.created_categories.length),
                  tone: 'default',
                },
              ]}
            />

            <div className="overflow-x-auto border-y border-border">
              <table className="w-full text-start text-sm">
                <thead className="border-b border-border text-xs text-text-muted">
                  <tr>
                    <th scope="col" className="w-12 py-2.5 pe-3 text-start font-medium">
                      {t('quiz.import.colNumber')}
                    </th>
                    <th scope="col" className="py-2.5 pe-3 text-start font-medium">
                      {t('quiz.import.colType')}
                    </th>
                    <th scope="col" className="py-2.5 pe-3 text-start font-medium">
                      {t('quiz.import.colPrompt')}
                    </th>
                    <th scope="col" className="py-2.5 pe-3 text-end font-medium">
                      {t('quiz.import.colPoints')}
                    </th>
                    <th scope="col" className="py-2.5 pe-3 text-start font-medium">
                      {t('quiz.import.colCategory')}
                    </th>
                    <th scope="col" className="py-2.5 pe-3 text-start font-medium">
                      {t('quiz.import.colStatus')}
                    </th>
                    <th scope="col" className="py-2.5 text-start font-medium">
                      {t('quiz.import.colNotes')}
                    </th>
                  </tr>
                </thead>
                <tbody className="divide-y divide-border">
                  {result.items.map((item) => (
                    <tr key={item.item_number}>
                      <td className="py-2.5 pe-3 align-top font-mono text-xs text-text-muted tabular-nums">
                        {item.item_number}
                      </td>
                      <td className="py-2.5 pe-3 align-top whitespace-nowrap text-text-muted">
                        {renderKind(item.kind)}
                      </td>
                      <td className="max-w-md py-2.5 pe-3 align-top">
                        <div className="flex flex-wrap items-center gap-2">
                          <p className="line-clamp-2 wrap-anywhere text-foreground">
                            {item.prompt_preview ||
                              ((item.media_count ?? 0) > 0 ? t('quiz.bank.imageOnlyPrompt') : '—')}
                          </p>
                          {(item.media_count ?? 0) > 0 && (
                            <span className="inline-flex items-center gap-1 rounded-sm border border-border bg-surface-muted px-1.5 py-0.5 text-xs text-text-muted">
                              <ImageIcon className="h-3 w-3 shrink-0" aria-hidden="true" />
                              <span>
                                {t('quiz.import.itemMediaCount', {
                                  count: formatNumber(item.media_count ?? 0),
                                })}
                              </span>
                            </span>
                          )}
                        </div>
                        {renderOptions(item, 'res')}
                        {renderExplanation(item)}
                      </td>
                      <td className="py-2.5 pe-3 text-end align-top text-xs whitespace-nowrap text-text-muted tabular-nums">
                        {renderPoints(item)}
                      </td>
                      <td className="py-2.5 pe-3 align-top text-xs text-text-muted">
                        {item.target_category}
                      </td>
                      <td className="py-2.5 pe-3 align-top whitespace-nowrap">
                        <span
                          className={cn(
                            'inline-flex rounded-sm border px-2 py-0.5 text-xs font-medium',
                            EXECUTE_BADGE_CLASSES[item.status],
                          )}
                        >
                          {t(`quiz.import.status.${item.status}`)}
                        </span>
                      </td>
                      <td className="py-2.5 align-top text-xs text-text-muted">
                        {item.messages.length > 0 ? item.messages.join(' ') : '—'}
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>

            <div className="flex flex-wrap items-center justify-end gap-3 pt-2">
              <Button variant="secondary" onClick={handleReset}>
                <RotateCcw className="h-4 w-4" aria-hidden="true" />
                <span>{t('quiz.import.chooseAnother')}</span>
              </Button>
              <Link to={returnBankUrl} className={buttonClassName('primary', 'md')}>
                <span>{t('quiz.import.backToBank')}</span>
              </Link>
            </div>
          </FormSection>
        ) : (
          <>
            <FormSection title={t('quiz.import.step1Section')}>
              <RadioGroup
                legend={t('quiz.import.formatLegend')}
                name="import-format"
                value={format}
                options={formatOptions}
                onChange={handleFormatChange}
              />

              <details className="rounded-sm border border-border bg-surface-muted/50 px-3.5 py-2.5 text-xs">
                <summary className="cursor-pointer font-medium text-foreground">
                  {t('quiz.import.exampleToggle', {
                    format: t(`quiz.import.format.${format}.label`),
                  })}
                </summary>
                <pre className="mt-2.5 overflow-x-auto rounded-sm border border-border bg-surface p-3 font-mono text-xs leading-relaxed text-foreground">
                  {formatExampleSnippet(format)}
                </pre>
              </details>

              {categoryOptions.length > 0 && (
                <Select
                  label={t('quiz.import.categoryLabel')}
                  name="import-category"
                  value={categoryId}
                  options={categoryOptions}
                  hint={t('quiz.import.categoryHint')}
                  onChange={(event) => {
                    setCategoryId(event.target.value)
                    clearPreviewState()
                  }}
                  className="sm:max-w-md"
                />
              )}

              <div className="space-y-1.5">
                <RadioGroup
                  legend={t('quiz.import.mcqMappingLegend')}
                  name="import-mcq-mapping"
                  value={mcqMapping}
                  options={mappingOptions}
                  onChange={(next) => {
                    setMcqMapping(next)
                    clearPreviewState()
                  }}
                />
                {mcqMapping !== 'standard' && (
                  <p className="text-xs text-text-muted">{t('quiz.import.mcqMappingNote')}</p>
                )}
              </div>

              {supportsFileCats && (
                <Checkbox
                  label={t('quiz.import.useFileCategoriesLabel')}
                  hint={t('quiz.import.useFileCategoriesHint')}
                  checked={useFileCategories}
                  onChange={(event) => {
                    setUseFileCategories(event.target.checked)
                    clearPreviewState()
                  }}
                />
              )}

              <FileDropzone
                label={t('quiz.import.fileLabel')}
                prompt={t('quiz.import.filePrompt')}
                chooseLabel={t('quiz.import.fileChoose')}
                accept={accept}
                hint={t('quiz.import.fileHint', { accept })}
                error={fileError ?? undefined}
                disabled={previewMutation.isPending || executeMutation.isPending}
                onFile={handleFilePick}
              />

              {selectedFile !== null && (
                <div className="flex flex-wrap items-center justify-between gap-3 rounded-sm border border-border bg-surface-muted px-3.5 py-2.5 text-sm">
                  <span className="flex min-w-0 items-center gap-2 text-foreground">
                    <FileText className="h-4 w-4 shrink-0 text-primary" aria-hidden="true" />
                    <span className="truncate">
                      {t('quiz.import.selectedFile', {
                        name: selectedFile.name,
                        size: formatBytesCompact(selectedFile.size),
                      })}
                    </span>
                  </span>
                  <div className="flex flex-wrap items-center gap-2">
                    <Button
                      variant="ghost"
                      size="sm"
                      onClick={handleReset}
                      disabled={previewMutation.isPending || executeMutation.isPending}
                    >
                      {t('quiz.import.chooseAnother')}
                    </Button>
                    <Button
                      variant="primary"
                      size="sm"
                      loading={previewMutation.isPending}
                      disabled={executeMutation.isPending}
                      onClick={() => void handlePreview()}
                    >
                      <Upload className="h-3.5 w-3.5" aria-hidden="true" />
                      <span>
                        {previewMutation.isPending
                          ? t('quiz.import.previewing')
                          : t('quiz.import.previewAction')}
                      </span>
                    </Button>
                  </div>
                </div>
              )}
            </FormSection>

            {preview !== null && (
              <FormSection title={t('quiz.import.step2Section')} divided>
                <SummaryStrip
                  metrics={[
                    {
                      label: t('quiz.import.metricTotal'),
                      value: formatNumber(preview.total_items),
                    },
                    {
                      label: t('quiz.import.metricValid'),
                      value: formatNumber(preview.valid_items),
                      tone: 'success',
                    },
                    {
                      label: t('quiz.import.metricWarning'),
                      value: formatNumber(preview.warning_items),
                      tone: preview.warning_items > 0 ? 'warning' : 'default',
                    },
                    {
                      label: t('quiz.import.metricError'),
                      value: formatNumber(preview.error_items),
                      tone: preview.error_items > 0 ? 'danger' : 'default',
                    },
                  ]}
                />

                {(preview.bundled_media_count ?? 0) > 0 && (
                  <div className="flex items-start gap-2.5 rounded-sm border border-primary/30 bg-primary/5 px-3.5 py-2.5 text-xs text-foreground">
                    <ImageIcon className="mt-0.5 h-4 w-4 shrink-0 text-primary" aria-hidden="true" />
                    <p>
                      {t('quiz.import.bundledMediaBanner', {
                        count: formatNumber(preview.bundled_media_count ?? 0),
                      })}
                    </p>
                  </div>
                )}

                {explainedCount > 0 && (
                  <p className="text-xs text-text-muted">
                    {t('quiz.import.explanationSummary', {
                      count: formatNumber(explainedCount),
                      total: formatNumber(preview.total_items),
                    })}
                  </p>
                )}

                {preview.categories_to_create.length > 0 && (
                  <div className="space-y-1.5 rounded-sm border border-border bg-surface-muted/60 px-3.5 py-2.5 text-xs">
                    <p className="font-medium text-foreground">
                      {t('quiz.import.categoriesToCreateTitle')}
                    </p>
                    <div className="flex flex-wrap gap-1.5">
                      {preview.categories_to_create.map((cat) => (
                        <span
                          key={cat}
                          className="rounded-sm border border-border bg-surface px-2 py-0.5 font-mono text-text-muted"
                        >
                          {cat}
                        </span>
                      ))}
                    </div>
                  </div>
                )}

                <div className="overflow-x-auto border-y border-border">
                  <table className="w-full text-start text-sm">
                    <thead className="border-b border-border text-xs text-text-muted">
                      <tr>
                        <th scope="col" className="w-12 py-2.5 pe-3 text-start font-medium">
                          {t('quiz.import.colNumber')}
                        </th>
                        <th scope="col" className="py-2.5 pe-3 text-start font-medium">
                          {t('quiz.import.colType')}
                        </th>
                        <th scope="col" className="py-2.5 pe-3 text-start font-medium">
                          {t('quiz.import.colPrompt')}
                        </th>
                        <th scope="col" className="py-2.5 pe-3 text-end font-medium">
                          {t('quiz.import.colPoints')}
                        </th>
                        <th scope="col" className="py-2.5 pe-3 text-start font-medium">
                          {t('quiz.import.colCategory')}
                        </th>
                        <th scope="col" className="py-2.5 pe-3 text-start font-medium">
                          {t('quiz.import.colStatus')}
                        </th>
                        <th scope="col" className="py-2.5 text-start font-medium">
                          {t('quiz.import.colNotes')}
                        </th>
                      </tr>
                    </thead>
                    <tbody className="divide-y divide-border">
                      {preview.items.map((item) => (
                        <tr key={item.item_number}>
                          <td className="py-2.5 pe-3 align-top font-mono text-xs text-text-muted tabular-nums">
                            {item.item_number}
                          </td>
                          <td className="py-2.5 pe-3 align-top whitespace-nowrap text-text-muted">
                            {renderKind(item.kind)}
                          </td>
                          <td className="max-w-md py-2.5 pe-3 align-top">
                            <div className="flex flex-wrap items-center gap-2">
                              <p className="line-clamp-2 wrap-anywhere text-foreground">
                                {item.prompt_preview ||
                                  ((item.media_count ?? 0) > 0
                                    ? t('quiz.bank.imageOnlyPrompt')
                                    : '—')}
                              </p>
                              {(item.media_count ?? 0) > 0 && (
                                <span className="inline-flex items-center gap-1 rounded-sm border border-border bg-surface-muted px-1.5 py-0.5 text-xs text-text-muted">
                                  <ImageIcon className="h-3 w-3 shrink-0" aria-hidden="true" />
                                  <span>
                                    {t('quiz.import.itemMediaCount', {
                                      count: formatNumber(item.media_count ?? 0),
                                    })}
                                  </span>
                                </span>
                              )}
                            </div>
                            {renderOptions(item, 'prev')}
                            {renderExplanation(item)}
                          </td>
                          <td className="py-2.5 pe-3 text-end align-top text-xs whitespace-nowrap text-text-muted tabular-nums">
                            {renderPoints(item)}
                          </td>
                          <td className="py-2.5 pe-3 align-top text-xs text-text-muted">
                            {item.target_category}
                          </td>
                          <td className="py-2.5 pe-3 align-top whitespace-nowrap">
                            <span
                              className={cn(
                                'inline-flex rounded-sm border px-2 py-0.5 text-xs font-medium',
                                PREVIEW_BADGE_CLASSES[item.status],
                              )}
                            >
                              {t(`quiz.import.status.${item.status}`)}
                            </span>
                          </td>
                          <td className="py-2.5 align-top text-xs text-text-muted">
                            {item.messages.length > 0 ? item.messages.join(' ') : '—'}
                          </td>
                        </tr>
                      ))}
                    </tbody>
                  </table>
                </div>

                <div className="flex flex-wrap items-center justify-end gap-3 pt-2">
                  <Button
                    variant="secondary"
                    onClick={handleReset}
                    disabled={executeMutation.isPending}
                  >
                    {t('quiz.import.chooseAnother')}
                  </Button>
                  <Button
                    variant="primary"
                    loading={executeMutation.isPending}
                    disabled={importableCount === 0}
                    onClick={() => void handleExecute()}
                  >
                    <Upload className="h-4 w-4" aria-hidden="true" />
                    <span>
                      {executeMutation.isPending
                        ? t('quiz.import.executing')
                        : importableCount === 0
                          ? t('quiz.import.executeDisabled')
                          : t('quiz.import.executeAction', {
                              count: formatNumber(importableCount),
                            })}
                    </span>
                  </Button>
                </div>
              </FormSection>
            )}
          </>
        )}
      </div>
    </FormPageLayout>
  )
}

/** Dedicated full-page multi-format question bank import: /courses/:courseId/questions/import. */
export function QuestionImportPage() {
  const { t } = useI18n()
  const { courseId = '' } = useParams<{ courseId: string }>()
  const [searchParams] = useSearchParams()
  const preselectedCategoryId = searchParams.get('category_id') ?? ''

  const access = useTeachingCourse(courseId, 'quiz:manage', t('quiz.import.errForbidden'))
  const categoriesQuery = useQuestionCategoriesQuery(
    courseId,
    courseId !== '' && access.unavailable === undefined,
  )

  if (courseId === '') {
    return <Navigate to="/courses" replace />
  }

  const bank = courseRoute(courseId, QUESTIONS_TAB)
  const title = t('quiz.import.title')

  if (access.unavailable !== undefined) {
    return (
      <FormPageUnavailable
        title={title}
        breadcrumbs={[{ label: title }]}
        fallbackPath={bank}
        width="wide"
        {...access.unavailable}
      />
    )
  }

  const breadcrumbs: readonly FormPageCrumb[] = [
    courseCrumb(access.course),
    { label: t('quiz.bank.title'), to: bank },
    { label: title },
  ]

  if (categoriesQuery.isPending || categoriesQuery.isError) {
    return (
      <FormPageUnavailable
        title={title}
        breadcrumbs={breadcrumbs}
        fallbackPath={bank}
        width="wide"
        error={categoriesQuery.isError ? categoriesQuery.error : undefined}
        onRetry={() => void categoriesQuery.refetch()}
        loadingLabel={t('quiz.categories.loading')}
        forbidden={{ title: t('formPage.forbiddenTitle'), body: t('quiz.import.errForbidden') }}
      />
    )
  }

  const categories = categoriesQuery.data.items
  const resolvedDefault =
    (preselectedCategoryId !== '' && categories.some((cat) => cat.id === preselectedCategoryId)
      ? preselectedCategoryId
      : undefined) ??
    categories.find((cat) => cat.is_default)?.id ??
    categories[0]?.id ??
    ''

  return (
    <QuestionImportBody
      key={`import-${courseId}-${resolvedDefault}`}
      courseId={courseId}
      categories={categories}
      defaultCategoryId={resolvedDefault}
      breadcrumbs={breadcrumbs}
    />
  )
}
