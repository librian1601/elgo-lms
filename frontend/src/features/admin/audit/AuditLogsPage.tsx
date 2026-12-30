import { Download, RotateCcw } from 'lucide-react'
import { useMemo, useState } from 'react'
import { useSearchParams } from 'react-router'
import {
  Button,
  Input,
  Select,
  StatusIndicator,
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
import { useSearchParamInput, useUpdateParams } from '../../courses/hooks/useUrlState.ts'
import { AuditLogDetailDialog } from './AuditLogDetailDialog.tsx'
import {
  MAX_AUDIT_SEARCH_LENGTH,
  auditActionLabel,
  auditActionTone,
  auditFiltersFrom,
  auditOptions,
  auditResourceLabel,
  hasAuditFilters,
  isRangeReversed,
  mergeAuditPages,
  shortResourceId,
} from './auditLogs.ts'
import { useAuditLogsQuery, useExportAuditLogsMutation } from './hooks.ts'
import type { AuditLogEntry } from './types.ts'

const COLUMNS = 6

/** Site Administration -> Audit Log: /admin/audit-logs */
export function AuditLogsPage() {
  const { t, formatDate, formatNumber } = useI18n()

  // The filters live in the address, like those of the other admin lists.
  const [params] = useSearchParams()
  const filters = useMemo(() => auditFiltersFrom(params), [params])
  const search = useSearchParamInput('q')
  const updateParams = useUpdateParams()
  const reversed = isRangeReversed(filters)

  const query = useAuditLogsQuery(filters)
  const exportMutation = useExportAuditLogsMutation()
  const [selected, setSelected] = useState<AuditLogEntry | null>(null)

  const pages = query.data?.pages
  const entries = useMemo(() => mergeAuditPages(pages ?? []), [pages])
  const latest = pages?.at(-1)

  const reset = (): void => {
    search.clear()
    updateParams({ q: null, action: null, resource_type: null, from: null, to: null })
  }

  return (
    <div className="space-y-6">
      <header className="space-y-1 border-b border-border pb-5">
        <h1 className="font-display text-2xl font-medium tracking-tight text-foreground sm:text-3xl">
          {t('admin.audit.title')}
        </h1>
        <p className="max-w-2xl text-sm text-text-muted">{t('admin.audit.subtitle')}</p>
      </header>

      <div role="group" aria-label={t('admin.audit.filtersLabel')} className="space-y-4">
        <div className="grid grid-cols-2 gap-x-3 gap-y-4 xl:grid-cols-[minmax(0,1.5fr)_repeat(4,minmax(0,1fr))]">
          <div className="col-span-2 xl:col-span-1">
            <Input
              type="search"
              name="audit-search"
              label={t('admin.audit.searchLabel')}
              placeholder={t('admin.audit.searchPlaceholder')}
              value={search.input}
              maxLength={MAX_AUDIT_SEARCH_LENGTH}
              spellCheck={false}
              autoComplete="off"
              onChange={(event) => search.onChange(event.target.value)}
            />
          </div>
          <Select
            name="audit-action"
            label={t('admin.audit.actionLabel')}
            placeholder={t('admin.audit.actionAll')}
            value={filters.action}
            options={auditOptions(latest?.available_actions ?? [], filters.action, (action) =>
              auditActionLabel(action, t),
            )}
            onChange={(event) => updateParams({ action: event.target.value })}
          />
          <Select
            name="audit-resource"
            label={t('admin.audit.resourceLabel')}
            placeholder={t('admin.audit.resourceAll')}
            value={filters.resourceType}
            options={auditOptions(
              latest?.available_resource_types ?? [],
              filters.resourceType,
              (type) => auditResourceLabel(type, t),
            )}
            onChange={(event) => updateParams({ resource_type: event.target.value })}
          />
          <Input
            type="date"
            name="audit-from"
            label={t('admin.audit.fromLabel')}
            value={filters.from}
            onChange={(event) => updateParams({ from: event.target.value })}
          />
          <Input
            type="date"
            name="audit-to"
            label={t('admin.audit.toLabel')}
            value={filters.to}
            error={reversed ? t('admin.audit.rangeReversed') : undefined}
            onChange={(event) => updateParams({ to: event.target.value })}
          />
        </div>
        <div className="flex flex-wrap items-center gap-2">
          <p role="status" className="me-auto text-sm text-text-muted">
            {query.isSuccess && !reversed && t('admin.audit.shown', { count: formatNumber(entries.length) })}
          </p>
          <Button
            variant="ghost"
            size="sm"
            disabled={!hasAuditFilters(filters) && search.input === ''}
            onClick={reset}
          >
            <RotateCcw className="h-4 w-4" aria-hidden="true" />
            <span>{t('admin.audit.reset')}</span>
          </Button>
          <Button
            variant="secondary"
            size="sm"
            loading={exportMutation.isPending}
            disabled={exportMutation.isPending || reversed}
            onClick={() => exportMutation.mutate(filters)}
          >
            <Download className="h-4 w-4" aria-hidden="true" />
            <span>{t('admin.audit.export')}</span>
          </Button>
        </div>
      </div>

      {exportMutation.isError && (
        <p
          role="alert"
          className="rounded-sm border border-danger bg-danger-soft px-4 py-3 text-sm text-danger-foreground"
        >
          {t('admin.audit.exportError')}
        </p>
      )}
      {query.isError && (
        <div
          role="alert"
          className="flex flex-wrap items-center justify-between gap-3 rounded-sm border border-danger bg-danger-soft px-4 py-3 text-sm text-danger-foreground"
        >
          <span>{t('admin.audit.loadError')}</span>
          <Button variant="secondary" size="sm" onClick={() => void query.refetch()}>
            {t('common.retry')}
          </Button>
        </div>
      )}

      {!reversed && (
        <div
          aria-busy={query.isPlaceholderData}
          className={cn('transition-opacity', query.isPlaceholderData && 'opacity-60')}
        >
          <Table>
            <TableHead>
              <TableRow>
                <TableHeaderCell compact>{t('admin.audit.colTime')}</TableHeaderCell>
                <TableHeaderCell compact className="hidden md:table-cell">
                  {t('admin.audit.colActor')}
                </TableHeaderCell>
                <TableHeaderCell compact className="hidden sm:table-cell">
                  {t('admin.audit.colAction')}
                </TableHeaderCell>
                <TableHeaderCell compact className="hidden xl:table-cell">
                  {t('admin.audit.colResource')}
                </TableHeaderCell>
                <TableHeaderCell compact>{t('admin.audit.colSummary')}</TableHeaderCell>
                <TableHeaderCell compact className="hidden whitespace-nowrap lg:table-cell">
                  {t('admin.audit.colIp')}
                </TableHeaderCell>
              </TableRow>
            </TableHead>
            <TableBody>
              {query.isPending ? (
                <TableEmpty colSpan={COLUMNS} message={t('admin.audit.loading')} />
              ) : entries.length === 0 && !query.isError ? (
                <TableEmpty
                  colSpan={COLUMNS}
                  message={t(hasAuditFilters(filters) ? 'admin.audit.noMatches' : 'admin.audit.empty')}
                />
              ) : (
                entries.map((entry) => (
                  <AuditRow key={entry.id} entry={entry} onOpen={setSelected} formatDate={formatDate} t={t} />
                ))
              )}
            </TableBody>
          </Table>
        </div>
      )}

      {query.hasNextPage && !reversed && (
        <div className="flex justify-center">
          <Button
            variant="secondary"
            loading={query.isFetchingNextPage}
            disabled={query.isFetchingNextPage || query.isPlaceholderData}
            onClick={() => void query.fetchNextPage()}
          >
            {t('admin.audit.loadMore')}
          </Button>
        </div>
      )}

      <AuditLogDetailDialog entry={selected} onClose={() => setSelected(null)} />
    </div>
  )
}

type AuditRowProps = Pick<ReturnType<typeof useI18n>, 't' | 'formatDate'> & {
  readonly entry: AuditLogEntry
  readonly onOpen: (entry: AuditLogEntry) => void
}

function AuditRow({ entry, onOpen, t, formatDate }: AuditRowProps) {
  const actor = entry.actor_name || entry.actor_email || t('admin.audit.unknown')
  const badge = (
    <StatusIndicator
      variant="badge"
      tone={auditActionTone(entry.action)}
      label={auditActionLabel(entry.action, t)}
      className="whitespace-nowrap"
    />
  )
  return (
    // The button in the row is for the keyboard; its click bubbles up to here.
    <TableRow className="cursor-pointer" onClick={() => onOpen(entry)}>
      <TableCell compact className="whitespace-nowrap align-top tabular-nums">
        <time dateTime={entry.created_at}>
          <span className="block">{formatDate(entry.created_at, { dateStyle: 'medium' })}</span>
          <span className="block text-xs text-text-muted">
            {formatDate(entry.created_at, { timeStyle: 'medium' })}
          </span>
        </time>
      </TableCell>
      <TableCell compact className="hidden max-w-48 align-top md:table-cell">
        <span className="block truncate">{actor}</span>
        {entry.actor_email !== '' && entry.actor_email !== actor && (
          <span className="block truncate text-xs text-text-muted">{entry.actor_email}</span>
        )}
      </TableCell>
      <TableCell compact className="hidden align-top sm:table-cell">
        {badge}
      </TableCell>
      <TableCell compact className="hidden align-top xl:table-cell">
        <span className="block">{auditResourceLabel(entry.resource_type, t)}</span>
        <span className="block break-all font-mono text-xs text-text-muted">
          {shortResourceId(entry.resource_id)}
        </span>
      </TableCell>
      <TableCell compact className="align-top">
        <span className="mb-1.5 block sm:hidden">{badge}</span>
        <button
          type="button"
          aria-haspopup="dialog"
          aria-label={t('admin.audit.openDetail', { summary: entry.summary })}
          className="cursor-pointer text-start [overflow-wrap:anywhere] hover:underline focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-primary"
        >
          {entry.summary}
        </button>
        <span className="mt-1 block text-xs text-text-muted md:hidden">{actor}</span>
      </TableCell>
      <TableCell compact mono className="hidden whitespace-nowrap align-top lg:table-cell">
        {entry.ip_address}
      </TableCell>
    </TableRow>
  )
}
