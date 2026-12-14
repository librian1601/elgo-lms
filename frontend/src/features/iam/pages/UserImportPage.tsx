import { useQueryClient } from '@tanstack/react-query'
import {
  AlertTriangle,
  ArrowLeft,
  CheckCircle2,
  ChevronRight,
  Download,
  FileSpreadsheet,
  Loader2,
  RotateCcw,
  Upload,
} from 'lucide-react'
import { useEffect, useMemo, useState } from 'react'
import type { MouseEvent } from 'react'
import { Link } from 'react-router'
import { ApiError } from '../../../api/types.ts'
import type {
  UserImportExecuteResponse,
  UserImportPreviewResponse,
} from '../../../api/types.ts'
import { useFormPageNavigation } from '../../../components/layout/formPageNavigation.ts'
import { useUnsavedChangesGuard } from '../../../components/layout/useUnsavedChangesGuard.ts'
import {
  Button,
  Checkbox,
  buttonClassName,
  cn,
  Dialog,
  FileDropzone,
} from '../../../components/ui/index.ts'
import { useAuthStore } from '../../../core/auth/index.ts'
import { useI18n } from '../../../core/i18n/index.ts'
import type { TranslationKey } from '../../../core/i18n/index.ts'
import { ExtensionSlot } from '../../../core/plugins/index.ts'
import { useTheme } from '../../../core/theme/index.ts'
import { cohortKeys } from '../../cohorts/hooks/useCohortQueries.ts'
import { useBackgroundJobQuery } from '../../completion/hooks/useCompletionQueries.ts'
import { ImportPreviewTable, ImportResultsTable } from '../components/ImportRowsTable.tsx'
import {
  iamQueryKeys,
  useExecuteUserImportAsyncMutation,
  useExecuteUserImportMutation,
  usePreviewUserImportMutation,
} from '../hooks/useIamQueries.ts'
import {
  buildImportReportCsv,
  buildImportTemplateCsv,
  downloadCsvContent,
  formatFileSize,
  reportDateStamp,
  validateCsvUploadFile,
} from '../utils/csvImport.ts'
import { ADMIN_ROUTE, USERS_ROUTE } from '../utils/routes.ts'

const SERVER_ERROR_KEYS: Readonly<Record<string, TranslationKey>> = {
  missing_file: 'users.import.errMissingFile',
  file_too_large: 'users.import.errFileTooLarge',
  too_many_rows: 'users.import.errTooManyRows',
  invalid_csv: 'users.import.errInvalidCsv',
  empty_csv: 'users.import.errEmptyCsv',
  missing_headers: 'users.import.errMissingHeaders',
  duplicate_headers: 'users.import.errDuplicateHeaders',
}

function isPlainClick(event: MouseEvent<HTMLAnchorElement>): boolean {
  return (
    event.button === 0 && !event.metaKey && !event.ctrlKey && !event.shiftKey && !event.altKey
  )
}

function resolveServerError(error: unknown, t: (key: TranslationKey) => string): string {
  if (error instanceof ApiError) {
    if (error.status === 403) {
      return t('users.import.errForbidden')
    }
    const mapped = SERVER_ERROR_KEYS[error.code]
    if (mapped !== undefined) {
      const detail = error.details?.['file']
      if (
        (error.code === 'missing_headers' || error.code === 'duplicate_headers') &&
        detail !== undefined &&
        detail.trim() !== ''
      ) {
        return `${t(mapped)} (${detail})`
      }
      return t(mapped)
    }
    return error.details?.['file'] ?? error.message
  }
  return error instanceof Error && error.message.trim() !== ''
    ? error.message
    : t('users.import.errGeneric')
}

interface SummaryMetric {
  readonly label: string
  readonly value: string
  readonly tone?: 'default' | 'success' | 'warning' | 'danger'
}

const METRIC_TONE_CLASSES: Readonly<Record<NonNullable<SummaryMetric['tone']>, string>> = {
  default: 'text-foreground',
  success: 'text-success-foreground',
  warning: 'text-warning-foreground',
  danger: 'text-danger',
}

function SummaryStrip({ metrics }: { readonly metrics: readonly SummaryMetric[] }) {
  return (
    <dl className="grid grid-cols-2 divide-y divide-border border-y border-border sm:grid-cols-none sm:auto-cols-fr sm:grid-flow-col sm:divide-x sm:divide-y-0">
      {metrics.map((metric) => (
        <div key={metric.label} className="px-4 py-3.5">
          <dt className="text-xs text-text-muted">{metric.label}</dt>
          <dd
            className={cn(
              'mt-1 font-mono text-xl font-semibold tabular-nums',
              METRIC_TONE_CLASSES[metric.tone ?? 'default'],
            )}
          >
            {metric.value}
          </dd>
        </div>
      ))}
    </dl>
  )
}

/** Two-stage CSV bulk user import workflow: /admin/users/import. */
export function UserImportPage() {
  const { t, formatNumber } = useI18n()
  const { mode } = useTheme()
  const user = useAuthStore((state) => state.user)
  const queryClient = useQueryClient()
  const navigation = useFormPageNavigation(USERS_ROUTE)

  const previewMutation = usePreviewUserImportMutation()
  const executeMutation = useExecuteUserImportMutation()
  const executeAsyncMutation = useExecuteUserImportAsyncMutation()
  const resetExecute = executeMutation.reset

  const [selectedFile, setSelectedFile] = useState<File | null>(null)
  const [fileError, setFileError] = useState<string | null>(null)
  const [preview, setPreview] = useState<UserImportPreviewResponse | null>(null)
  const [result, setResult] = useState<UserImportExecuteResponse | null>(null)
  const [runInBackground, setRunInBackground] = useState(false)
  const [asyncJobId, setAsyncJobId] = useState<string | null>(null)
  const [credentialsDownloaded, setCredentialsDownloaded] = useState(false)
  const [confirmingReset, setConfirmingReset] = useState(false)

  const asyncJobQuery = useBackgroundJobQuery(asyncJobId)
  const asyncJob = asyncJobQuery.data
  const asyncJobInFlight =
    asyncJobId !== null &&
    (asyncJob === undefined || asyncJob.status === 'queued' || asyncJob.status === 'running')

  useEffect(() => {
    if (asyncJob?.status === 'completed') {
      void queryClient.invalidateQueries({ queryKey: iamQueryKeys.users() })
      void queryClient.invalidateQueries({ queryKey: cohortKeys.all })
    }
  }, [asyncJob?.status, queryClient])

  // Drop one-time generated passwords from React Query mutation state on unmount.
  useEffect(() => {
    return () => {
      resetExecute()
    }
  }, [resetExecute])

  const generatedPreviewCount = useMemo(
    () => (preview?.rows ?? []).filter((row) => row.will_generate_password).length,
    [preview],
  )

  const generatedResultCount = useMemo(
    () =>
      (result?.rows ?? []).filter(
        (row) => row.status === 'created' && row.generated_password !== undefined,
      ).length,
    [result],
  )

  const hasUndownloadedCredentials =
    result !== null && generatedResultCount > 0 && !credentialsDownloaded
  const isImporting =
    executeMutation.isPending || executeAsyncMutation.isPending || asyncJobInFlight
  const shouldBlockNavigation = isImporting || hasUndownloadedCredentials

  const guard = useUnsavedChangesGuard(shouldBlockNavigation)

  const activeStep: 1 | 2 = result !== null ? 2 : 1

  const slotContext = useMemo(
    () => ({
      section: 'admin-users-import',
      step: activeStep,
      userId: user?.id ?? null,
      themeMode: mode,
    }),
    [activeStep, mode, user?.id],
  )

  const handleDownloadTemplate = (): void => {
    downloadCsvContent(buildImportTemplateCsv(), 'user-import-template.csv')
  }

  const handleFileSelected = (file: File): void => {
    setFileError(null)
    setResult(null)
    setCredentialsDownloaded(false)
    executeMutation.reset()

    const validationErr = validateCsvUploadFile(file)
    if (validationErr !== null) {
      setSelectedFile(null)
      setPreview(null)
      const key: TranslationKey =
        validationErr === 'empty'
          ? 'users.import.fileEmpty'
          : validationErr === 'too_large'
            ? 'users.import.fileTooLarge'
            : 'users.import.fileInvalidType'
      setFileError(t(key))
      return
    }

    setSelectedFile(file)
    setPreview(null)
    previewMutation.mutate(file, {
      onSuccess: (data) => {
        setPreview(data)
      },
      onError: (err) => {
        setPreview(null)
        setFileError(resolveServerError(err, t))
      },
    })
  }

  const handleExecuteImport = (): void => {
    if (selectedFile === null || preview === null || preview.valid_rows === 0 || isImporting) {
      return
    }
    setFileError(null)
    if (runInBackground) {
      setAsyncJobId(null)
      executeAsyncMutation.mutate(selectedFile, {
        onSuccess: (accepted) => {
          setAsyncJobId(accepted.job_id)
        },
        onError: (err) => {
          setFileError(resolveServerError(err, t))
        },
      })
      return
    }
    executeMutation.mutate(selectedFile, {
      onSuccess: (data) => {
        setResult(data)
        setCredentialsDownloaded(false)
      },
      onError: (err) => {
        setFileError(resolveServerError(err, t))
      },
    })
  }

  const handleDownloadReport = (): void => {
    if (result === null) {
      return
    }
    // Prefer the backend's formula-safe CSV, falling back to our formula-safe builder.
    const csvContent =
      result.report_csv.trim().length > 0 ? result.report_csv : buildImportReportCsv(result.rows)
    const stamp = reportDateStamp()
    const filename =
      generatedResultCount > 0
        ? `user-import-credentials-${stamp}.csv`
        : `user-import-report-${stamp}.csv`
    downloadCsvContent(csvContent, filename)
    if (generatedResultCount > 0) {
      setCredentialsDownloaded(true)
    }
  }

  const resetWorkflow = (): void => {
    setSelectedFile(null)
    setFileError(null)
    setPreview(null)
    setResult(null)
    setAsyncJobId(null)
    setCredentialsDownloaded(false)
    setConfirmingReset(false)
    previewMutation.reset()
    executeMutation.reset()
    executeAsyncMutation.reset()
  }

  const handleRequestReset = (): void => {
    if (hasUndownloadedCredentials) {
      setConfirmingReset(true)
      return
    }
    resetWorkflow()
  }

  const handleBackToUsers = (): void => {
    if (result !== null && result.created_rows > 0) {
      void queryClient.invalidateQueries({ queryKey: iamQueryKeys.users() })
      void queryClient.invalidateQueries({ queryKey: cohortKeys.all })
    }
    navigation.leave()
  }

  const handleBackLinkClick = (event: MouseEvent<HTMLAnchorElement>): void => {
    if (!isPlainClick(event)) {
      return
    }
    event.preventDefault()
    handleBackToUsers()
  }

  const leaveDialogOpen = guard.isConfirming || confirmingReset

  const handleLeaveDialogStay = (): void => {
    if (guard.isConfirming) {
      guard.stay()
    }
    setConfirmingReset(false)
  }

  const handleLeaveDialogProceed = (): void => {
    if (guard.isConfirming) {
      guard.discard()
      return
    }
    resetWorkflow()
  }

  const handleLeaveDialogDownload = (): void => {
    handleDownloadReport()
    if (guard.isConfirming) {
      guard.stay()
    }
    setConfirmingReset(false)
  }

  return (
    <div className="mx-auto w-full max-w-5xl space-y-6">
      {/* Top navigation & page heading */}
      <div className="space-y-4">
        <div className="flex flex-wrap items-center gap-x-3 gap-y-2">
          <Link
            to={navigation.backTo}
            onClick={handleBackLinkClick}
            className={buttonClassName('ghost', 'sm', '-ms-2.5 shrink-0')}
          >
            <ArrowLeft className="h-3.5 w-3.5 rtl:rotate-180" aria-hidden="true" />
            <span>{t('formPage.back')}</span>
          </Link>
          <span aria-hidden="true" className="hidden h-4 w-px bg-border sm:block" />
          <nav aria-label={t('formPage.breadcrumbAria')} className="min-w-0">
            <ol className="flex flex-wrap items-center gap-x-1.5 gap-y-1 text-sm text-text-muted">
              <li className="flex items-center gap-1.5">
                <Link
                  to={ADMIN_ROUTE}
                  className="rounded-sm underline-offset-4 transition-colors hover:text-foreground hover:underline focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-primary"
                >
                  {t('admin.hubTitle')}
                </Link>
              </li>
              <li className="flex items-center gap-1.5">
                <ChevronRight
                  className="h-3.5 w-3.5 shrink-0 text-text-muted rtl:rotate-180"
                  aria-hidden="true"
                />
                <Link
                  to={USERS_ROUTE}
                  className="rounded-sm underline-offset-4 transition-colors hover:text-foreground hover:underline focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-primary"
                >
                  {t('users.title')}
                </Link>
              </li>
              <li className="flex items-center gap-1.5">
                <ChevronRight
                  className="h-3.5 w-3.5 shrink-0 text-text-muted rtl:rotate-180"
                  aria-hidden="true"
                />
                <span aria-current="page" className="text-foreground">
                  {t('users.import.title')}
                </span>
              </li>
            </ol>
          </nav>
        </div>

        <header className="flex flex-col justify-between gap-4 sm:flex-row sm:items-end">
          <div className="space-y-1.5">
            <h1 className="font-display text-2xl leading-tight font-medium tracking-tight text-foreground sm:text-3xl">
              {t('users.import.title')}
            </h1>
            <p className="max-w-prose text-sm leading-relaxed text-text-muted">
              {t('users.import.subtitle')}
            </p>
          </div>

          {/* 2-stage stepper */}
          <ol
            aria-label={t('users.import.stepsAria')}
            className="flex items-center gap-2 text-xs font-medium"
          >
            <li
              aria-current={activeStep === 1 ? 'step' : undefined}
              className={cn(
                'flex items-center gap-1.5',
                activeStep === 1 ? 'text-foreground' : 'text-success-foreground',
              )}
            >
              <span
                className={cn(
                  'inline-flex h-5 w-5 items-center justify-center rounded-full font-mono text-[11px] tabular-nums',
                  activeStep === 1
                    ? 'bg-primary text-primary-foreground'
                    : 'bg-success-soft text-success-foreground',
                )}
              >
                1
              </span>
              <span>{t('users.import.step1')}</span>
            </li>
            <li aria-hidden="true" className="h-px w-5 bg-border" />
            <li
              aria-current={activeStep === 2 ? 'step' : undefined}
              className={cn(
                'flex items-center gap-1.5',
                activeStep === 2 ? 'text-foreground' : 'text-text-muted',
              )}
            >
              <span
                className={cn(
                  'inline-flex h-5 w-5 items-center justify-center rounded-full font-mono text-[11px] tabular-nums',
                  activeStep === 2
                    ? 'bg-primary text-primary-foreground'
                    : 'bg-surface-muted text-text-muted',
                )}
              >
                2
              </span>
              <span>{t('users.import.step2')}</span>
            </li>
          </ol>
        </header>
      </div>

      {/* Main elevated studio surface (no card-in-card nesting) */}
      <section className="rounded-md border border-border bg-surface shadow-card">
        {activeStep === 1 ? (
          <>
            {/* Format guidance & template download */}
            <div className="flex flex-col justify-between gap-4 border-b border-border px-5 py-5 sm:flex-row sm:items-start sm:px-7">
              <div className="space-y-1">
                <h2 className="text-sm font-semibold text-foreground">
                  {t('users.import.formatTitle')}
                </h2>
                <p className="max-w-2xl text-xs leading-relaxed text-text-muted">
                  {t('users.import.formatDescription')}
                </p>
              </div>
              <Button
                variant="secondary"
                size="sm"
                className="shrink-0 self-start"
                onClick={handleDownloadTemplate}
              >
                <Download className="h-3.5 w-3.5" aria-hidden="true" />
                <span>{t('users.import.downloadTemplate')}</span>
              </Button>
            </div>

            {/* File selection / preview area */}
            <div className="space-y-6 px-5 py-6 sm:px-7">
              {selectedFile === null || preview === null ? (
                <div className="space-y-4">
                  <FileDropzone
                    label={t('users.import.dropzoneLabel')}
                    prompt={t('users.import.dropzonePrompt')}
                    chooseLabel={t('users.import.dropzoneChoose')}
                    accept=".csv,text/csv"
                    hint={t('users.import.dropzoneHint')}
                    disabled={previewMutation.isPending}
                    onFile={handleFileSelected}
                  />

                  {previewMutation.isPending && selectedFile !== null && (
                    <div
                      role="status"
                      aria-live="polite"
                      className="flex items-center gap-2.5 rounded-sm bg-surface-muted px-4 py-3 text-sm text-foreground"
                    >
                      <Loader2 className="h-4 w-4 animate-spin text-primary" aria-hidden="true" />
                      <span>{t('users.import.validating', { name: selectedFile.name })}</span>
                    </div>
                  )}

                  {fileError !== null && (
                    <div
                      role="alert"
                      className="flex items-start gap-2.5 rounded-sm border border-danger bg-danger-soft px-4 py-3 text-sm text-danger-foreground"
                    >
                      <AlertTriangle className="mt-0.5 h-4 w-4 shrink-0" aria-hidden="true" />
                      <span className="wrap-anywhere">{fileError}</span>
                    </div>
                  )}
                </div>
              ) : (
                <div className="space-y-5">
                  {/* Selected file header */}
                  <div className="flex flex-wrap items-center justify-between gap-3">
                    <div className="flex min-w-0 items-center gap-2.5 text-sm text-foreground">
                      <FileSpreadsheet
                        className="h-4 w-4 shrink-0 text-primary"
                        aria-hidden="true"
                      />
                      <span className="truncate font-medium">
                        {t('users.import.selectedFile', {
                          name: selectedFile.name,
                          size: formatFileSize(selectedFile.size),
                        })}
                      </span>
                    </div>
                    <Button
                      variant="ghost"
                      size="sm"
                      disabled={isImporting}
                      onClick={resetWorkflow}
                    >
                      <RotateCcw className="h-3.5 w-3.5" aria-hidden="true" />
                      <span>{t('users.import.chooseAnother')}</span>
                    </Button>
                  </div>

                  {fileError !== null && (
                    <div
                      role="alert"
                      className="flex items-start gap-2.5 rounded-sm border border-danger bg-danger-soft px-4 py-3 text-sm text-danger-foreground"
                    >
                      <AlertTriangle className="mt-0.5 h-4 w-4 shrink-0" aria-hidden="true" />
                      <span className="wrap-anywhere">{fileError}</span>
                    </div>
                  )}

                  {/* Preview counts summary */}
                  <SummaryStrip
                    metrics={[
                      {
                        label: t('users.import.summaryTotal'),
                        value: formatNumber(preview.total_rows),
                      },
                      {
                        label: t('users.import.summaryValid'),
                        value: formatNumber(preview.valid_rows),
                        tone: preview.valid_rows > 0 ? 'success' : 'default',
                      },
                      {
                        label: t('users.import.summaryErrors'),
                        value: formatNumber(preview.error_rows),
                        tone: preview.error_rows > 0 ? 'danger' : 'default',
                      },
                    ]}
                  />

                  {generatedPreviewCount > 0 && (
                    <p className="rounded-sm border border-warning bg-warning-soft px-4 py-2.5 text-xs leading-relaxed text-warning-foreground">
                      {t('users.import.autoPasswordPreviewNote', {
                        count: formatNumber(generatedPreviewCount),
                      })}
                    </p>
                  )}

                  {preview.valid_rows === 0 && (
                    <p
                      role="status"
                      className="rounded-sm border border-danger bg-danger-soft px-4 py-2.5 text-xs leading-relaxed text-danger-foreground"
                    >
                      {t('users.import.noValidRowsHint')}
                    </p>
                  )}

                  {preview.valid_rows > 0 && asyncJobId === null && (
                    <div className="rounded-sm border border-border bg-surface-muted/40 px-4 py-3">
                      <Checkbox
                        label={t('users.import.asyncToggleLabel')}
                        hint={t('users.import.asyncToggleHint')}
                        checked={runInBackground}
                        disabled={isImporting}
                        onChange={(event) => setRunInBackground(event.target.checked)}
                      />
                    </div>
                  )}

                  {asyncJobId !== null && (
                    <div
                      role="status"
                      aria-live="polite"
                      className={cn(
                        'space-y-2 rounded-sm border px-4 py-3.5 text-sm',
                        asyncJob?.status === 'completed'
                          ? 'border-success bg-success-soft text-success-foreground'
                          : asyncJob?.status === 'failed'
                            ? 'border-danger bg-danger-soft text-danger-foreground'
                            : 'border-primary/30 bg-surface-muted text-foreground',
                      )}
                    >
                      <div className="flex items-center gap-2 font-medium">
                        {asyncJobInFlight && (
                          <Loader2 className="h-4 w-4 animate-spin text-primary" aria-hidden="true" />
                        )}
                        {asyncJob?.status === 'completed' && (
                          <CheckCircle2 className="h-4 w-4 text-success" aria-hidden="true" />
                        )}
                        {asyncJob?.status === 'failed' && (
                          <AlertTriangle className="h-4 w-4 text-danger" aria-hidden="true" />
                        )}
                        <span>
                          {asyncJob?.status === 'completed'
                            ? t('users.import.asyncCompletedTitle')
                            : asyncJob?.status === 'failed'
                              ? t('users.import.asyncFailedTitle')
                              : t('users.import.asyncPolling', {
                                  status:
                                    asyncJob?.status === 'running'
                                      ? t('jobs.statusRunning')
                                      : t('jobs.statusQueued'),
                                })}
                        </span>
                      </div>
                      {asyncJob?.status === 'completed' && asyncJob.result !== undefined && (
                        <p className="text-xs">
                          {t('users.import.asyncCompletedDesc', {
                            total: formatNumber(
                              typeof asyncJob.result['total_rows'] === 'number'
                                ? asyncJob.result['total_rows']
                                : preview.total_rows,
                            ),
                            created: formatNumber(
                              typeof asyncJob.result['created_rows'] === 'number'
                                ? asyncJob.result['created_rows']
                                : 0,
                            ),
                            skipped: formatNumber(
                              typeof asyncJob.result['skipped_rows'] === 'number'
                                ? asyncJob.result['skipped_rows']
                                : 0,
                            ),
                            failed: formatNumber(
                              typeof asyncJob.result['failed_rows'] === 'number'
                                ? asyncJob.result['failed_rows']
                                : 0,
                            ),
                          })}
                        </p>
                      )}
                      {asyncJob?.status === 'failed' &&
                        asyncJob.error_message !== undefined &&
                        asyncJob.error_message !== null && (
                          <p className="text-xs">{asyncJob.error_message}</p>
                        )}
                      <p className="font-mono text-xs opacity-80">
                        {t('users.import.asyncJobId', { id: asyncJobId })}
                      </p>
                    </div>
                  )}

                  {/* Executing progress banner */}
                  {isImporting && asyncJobId === null && (
                    <div
                      role="status"
                      aria-live="polite"
                      className="space-y-2 rounded-sm border border-primary/30 bg-surface-muted px-4 py-3"
                    >
                      <div className="flex items-center gap-2.5 text-sm font-medium text-foreground">
                        <Loader2 className="h-4 w-4 animate-spin text-primary" aria-hidden="true" />
                        <span>
                          {t('users.import.executing', {
                            count: formatNumber(preview.valid_rows),
                          })}
                        </span>
                      </div>
                      <p className="text-xs text-text-muted">{t('users.import.executingHint')}</p>
                      <div className="h-1.5 w-full overflow-hidden rounded-full bg-border">
                        <div className="h-full w-1/2 animate-pulse rounded-full bg-primary" />
                      </div>
                    </div>
                  )}

                  <ImportPreviewTable
                    rows={preview.rows}
                    validCount={preview.valid_rows}
                    errorCount={preview.error_rows}
                  />
                </div>
              )}
            </div>

            {/* Stage 1 footer actions */}
            <div className="flex flex-col-reverse gap-2 border-t border-border px-5 py-4 sm:flex-row sm:items-center sm:justify-end sm:px-7">
              {asyncJob?.status === 'completed' ? (
                <>
                  <Button
                    variant="secondary"
                    onClick={resetWorkflow}
                    className="w-full sm:w-auto"
                  >
                    <RotateCcw className="h-4 w-4" aria-hidden="true" />
                    <span>{t('users.import.importAnother')}</span>
                  </Button>
                  <Button
                    variant="primary"
                    onClick={handleBackToUsers}
                    className="w-full sm:w-auto"
                  >
                    <span>{t('users.import.backToUsers')}</span>
                  </Button>
                </>
              ) : (
                <>
                  <Button
                    disabled={isImporting}
                    onClick={handleBackToUsers}
                    className="w-full sm:w-auto"
                  >
                    {t('common.cancel')}
                  </Button>
                  {preview !== null && (
                    <Button
                      variant="primary"
                      loading={isImporting}
                      disabled={preview.valid_rows === 0 || isImporting}
                      onClick={handleExecuteImport}
                      className="w-full sm:w-auto"
                    >
                      {!isImporting && <Upload className="h-4 w-4" aria-hidden="true" />}
                      <span>
                        {isImporting
                          ? t('users.import.executing', { count: formatNumber(preview.valid_rows) })
                          : preview.valid_rows === 1
                            ? t('users.import.executeOne')
                            : t('users.import.executeMany', {
                                count: formatNumber(preview.valid_rows),
                              })}
                      </span>
                    </Button>
                  )}
                </>
              )}
            </div>
          </>
        ) : (
          result !== null && (
            <>
              {/* Stage 2: Execution results & report */}
              <div className="space-y-5 px-5 py-6 sm:px-7">
                <div className="flex flex-col justify-between gap-4 sm:flex-row sm:items-start">
                  <div className="flex items-start gap-3">
                    <CheckCircle2
                      className="mt-0.5 h-5 w-5 shrink-0 text-success"
                      aria-hidden="true"
                    />
                    <div className="space-y-1">
                      <h2 className="text-base font-semibold text-foreground">
                        {t('users.import.resultHeading')}
                      </h2>
                      <p className="text-sm text-text-muted">
                        {t('users.import.resultSummary', {
                          created: formatNumber(result.created_rows),
                          skipped: formatNumber(result.skipped_rows),
                          failed: formatNumber(result.failed_rows),
                          total: formatNumber(result.total_rows),
                        })}
                      </p>
                    </div>
                  </div>

                  {generatedResultCount === 0 && (
                    <Button
                      variant="secondary"
                      size="sm"
                      className="shrink-0 self-start"
                      onClick={handleDownloadReport}
                    >
                      <Download className="h-3.5 w-3.5" aria-hidden="true" />
                      <span>{t('users.import.downloadReportCsv')}</span>
                    </Button>
                  )}
                </div>

                {/* Result summary metrics */}
                <SummaryStrip
                  metrics={[
                    {
                      label: t('users.import.summaryTotal'),
                      value: formatNumber(result.total_rows),
                    },
                    {
                      label: t('users.import.summaryCreated'),
                      value: formatNumber(result.created_rows),
                      tone: result.created_rows > 0 ? 'success' : 'default',
                    },
                    {
                      label: t('users.import.summarySkipped'),
                      value: formatNumber(result.skipped_rows),
                      tone: result.skipped_rows > 0 ? 'warning' : 'default',
                    },
                    {
                      label: t('users.import.summaryFailed'),
                      value: formatNumber(result.failed_rows),
                      tone: result.failed_rows > 0 ? 'danger' : 'default',
                    },
                  ]}
                />

                {/* One-time generated credentials banner */}
                {generatedResultCount > 0 && (
                  <div
                    role="status"
                    className={cn(
                      'flex flex-col justify-between gap-4 rounded-sm border px-4 py-3.5 sm:flex-row sm:items-center',
                      credentialsDownloaded
                        ? 'border-success bg-success-soft text-success-foreground'
                        : 'border-warning bg-warning-soft text-warning-foreground',
                    )}
                  >
                    <div className="space-y-1">
                      <p className="text-sm font-semibold">
                        {credentialsDownloaded
                          ? t('users.import.credentialsDownloaded')
                          : t('users.import.credentialsTitle')}
                      </p>
                      {!credentialsDownloaded && (
                        <p className="text-xs leading-relaxed">
                          {t('users.import.credentialsBody', {
                            count: formatNumber(generatedResultCount),
                          })}
                        </p>
                      )}
                    </div>
                    <Button
                      variant={credentialsDownloaded ? 'secondary' : 'primary'}
                      size="sm"
                      className="shrink-0 self-start sm:self-center"
                      onClick={handleDownloadReport}
                    >
                      <Download className="h-3.5 w-3.5" aria-hidden="true" />
                      <span>
                        {t('users.import.downloadCredentialsCsv', {
                          count: formatNumber(generatedResultCount),
                        })}
                      </span>
                    </Button>
                  </div>
                )}

                <ImportResultsTable
                  rows={result.rows}
                  createdCount={result.created_rows}
                  skippedCount={result.skipped_rows}
                  failedCount={result.failed_rows}
                />
              </div>

              {/* Stage 2 footer actions */}
              <div className="flex flex-col-reverse gap-2 border-t border-border px-5 py-4 sm:flex-row sm:items-center sm:justify-end sm:px-7">
                <Button
                  variant="secondary"
                  onClick={handleRequestReset}
                  className="w-full sm:w-auto"
                >
                  <RotateCcw className="h-4 w-4" aria-hidden="true" />
                  <span>{t('users.import.importAnother')}</span>
                </Button>
                <Button
                  variant="primary"
                  onClick={handleBackToUsers}
                  className="w-full sm:w-auto"
                >
                  <span>{t('users.import.backToUsers')}</span>
                </Button>
              </div>
            </>
          )
        )}
      </section>

      <ExtensionSlot name="admin.users.import" context={slotContext} />

      {/* Blocker dialog for undownloaded one-time credentials or in-flight import */}
      <Dialog
        open={leaveDialogOpen}
        onClose={handleLeaveDialogStay}
        title={t('users.import.leaveTitle')}
        size="sm"
        closeOnBackdrop={false}
        footer={
          <>
            {hasUndownloadedCredentials && (
              <Button variant="primary" onClick={handleLeaveDialogDownload}>
                <Download className="h-4 w-4" aria-hidden="true" />
                <span>{t('users.import.leaveDownloadNow')}</span>
              </Button>
            )}
            <Button variant={hasUndownloadedCredentials ? 'secondary' : 'primary'} onClick={handleLeaveDialogStay}>
              {t('users.import.leaveStay')}
            </Button>
            <Button variant="danger" onClick={handleLeaveDialogProceed}>
              {t('users.import.leaveAnyway')}
            </Button>
          </>
        }
      >
        <p className="text-sm leading-relaxed text-foreground">
          {isImporting
            ? t('users.import.leaveBodyImporting')
            : t('users.import.leaveBodyCredentials', {
                count: formatNumber(generatedResultCount),
              })}
        </p>
      </Dialog>
    </div>
  )
}
