import {
  BookOpen,
  ChevronLeft,
  ChevronRight,
  CircleAlert,
  CircleCheck,
  Eraser,
  FileText,
  FolderTree,
  HardDrive,
  Layers,
  Loader2,
  RotateCcw,
  Save,
  TimerReset,
  Trash2,
  UserRound,
} from 'lucide-react'
import type { LucideIcon } from 'lucide-react'
import { useState } from 'react'
import { useSearchParams } from 'react-router'
import { ApiError } from '../../../api/types.ts'
import {
  Button,
  Dialog,
  Input,
  Select,
  Table,
  TableBody,
  TableCell,
  TableEmpty,
  TableHead,
  TableHeaderCell,
  TableRow,
  cn,
} from '../../../components/ui/index.ts'
import { useI18n } from '../../../core/i18n/index.ts'
import { useBackgroundJobQuery } from '../../completion/hooks/useCompletionQueries.ts'
import {
  usePageParam,
  useSearchParamInput,
  useUpdateParams,
} from '../../courses/hooks/useUrlState.ts'
import {
  useEmptyTrashMutation,
  usePurgeTrashItemMutation,
  useRestoreTrashItemMutation,
  useStartStorageCleanupMutation,
  useTrashListQuery,
  useTrashSettingsQuery,
  useUpdateTrashSettingsMutation,
} from './hooks.ts'
import {
  TRASH_FILTERS,
  TRASH_PAGE_SIZE,
  TRASH_TYPE_LABEL_KEYS,
  canEmptyTrash,
  confirmationMatches,
  countForFilter,
  formatBytes,
  isEntityType,
  normalizeSearch,
  pageCount,
  pageRange,
  parseCleanupResult,
  retentionOptions,
  trashErrorKey,
} from './trashLogic.ts'
import type {
  EmptyTrashResult,
  TrashEntityType,
  TrashItem,
  TrashTypeFilter,
} from './types.ts'

type Notice = { readonly tone: 'success' | 'danger'; readonly message: string }

const TYPE_ICONS: Readonly<Record<TrashEntityType, LucideIcon>> = {
  course: BookOpen,
  section: Layers,
  activity: FileText,
  category: FolderTree,
  user: UserRound,
}

function parseFilter(raw: string | null): TrashTypeFilter {
  return TRASH_FILTERS.find((filter) => filter === raw) ?? 'all'
}

/** Site Administration -> Trash & Storage: /admin/trash */
export function TrashStoragePage() {
  const { t, formatDate, formatNumber, locale, siteSettings } = useI18n()
  const bcp47 = siteSettings.supported_locales.find((item) => item.code === locale)?.bcp47 ?? locale
  const bytes = (value: number): string => formatBytes(value, bcp47)
  const errorText = (error: unknown): string =>
    t(error instanceof ApiError ? trashErrorKey(error.code, error.status) : 'admin.trash.error.generic')

  // Filter, search and page live in the address, like the other admin lists.
  const [params] = useSearchParams()
  const filter = parseFilter(params.get('type'))
  const search = useSearchParamInput('q')
  const [page, setPage] = usePageParam()
  const updateParams = useUpdateParams()
  const committedSearch = normalizeSearch(search.committed)

  const listQuery = useTrashListQuery({ filter, search: committedSearch, page: page - 1 })
  // The metrics and Empty Trash ignore the search.
  const overallQuery = useTrashListQuery({ filter: 'all', search: '', page: 0, pageSize: 1 })
  const settingsQuery = useTrashSettingsQuery()

  const restoreMutation = useRestoreTrashItemMutation()
  const purgeMutation = usePurgeTrashItemMutation()
  const emptyMutation = useEmptyTrashMutation()
  const settingsMutation = useUpdateTrashSettingsMutation()
  const cleanupMutation = useStartStorageCleanupMutation()

  const [notice, setNotice] = useState<Notice | null>(null)
  const [restoringId, setRestoringId] = useState<string | null>(null)
  const [purging, setPurging] = useState<TrashItem | null>(null)
  const [purgeError, setPurgeError] = useState<string | null>(null)
  const [emptyOpen, setEmptyOpen] = useState(false)
  const [emptyTyped, setEmptyTyped] = useState('')
  const [emptyResult, setEmptyResult] = useState<EmptyTrashResult | null>(null)
  const [emptyError, setEmptyError] = useState<string | null>(null)
  const [retentionDraft, setRetentionDraft] = useState<number | null>(null)
  const [cleanupJobId, setCleanupJobId] = useState<string | null>(null)
  const jobQuery = useBackgroundJobQuery(cleanupJobId)

  const list = listQuery.data
  const items = list?.items ?? []
  const total = list?.total ?? 0
  const overallCounts = overallQuery.data?.counts
  const reclaimable = overallQuery.data?.reclaimable_bytes ?? list?.reclaimable_bytes ?? 0
  const pages = pageCount(total, TRASH_PAGE_SIZE)
  const range = pageRange(page - 1, items.length, TRASH_PAGE_SIZE)
  const emptyCount = countForFilter(overallCounts, filter)

  const savedRetention = settingsQuery.data?.retention_days
  const retention = retentionDraft ?? savedRetention ?? 0
  const retentionDirty = retentionDraft !== null && retentionDraft !== savedRetention

  const setFilter = (next: TrashTypeFilter): void => {
    updateParams({ type: next === 'all' ? null : next, page: null })
  }

  const handleRestore = async (item: TrashItem): Promise<void> => {
    setNotice(null)
    setRestoringId(item.id)
    try {
      await restoreMutation.mutateAsync({ entityType: item.entity_type, id: item.id })
      setNotice({ tone: 'success', message: t('admin.trash.restored', { title: item.title }) })
      if (items.length === 1 && page > 1) {
        setPage(page - 1)
      }
    } catch (error: unknown) {
      setNotice({ tone: 'danger', message: errorText(error) })
    } finally {
      setRestoringId(null)
    }
  }

  const confirmPurge = async (): Promise<void> => {
    if (purging === null) {
      return
    }
    setPurgeError(null)
    try {
      const result = await purgeMutation.mutateAsync({ entityType: purging.entity_type, id: purging.id })
      setNotice({
        tone: 'success',
        message: t('admin.trash.purged', { title: purging.title, bytes: bytes(result.freed_bytes) }),
      })
      setPurging(null)
      if (items.length === 1 && page > 1) {
        setPage(page - 1)
      }
    } catch (error: unknown) {
      setPurgeError(errorText(error))
    }
  }

  const openEmpty = (): void => {
    setNotice(null)
    setEmptyTyped('')
    setEmptyResult(null)
    setEmptyError(null)
    setEmptyOpen(true)
  }

  const closeEmpty = (): void => {
    if (emptyMutation.isPending) {
      return
    }
    setEmptyOpen(false)
    if (emptyResult !== null) {
      setPage(1)
    }
  }

  const confirmEmpty = async (): Promise<void> => {
    setEmptyError(null)
    try {
      const result = await emptyMutation.mutateAsync(
        isEntityType(filter) ? { entity_type: filter } : {},
      )
      setEmptyResult(result)
    } catch (error: unknown) {
      setEmptyError(errorText(error))
    }
  }

  const saveRetention = async (): Promise<void> => {
    setNotice(null)
    try {
      await settingsMutation.mutateAsync(retention)
      setRetentionDraft(null)
      setNotice({ tone: 'success', message: t('admin.trash.retentionSaved') })
    } catch (error: unknown) {
      setNotice({ tone: 'danger', message: errorText(error) })
    }
  }

  const startCleanup = async (): Promise<void> => {
    setNotice(null)
    try {
      const job = await cleanupMutation.mutateAsync()
      setCleanupJobId(job.id)
    } catch (error: unknown) {
      setNotice({ tone: 'danger', message: errorText(error) })
    }
  }

  const job = jobQuery.data
  const cleanupBusy =
    cleanupMutation.isPending || job?.status === 'queued' || job?.status === 'running'
  const cleanupSummary = job?.status === 'completed' ? parseCleanupResult(job.result) : null

  const retentionLabel = (days: number): string =>
    days === 0
      ? t('admin.trash.retentionPresetOff')
      : t('admin.trash.retentionPresetDays', { days: formatNumber(days) })

  const emptyWord = t('admin.trash.emptyConfirmWord')

  return (
    <div className="space-y-6">
      <header className="space-y-1 border-b border-border pb-5">
        <h1 className="font-display text-2xl font-medium tracking-tight text-foreground sm:text-3xl">
          {t('admin.trash.title')}
        </h1>
        <p className="max-w-2xl text-sm text-text-muted">{t('admin.trash.subtitle')}</p>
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

      {/* Metrics */}
      <dl className="grid grid-cols-1 gap-4 sm:grid-cols-3">
        <div className="rounded-md border border-border bg-surface p-5 shadow-card">
          <dt className="flex items-center gap-2 text-xs font-medium text-text-muted">
            <Trash2 className="h-3.5 w-3.5" aria-hidden="true" />
            {t('admin.trash.metricItems')}
          </dt>
          <dd className="mt-2 font-display text-2xl font-medium tabular-nums text-foreground">
            {overallCounts === undefined ? '—' : formatNumber(overallCounts.all)}
          </dd>
        </div>
        <div className="rounded-md border border-border bg-surface p-5 shadow-card">
          <dt className="flex items-center gap-2 text-xs font-medium text-text-muted">
            <HardDrive className="h-3.5 w-3.5" aria-hidden="true" />
            {t('admin.trash.metricReclaimable')}
          </dt>
          <dd className="mt-2 font-display text-2xl font-medium tabular-nums text-foreground">
            {overallQuery.data === undefined && list === undefined ? '—' : bytes(reclaimable)}
          </dd>
          <dd className="mt-1 text-xs text-text-muted">{t('admin.trash.metricReclaimableHint')}</dd>
        </div>
        <div className="rounded-md border border-border bg-surface p-5 shadow-card">
          <dt className="flex items-center gap-2 text-xs font-medium text-text-muted">
            <TimerReset className="h-3.5 w-3.5" aria-hidden="true" />
            {t('admin.trash.metricRetention')}
          </dt>
          <dd className="mt-2 font-display text-2xl font-medium tabular-nums text-foreground">
            {savedRetention === undefined
              ? '—'
              : savedRetention === 0
                ? t('admin.trash.retentionOff')
                : t('admin.trash.retentionOn', { days: formatNumber(savedRetention) })}
          </dd>
        </div>
      </dl>

      <div className="grid grid-cols-1 gap-6 lg:grid-cols-2 lg:items-start">
        {/* Retention */}
        <section
          aria-labelledby="trash-retention-heading"
          className="space-y-4 rounded-md border border-border bg-surface p-6 shadow-card"
        >
          <div className="space-y-1">
            <h2
              id="trash-retention-heading"
              className="font-display text-lg font-medium tracking-tight text-foreground"
            >
              {t('admin.trash.retentionTitle')}
            </h2>
            <p className="text-sm text-text-muted">{t('admin.trash.retentionHint')}</p>
          </div>
          <div className="flex flex-col gap-3 sm:flex-row sm:items-end">
            <div className="w-full sm:max-w-xs">
              <Select
                label={t('admin.trash.retentionLabel')}
                name="trash-retention"
                value={String(retention)}
                disabled={settingsQuery.isPending || settingsMutation.isPending}
                onChange={(event) => setRetentionDraft(Number(event.target.value))}
                options={retentionOptions(savedRetention).map((days) => ({
                  value: String(days),
                  label: retentionLabel(days),
                }))}
              />
            </div>
            <Button
              variant="primary"
              loading={settingsMutation.isPending}
              disabled={!retentionDirty || settingsMutation.isPending}
              onClick={() => void saveRetention()}
            >
              <Save className="h-4 w-4" aria-hidden="true" />
              <span>{t('admin.trash.retentionSave')}</span>
            </Button>
          </div>
          {settingsQuery.data?.updated_at !== undefined && (
            <p className="text-xs text-text-muted">
              {t('admin.trash.retentionUpdatedAt', {
                date: formatDate(settingsQuery.data.updated_at, { dateStyle: 'medium', timeStyle: 'short' }),
              })}
            </p>
          )}
        </section>

        {/* Orphaned files */}
        <section
          aria-labelledby="trash-cleanup-heading"
          className="space-y-4 rounded-md border border-border bg-surface p-6 shadow-card"
        >
          <div className="space-y-1">
            <h2
              id="trash-cleanup-heading"
              className="font-display text-lg font-medium tracking-tight text-foreground"
            >
              {t('admin.trash.cleanupTitle')}
            </h2>
            <p className="text-sm text-text-muted">{t('admin.trash.cleanupHint')}</p>
          </div>
          <Button
            variant="secondary"
            loading={cleanupBusy}
            disabled={cleanupBusy}
            onClick={() => void startCleanup()}
          >
            <Eraser className="h-4 w-4" aria-hidden="true" />
            <span>{t('admin.trash.cleanupAction')}</span>
          </Button>
          <div aria-live="polite" className="text-sm">
            {job !== undefined && (job.status === 'queued' || job.status === 'running') && (
              <p className="flex items-center gap-2 text-text-muted">
                <Loader2 className="h-4 w-4 animate-spin" aria-hidden="true" />
                {job.status === 'queued' ? t('admin.trash.cleanupQueued') : t('admin.trash.cleanupRunning')}
              </p>
            )}
            {job?.status === 'completed' && (
              <div className="space-y-1 rounded-sm border border-success bg-success-soft px-3 py-2 text-success-foreground">
                <p className="flex items-center gap-2 font-medium">
                  <CircleCheck className="h-4 w-4" aria-hidden="true" />
                  {t('admin.trash.cleanupDone')}
                </p>
                {cleanupSummary !== null && (
                  <p className="tabular-nums">
                    {t('admin.trash.cleanupSummary', {
                      scanned: formatNumber(cleanupSummary.scanned),
                      deleted: formatNumber(cleanupSummary.deleted),
                      bytes: bytes(cleanupSummary.deletedBytes),
                      recent: formatNumber(cleanupSummary.recent),
                      failed: formatNumber(cleanupSummary.failed),
                    })}
                  </p>
                )}
              </div>
            )}
            {job?.status === 'failed' && (
              <p role="alert" className="flex items-center gap-2 text-danger">
                <CircleAlert className="h-4 w-4" aria-hidden="true" />
                {t('admin.trash.cleanupFailed', { message: job.error_message ?? '' })}
              </p>
            )}
            {jobQuery.isError && (
              <p role="alert" className="text-danger">
                {errorText(jobQuery.error)}
              </p>
            )}
          </div>
        </section>
      </div>

      {/* Items */}
      <section aria-label={t('admin.trash.title')} className="space-y-4">
        <div className="flex flex-col gap-3 xl:flex-row xl:items-center xl:justify-between">
          <div role="group" aria-label={t('admin.trash.filterLabel')} className="flex flex-wrap gap-1.5">
            {TRASH_FILTERS.map((option) => {
              const active = option === filter
              return (
                <button
                  key={option}
                  type="button"
                  aria-pressed={active}
                  onClick={() => setFilter(option)}
                  className={cn(
                    'inline-flex h-8 items-center gap-1.5 rounded-sm border px-3 text-xs font-medium transition-colors',
                    'focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-primary',
                    active
                      ? 'border-primary bg-primary text-primary-foreground'
                      : 'border-border bg-surface text-text-muted hover:bg-surface-muted hover:text-foreground',
                  )}
                >
                  <span>{t(TRASH_TYPE_LABEL_KEYS[option])}</span>
                  <span
                    className={cn(
                      'rounded-sm px-1.5 tabular-nums',
                      active ? 'bg-primary-hover' : 'bg-surface-muted',
                    )}
                  >
                    {formatNumber(countForFilter(list?.counts, option))}
                  </span>
                </button>
              )
            })}
          </div>

          <div className="flex flex-col gap-2 sm:flex-row sm:items-center">
            <div className="w-full sm:w-72">
              <Input
                type="search"
                name="trash-search"
                aria-label={t('admin.trash.searchLabel')}
                placeholder={t('admin.trash.searchPlaceholder')}
                value={search.input}
                maxLength={200}
                spellCheck={false}
                onChange={(event) => search.onChange(event.target.value)}
              />
            </div>
            {canEmptyTrash(emptyCount) && (
              <Button variant="danger" onClick={openEmpty} className="whitespace-nowrap">
                <Trash2 className="h-4 w-4" aria-hidden="true" />
                <span>{t('admin.trash.emptyAction')}</span>
              </Button>
            )}
          </div>
        </div>

        {listQuery.isError && (
          <div
            role="alert"
            className="flex flex-wrap items-center justify-between gap-3 rounded-sm border border-danger bg-danger-soft px-4 py-3 text-sm text-danger-foreground"
          >
            <span>{t('admin.trash.loadError')}</span>
            <Button variant="secondary" size="sm" onClick={() => void listQuery.refetch()}>
              {t('common.retry')}
            </Button>
          </div>
        )}

        <Table>
          <TableHead>
            <TableRow>
              <TableHeaderCell compact>{t('admin.trash.colName')}</TableHeaderCell>
              <TableHeaderCell compact>{t('admin.trash.colType')}</TableHeaderCell>
              <TableHeaderCell compact>{t('admin.trash.colParent')}</TableHeaderCell>
              <TableHeaderCell compact className="whitespace-nowrap">
                {t('admin.trash.colDeletedAt')}
              </TableHeaderCell>
              <TableHeaderCell compact className="whitespace-nowrap text-end">
                {t('admin.trash.colSize')}
              </TableHeaderCell>
              <TableHeaderCell compact className="text-end">
                {t('admin.trash.colActions')}
              </TableHeaderCell>
            </TableRow>
          </TableHead>
          <TableBody>
            {listQuery.isPending ? (
              <TableEmpty colSpan={6} message={t('admin.trash.loading')} />
            ) : items.length === 0 ? (
              <TableEmpty
                colSpan={6}
                message={
                  committedSearch !== '' || filter !== 'all'
                    ? t('admin.trash.noMatches')
                    : t('admin.trash.emptyState')
                }
              />
            ) : (
              items.map((item) => {
                const Icon = TYPE_ICONS[item.entity_type]
                const restoreBlock =
                  item.restore_blocker !== undefined ? t(trashErrorKey(item.restore_blocker)) : null
                const purgeBlock =
                  item.purge_blocker !== undefined ? t(trashErrorKey(item.purge_blocker)) : null
                return (
                  <TableRow key={`${item.entity_type}:${item.id}`}>
                    <TableCell compact className="min-w-52 align-top">
                      <p className="font-medium break-words text-foreground">{item.title}</p>
                      {item.subtitle !== '' && (
                        <p className="text-xs break-all text-text-muted">{item.subtitle}</p>
                      )}
                      {restoreBlock !== null && (
                        <p className="mt-1 text-xs text-warning-foreground">{restoreBlock}</p>
                      )}
                      {purgeBlock !== null && (
                        <p className="mt-1 text-xs text-text-muted">{purgeBlock}</p>
                      )}
                    </TableCell>
                    <TableCell compact className="align-top whitespace-nowrap">
                      <span className="inline-flex items-center gap-1.5 text-xs text-text-muted">
                        <Icon className="h-3.5 w-3.5" aria-hidden="true" />
                        {t(TRASH_TYPE_LABEL_KEYS[item.entity_type])}
                      </span>
                    </TableCell>
                    <TableCell compact className="max-w-56 align-top text-xs break-words text-text-muted">
                      {item.parent_label ?? '—'}
                    </TableCell>
                    <TableCell compact className="align-top text-xs whitespace-nowrap text-text-muted tabular-nums">
                      <time dateTime={item.deleted_at}>
                        {formatDate(item.deleted_at, { dateStyle: 'medium', timeStyle: 'short' })}
                      </time>
                    </TableCell>
                    <TableCell compact className="align-top text-end text-xs whitespace-nowrap text-foreground tabular-nums">
                      {bytes(item.estimated_bytes)}
                    </TableCell>
                    <TableCell compact className="align-top text-end whitespace-nowrap">
                      <div className="inline-flex items-center justify-end gap-1">
                        <Button
                          variant="secondary"
                          size="sm"
                          loading={restoringId === item.id}
                          disabled={!item.can_restore || restoringId !== null}
                          title={restoreBlock ?? undefined}
                          onClick={() => void handleRestore(item)}
                        >
                          <RotateCcw className="h-3.5 w-3.5" aria-hidden="true" />
                          <span>{t('admin.trash.restoreAction')}</span>
                        </Button>
                        <Button
                          variant="ghost-danger"
                          size="sm"
                          disabled={!item.can_purge}
                          title={purgeBlock ?? undefined}
                          onClick={() => {
                            setPurgeError(null)
                            setPurging(item)
                          }}
                        >
                          <Trash2 className="h-3.5 w-3.5" aria-hidden="true" />
                          <span>{t('admin.trash.purgeAction')}</span>
                        </Button>
                      </div>
                    </TableCell>
                  </TableRow>
                )
              })
            )}
          </TableBody>
        </Table>

        {total > 0 && (
          <div className="flex items-center justify-between gap-3 text-xs text-text-muted">
            <span className="tabular-nums" aria-live="polite">
              {t('admin.trash.pageInfo', {
                from: formatNumber(range.from),
                to: formatNumber(range.to),
                total: formatNumber(total),
              })}
              {listQuery.isFetching && !listQuery.isPending && ` · ${t('common.updating')}`}
            </span>
            <div className="flex items-center gap-1">
              <Button
                variant="ghost"
                size="sm"
                disabled={page <= 1}
                onClick={() => setPage(page - 1)}
                aria-label={t('common.previous')}
              >
                <ChevronLeft className="h-3.5 w-3.5 rtl:rotate-180" aria-hidden="true" />
              </Button>
              <Button
                variant="ghost"
                size="sm"
                disabled={page >= pages}
                onClick={() => setPage(page + 1)}
                aria-label={t('common.next')}
              >
                <ChevronRight className="h-3.5 w-3.5 rtl:rotate-180" aria-hidden="true" />
              </Button>
            </div>
          </div>
        )}
      </section>

      {purging !== null && (
        <Dialog
          open
          size="sm"
          title={t('admin.trash.purgeDialogTitle')}
          preventClose={purgeMutation.isPending}
          onClose={() => setPurging(null)}
          footer={
            <>
              <Button
                variant="secondary"
                disabled={purgeMutation.isPending}
                onClick={() => setPurging(null)}
              >
                {t('common.cancel')}
              </Button>
              <Button variant="danger" loading={purgeMutation.isPending} onClick={() => void confirmPurge()}>
                <Trash2 className="h-4 w-4" aria-hidden="true" />
                <span>{purgeMutation.isPending ? t('common.deleting') : t('admin.trash.purgeAction')}</span>
              </Button>
            </>
          }
        >
          <div className="space-y-3 text-sm">
            <p className="text-text-muted">{t('admin.trash.purgeDialogBody', { title: purging.title })}</p>
            {purging.estimated_bytes > 0 && (
              <p className="tabular-nums text-foreground">
                {t('admin.trash.purgeDialogFiles', { bytes: bytes(purging.estimated_bytes) })}
              </p>
            )}
            {purgeError !== null && (
              <p role="alert" className="rounded-sm border border-danger bg-danger-soft px-3 py-2 text-danger-foreground">
                {purgeError}
              </p>
            )}
          </div>
        </Dialog>
      )}

      {emptyOpen && (
        <Dialog
          open
          size="md"
          title={t('admin.trash.emptyDialogTitle')}
          preventClose={emptyMutation.isPending}
          onClose={closeEmpty}
          footer={
            emptyResult === null ? (
              <>
                <Button variant="secondary" disabled={emptyMutation.isPending} onClick={closeEmpty}>
                  {t('common.cancel')}
                </Button>
                <Button
                  variant="danger"
                  loading={emptyMutation.isPending}
                  disabled={!confirmationMatches(emptyTyped, emptyWord)}
                  onClick={() => void confirmEmpty()}
                >
                  <Trash2 className="h-4 w-4" aria-hidden="true" />
                  <span>
                    {emptyMutation.isPending ? t('admin.trash.emptyRunning') : t('admin.trash.emptyAction')}
                  </span>
                </Button>
              </>
            ) : (
              <Button variant="primary" onClick={closeEmpty}>
                {t('common.close')}
              </Button>
            )
          }
        >
          {emptyResult === null ? (
            <div className="space-y-4 text-sm">
              <p className="text-text-muted">
                {t('admin.trash.emptyDialogBody', { count: formatNumber(emptyCount) })}
              </p>
              {filter !== 'all' && (
                <p className="font-medium text-foreground">
                  {t('admin.trash.emptyDialogScope', { type: t(TRASH_TYPE_LABEL_KEYS[filter]) })}
                </p>
              )}
              <Input
                label={t('admin.trash.emptyConfirmLabel', { word: emptyWord })}
                name="trash-empty-confirm"
                value={emptyTyped}
                autoComplete="off"
                spellCheck={false}
                disabled={emptyMutation.isPending}
                onChange={(event) => setEmptyTyped(event.target.value)}
              />
              {emptyError !== null && (
                <p role="alert" className="rounded-sm border border-danger bg-danger-soft px-3 py-2 text-danger-foreground">
                  {emptyError}
                </p>
              )}
            </div>
          ) : (
            <EmptyResultSummary result={emptyResult} bytes={bytes} />
          )}
        </Dialog>
      )}
    </div>
  )
}

interface EmptyResultSummaryProps {
  readonly result: EmptyTrashResult
  readonly bytes: (value: number) => string
}

function EmptyResultSummary({ result, bytes }: EmptyResultSummaryProps) {
  const { t, formatNumber } = useI18n()
  const hidden = result.skipped_count - result.errors.length
  return (
    <div className="space-y-4 text-sm" aria-live="polite">
      <p
        className={cn(
          'flex items-start gap-2 rounded-sm border px-3 py-2 tabular-nums',
          result.skipped_count === 0
            ? 'border-success bg-success-soft text-success-foreground'
            : 'border-warning bg-warning-soft text-warning-foreground',
        )}
      >
        <CircleCheck className="mt-0.5 h-4 w-4 shrink-0" aria-hidden="true" />
        {t('admin.trash.emptyResult', {
          purged: formatNumber(result.purged_count),
          skipped: formatNumber(result.skipped_count),
          bytes: bytes(result.freed_bytes),
        })}
      </p>
      {result.errors.length > 0 && (
        <div className="space-y-2">
          <h3 className="text-xs font-medium text-text-muted">{t('admin.trash.emptySkippedTitle')}</h3>
          <ul className="max-h-60 divide-y divide-border overflow-y-auto rounded-sm border border-border">
            {result.errors.map((failure) => (
              <li key={`${failure.entity_type}:${failure.id}`} className="space-y-0.5 px-3 py-2">
                <p className="font-medium break-words text-foreground">
                  {failure.title}{' '}
                  <span className="text-xs font-normal text-text-muted">
                    · {t(TRASH_TYPE_LABEL_KEYS[failure.entity_type])}
                  </span>
                </p>
                <p className="text-xs text-text-muted">{t(trashErrorKey(failure.code))}</p>
              </li>
            ))}
          </ul>
          {hidden > 0 && (
            <p className="text-xs text-text-muted">
              {t('admin.trash.emptySkippedMore', { count: formatNumber(hidden) })}
            </p>
          )}
        </div>
      )}
    </div>
  )
}
