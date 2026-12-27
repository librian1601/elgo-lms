import {
  CheckCircle2,
  ChevronLeft,
  ChevronRight,
  Clock,
  ExternalLink,
  Eye,
  FileDown,
  Image as ImageIcon,
  Paperclip,
  Pencil,
  Plus,
  Search,
  Trash2,
} from 'lucide-react'
import { useMemo, useState } from 'react'
import { Link } from 'react-router'
import { useReturnToState } from '../../../components/layout/formPageNavigation.ts'
import { Button, buttonClassName, Input, Select, StatusIndicator } from '../../../components/ui/index.ts'
import { useI18n } from '../../../core/i18n/index.ts'
import { ExtensionSlot } from '../../../core/plugins/index.ts'
import { ConfirmDialog } from '../../courses/components/ConfirmDialog.tsx'
import { ErrorNotice } from '../../courses/components/Feedback.tsx'
import { toFormError } from '../../courses/utils/format.ts'
import { saveFile } from '../../gradebook/utils/format.ts'
import { exportDatabaseEntriesCsv } from '../database/api.ts'
import type { DatabaseEntriesSearch } from '../database/api.ts'
import {
  buildEntryValueMap,
  FILTERABLE_FIELD_TYPES,
  isSafeHttpUrl,
  SORTABLE_FIELD_TYPES,
  stripHtmlPreview,
} from '../database/guards.ts'
import type {
  DatabaseDetail,
  DatabaseEntry,
  DatabaseEntrySort,
  DatabaseEntryStatusFilter,
  DatabaseEntryValue,
  DatabaseField,
  DatabaseSortDirection,
} from '../database/types.ts'
import {
  useDatabaseEntriesQuery,
  useDatabaseMutations,
  useDatabaseQuery,
} from '../database/useDatabaseQueries.ts'
import {
  databaseEntryRoute,
  editDatabaseEntryRoute,
  formatDateTime,
  formatScore,
  newDatabaseEntryRoute,
} from '../utils/format.ts'
import { DatabaseFieldManagerPanel } from './DatabaseFieldManagerPanel.tsx'
import { ViewTabs } from './ViewTabs.tsx'

export interface DatabaseViewProps {
  readonly courseId: string
  readonly activityId: string
}

type TeacherTab = 'entries' | 'fields'
const PAGE_SIZE = 20

function CellPreview({
  field,
  value,
}: {
  readonly field: DatabaseField
  readonly value: DatabaseEntryValue | undefined
}) {
  const { t, locale } = useI18n()
  if (value === undefined) {
    return <span className="text-text-muted">—</span>
  }
  switch (field.field_type) {
    case 'text':
      return <span className="text-text">{value.value_text ?? '—'}</span>
    case 'textarea': {
      const preview = value.value_text !== undefined ? stripHtmlPreview(value.value_text, 90) : ''
      return <span className="text-text-muted">{preview !== '' ? preview : '—'}</span>
    }
    case 'number':
      return (
        <span className="font-mono tabular-nums text-text">
          {value.value_number !== undefined ? formatScore(value.value_number, locale) : '—'}
        </span>
      )
    case 'date':
      return (
        <span className="font-mono text-xs tabular-nums text-text">
          {value.value_date ?? '—'}
        </span>
      )
    case 'url': {
      const raw = value.value_text ?? ''
      if (raw === '' || !isSafeHttpUrl(raw)) {
        return <span className="text-text-muted">—</span>
      }
      let host = raw
      try {
        host = new URL(raw).host
      } catch {
        host = raw
      }
      return (
        <a
          href={raw}
          target="_blank"
          rel="noopener noreferrer"
          className="inline-flex items-center gap-1 text-primary underline-offset-2 hover:underline"
        >
          <span className="max-w-[14rem] truncate">{host}</span>
          <ExternalLink className="h-3 w-3 shrink-0" aria-hidden="true" />
        </a>
      )
    }
    case 'select':
      return value.value_text !== undefined ? (
        <span className="inline-block rounded-sm bg-surface-muted px-2 py-0.5 text-xs text-text">
          {value.value_text}
        </span>
      ) : (
        <span className="text-text-muted">—</span>
      )
    case 'multiselect': {
      const opts = value.value_options ?? []
      if (opts.length === 0) {
        return <span className="text-text-muted">—</span>
      }
      return (
        <div className="flex flex-wrap gap-1">
          {opts.slice(0, 3).map((opt) => (
            <span
              key={opt}
              className="rounded-sm bg-surface-muted px-1.5 py-0.5 text-xs text-text"
            >
              {opt}
            </span>
          ))}
          {opts.length > 3 && (
            <span className="text-xs text-text-muted">+{opts.length - 3}</span>
          )}
        </div>
      )
    }
    case 'checkbox':
      return (
        <span className="text-xs font-medium text-text">
          {value.value_bool === true
            ? t('activity.database.boolYes')
            : t('activity.database.boolNo')}
        </span>
      )
    case 'file':
      return value.file !== undefined ? (
        <a
          href={value.file.download_url}
          className="inline-flex items-center gap-1 text-xs text-primary underline-offset-2 hover:underline"
        >
          <Paperclip className="h-3.5 w-3.5 shrink-0" aria-hidden="true" />
          <span className="max-w-[12rem] truncate">{value.file.file_name}</span>
        </a>
      ) : (
        <span className="text-text-muted">—</span>
      )
    case 'image':
      return value.file !== undefined ? (
        <span className="inline-flex items-center gap-1.5">
          <img
            src={value.file.download_url}
            alt={value.file.file_name}
            loading="lazy"
            className="h-8 w-8 rounded-sm border border-border object-cover"
          />
          <ImageIcon className="h-3 w-3 text-text-muted" aria-hidden="true" />
        </span>
      ) : (
        <span className="text-text-muted">—</span>
      )
  }
}

function DatabaseEntriesPanel({
  courseId,
  detail,
}: {
  readonly courseId: string
  readonly detail: DatabaseDetail
}) {
  const { t, locale } = useI18n()
  const returnTo = useReturnToState()
  const { activity, fields, settings, can_manage: canManage } = detail
  const { approveEntry, deleteEntry } = useDatabaseMutations(activity.id)

  const [queryText, setQueryText] = useState('')
  const [statusFilter, setStatusFilter] = useState<DatabaseEntryStatusFilter>('all')
  const [filterFieldId, setFilterFieldId] = useState('')
  const [filterValue, setFilterValue] = useState('')
  const [sortChoice, setSortChoice] = useState('newest')
  const [offset, setOffset] = useState(0)
  const [exporting, setExporting] = useState(false)
  const [actionError, setActionError] = useState<string | null>(null)
  const [deletingEntry, setDeletingEntry] = useState<DatabaseEntry | null>(null)

  const listColumns = useMemo(() => {
    const shown = fields.filter((f) => f.show_in_list)
    return shown.length > 0 ? shown : fields.slice(0, 4)
  }, [fields])

  const filterableFields = useMemo(
    () => fields.filter((f) => FILTERABLE_FIELD_TYPES.has(f.field_type)),
    [fields],
  )
  const activeFilterField = useMemo(
    () => filterableFields.find((f) => f.id === filterFieldId),
    [filterableFields, filterFieldId],
  )
  const sortableFields = useMemo(
    () => fields.filter((f) => SORTABLE_FIELD_TYPES.has(f.field_type)),
    [fields],
  )

  const parsedSort = useMemo((): {
    readonly sort: DatabaseEntrySort
    readonly sortFieldId?: string
    readonly sortDir?: DatabaseSortDirection
  } => {
    if (sortChoice === 'oldest') {
      return { sort: 'oldest' }
    }
    if (sortChoice.startsWith('field:')) {
      const [, fieldId = '', dir = 'asc'] = sortChoice.split(':')
      if (fieldId !== '') {
        return {
          sort: 'field',
          sortFieldId: fieldId,
          sortDir: dir === 'desc' ? 'desc' : 'asc',
        }
      }
    }
    return { sort: 'newest' }
  }, [sortChoice])

  const searchParams = useMemo<DatabaseEntriesSearch>(
    () => ({
      q: queryText,
      status: canManage ? statusFilter : 'all',
      filterFieldId: filterFieldId !== '' ? filterFieldId : undefined,
      filterValue: filterFieldId !== '' && filterValue !== '' ? filterValue : undefined,
      sort: parsedSort.sort,
      sortFieldId: parsedSort.sortFieldId,
      sortDir: parsedSort.sortDir,
      limit: PAGE_SIZE,
      offset,
    }),
    [queryText, canManage, statusFilter, filterFieldId, filterValue, parsedSort, offset],
  )

  const entriesQuery = useDatabaseEntriesQuery(activity.id, searchParams, fields.length > 0)

  const handleExportCsv = async () => {
    setExporting(true)
    setActionError(null)
    try {
      const file = await exportDatabaseEntriesCsv(activity.id)
      saveFile(file.blob, file.filename ?? `database-${activity.id.slice(0, 8)}.csv`)
    } catch (err) {
      setActionError(toFormError(err, { 403: t('activity.database.forbidden') }, {}, locale).message)
    } finally {
      setExporting(false)
    }
  }

  const handleApprove = async (entryId: string) => {
    setActionError(null)
    try {
      await approveEntry.mutateAsync(entryId)
    } catch (err) {
      setActionError(toFormError(err, { 403: t('activity.database.forbidden') }, {}, locale).message)
    }
  }

  const statusOptions = [
    { value: 'all', label: t('activity.database.filterStatusAll') },
    { value: 'approved', label: t('activity.database.filterStatusApproved') },
    { value: 'pending', label: t('activity.database.filterStatusPending') },
  ]

  const sortOptions = [
    { value: 'newest', label: t('activity.database.sortNewest') },
    { value: 'oldest', label: t('activity.database.sortOldest') },
    ...sortableFields.flatMap((f) => [
      { value: `field:${f.id}:asc`, label: t('activity.database.sortFieldAsc', { name: f.name }) },
      { value: `field:${f.id}:desc`, label: t('activity.database.sortFieldDesc', { name: f.name }) },
    ]),
  ]

  const filterFieldOptions = [
    { value: '', label: t('activity.database.filterFieldNone') },
    ...filterableFields.map((f) => ({ value: f.id, label: f.name })),
  ]

  const filterValueOptions = useMemo(() => {
    if (activeFilterField === undefined) {
      return []
    }
    if (activeFilterField.field_type === 'checkbox') {
      return [
        { value: '', label: t('activity.database.filterValueAll') },
        { value: 'true', label: t('activity.database.boolYes') },
        { value: 'false', label: t('activity.database.boolNo') },
      ]
    }
    return [
      { value: '', label: t('activity.database.filterValueAll') },
      ...activeFilterField.options.map((opt) => ({ value: opt, label: opt })),
    ]
  }, [activeFilterField, t])

  if (fields.length === 0) {
    return (
      <section className="rounded-md border border-border bg-surface p-6 text-sm text-text-muted shadow-card">
        {canManage
          ? t('activity.database.noFieldsTeacherHint')
          : t('activity.database.noFieldsStudentHint')}
      </section>
    )
  }

  const page = entriesQuery.data
  const items = page?.items ?? []
  const total = page?.total ?? 0
  const hasPrev = offset > 0
  const hasNext = offset + items.length < total

  return (
    <section className="space-y-5 rounded-md border border-border bg-surface p-5 shadow-card sm:p-6">
      {/* Toolbar: search, filters, sort, CSV export */}
      <div className="flex flex-col gap-3 lg:flex-row lg:items-end lg:justify-between">
        <div className="grid flex-1 gap-3 sm:grid-cols-2 lg:grid-cols-4">
          <div className="relative">
            <Input
              label={t('activity.database.searchLabel')}
              name="database_search"
              value={queryText}
              placeholder={t('activity.database.searchPlaceholder')}
              onChange={(e) => {
                setQueryText(e.target.value)
                setOffset(0)
              }}
            />
            <Search
              className="pointer-events-none absolute end-3 bottom-2.5 h-4 w-4 text-text-muted"
              aria-hidden="true"
            />
          </div>

          {canManage && settings.require_approval && (
            <Select
              label={t('activity.database.statusFilterLabel')}
              name="database_status_filter"
              value={statusFilter}
              options={statusOptions}
              onChange={(e) => {
                const v = e.target.value
                setStatusFilter(v === 'approved' || v === 'pending' ? v : 'all')
                setOffset(0)
              }}
            />
          )}

          {filterableFields.length > 0 && (
            <Select
              label={t('activity.database.filterFieldLabel')}
              name="database_filter_field"
              value={filterFieldId}
              options={filterFieldOptions}
              onChange={(e) => {
                setFilterFieldId(e.target.value)
                setFilterValue('')
                setOffset(0)
              }}
            />
          )}

          {activeFilterField !== undefined && (
            <Select
              label={t('activity.database.filterValueLabel')}
              name="database_filter_value"
              value={filterValue}
              options={filterValueOptions}
              onChange={(e) => {
                setFilterValue(e.target.value)
                setOffset(0)
              }}
            />
          )}

          <Select
            label={t('activity.database.sortLabel')}
            name="database_sort"
            value={sortChoice}
            options={sortOptions}
            onChange={(e) => {
              setSortChoice(e.target.value)
              setOffset(0)
            }}
          />
        </div>

        {canManage && (
          <Button
            variant="secondary"
            size="sm"
            disabled={exporting}
            onClick={() => void handleExportCsv()}
          >
            <FileDown className="h-4 w-4" aria-hidden="true" />
            {exporting ? t('activity.database.exportingCsv') : t('activity.database.exportCsvBtn')}
          </Button>
        )}
      </div>

      {actionError !== null && <ErrorNotice message={actionError} />}

      {entriesQuery.isPending ? (
        <p aria-live="polite" className="py-4 text-sm text-text-muted">
          {t('activity.database.loadingEntries')}
        </p>
      ) : entriesQuery.isError ? (
        <ErrorNotice
          message={toFormError(entriesQuery.error, {}, {}, locale).message}
          onRetry={() => void entriesQuery.refetch()}
        />
      ) : items.length === 0 ? (
        <p className="border-t border-border py-6 text-sm text-text-muted">
          {queryText !== '' || filterValue !== '' || statusFilter !== 'all'
            ? t('activity.database.entriesEmptyFiltered')
            : t('activity.database.entriesEmpty')}
        </p>
      ) : (
        <>
          {/* Desktop responsive table */}
          <div className="hidden overflow-x-auto border-t border-border md:block">
            <table className="w-full border-collapse text-start text-sm">
              <thead>
                <tr className="border-b border-border text-xs font-medium text-text-muted">
                  {listColumns.map((col) => (
                    <th key={col.id} className="px-3 py-2.5 text-start font-medium">
                      {col.name}
                    </th>
                  ))}
                  <th className="px-3 py-2.5 text-start font-medium">
                    {t('activity.database.colAuthor')}
                  </th>
                  <th className="px-3 py-2.5 text-end font-medium">
                    {t('grading.colActions')}
                  </th>
                </tr>
              </thead>
              <tbody className="divide-y divide-border">
                {items.map((entry) => {
                  const valMap = buildEntryValueMap(entry)
                  return (
                    <tr key={entry.id} className="hover:bg-surface-muted/40">
                      {listColumns.map((col) => (
                        <td key={col.id} className="px-3 py-3 align-top">
                          <CellPreview field={col} value={valMap.get(col.id)} />
                        </td>
                      ))}
                      <td className="px-3 py-3 align-top">
                        <div className="space-y-0.5">
                          <p className="font-medium text-text">{entry.author.full_name}</p>
                          <p className="text-xs text-text-muted">
                            {formatDateTime(entry.created_at, locale)}
                          </p>
                          {entry.status === 'pending' && (
                            <span className="inline-flex items-center gap-1 rounded-sm border border-warning/40 bg-warning-soft px-1.5 py-0.5 text-[11px] font-medium text-warning-foreground">
                              <Clock className="h-3 w-3" aria-hidden="true" />
                              {t('activity.database.statusPending')}
                            </span>
                          )}
                        </div>
                      </td>
                      <td className="px-3 py-3 align-top text-end">
                        <div className="inline-flex items-center justify-end gap-1">
                          <Link
                            to={databaseEntryRoute(courseId, activity.id, entry.id)}
                            state={returnTo}
                            className={buttonClassName('ghost', 'sm')}
                            aria-label={t('activity.database.viewEntryAria')}
                          >
                            <Eye className="h-3.5 w-3.5" aria-hidden="true" />
                            <span>{t('activity.database.viewEntryBtn')}</span>
                          </Link>
                          {entry.can_approve && (
                            <Button
                              variant="secondary"
                              size="sm"
                              disabled={approveEntry.isPending}
                              onClick={() => void handleApprove(entry.id)}
                            >
                              <CheckCircle2 className="h-3.5 w-3.5" aria-hidden="true" />
                              {t('activity.database.approveBtn')}
                            </Button>
                          )}
                          {entry.can_edit && (
                            <Link
                              to={editDatabaseEntryRoute(courseId, activity.id, entry.id)}
                              state={returnTo}
                              className={buttonClassName('ghost', 'sm')}
                              aria-label={t('activity.database.editEntryAria')}
                            >
                              <Pencil className="h-3.5 w-3.5" aria-hidden="true" />
                            </Link>
                          )}
                          {entry.can_delete && (
                            <Button
                              variant="ghost-danger"
                              size="sm"
                              aria-label={t('activity.database.deleteEntryAria')}
                              onClick={() => setDeletingEntry(entry)}
                            >
                              <Trash2 className="h-3.5 w-3.5" aria-hidden="true" />
                            </Button>
                          )}
                        </div>
                      </td>
                    </tr>
                  )
                })}
              </tbody>
            </table>
          </div>

          {/* Mobile stacked list (no card-in-card nesting) */}
          <ul className="divide-y divide-border border-t border-border md:hidden">
            {items.map((entry) => {
              const valMap = buildEntryValueMap(entry)
              return (
                <li key={entry.id} className="space-y-3 py-4">
                  <div className="flex flex-wrap items-center justify-between gap-2">
                    <div>
                      <p className="text-sm font-semibold text-text">{entry.author.full_name}</p>
                      <p className="text-xs text-text-muted">
                        {formatDateTime(entry.created_at, locale)}
                      </p>
                    </div>
                    {entry.status === 'pending' && (
                      <span className="inline-flex items-center gap-1 rounded-sm border border-warning/40 bg-warning-soft px-2 py-0.5 text-xs font-medium text-warning-foreground">
                        <Clock className="h-3 w-3" aria-hidden="true" />
                        {t('activity.database.statusPending')}
                      </span>
                    )}
                  </div>

                  <dl className="grid gap-2 text-sm">
                    {listColumns.map((col) => (
                      <div key={col.id} className="space-y-0.5">
                        <dt className="text-xs font-medium text-text-muted">{col.name}</dt>
                        <dd>
                          <CellPreview field={col} value={valMap.get(col.id)} />
                        </dd>
                      </div>
                    ))}
                  </dl>

                  <div className="flex flex-wrap items-center gap-2 pt-1">
                    <Link
                      to={databaseEntryRoute(courseId, activity.id, entry.id)}
                      state={returnTo}
                      className={buttonClassName('secondary', 'sm')}
                    >
                      <Eye className="h-3.5 w-3.5" aria-hidden="true" />
                      {t('activity.database.viewEntryBtn')}
                    </Link>
                    {entry.can_approve && (
                      <Button
                        size="sm"
                        disabled={approveEntry.isPending}
                        onClick={() => void handleApprove(entry.id)}
                      >
                        <CheckCircle2 className="h-3.5 w-3.5" aria-hidden="true" />
                        {t('activity.database.approveBtn')}
                      </Button>
                    )}
                    {entry.can_edit && (
                      <Link
                        to={editDatabaseEntryRoute(courseId, activity.id, entry.id)}
                        state={returnTo}
                        className={buttonClassName('ghost', 'sm')}
                      >
                        <Pencil className="h-3.5 w-3.5" aria-hidden="true" />
                        {t('common.edit')}
                      </Link>
                    )}
                    {entry.can_delete && (
                      <Button
                        variant="ghost-danger"
                        size="sm"
                        onClick={() => setDeletingEntry(entry)}
                      >
                        <Trash2 className="h-3.5 w-3.5" aria-hidden="true" />
                        {t('common.delete')}
                      </Button>
                    )}
                  </div>
                </li>
              )
            })}
          </ul>

          {/* Pagination */}
          {total > PAGE_SIZE && (
            <div className="flex flex-wrap items-center justify-between gap-3 border-t border-border pt-4 text-xs text-text-muted">
              <span className="font-mono tabular-nums">
                {t('activity.database.paginationSummary', {
                  from: offset + 1,
                  to: Math.min(offset + items.length, total),
                  total,
                })}
              </span>
              <div className="flex items-center gap-2">
                <Button
                  variant="secondary"
                  size="sm"
                  disabled={!hasPrev}
                  onClick={() => setOffset((prev) => Math.max(0, prev - PAGE_SIZE))}
                >
                  <ChevronLeft className="h-4 w-4" aria-hidden="true" />
                  {t('activity.database.prevPage')}
                </Button>
                <Button
                  variant="secondary"
                  size="sm"
                  disabled={!hasNext}
                  onClick={() => setOffset((prev) => prev + PAGE_SIZE)}
                >
                  {t('activity.database.nextPage')}
                  <ChevronRight className="h-4 w-4" aria-hidden="true" />
                </Button>
              </div>
            </div>
          )}
        </>
      )}

      {deletingEntry !== null && (
        <ConfirmDialog
          title={t('activity.database.deleteEntryTitle')}
          confirmLabel={t('common.delete')}
          pendingLabel={t('common.deleting')}
          errorByStatus={{ 403: t('activity.database.forbidden') }}
          onConfirm={async () => {
            await deleteEntry.mutateAsync(deletingEntry.id)
          }}
          onClose={() => setDeletingEntry(null)}
        >
          <p>{t('activity.database.deleteEntryConfirm', { author: deletingEntry.author.full_name })}</p>
        </ConfirmDialog>
      )}
    </section>
  )
}

export function DatabaseView({ courseId, activityId }: DatabaseViewProps) {
  const { t, locale } = useI18n()
  const returnTo = useReturnToState()
  const query = useDatabaseQuery(activityId)
  const [teacherTab, setTeacherTab] = useState<TeacherTab>('entries')

  if (query.isPending) {
    return (
      <p aria-live="polite" className="text-sm text-text-muted">
        {t('activity.database.loading')}
      </p>
    )
  }

  if (query.isError) {
    return (
      <ErrorNotice
        message={toFormError(query.error, {}, {}, locale).message}
        onRetry={() => void query.refetch()}
      />
    )
  }

  const detail = query.data
  const { settings, counts, fields, can_manage: canManage, can_add_entry: canAddEntry } = detail

  const windowNotice =
    detail.window_status === 'not_open' && settings.open_at !== undefined
      ? t('activity.database.windowOpensAt', { date: formatDateTime(settings.open_at, locale) })
      : detail.window_status === 'closed' && settings.close_at !== undefined
        ? t('activity.database.windowClosedAt', { date: formatDateTime(settings.close_at, locale) })
        : settings.close_at !== undefined
          ? t('activity.database.windowClosesAt', { date: formatDateTime(settings.close_at, locale) })
          : null

  const teacherTabs = [
    {
      value: 'entries' as const,
      label: t('activity.database.tabEntries', {
        count: counts.approved_count + counts.pending_count,
      }),
    },
    {
      value: 'fields' as const,
      label: t('activity.database.tabFields', { count: fields.length }),
    },
  ]

  return (
    <div className="space-y-6">
      {/* Status & summary header bar */}
      <section className="flex flex-wrap items-center justify-between gap-4 rounded-md border border-border bg-surface p-5 shadow-card">
        <div className="space-y-1.5">
          <div className="flex flex-wrap items-center gap-3 text-sm text-text">
            <StatusIndicator
              tone={
                detail.window_status === 'open'
                  ? 'success'
                  : detail.window_status === 'not_open'
                    ? 'warning'
                    : 'neutral'
              }
              label={t(`activity.database.window_${detail.window_status}`)}
            />
            <span className="font-mono text-xs tabular-nums text-text-muted">
              {t('activity.database.countsSummary', {
                approved: counts.approved_count,
                pending: counts.pending_count,
              })}
            </span>
            {settings.max_entries_per_user !== null && settings.max_entries_per_user !== undefined && !canManage && (
              <span className="font-mono text-xs tabular-nums text-text-muted">
                {t('activity.database.myQuotaSummary', {
                  used: counts.my_entries_count,
                  max: settings.max_entries_per_user,
                })}
              </span>
            )}
          </div>
          {windowNotice !== null && <p className="text-xs text-text-muted">{windowNotice}</p>}
        </div>

        <div className="flex flex-wrap items-center gap-2">
          {canAddEntry && (
            <Link
              to={newDatabaseEntryRoute(courseId, activityId)}
              state={returnTo}
              className={buttonClassName('primary', 'sm')}
            >
              <Plus className="h-4 w-4" aria-hidden="true" />
              {t('activity.database.addEntryBtn')}
            </Link>
          )}
          {!canAddEntry && !canManage && fields.length > 0 && (
            <span className="inline-flex items-center gap-1.5 text-xs text-text-muted">
              {!settings.allow_student_entries
                ? t('activity.database.studentEntriesDisabledHint')
                : settings.max_entries_per_user !== null &&
                    settings.max_entries_per_user !== undefined &&
                    counts.my_entries_count >= settings.max_entries_per_user
                  ? t('activity.database.maxEntriesReachedHint')
                  : t('activity.database.windowBlockedHint')}
            </span>
          )}
        </div>
      </section>

      {canManage ? (
        <>
          <ViewTabs<TeacherTab>
            id="database-view"
            label={t('activity.database.tabsAria')}
            tabs={teacherTabs}
            value={teacherTab}
            onChange={setTeacherTab}
          />
          <div
            id="database-view-panel"
            role="tabpanel"
            aria-labelledby={`database-view-tab-${teacherTab}`}
          >
            {teacherTab === 'entries' ? (
              <DatabaseEntriesPanel courseId={courseId} detail={detail} />
            ) : (
              <DatabaseFieldManagerPanel detail={detail} />
            )}
          </div>
        </>
      ) : (
        <DatabaseEntriesPanel courseId={courseId} detail={detail} />
      )}

      <ExtensionSlot
        name="activity.database.footer"
        context={{ courseId, activityId }}
      />
    </div>
  )
}
