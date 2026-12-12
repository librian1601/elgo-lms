import { Check, Loader2, Search, X } from 'lucide-react'
import { useId, useRef, useState } from 'react'
import type { KeyboardEvent } from 'react'
import { ApiError } from '../../../api/types.ts'
import { Button, cn } from '../../../components/ui/index.ts'
import { useI18n } from '../../../core/i18n/index.ts'
import { avatarSource } from '../../iam/utils/avatar.ts'
import { CANDIDATE_MIN_QUERY_LEN } from '../hooks/useCohortQueries.ts'
import type { UserCandidate } from '../types.ts'
import { userInitials } from '../utils/cohortDraft.ts'

export function CandidateAvatar({
  fullName,
  username,
  avatarUrl,
  size = 'sm',
}: {
  readonly fullName: string
  readonly username: string
  readonly avatarUrl?: string
  readonly size?: 'xs' | 'sm'
}) {
  const src = avatarSource(avatarUrl)
  const dims = size === 'xs' ? 'h-6 w-6 text-[10px]' : 'h-8 w-8 text-xs'
  if (src !== undefined) {
    return (
      <img
        src={src}
        alt=""
        aria-hidden="true"
        className={cn(dims, 'shrink-0 rounded-full border border-border object-cover')}
      />
    )
  }
  return (
    <span
      aria-hidden="true"
      className={cn(
        dims,
        'inline-flex shrink-0 items-center justify-center rounded-full border border-border bg-surface-muted font-medium text-foreground',
      )}
    >
      {userInitials(fullName, username)}
    </span>
  )
}

interface CandidateSearchCoreProps {
  readonly label?: string
  readonly placeholder?: string
  readonly query: string
  readonly onQueryChange: (next: string) => void
  readonly candidates: readonly UserCandidate[]
  readonly total: number
  readonly isFetching: boolean
  readonly error: unknown
  readonly disabled?: boolean
  readonly required?: boolean
  readonly fieldError?: string
  readonly selectedIds: ReadonlySet<string>
  readonly onPick: (candidate: UserCandidate) => void
}

function CandidateSearchCore({
  label,
  placeholder,
  query,
  onQueryChange,
  candidates,
  total,
  isFetching,
  error,
  disabled = false,
  required = false,
  fieldError,
  selectedIds,
  onPick,
}: CandidateSearchCoreProps) {
  const { t, formatNumber } = useI18n()
  const inputId = useId()
  const listboxId = `${inputId}-listbox`
  const containerRef = useRef<HTMLDivElement>(null)
  const [open, setOpen] = useState(false)
  const [activeIndex, setActiveIndex] = useState(0)

  const trimmed = query.trim()
  const queryTooShort = trimmed.length < CANDIDATE_MIN_QUERY_LEN
  const isRateLimited = error instanceof ApiError && error.status === 429
  const hasError = error !== null && error !== undefined

  const clampedIndex =
    candidates.length === 0 ? -1 : Math.min(activeIndex, candidates.length - 1)
  const showDropdown = open && !disabled && trimmed.length > 0

  const handleKeyDown = (event: KeyboardEvent<HTMLInputElement>): void => {
    if (!showDropdown || queryTooShort || candidates.length === 0) {
      if (event.key === 'Escape') {
        setOpen(false)
      }
      return
    }
    if (event.key === 'ArrowDown') {
      event.preventDefault()
      setActiveIndex((prev) => (prev + 1) % candidates.length)
    } else if (event.key === 'ArrowUp') {
      event.preventDefault()
      setActiveIndex((prev) => (prev - 1 + candidates.length) % candidates.length)
    } else if (event.key === 'Enter') {
      const target = clampedIndex >= 0 ? candidates[clampedIndex] : undefined
      if (target !== undefined) {
        event.preventDefault()
        onPick(target)
        setActiveIndex(0)
      }
    } else if (event.key === 'Escape') {
      event.preventDefault()
      setOpen(false)
    }
  }

  return (
    <div
      ref={containerRef}
      className="relative space-y-1.5"
      onBlur={(event) => {
        if (!containerRef.current?.contains(event.relatedTarget as Node | null)) {
          setOpen(false)
        }
      }}
    >
      {label !== undefined && (
        <label htmlFor={inputId} className="block text-sm font-medium text-foreground">
          {label}
          {required && (
            <span aria-hidden="true" className="ms-0.5 text-danger">
              *
            </span>
          )}
        </label>
      )}

      <div className="relative">
        <Search
          className="pointer-events-none absolute start-3 top-1/2 h-4 w-4 -translate-y-1/2 text-text-muted"
          aria-hidden="true"
        />
        <input
          id={inputId}
          type="search"
          role="combobox"
          aria-autocomplete="list"
          aria-expanded={showDropdown}
          aria-controls={listboxId}
          aria-activedescendant={
            showDropdown && clampedIndex >= 0
              ? `${listboxId}-opt-${clampedIndex}`
              : undefined
          }
          aria-invalid={fieldError !== undefined && fieldError !== '' ? 'true' : undefined}
          disabled={disabled}
          value={query}
          onFocus={() => setOpen(true)}
          onChange={(event) => {
            onQueryChange(event.target.value)
            setActiveIndex(0)
            setOpen(true)
          }}
          onKeyDown={handleKeyDown}
          placeholder={placeholder ?? t('candidates.searchPlaceholder')}
          autoComplete="off"
          spellCheck={false}
          className={cn(
            'block w-full rounded-sm border bg-surface py-2 ps-9 pe-9 text-sm text-foreground',
            'placeholder:text-text-muted transition-colors',
            'focus:border-primary focus:outline-2 focus:outline-offset-0 focus:outline-primary/25',
            'disabled:cursor-not-allowed disabled:bg-surface-muted disabled:text-text-muted',
            fieldError !== undefined && fieldError !== '' ? 'border-danger' : 'border-border',
          )}
        />
        {isFetching ? (
          <Loader2
            className="pointer-events-none absolute end-3 top-1/2 h-4 w-4 -translate-y-1/2 animate-spin text-text-muted"
            aria-hidden="true"
          />
        ) : (
          query !== '' &&
          !disabled && (
            <button
              type="button"
              onClick={() => {
                onQueryChange('')
                setActiveIndex(0)
              }}
              aria-label={t('common.clearSearch')}
              className="absolute end-2 top-1/2 -translate-y-1/2 rounded-sm p-1 text-text-muted transition-colors hover:bg-surface-muted hover:text-foreground focus-visible:outline-2 focus-visible:outline-offset-1 focus-visible:outline-primary"
            >
              <X className="h-3.5 w-3.5" aria-hidden="true" />
            </button>
          )
        )}
      </div>

      {showDropdown && (
        <div
          id={listboxId}
          role="listbox"
          aria-label={t('candidates.listboxAria')}
          className="absolute z-30 mt-1 max-h-72 w-full overflow-y-auto rounded-md border border-border bg-surface shadow-popover"
        >
          {queryTooShort ? (
            <p className="px-3.5 py-3 text-xs text-text-muted">{t('candidates.minCharsHint')}</p>
          ) : isRateLimited ? (
            <p role="alert" className="bg-warning-soft px-3.5 py-3 text-xs text-warning-foreground">
              {t('candidates.rateLimited')}
            </p>
          ) : hasError ? (
            <p role="alert" className="bg-danger-soft px-3.5 py-3 text-xs text-danger-foreground">
              {t('candidates.loadError')}
            </p>
          ) : isFetching && candidates.length === 0 ? (
            <p className="px-3.5 py-3 text-xs text-text-muted">{t('candidates.searching')}</p>
          ) : candidates.length === 0 ? (
            <p className="px-3.5 py-3 text-xs text-text-muted">
              {t('candidates.noResults', { query: trimmed })}
            </p>
          ) : (
            <>
              <ul className="divide-y divide-border py-0.5">
                {candidates.map((candidate, index) => {
                  const picked = selectedIds.has(candidate.id)
                  const active = index === clampedIndex
                  return (
                    <li
                      key={candidate.id}
                      id={`${listboxId}-opt-${index}`}
                      role="option"
                      aria-selected={picked}
                    >
                      <button
                        type="button"
                        onMouseDown={(event) => {
                          event.preventDefault()
                          onPick(candidate)
                        }}
                        onMouseEnter={() => setActiveIndex(index)}
                        className={cn(
                          'flex w-full items-center justify-between gap-3 px-3.5 py-2.5 text-start transition-colors',
                          active ? 'bg-surface-muted' : 'hover:bg-surface-muted/70',
                        )}
                      >
                        <span className="flex min-w-0 items-center gap-2.5">
                          <CandidateAvatar
                            fullName={candidate.full_name}
                            username={candidate.username}
                            avatarUrl={candidate.avatar_url}
                          />
                          <span className="min-w-0">
                            <span className="block truncate text-sm font-medium text-foreground">
                              {candidate.full_name}
                            </span>
                            <span className="block truncate text-xs text-text-muted">
                              <span className="font-mono">@{candidate.username}</span>
                              {candidate.email !== undefined && candidate.email !== '' && (
                                <> · {candidate.email}</>
                              )}
                            </span>
                          </span>
                        </span>
                        {picked && (
                          <Check className="h-4 w-4 shrink-0 text-primary" aria-hidden="true" />
                        )}
                      </button>
                    </li>
                  )
                })}
              </ul>
              {total > candidates.length && (
                <p className="border-t border-border bg-surface-muted/50 px-3.5 py-2 text-xs text-text-muted tabular-nums">
                  {t('candidates.first20Hint', {
                    shown: formatNumber(candidates.length),
                    total: formatNumber(total),
                  })}
                </p>
              )}
            </>
          )}
        </div>
      )}

      {fieldError !== undefined && fieldError !== '' ? (
        <p role="alert" className="text-xs text-danger">
          {fieldError}
        </p>
      ) : (
        trimmed.length === 0 && (
          <p className="text-xs text-text-muted">{t('candidates.minCharsHint')}</p>
        )
      )}
    </div>
  )
}

export interface SingleCandidateAutocompleteProps {
  readonly label?: string
  readonly placeholder?: string
  readonly query: string
  readonly onQueryChange: (next: string) => void
  readonly candidates: readonly UserCandidate[]
  readonly total: number
  readonly isFetching: boolean
  readonly error: unknown
  readonly selected: UserCandidate | null
  readonly onSelect: (candidate: UserCandidate | null) => void
  readonly fieldError?: string
  readonly required?: boolean
  readonly disabled?: boolean
}

export function SingleCandidateAutocomplete({
  label,
  placeholder,
  query,
  onQueryChange,
  candidates,
  total,
  isFetching,
  error,
  selected,
  onSelect,
  fieldError,
  required = false,
  disabled = false,
}: SingleCandidateAutocompleteProps) {
  const { t } = useI18n()

  if (selected !== null) {
    return (
      <div className="space-y-1.5">
        {label !== undefined && (
          <p className="text-sm font-medium text-foreground">
            {label}
            {required && (
              <span aria-hidden="true" className="ms-0.5 text-danger">
                *
              </span>
            )}
          </p>
        )}
        <div className="flex items-center justify-between gap-3 rounded-sm border border-border bg-surface-muted/45 px-3.5 py-2.5">
          <div className="flex min-w-0 items-center gap-2.5">
            <CandidateAvatar
              fullName={selected.full_name}
              username={selected.username}
              avatarUrl={selected.avatar_url}
            />
            <div className="min-w-0">
              <p className="truncate text-sm font-medium text-foreground">{selected.full_name}</p>
              <p className="truncate text-xs text-text-muted">
                <span className="font-mono">@{selected.username}</span>
                {selected.email !== undefined && selected.email !== '' && <> · {selected.email}</>}
              </p>
            </div>
          </div>
          <Button
            variant="ghost"
            size="sm"
            disabled={disabled}
            onClick={() => {
              onSelect(null)
              onQueryChange('')
            }}
          >
            {t('candidates.clearSelection')}
          </Button>
        </div>
        {fieldError !== undefined && fieldError !== '' && (
          <p role="alert" className="text-xs text-danger">
            {fieldError}
          </p>
        )}
      </div>
    )
  }

  return (
    <CandidateSearchCore
      label={label}
      placeholder={placeholder}
      query={query}
      onQueryChange={onQueryChange}
      candidates={candidates}
      total={total}
      isFetching={isFetching}
      error={error}
      disabled={disabled}
      required={required}
      fieldError={fieldError}
      selectedIds={new Set()}
      onPick={(candidate) => {
        onSelect(candidate)
      }}
    />
  )
}

export interface MultiCandidateAutocompleteProps {
  readonly label?: string
  readonly placeholder?: string
  readonly query: string
  readonly onQueryChange: (next: string) => void
  readonly candidates: readonly UserCandidate[]
  readonly total: number
  readonly isFetching: boolean
  readonly error: unknown
  readonly staged: readonly UserCandidate[]
  readonly onToggleStage: (candidate: UserCandidate) => void
  readonly onRemoveStaged: (userId: string) => void
  readonly disabled?: boolean
}

export function MultiCandidateAutocomplete({
  label,
  placeholder,
  query,
  onQueryChange,
  candidates,
  total,
  isFetching,
  error,
  staged,
  onToggleStage,
  onRemoveStaged,
  disabled = false,
}: MultiCandidateAutocompleteProps) {
  const { t, formatNumber } = useI18n()
  const selectedIds = new Set(staged.map((item) => item.id))

  return (
    <div className="space-y-3">
      <CandidateSearchCore
        label={label}
        placeholder={placeholder}
        query={query}
        onQueryChange={onQueryChange}
        candidates={candidates}
        total={total}
        isFetching={isFetching}
        error={error}
        disabled={disabled}
        selectedIds={selectedIds}
        onPick={onToggleStage}
      />

      {staged.length > 0 && (
        <div className="space-y-2">
          <p className="text-xs font-medium text-text-muted tabular-nums">
            {t('candidates.stagedCount', { count: formatNumber(staged.length) })}
          </p>
          <ul className="flex flex-wrap gap-2">
            {staged.map((candidate) => (
              <li
                key={candidate.id}
                className="inline-flex max-w-full items-center gap-2 rounded-sm border border-border bg-surface-muted px-2.5 py-1 text-xs text-foreground"
              >
                <CandidateAvatar
                  fullName={candidate.full_name}
                  username={candidate.username}
                  avatarUrl={candidate.avatar_url}
                  size="xs"
                />
                <span className="truncate font-medium">{candidate.full_name}</span>
                <span className="hidden font-mono text-text-muted sm:inline">
                  @{candidate.username}
                </span>
                <button
                  type="button"
                  disabled={disabled}
                  onClick={() => onRemoveStaged(candidate.id)}
                  aria-label={t('candidates.removeStagedAria', { name: candidate.full_name })}
                  className="rounded-sm p-0.5 text-text-muted transition-colors hover:bg-surface hover:text-foreground focus-visible:outline-2 focus-visible:outline-offset-1 focus-visible:outline-primary"
                >
                  <X className="h-3.5 w-3.5" aria-hidden="true" />
                </button>
              </li>
            ))}
          </ul>
        </div>
      )}
    </div>
  )
}
