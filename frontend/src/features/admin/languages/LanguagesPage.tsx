import { Download, FileDiff, Power, Trash2, Upload } from 'lucide-react'
import { useState } from 'react'
import { Link } from 'react-router'
import { ApiError } from '../../../api/types.ts'
import type { LanguagePackSummary } from '../../../api/types.ts'
import { Button, Dialog, StatusIndicator, buttonClassName, cn } from '../../../components/ui/index.ts'
import {
  fetchLanguageBundle,
  loadEnDictionary,
  useI18n,
} from '../../../core/i18n/index.ts'
import { idMessages } from '../../../core/i18n/locales/id.ts'
import {
  buildFullExportPack,
  buildMissingKeysExportPack,
  serializeLanguagePackJson,
} from '../../../core/i18n/packUtils.ts'
import { ErrorNotice } from '../../courses/components/Feedback.tsx'
import { extractProblemError } from '../../iam/utils/formatters.ts'
import { IMPORT_LANGUAGE_ROUTE } from '../utils/routes.ts'
import { downloadJsonFile } from './api.ts'
import {
  useAdminLanguagesQuery,
  useDeleteLanguagePackMutation,
  useUpdateLanguagePackMutation,
} from './hooks.ts'

const TOTAL_CATALOG_KEYS = Object.keys(idMessages).length

type NoticeState = {
  readonly tone: 'success' | 'danger' | 'info'
  readonly message: string
}

/** The Languages tab of General & Language: /admin/languages. The page title is AdminTabbedPage's. */
export function LanguagesPage() {
  const { t, formatNumber } = useI18n()
  const query = useAdminLanguagesQuery()
  const updateMutation = useUpdateLanguagePackMutation()
  const deleteMutation = useDeleteLanguagePackMutation()

  const [notice, setNotice] = useState<NoticeState | null>(null)
  const [busyCode, setBusyCode] = useState<string | null>(null)
  const [deleting, setDeleting] = useState<LanguagePackSummary | null>(null)

  const items = query.data?.items ?? []

  const handleDownloadBuiltinTemplate = async (pack: LanguagePackSummary): Promise<void> => {
    setNotice(null)
    setBusyCode(`tpl:${pack.code}`)
    try {
      const sourceLocale = pack.code === 'en' ? 'en' : 'id'
      const catalog = sourceLocale === 'en' ? await loadEnDictionary() : idMessages
      const exported = buildFullExportPack(catalog, sourceLocale, {
        code: pack.code,
        name: pack.name,
        native_name: pack.native_name,
        bcp47: pack.bcp47,
        dir: pack.dir,
      })
      const filename = `elgo-lang-template-${pack.code}.json`
      downloadJsonFile(filename, serializeLanguagePackJson(exported))
      setNotice({ tone: 'success', message: t('admin.languages.downloadSuccess', { filename }) })
    } catch (error: unknown) {
      setNotice({
        tone: 'danger',
        message: extractProblemError(error, t('admin.languages.actionError')).message,
      })
    } finally {
      setBusyCode(null)
    }
  }

  const handleDownloadCustomPack = async (
    pack: LanguagePackSummary,
    mode: 'full' | 'delta',
  ): Promise<void> => {
    setNotice(null)
    setBusyCode(`${mode}:${pack.code}`)
    try {
      const bundle = await fetchLanguageBundle(pack.code, { authenticated: true })
      const meta = {
        code: bundle.code,
        name: bundle.name,
        native_name: bundle.native_name,
        bcp47: bundle.bcp47,
        dir: bundle.dir,
      }
      if (mode === 'delta') {
        const delta = buildMissingKeysExportPack(idMessages, bundle.messages, 'id', meta)
        if (delta.missingCount === 0) {
          setNotice({ tone: 'info', message: t('admin.languages.deltaUpToDate') })
          return
        }
        const filename = `elgo-lang-delta-${pack.code}.json`
        downloadJsonFile(filename, serializeLanguagePackJson(delta.pack))
        setNotice({ tone: 'success', message: t('admin.languages.downloadSuccess', { filename }) })
        return
      }
      const fullPack = buildFullExportPack(bundle.messages, 'id', meta)
      const filename = `elgo-lang-${pack.code}.json`
      downloadJsonFile(filename, serializeLanguagePackJson(fullPack))
      setNotice({ tone: 'success', message: t('admin.languages.downloadSuccess', { filename }) })
    } catch (error: unknown) {
      setNotice({
        tone: 'danger',
        message: extractProblemError(error, t('admin.languages.actionError')).message,
      })
    } finally {
      setBusyCode(null)
    }
  }

  const handleToggleEnabled = async (pack: LanguagePackSummary): Promise<void> => {
    setNotice(null)
    setBusyCode(`toggle:${pack.code}`)
    try {
      const nextEnabled = !pack.is_enabled
      await updateMutation.mutateAsync({
        code: pack.code,
        body: { is_enabled: nextEnabled },
      })
      setNotice({
        tone: 'success',
        message: nextEnabled
          ? t('admin.languages.toggleSuccessEnabled', { name: pack.native_name })
          : t('admin.languages.toggleSuccessDisabled', { name: pack.native_name }),
      })
    } catch (error: unknown) {
      const message =
        error instanceof ApiError && error.code === 'language_in_use_as_default'
          ? t('admin.languages.conflictDefaultError')
          : extractProblemError(error, t('admin.languages.actionError')).message
      setNotice({ tone: 'danger', message })
    } finally {
      setBusyCode(null)
    }
  }

  const confirmDelete = async (): Promise<void> => {
    if (deleting === null) {
      return
    }
    const target = deleting
    setNotice(null)
    try {
      await deleteMutation.mutateAsync(target.code)
      setDeleting(null)
      setNotice({
        tone: 'success',
        message: t('admin.languages.deleteSuccess', { name: target.native_name }),
      })
    } catch (error: unknown) {
      setDeleting(null)
      const message =
        error instanceof ApiError && error.code === 'language_in_use_as_default'
          ? t('admin.languages.conflictDefaultError')
          : extractProblemError(error, t('admin.languages.actionError')).message
      setNotice({ tone: 'danger', message })
    }
  }

  return (
    <div className="space-y-6">
      <header className="flex flex-wrap items-end justify-between gap-4">
        <div className="space-y-1">
          <h2 className="font-display text-xl font-medium tracking-tight text-foreground">
            {t('admin.languages.title')}
          </h2>
          <p className="max-w-2xl text-sm text-text-muted">{t('admin.languages.subtitle')}</p>
          <p className="font-mono text-xs text-text-muted tabular-nums">
            {t('admin.languages.catalogInfo', { count: formatNumber(TOTAL_CATALOG_KEYS) })}
          </p>
        </div>
        <Link to={IMPORT_LANGUAGE_ROUTE} className={buttonClassName('primary', 'md')}>
          <Upload className="h-4 w-4" aria-hidden="true" />
          <span>{t('admin.languages.importAction')}</span>
        </Link>
      </header>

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

      {query.isError ? (
        <ErrorNotice
          message={extractProblemError(query.error, t('admin.languages.loadError')).message}
          onRetry={() => void query.refetch()}
        />
      ) : query.isPending ? (
        <p aria-live="polite" className="py-10 text-center text-sm text-text-muted">
          {t('admin.languages.loading')}
        </p>
      ) : (
        <div className="overflow-x-auto rounded-md border border-border bg-surface shadow-card">
          <table className="w-full text-start text-sm">
            <thead className="border-b border-border text-xs text-text-muted">
              <tr>
                <th scope="col" className="px-5 py-3 text-start font-medium">
                  {t('admin.languages.colLanguage')}
                </th>
                <th scope="col" className="px-4 py-3 text-start font-medium">
                  {t('admin.languages.colDirection')}
                </th>
                <th scope="col" className="px-4 py-3 text-start font-medium">
                  {t('admin.languages.colCoverage')}
                </th>
                <th scope="col" className="px-4 py-3 text-start font-medium">
                  {t('admin.languages.colStatus')}
                </th>
                <th scope="col" className="px-5 py-3 text-end font-medium">
                  {t('admin.languages.colActions')}
                </th>
              </tr>
            </thead>
            <tbody className="divide-y divide-border">
              {items.map((pack) => {
                const translated = pack.is_builtin
                  ? TOTAL_CATALOG_KEYS
                  : Math.min(pack.key_count, TOTAL_CATALOG_KEYS)
                const percent =
                  TOTAL_CATALOG_KEYS === 0
                    ? 100
                    : Math.min(100, Math.round((translated / TOTAL_CATALOG_KEYS) * 100))
                const missing = Math.max(0, TOTAL_CATALOG_KEYS - translated)

                return (
                  <tr key={pack.code}>
                    <td className="px-5 py-4 align-top">
                      <div className="space-y-1">
                        <div className="flex flex-wrap items-center gap-2">
                          <span className="font-medium text-foreground" lang={pack.code}>
                            {pack.native_name}
                          </span>
                          <span className="text-xs text-text-muted">({pack.name})</span>
                          {pack.is_builtin && (
                            <span className="rounded-sm border border-border bg-surface-muted px-1.5 py-0.5 text-xs text-text-muted">
                              {t('admin.languages.builtinBadge')}
                            </span>
                          )}
                          {pack.is_default && (
                            <span className="rounded-sm bg-accent-soft px-1.5 py-0.5 text-xs font-medium text-accent-foreground">
                              {t('admin.languages.defaultBadge')}
                            </span>
                          )}
                        </div>
                        <p className="font-mono text-xs text-text-muted">
                          <span translate="no">{pack.code}</span> ·{' '}
                          <span translate="no">{pack.bcp47}</span>
                          {!pack.is_builtin && ` · v${pack.version}`}
                        </p>
                      </div>
                    </td>

                    <td className="px-4 py-4 align-top whitespace-nowrap">
                      <span className="font-mono text-xs text-text-muted">
                        {pack.dir === 'rtl'
                          ? t('admin.languages.directionRtl')
                          : t('admin.languages.directionLtr')}
                      </span>
                    </td>

                    <td className="min-w-48 px-4 py-4 align-top">
                      <div className="space-y-1.5">
                        <p className="font-mono text-xs text-foreground tabular-nums">
                          {pack.is_builtin
                            ? t('admin.languages.coverageComplete')
                            : t('admin.languages.coverageRatio', {
                                translated: formatNumber(translated),
                                total: formatNumber(TOTAL_CATALOG_KEYS),
                                percent: formatNumber(percent),
                              })}
                        </p>
                        <div
                          aria-hidden="true"
                          className="h-1.5 w-full overflow-hidden rounded-full bg-surface-muted"
                        >
                          <div
                            className={cn(
                              'h-full rounded-full transition-all',
                              percent === 100 ? 'bg-success' : 'bg-primary',
                            )}
                            style={{ width: `${percent}%` }}
                          />
                        </div>
                        {!pack.is_builtin && missing > 0 && (
                          <p className="text-xs text-text-muted">
                            {t('admin.languages.missingKeysNote', {
                              count: formatNumber(missing),
                            })}
                          </p>
                        )}
                      </div>
                    </td>

                    <td className="px-4 py-4 align-top whitespace-nowrap">
                      <StatusIndicator
                        label={pack.is_enabled ? t('common.active') : t('common.inactive')}
                        tone={pack.is_enabled ? 'success' : 'neutral'}
                        variant="quiet"
                      />
                    </td>

                    <td className="px-5 py-4 text-end align-top">
                      <div className="inline-flex flex-wrap items-center justify-end gap-1.5">
                        {pack.is_builtin ? (
                          <Button
                            variant="secondary"
                            size="sm"
                            loading={busyCode === `tpl:${pack.code}`}
                            disabled={busyCode !== null}
                            onClick={() => void handleDownloadBuiltinTemplate(pack)}
                          >
                            <Download className="h-3.5 w-3.5" aria-hidden="true" />
                            <span>{t('admin.languages.downloadTemplate')}</span>
                          </Button>
                        ) : (
                          <>
                            {missing > 0 && (
                              <Button
                                variant="secondary"
                                size="sm"
                                loading={busyCode === `delta:${pack.code}`}
                                disabled={busyCode !== null}
                                onClick={() => void handleDownloadCustomPack(pack, 'delta')}
                              >
                                <FileDiff className="h-3.5 w-3.5" aria-hidden="true" />
                                <span>{t('admin.languages.downloadDelta')}</span>
                              </Button>
                            )}
                            <Button
                              variant="ghost"
                              size="sm"
                              loading={busyCode === `full:${pack.code}`}
                              disabled={busyCode !== null}
                              onClick={() => void handleDownloadCustomPack(pack, 'full')}
                            >
                              <Download className="h-3.5 w-3.5" aria-hidden="true" />
                              <span>{t('admin.languages.downloadFull')}</span>
                            </Button>
                            <Button
                              variant="ghost"
                              size="sm"
                              loading={busyCode === `toggle:${pack.code}`}
                              disabled={busyCode !== null || (pack.is_default && pack.is_enabled)}
                              title={
                                pack.is_default && pack.is_enabled
                                  ? t('admin.languages.toggleDefaultTooltip')
                                  : undefined
                              }
                              onClick={() => void handleToggleEnabled(pack)}
                            >
                              <Power className="h-3.5 w-3.5" aria-hidden="true" />
                              <span>
                                {pack.is_enabled
                                  ? t('admin.languages.disableAction')
                                  : t('admin.languages.enableAction')}
                              </span>
                            </Button>
                            <Button
                              variant="ghost-danger"
                              size="sm"
                              disabled={busyCode !== null || pack.is_default}
                              title={
                                pack.is_default
                                  ? t('admin.languages.deleteDefaultTooltip')
                                  : t('admin.languages.deleteAction')
                              }
                              aria-label={t('admin.languages.deleteAction')}
                              onClick={() => setDeleting(pack)}
                            >
                              <Trash2 className="h-3.5 w-3.5" aria-hidden="true" />
                            </Button>
                          </>
                        )}
                      </div>
                    </td>
                  </tr>
                )
              })}
            </tbody>
          </table>
        </div>
      )}

      {deleting !== null && (
        <Dialog
          open
          onClose={() => setDeleting(null)}
          title={t('admin.languages.deleteDialogTitle')}
          size="sm"
          footer={
            <>
              <Button
                variant="secondary"
                disabled={deleteMutation.isPending}
                onClick={() => setDeleting(null)}
              >
                {t('common.cancel')}
              </Button>
              <Button
                variant="danger"
                loading={deleteMutation.isPending}
                onClick={() => void confirmDelete()}
              >
                {deleteMutation.isPending
                  ? t('common.deleting')
                  : t('admin.languages.deleteConfirm')}
              </Button>
            </>
          }
        >
          <p className="text-sm text-text-muted">
            {t('admin.languages.deleteDialogBody', {
              name: deleting.native_name,
              code: deleting.code,
            })}
          </p>
        </Dialog>
      )}
    </div>
  )
}
