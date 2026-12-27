import { Check, Pencil, Plus, Trash2, X } from 'lucide-react'
import { useEffect, useMemo, useState } from 'react'
import { Link, useSearchParams } from 'react-router'
import { useReturnToState } from '../../../components/layout/formPageNavigation.ts'
import { Button, buttonClassName, cn, Input, StatusIndicator } from '../../../components/ui/index.ts'
import { SafeContent } from '../../../components/ui/SafeContent.tsx'
import { useI18n } from '../../../core/i18n/index.ts'
import { ExtensionSlot } from '../../../core/plugins/index.ts'
import { ConfirmDialog } from '../../courses/components/ConfirmDialog.tsx'
import { ErrorNotice } from '../../courses/components/Feedback.tsx'
import { Pagination } from '../../courses/components/Pagination.tsx'
import { toFormError } from '../../courses/utils/format.ts'
import { useDebouncedValue } from '../../iam/hooks/useDebouncedValue.ts'
import {
  GLOSSARY_LETTERS,
  MAX_SEARCH_LENGTH,
  parseLetter,
  parsePage,
} from '../glossary/guards.ts'
import type { Glossary, GlossaryEntry } from '../glossary/types.ts'
import {
  useGlossaryEntriesQuery,
  useGlossaryEntryMutations,
  useGlossaryQuery,
} from '../glossary/useGlossaryQueries.ts'
import { editGlossaryEntryRoute, formatDateTime, newGlossaryEntryRoute } from '../utils/format.ts'
import { ViewTabs } from './ViewTabs.tsx'

const PAGE_SIZE = 20

export interface GlossaryViewProps {
  readonly courseId: string
  readonly activityId: string
}

function LetterFilter({
  value,
  onChange,
}: {
  readonly value: string | null
  readonly onChange: (letter: string | null) => void
}) {
  const { t } = useI18n()
  return (
    <div
      role="group"
      aria-label={t('activity.glossary.letterFilterAria')}
      className="flex flex-wrap gap-0.5"
    >
      {[null, ...GLOSSARY_LETTERS].map((letter) => {
        const selected = letter === value
        return (
          <button
            key={letter ?? 'all'}
            type="button"
            aria-pressed={selected}
            aria-label={letter === '#' ? t('activity.glossary.letterOther') : undefined}
            title={letter === '#' ? t('activity.glossary.letterOther') : undefined}
            onClick={() => onChange(letter)}
            className={cn(
              'inline-flex h-8 min-w-7 cursor-pointer items-center justify-center rounded-sm px-1.5 text-xs font-medium transition-colors',
              'focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-primary',
              selected
                ? 'bg-primary text-primary-foreground'
                : 'text-text-muted hover:bg-surface-muted hover:text-foreground',
            )}
          >
            {letter ?? t('activity.glossary.letterAll')}
          </button>
        )
      })}
    </div>
  )
}

interface EntryItemProps {
  readonly entry: GlossaryEntry
  readonly courseId: string
  readonly canManage: boolean
  readonly approving: boolean
  readonly busy: boolean
  readonly onApprove: () => void
  readonly onReject: () => void
  readonly onDelete: () => void
}

function EntryItem({
  entry,
  courseId,
  canManage,
  approving,
  busy,
  onApprove,
  onReject,
  onDelete,
}: EntryItemProps) {
  const { t, locale } = useI18n()
  const returnTo = useReturnToState()
  const { concept } = entry
  const pending = entry.status === 'pending'

  return (
    <li className="space-y-3 py-5 first:pt-1 last:pb-1">
      <div className="flex flex-wrap items-start justify-between gap-3">
        <div className="min-w-0 space-y-1.5">
          <div className="flex flex-wrap items-center gap-x-3 gap-y-1">
            <h3 className="font-display text-lg font-semibold wrap-anywhere text-foreground">
              {concept}
            </h3>
            {pending && !canManage && (
              <StatusIndicator
                label={t('activity.glossary.statusPending')}
                tone="warning"
                variant="badge"
              />
            )}
          </div>
          {entry.aliases.length > 0 && (
            <ul
              aria-label={t('activity.glossary.aliasesOf', { concept })}
              className="flex flex-wrap gap-1.5"
            >
              {entry.aliases.map((alias) => (
                <li
                  key={alias}
                  className="rounded-sm bg-activity-glossary-bg px-2 py-0.5 text-xs font-medium wrap-anywhere text-activity-glossary-fg"
                >
                  {alias}
                </li>
              ))}
            </ul>
          )}
        </div>

        {(entry.can_edit || entry.can_approve) && (
          <div className="flex shrink-0 flex-wrap items-center gap-1">
            {entry.can_approve && (
              <>
                <Button
                  variant="primary"
                  size="sm"
                  loading={approving}
                  disabled={busy}
                  aria-label={t('activity.glossary.approveEntry', { concept })}
                  onClick={onApprove}
                >
                  {!approving && <Check className="h-4 w-4" aria-hidden="true" />}
                  <span>
                    {approving ? t('activity.glossary.approving') : t('activity.glossary.approve')}
                  </span>
                </Button>
                <Button
                  variant="ghost-danger"
                  size="sm"
                  disabled={busy}
                  aria-label={t('activity.glossary.rejectEntry', { concept })}
                  onClick={onReject}
                >
                  <X className="h-4 w-4" aria-hidden="true" />
                  <span>{t('activity.glossary.reject')}</span>
                </Button>
              </>
            )}
            {entry.can_edit && (
              <Link
                to={editGlossaryEntryRoute(courseId, entry.activity_id, entry.id)}
                state={returnTo}
                aria-label={t('activity.glossary.editEntry', { concept })}
                className={buttonClassName('ghost', 'sm')}
              >
                <Pencil className="h-4 w-4" aria-hidden="true" />
              </Link>
            )}
            {entry.can_edit && !entry.can_approve && (
              <Button
                variant="ghost-danger"
                size="sm"
                aria-label={t('activity.glossary.deleteEntry', { concept })}
                onClick={onDelete}
              >
                <Trash2 className="h-4 w-4" aria-hidden="true" />
              </Button>
            )}
          </div>
        )}
      </div>

      <SafeContent content={entry.definition_html} format="html" className="text-sm" />

      <p className="text-xs text-text-muted">
        {t('activity.glossary.writtenBy', {
          name: entry.author?.full_name ?? t('activity.glossary.authorGone'),
        })}
        {' · '}
        {t('activity.glossary.updatedAt', { date: formatDateTime(entry.updated_at, locale) })}
        {pending && !canManage && ` · ${t('activity.glossary.pendingOwnHint')}`}
      </p>
    </li>
  )
}

type DecisionKind = 'reject' | 'delete'

function DecisionDialog({
  kind,
  entry,
  onClose,
}: {
  readonly kind: DecisionKind
  readonly entry: GlossaryEntry
  readonly onClose: () => void
}) {
  const { t } = useI18n()
  const { remove, reject } = useGlossaryEntryMutations(entry.activity_id)
  const rejecting = kind === 'reject'

  return (
    <ConfirmDialog
      title={rejecting ? t('activity.glossary.rejectTitle') : t('activity.glossary.deleteTitle')}
      confirmLabel={
        rejecting ? t('activity.glossary.rejectTitle') : t('activity.glossary.deleteTitle')
      }
      pendingLabel={rejecting ? t('activity.glossary.rejecting') : t('common.deleting')}
      errorByStatus={{
        403: t('activity.glossary.entryForbidden'),
        404: t('activity.glossary.errGone'),
      }}
      errorByCode={{
        glossary_entry_not_pending: t('activity.glossary.errNotPending'),
        glossary_entries_by_staff: t('activity.glossary.errStaffOnly'),
      }}
      onConfirm={() => (rejecting ? reject : remove).mutateAsync(entry.id)}
      onClose={onClose}
    >
      <p>
        {rejecting ? t('activity.glossary.rejectBody') : t('activity.glossary.deleteBody')}
      </p>
      <p className="font-medium wrap-anywhere">{entry.concept}</p>
    </ConfirmDialog>
  )
}

type GlossaryTab = 'entries' | 'pending'

function GlossaryWorkspace({
  glossary,
  courseId,
}: {
  readonly glossary: Glossary
  readonly courseId: string
}) {
  const { t, locale } = useI18n()
  const returnTo = useReturnToState()
  const activityId = glossary.activity.id
  const canManage = glossary.can_manage
  const { approve } = useGlossaryEntryMutations(activityId)

  // The filters live in the address, so that they are still there after an edit.
  const [params, setParams] = useSearchParams()
  const query = params.get('q') ?? ''
  const letter = parseLetter(params.get('letter'))
  const page = parsePage(params.get('page'))
  const tab: GlossaryTab = canManage && params.get('view') === 'pending' ? 'pending' : 'entries'
  const [text, setText] = useState(query)
  const typed = useDebouncedValue(text.trim(), 300)
  const [approved, setApproved] = useState<string | null>(null)
  const [approveError, setApproveError] = useState<string | null>(null)
  const [decision, setDecision] = useState<{
    readonly kind: DecisionKind
    readonly entry: GlossaryEntry
  } | null>(null)
  const tabsId = `glossary-${activityId}`

  useEffect(() => {
    if (typed === query) {
      return
    }
    setParams(
      (current) => {
        const next = new URLSearchParams(current)
        next.delete('page')
        if (typed === '') {
          next.delete('q')
        } else {
          next.set('q', typed)
        }
        return next
      },
      { replace: true, preventScrollReset: true },
    )
  }, [typed, query, setParams])

  /** Changes one part of the address and starts again from the first page. */
  const setParam = (name: 'letter' | 'page' | 'view', value: string | null) =>
    setParams(
      (current) => {
        const next = new URLSearchParams(current)
        next.delete('page')
        if (value === null) {
          next.delete(name)
        } else {
          next.set(name, value)
        }
        return next
      },
      { replace: true, preventScrollReset: true },
    )

  const entriesQuery = useGlossaryEntriesQuery(activityId, {
    q: query,
    letter,
    // Teachers have a queue for the rest; members see their own pending entries here.
    status: tab === 'pending' ? 'pending' : canManage ? 'approved' : null,
    limit: PAGE_SIZE,
    offset: (page - 1) * PAGE_SIZE,
  })

  const handleApprove = async (entry: GlossaryEntry) => {
    setApproved(null)
    setApproveError(null)
    try {
      await approve.mutateAsync(entry.id)
      setApproved(entry.concept)
    } catch (cause: unknown) {
      setApproveError(
        toFormError(
          cause,
          {
            403: t('activity.glossary.entryForbidden'),
            404: t('activity.glossary.errGone'),
          },
          {
            glossary_entry_not_pending: t('activity.glossary.errNotPending'),
            glossary_concept_exists: t('activity.glossary.errConceptExists'),
          },
          locale,
        ).message,
      )
    }
  }

  const filtered = query !== '' || letter !== null
  const clearFilters = () => {
    setText('')
    setParams(
      (current) => {
        const view = current.get('view')
        return new URLSearchParams(view !== null ? { view } : {})
      },
      { replace: true, preventScrollReset: true },
    )
  }

  const emptyMessage = filtered
    ? t('activity.glossary.emptyFiltered')
    : tab === 'pending'
      ? t('activity.glossary.emptyPending')
      : canManage
        ? t('activity.glossary.emptyManager')
        : glossary.can_add_entry
          ? t('activity.glossary.emptyContributor')
          : t('activity.glossary.emptyReader')

  const found = entriesQuery.data
  const list = (
    <section
      aria-busy={entriesQuery.isPlaceholderData}
      className="space-y-4 rounded-md border border-border bg-surface p-5 shadow-card"
    >
      <Input
        type="search"
        label={t('activity.glossary.searchLabel')}
        placeholder={t('activity.glossary.searchPlaceholder')}
        value={text}
        onChange={(event) => setText(event.target.value)}
        maxLength={MAX_SEARCH_LENGTH}
        autoComplete="off"
      />
      <LetterFilter value={letter} onChange={(next) => setParam('letter', next)} />

      <div className="space-y-4 border-t border-border pt-4">
        {entriesQuery.isError ? (
          <ErrorNotice
            message={toFormError(entriesQuery.error, undefined, undefined, locale).message}
            onRetry={() => void entriesQuery.refetch()}
          />
        ) : found === undefined ? (
          <p role="status" aria-live="polite" className="text-sm text-text-muted">
            {t('activity.glossary.entriesLoading')}
          </p>
        ) : (
          <>
            <div className="flex flex-wrap items-center justify-between gap-2">
              <p role="status" className="text-xs tabular-nums text-text-muted">
                {found.total === 1
                  ? t('activity.glossary.resultCountOne')
                  : t('activity.glossary.resultCount', { count: found.total })}
              </p>
              {filtered && (
                <Button variant="ghost" size="sm" onClick={clearFilters}>
                  {t('activity.glossary.clearFilters')}
                </Button>
              )}
            </div>
            {found.items.length === 0 ? (
              <p className="text-sm text-text-muted">{emptyMessage}</p>
            ) : (
              <ul className="divide-y divide-border">
                {found.items.map((entry) => (
                  <EntryItem
                    key={entry.id}
                    entry={entry}
                    courseId={courseId}
                    canManage={canManage}
                    approving={approve.isPending && approve.variables === entry.id}
                    busy={approve.isPending}
                    onApprove={() => void handleApprove(entry)}
                    onReject={() => setDecision({ kind: 'reject', entry })}
                    onDelete={() => setDecision({ kind: 'delete', entry })}
                  />
                ))}
              </ul>
            )}
            <Pagination
              page={page}
              pageSize={PAGE_SIZE}
              total={found.total}
              busy={entriesQuery.isPlaceholderData}
              onPageChange={(next) => setParam('page', next === 1 ? null : String(next))}
            />
          </>
        )}
      </div>
    </section>
  )

  return (
    <div className="space-y-4">
      <div className="flex flex-wrap items-center justify-between gap-3">
        {canManage ? (
          <ViewTabs<GlossaryTab>
            label={t('activity.glossary.tabsAria')}
            id={tabsId}
            value={tab}
            onChange={(next) => {
              setApproved(null)
              setApproveError(null)
              setParam('view', next === 'pending' ? 'pending' : null)
            }}
            tabs={[
              {
                value: 'entries',
                label: t('activity.glossary.tabEntries', { count: glossary.entry_count }),
              },
              {
                value: 'pending',
                label: t('activity.glossary.tabPending', { count: glossary.pending_count }),
              },
            ]}
          />
        ) : (
          <span />
        )}
        {glossary.can_add_entry && (
          <Link
            to={newGlossaryEntryRoute(courseId, activityId)}
            state={returnTo}
            className={buttonClassName('primary', 'sm')}
          >
            <Plus className="h-4 w-4" aria-hidden="true" />
            <span>{t('activity.glossary.addEntry')}</span>
          </Link>
        )}
      </div>

      {approved !== null && (
        <div
          role="status"
          className="rounded-sm border border-success bg-success-soft px-3.5 py-2.5 text-sm wrap-anywhere text-success-foreground"
        >
          {t('activity.glossary.approvedNotice', { concept: approved })}
        </div>
      )}
      {approveError !== null && <ErrorNotice message={approveError} />}

      {canManage ? (
        <div id={`${tabsId}-panel`} role="tabpanel" aria-labelledby={`${tabsId}-tab-${tab}`}>
          {list}
        </div>
      ) : (
        list
      )}

      {decision !== null && (
        <DecisionDialog
          kind={decision.kind}
          entry={decision.entry}
          onClose={() => setDecision(null)}
        />
      )}
    </div>
  )
}

/** A glossary: searched by everyone, written by those its settings allow. */
export function GlossaryView({ courseId, activityId }: GlossaryViewProps) {
  const { t, locale } = useI18n()
  const query = useGlossaryQuery(activityId)
  const slotContext = useMemo(() => ({ courseId, activityId }), [courseId, activityId])

  if (query.data === undefined) {
    return query.isError ? (
      <ErrorNotice
        message={toFormError(query.error, undefined, undefined, locale).message}
        onRetry={() => void query.refetch()}
      />
    ) : (
      <p role="status" aria-live="polite" className="text-sm text-text-muted">
        {t('activity.glossary.loading')}
      </p>
    )
  }

  return (
    <div className="space-y-6">
      <GlossaryWorkspace glossary={query.data} courseId={courseId} />
      <ExtensionSlot name="activity.glossary.footer" context={slotContext} />
    </div>
  )
}
