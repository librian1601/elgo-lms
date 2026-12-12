import { Check, ChevronLeft, ChevronRight, Copy, Eye, EyeOff } from 'lucide-react'
import { useMemo, useState } from 'react'
import type {
  UserImportPreviewRow,
  UserImportResultRow,
  UserImportRowStatus,
} from '../../../api/types.ts'
import {
  Button,
  cn,
  StatusIndicator,
  Table,
  TableBody,
  TableCell,
  TableEmpty,
  TableHead,
  TableHeaderCell,
  TableRow,
} from '../../../components/ui/index.ts'
import { useI18n } from '../../../core/i18n/index.ts'
import type { TranslationKey } from '../../../core/i18n/index.ts'

const PAGE_SIZE = 50

const ROW_ERROR_KEYS: Readonly<Record<string, TranslationKey>> = {
  invalid_column_count: 'users.import.rowErr.invalid_column_count',
  missing_required_field: 'users.import.rowErr.missing_required_field',
  invalid_username: 'users.import.rowErr.invalid_username',
  invalid_name: 'users.import.rowErr.invalid_name',
  invalid_email: 'users.import.rowErr.invalid_email',
  invalid_password: 'users.import.rowErr.invalid_password',
  invalid_role: 'users.import.rowErr.invalid_role',
  forbidden_role: 'users.import.rowErr.forbidden_role',
  unknown_cohort: 'users.import.rowErr.unknown_cohort',
  forbidden_cohort: 'users.import.rowErr.forbidden_cohort',
  duplicate_in_file: 'users.import.rowErr.duplicate_in_file',
  already_exists: 'users.import.rowErr.already_exists',
}

function formatRowError(
  errorCode: string | undefined,
  message: string | undefined,
  t: (key: TranslationKey) => string,
): { readonly headline: string; readonly detail?: string } {
  const mappedKey = errorCode !== undefined ? ROW_ERROR_KEYS[errorCode] : undefined
  if (mappedKey !== undefined) {
    const headline = t(mappedKey)
    if (message !== undefined && message.trim() !== '' && message !== headline) {
      return { headline, detail: message }
    }
    return { headline }
  }
  return { headline: message !== undefined && message.trim() !== '' ? message : '—' }
}

interface FilterOption<T extends string> {
  readonly value: T
  readonly label: string
}

function FilterTabs<T extends string>({
  options,
  active,
  onSelect,
}: {
  readonly options: readonly FilterOption<T>[]
  readonly active: T
  readonly onSelect: (value: T) => void
}) {
  return (
    <div className="flex flex-wrap items-center gap-1.5" role="group">
      {options.map((option) => {
        const selected = option.value === active
        return (
          <button
            key={option.value}
            type="button"
            aria-pressed={selected}
            onClick={() => onSelect(option.value)}
            className={cn(
              'rounded-sm px-2.5 py-1 text-xs font-medium tabular-nums transition-colors',
              'focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-primary',
              selected
                ? 'bg-primary text-primary-foreground'
                : 'bg-surface-muted text-text-muted hover:text-foreground',
            )}
          >
            {option.label}
          </button>
        )
      })}
    </div>
  )
}

function TablePagination({
  page,
  total,
  onPageChange,
}: {
  readonly page: number
  readonly total: number
  readonly onPageChange: (nextPage: number) => void
}) {
  const { t, formatNumber } = useI18n()
  if (total <= PAGE_SIZE) {
    return null
  }
  const start = (page - 1) * PAGE_SIZE + 1
  const end = Math.min(page * PAGE_SIZE, total)
  const hasPrev = page > 1
  const hasNext = end < total

  return (
    <div className="flex flex-col items-center justify-between gap-2 pt-3 text-xs text-text-muted sm:flex-row">
      <p className="tabular-nums">
        {t('common.showingRange', {
          start: formatNumber(start),
          end: formatNumber(end),
          total: formatNumber(total),
        })}
      </p>
      <div className="flex items-center gap-2">
        <Button
          variant="secondary"
          size="sm"
          disabled={!hasPrev}
          onClick={() => onPageChange(page - 1)}
        >
          <ChevronLeft className="h-3.5 w-3.5" aria-hidden="true" />
          <span>{t('common.previous')}</span>
        </Button>
        <Button
          variant="secondary"
          size="sm"
          disabled={!hasNext}
          onClick={() => onPageChange(page + 1)}
        >
          <span>{t('common.next')}</span>
          <ChevronRight className="h-3.5 w-3.5" aria-hidden="true" />
        </Button>
      </div>
    </div>
  )
}

type PreviewFilter = 'all' | 'valid' | 'error'

export interface ImportPreviewTableProps {
  readonly rows: readonly UserImportPreviewRow[]
  readonly validCount: number
  readonly errorCount: number
}

export function ImportPreviewTable({ rows, validCount, errorCount }: ImportPreviewTableProps) {
  const { t, formatNumber } = useI18n()
  const [filter, setFilter] = useState<PreviewFilter>('all')
  const [page, setPage] = useState(1)

  const filtered = useMemo(() => {
    if (filter === 'all') {
      return rows
    }
    return rows.filter((row) => row.status === filter)
  }, [filter, rows])

  const pageRows = useMemo(() => {
    const start = (page - 1) * PAGE_SIZE
    return filtered.slice(start, start + PAGE_SIZE)
  }, [filtered, page])

  const showFilters = validCount > 0 && errorCount > 0

  const handleFilterChange = (next: PreviewFilter): void => {
    setFilter(next)
    setPage(1)
  }

  return (
    <div className="space-y-3">
      {showFilters && (
        <FilterTabs
          active={filter}
          onSelect={handleFilterChange}
          options={[
            { value: 'all', label: t('users.import.filterAll', { count: formatNumber(rows.length) }) },
            { value: 'valid', label: t('users.import.filterValid', { count: formatNumber(validCount) }) },
            { value: 'error', label: t('users.import.filterError', { count: formatNumber(errorCount) }) },
          ]}
        />
      )}

      <div className="max-h-[32rem] overflow-y-auto">
        <Table>
          <TableHead className="sticky top-0 z-10">
            <TableRow>
              <TableHeaderCell className="w-16">{t('users.import.colRow')}</TableHeaderCell>
              <TableHeaderCell>{t('users.import.colUser')}</TableHeaderCell>
              <TableHeaderCell>{t('users.import.colEmail')}</TableHeaderCell>
              <TableHeaderCell>{t('users.import.colRole')}</TableHeaderCell>
              <TableHeaderCell>{t('users.import.colCohort')}</TableHeaderCell>
              <TableHeaderCell>{t('users.import.colPassword')}</TableHeaderCell>
              <TableHeaderCell>{t('users.import.colStatus')}</TableHeaderCell>
              <TableHeaderCell>{t('users.import.colDetails')}</TableHeaderCell>
            </TableRow>
          </TableHead>
          <TableBody>
            {pageRows.length === 0 ? (
              <TableEmpty colSpan={8} message={t('users.import.emptyFilter')} />
            ) : (
              pageRows.map((row) => {
                const fullName = `${row.first_name} ${row.last_name}`.trim()
                const isError = row.status === 'error'
                const formattedError = isError ? formatRowError(row.error_code, row.message, t) : null
                return (
                  <TableRow
                    key={`${row.row_number}-${row.username}-${row.email}`}
                    className={isError ? 'bg-danger-soft/35 hover:bg-danger-soft/55' : undefined}
                  >
                    <TableCell mono className="text-text-muted">
                      #{row.row_number}
                    </TableCell>
                    <TableCell>
                      <div className="min-w-0">
                        <p className="font-medium text-foreground">
                          {fullName !== '' ? fullName : '—'}
                        </p>
                        <p className="font-mono text-xs text-text-muted">
                          {row.username !== '' ? `@${row.username}` : '—'}
                        </p>
                      </div>
                    </TableCell>
                    <TableCell className="text-text-muted">
                      {row.email !== '' ? row.email : '—'}
                    </TableCell>
                    <TableCell className="text-text-muted">
                      {row.role !== '' ? (
                        <span className="font-mono text-xs text-foreground">{row.role}</span>
                      ) : (
                        t('users.import.noRole')
                      )}
                    </TableCell>
                    <TableCell className="text-text-muted">
                      {row.cohort !== undefined && row.cohort !== '' ? (
                        <span
                          className={cn(
                            'font-mono text-xs',
                            row.error_code === 'unknown_cohort' ||
                              row.error_code === 'forbidden_cohort'
                              ? 'font-medium text-danger-foreground'
                              : 'text-foreground',
                          )}
                        >
                          {row.cohort}
                        </span>
                      ) : (
                        '—'
                      )}
                    </TableCell>
                    <TableCell className="text-xs text-text-muted">
                      {row.will_generate_password
                        ? t('users.import.passwordGenerated')
                        : t('users.import.passwordProvided')}
                    </TableCell>
                    <TableCell>
                      <StatusIndicator
                        label={isError ? t('users.import.statusError') : t('users.import.statusValid')}
                        tone={isError ? 'danger' : 'success'}
                        variant={isError ? 'badge' : 'quiet'}
                      />
                    </TableCell>
                    <TableCell className="max-w-xs">
                      {formattedError !== null ? (
                        <div className="space-y-0.5 text-xs">
                          <p className="font-medium text-danger-foreground">
                            {formattedError.headline}
                          </p>
                          {formattedError.detail !== undefined && (
                            <p className="wrap-anywhere text-text-muted">{formattedError.detail}</p>
                          )}
                        </div>
                      ) : (
                        <span className="text-xs text-text-muted">—</span>
                      )}
                    </TableCell>
                  </TableRow>
                )
              })
            )}
          </TableBody>
        </Table>
      </div>

      <TablePagination page={page} total={filtered.length} onPageChange={setPage} />
    </div>
  )
}

type ResultFilter = 'all' | UserImportRowStatus

export interface ImportResultsTableProps {
  readonly rows: readonly UserImportResultRow[]
  readonly createdCount: number
  readonly skippedCount: number
  readonly failedCount: number
}

function GeneratedPasswordCell({
  password,
}: {
  readonly password: string
}) {
  const { t } = useI18n()
  const [revealed, setRevealed] = useState(false)
  const [copied, setCopied] = useState(false)

  const handleCopy = async (): Promise<void> => {
    try {
      await navigator.clipboard.writeText(password)
      setCopied(true)
      window.setTimeout(() => setCopied(false), 2000)
    } catch {
      setCopied(false)
    }
  }

  return (
    <div className="inline-flex items-center gap-1.5">
      <code className="rounded-sm bg-surface-muted px-2 py-0.5 font-mono text-xs text-foreground">
        {revealed ? password : '••••••••••••••••'}
      </code>
      <button
        type="button"
        onClick={() => setRevealed((prev) => !prev)}
        aria-label={revealed ? t('users.import.hidePassword') : t('users.import.revealPassword')}
        className="rounded-sm p-1 text-text-muted transition-colors hover:bg-surface-muted hover:text-foreground focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-primary"
      >
        {revealed ? (
          <EyeOff className="h-3.5 w-3.5" aria-hidden="true" />
        ) : (
          <Eye className="h-3.5 w-3.5" aria-hidden="true" />
        )}
      </button>
      <button
        type="button"
        onClick={() => void handleCopy()}
        aria-label={t('users.import.copyPassword')}
        className="rounded-sm p-1 text-text-muted transition-colors hover:bg-surface-muted hover:text-foreground focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-primary"
      >
        {copied ? (
          <Check className="h-3.5 w-3.5 text-success" aria-hidden="true" />
        ) : (
          <Copy className="h-3.5 w-3.5" aria-hidden="true" />
        )}
      </button>
    </div>
  )
}

export function ImportResultsTable({
  rows,
  createdCount,
  skippedCount,
  failedCount,
}: ImportResultsTableProps) {
  const { t, formatNumber } = useI18n()
  const [filter, setFilter] = useState<ResultFilter>('all')
  const [page, setPage] = useState(1)

  const filtered = useMemo(() => {
    if (filter === 'all') {
      return rows
    }
    return rows.filter((row) => row.status === filter)
  }, [filter, rows])

  const pageRows = useMemo(() => {
    const start = (page - 1) * PAGE_SIZE
    return filtered.slice(start, start + PAGE_SIZE)
  }, [filtered, page])

  const filterOptions = useMemo<readonly FilterOption<ResultFilter>[]>(() => {
    const options: FilterOption<ResultFilter>[] = [
      { value: 'all', label: t('users.import.filterAll', { count: formatNumber(rows.length) }) },
    ]
    if (createdCount > 0) {
      options.push({
        value: 'created',
        label: t('users.import.filterCreated', { count: formatNumber(createdCount) }),
      })
    }
    if (skippedCount > 0) {
      options.push({
        value: 'skipped',
        label: t('users.import.filterSkipped', { count: formatNumber(skippedCount) }),
      })
    }
    if (failedCount > 0) {
      options.push({
        value: 'failed',
        label: t('users.import.filterFailed', { count: formatNumber(failedCount) }),
      })
    }
    return options
  }, [createdCount, failedCount, formatNumber, rows.length, skippedCount, t])

  const handleFilterChange = (next: ResultFilter): void => {
    setFilter(next)
    setPage(1)
  }

  return (
    <div className="space-y-3">
      {filterOptions.length > 2 && (
        <FilterTabs active={filter} onSelect={handleFilterChange} options={filterOptions} />
      )}

      <div className="max-h-[32rem] overflow-y-auto">
        <Table>
          <TableHead className="sticky top-0 z-10">
            <TableRow>
              <TableHeaderCell className="w-16">{t('users.import.colRow')}</TableHeaderCell>
              <TableHeaderCell>{t('users.import.colUser')}</TableHeaderCell>
              <TableHeaderCell>{t('users.import.colEmail')}</TableHeaderCell>
              <TableHeaderCell>{t('users.import.colRole')}</TableHeaderCell>
              <TableHeaderCell>{t('users.import.colCohort')}</TableHeaderCell>
              <TableHeaderCell>{t('users.import.colStatus')}</TableHeaderCell>
              <TableHeaderCell>{t('users.import.colCredentials')}</TableHeaderCell>
            </TableRow>
          </TableHead>
          <TableBody>
            {pageRows.length === 0 ? (
              <TableEmpty colSpan={7} message={t('users.import.emptyFilter')} />
            ) : (
              pageRows.map((row) => {
                const fullName = `${row.first_name} ${row.last_name}`.trim()
                const statusTone =
                  row.status === 'created'
                    ? 'success'
                    : row.status === 'skipped'
                      ? 'warning'
                      : 'danger'
                const statusLabel =
                  row.status === 'created'
                    ? t('users.import.statusCreated')
                    : row.status === 'skipped'
                      ? t('users.import.statusSkipped')
                      : t('users.import.statusFailed')
                const formattedError =
                  row.status !== 'created' ? formatRowError(row.error_code, row.message, t) : null

                return (
                  <TableRow
                    key={`${row.row_number}-${row.username}-${row.email}`}
                    className={
                      row.status === 'failed'
                        ? 'bg-danger-soft/35 hover:bg-danger-soft/55'
                        : undefined
                    }
                  >
                    <TableCell mono className="text-text-muted">
                      #{row.row_number}
                    </TableCell>
                    <TableCell>
                      <div className="min-w-0">
                        <p className="font-medium text-foreground">
                          {fullName !== '' ? fullName : '—'}
                        </p>
                        <p className="font-mono text-xs text-text-muted">
                          {row.username !== '' ? `@${row.username}` : '—'}
                        </p>
                      </div>
                    </TableCell>
                    <TableCell className="text-text-muted">
                      {row.email !== '' ? row.email : '—'}
                    </TableCell>
                    <TableCell className="text-text-muted">
                      {row.role !== '' ? (
                        <span className="font-mono text-xs text-foreground">{row.role}</span>
                      ) : (
                        t('users.import.noRole')
                      )}
                    </TableCell>
                    <TableCell className="text-text-muted">
                      {row.cohort !== undefined && row.cohort !== '' ? (
                        <span className="font-mono text-xs text-foreground">{row.cohort}</span>
                      ) : (
                        '—'
                      )}
                    </TableCell>
                    <TableCell>
                      <StatusIndicator
                        label={statusLabel}
                        tone={statusTone}
                        variant={row.status === 'failed' ? 'badge' : 'quiet'}
                      />
                    </TableCell>
                    <TableCell className="max-w-sm">
                      {row.status === 'created' && row.generated_password !== undefined ? (
                        <GeneratedPasswordCell password={row.generated_password} />
                      ) : formattedError !== null ? (
                        <div className="space-y-0.5 text-xs">
                          <p
                            className={cn(
                              'font-medium',
                              row.status === 'failed'
                                ? 'text-danger-foreground'
                                : 'text-warning-foreground',
                            )}
                          >
                            {formattedError.headline}
                          </p>
                          {formattedError.detail !== undefined && (
                            <p className="wrap-anywhere text-text-muted">{formattedError.detail}</p>
                          )}
                        </div>
                      ) : (
                        <span className="text-xs text-text-muted">
                          {t('users.import.passwordProvided')}
                        </span>
                      )}
                    </TableCell>
                  </TableRow>
                )
              })
            )}
          </TableBody>
        </Table>
      </div>

      <TablePagination page={page} total={filtered.length} onPageChange={setPage} />
    </div>
  )
}
