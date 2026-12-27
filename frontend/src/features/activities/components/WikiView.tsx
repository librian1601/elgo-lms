import {
  FileText,
  Home,
  Lock,
  Pencil,
  Plus,
  RotateCcw,
  Trash2,
  Unlock,
} from 'lucide-react'
import { useMemo, useState } from 'react'
import { Link, useSearchParams } from 'react-router'
import { useReturnToState } from '../../../components/layout/formPageNavigation.ts'
import { SafeContent } from '../../../components/ui/SafeContent.tsx'
import {
  Button,
  buttonClassName,
  cn,
  Input,
  StatusIndicator,
} from '../../../components/ui/index.ts'
import { useI18n } from '../../../core/i18n/index.ts'
import { ExtensionSlot } from '../../../core/plugins/index.ts'
import { ConfirmDialog } from '../../courses/components/ConfirmDialog.tsx'
import { ErrorNotice } from '../../courses/components/Feedback.tsx'
import { toFormError } from '../../courses/utils/format.ts'
import { editWikiPageRoute, formatDateTime, newWikiPageRoute } from '../utils/format.ts'
import { computeWikiLineDiff, resolveActiveWikiPageId } from '../wiki/guards.ts'
import type { Wiki, WikiPage } from '../wiki/types.ts'
import {
  useWikiMutations,
  useWikiPageQuery,
  useWikiPageVersionDetailQuery,
  useWikiPageVersionsQuery,
  useWikiQuery,
} from '../wiki/useWikiQueries.ts'
import { ViewTabs } from './ViewTabs.tsx'

export interface WikiViewProps {
  readonly courseId: string
  readonly activityId: string
}

type WikiTab = 'read' | 'history'

interface VersionHistoryPanelProps {
  readonly activityId: string
  readonly page: WikiPage
  readonly onReverted: (fromVersion: number, toVersion: number) => void
}

function VersionHistoryPanel({ activityId, page, onReverted }: VersionHistoryPanelProps) {
  const { t, locale } = useI18n()
  const versionsQuery = useWikiPageVersionsQuery(activityId, page.id)
  const { revertVersion } = useWikiMutations(activityId)
  const [selectedVersion, setSelectedVersion] = useState<number | null>(null)
  const [revertingVersion, setRevertingVersion] = useState<number | null>(null)

  const versions = versionsQuery.data?.items ?? []
  const effectiveVersion =
    selectedVersion !== null && versions.some((v) => v.version_number === selectedVersion)
      ? selectedVersion
      : (versions[0]?.version_number ?? null)

  const detailQuery = useWikiPageVersionDetailQuery(activityId, page.id, effectiveVersion)
  const detail = detailQuery.data

  const diffLines = useMemo(() => {
    if (detail === undefined || detail.version_number === page.current_version_number) {
      return []
    }
    return computeWikiLineDiff(detail.content_html, page.content_html)
  }, [detail, page.content_html, page.current_version_number])

  const hasDiffChanges = diffLines.some((line) => line.kind !== 'same')

  if (versionsQuery.isPending) {
    return (
      <p role="status" aria-live="polite" className="text-sm text-text-muted">
        {t('activity.wiki.historyLoading')}
      </p>
    )
  }

  if (versionsQuery.isError) {
    return (
      <ErrorNotice
        message={toFormError(versionsQuery.error, undefined, undefined, locale).message}
        onRetry={() => void versionsQuery.refetch()}
      />
    )
  }

  return (
    <div className="grid gap-5 lg:grid-cols-[16rem_minmax(0,1fr)] lg:items-start">
      <div className="space-y-2">
        <h3 className="text-xs font-semibold tracking-wide text-text-muted uppercase">
          {t('activity.wiki.historyListHeading')}
        </h3>
        <ol className="divide-y divide-border rounded-sm border border-border">
          {versions.map((ver) => {
            const selected = ver.version_number === effectiveVersion
            const isCurrent = ver.version_number === page.current_version_number
            return (
              <li key={ver.id}>
                <button
                  type="button"
                  aria-current={selected ? 'true' : undefined}
                  onClick={() => setSelectedVersion(ver.version_number)}
                  className={cn(
                    'flex w-full cursor-pointer flex-col gap-1 px-3 py-2.5 text-start transition-colors',
                    'focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-primary',
                    selected ? 'bg-surface-muted' : 'hover:bg-surface-muted/50',
                  )}
                >
                  <div className="flex flex-wrap items-center justify-between gap-1.5">
                    <span className="font-mono text-xs font-semibold tabular-nums text-foreground">
                      {t('activity.wiki.versionTag', { version: ver.version_number })}
                    </span>
                    {isCurrent && (
                      <StatusIndicator
                        label={t('activity.wiki.historyCurrentBadge')}
                        tone="success"
                        variant="badge"
                      />
                    )}
                  </div>
                  <p className="line-clamp-2 text-xs text-foreground">
                    {ver.edit_summary !== ''
                      ? ver.edit_summary
                      : t('activity.wiki.historyNoSummary')}
                  </p>
                  <p className="text-xs text-text-muted">
                    {ver.author?.full_name ?? t('activity.wiki.authorGone')}
                    {' · '}
                    {formatDateTime(ver.created_at, locale)}
                  </p>
                  <p className="font-mono text-xs tabular-nums text-text-muted">
                    {t('activity.wiki.historyChars', { count: ver.content_length })}
                  </p>
                </button>
              </li>
            )
          })}
        </ol>
      </div>

      <div className="min-w-0 space-y-5">
        {detailQuery.isPending && effectiveVersion !== null ? (
          <p role="status" aria-live="polite" className="text-sm text-text-muted">
            {t('activity.wiki.historyLoading')}
          </p>
        ) : detailQuery.isError ? (
          <ErrorNotice
            message={toFormError(detailQuery.error, undefined, undefined, locale).message}
            onRetry={() => void detailQuery.refetch()}
          />
        ) : detail !== undefined ? (
          <>
            <div className="flex flex-wrap items-start justify-between gap-3 border-b border-border pb-3">
              <div className="space-y-1">
                <h3 className="font-display text-lg font-medium text-foreground">
                  {t('activity.wiki.historyPreviewHeading', { version: detail.version_number })}
                </h3>
                <p className="text-xs text-text-muted">
                  {t('activity.wiki.lastEditedBy', {
                    version: detail.version_number,
                    name: detail.author?.full_name ?? t('activity.wiki.authorGone'),
                    date: formatDateTime(detail.created_at, locale),
                  })}
                </p>
                {detail.edit_summary !== '' && (
                  <p className="text-xs text-foreground">{detail.edit_summary}</p>
                )}
              </div>

              {page.can_edit && detail.version_number !== page.current_version_number && (
                <Button
                  variant="secondary"
                  size="sm"
                  onClick={() => setRevertingVersion(detail.version_number)}
                >
                  <RotateCcw className="h-3.5 w-3.5" aria-hidden="true" />
                  <span>{t('activity.wiki.revertAction')}</span>
                </Button>
              )}
            </div>

            {detail.version_number !== page.current_version_number && (
              <div className="space-y-2 border-b border-border pb-4">
                <h4 className="text-xs font-semibold tracking-wide text-text-muted uppercase">
                  {t('activity.wiki.historyCompareHeading', {
                    current: page.current_version_number,
                  })}
                </h4>
                {!hasDiffChanges ? (
                  <p className="text-xs text-text-muted">{t('activity.wiki.historyIdentical')}</p>
                ) : (
                  <ul className="max-h-56 space-y-1 overflow-y-auto rounded-sm border border-border bg-bg p-2.5 text-xs">
                    {diffLines
                      .filter((line) => line.kind !== 'same')
                      .map((line, idx) => (
                        <li
                          key={`${line.kind}:${idx}`}
                          className={cn(
                            'rounded-sm px-2 py-1 wrap-anywhere',
                            line.kind === 'added'
                              ? 'bg-success-soft text-success-foreground'
                              : 'bg-danger-soft text-danger-foreground',
                          )}
                        >
                          <span className="me-1.5 font-mono font-semibold" aria-hidden="true">
                            {line.kind === 'added' ? '+' : '−'}
                          </span>
                          <span className="sr-only">
                            {line.kind === 'added'
                              ? t('activity.wiki.historyDiffAdded')
                              : t('activity.wiki.historyDiffRemoved', {
                                  version: detail.version_number,
                                })}
                            :{' '}
                          </span>
                          {line.text}
                        </li>
                      ))}
                  </ul>
                )}
              </div>
            )}

            <div className="min-w-0">
              {detail.content_html.trim() === '' ? (
                <p className="text-sm text-text-muted">{t('activity.wiki.emptyPageReadOnly')}</p>
              ) : (
                <SafeContent content={detail.content_html} format="html" />
              )}
            </div>
          </>
        ) : null}
      </div>

      {revertingVersion !== null && (
        <ConfirmDialog
          title={t('activity.wiki.revertTitle', { version: revertingVersion })}
          confirmLabel={t('activity.wiki.revertConfirm', { version: revertingVersion })}
          pendingLabel={t('activity.wiki.reverting')}
          errorByCode={{
            wiki_locked: t('activity.wiki.errLocked'),
            wiki_page_locked: t('activity.wiki.errPageLocked'),
            wiki_version_conflict: t('activity.wiki.errVersionConflictBody'),
            wiki_already_current: t('activity.wiki.errAlreadyCurrent'),
          }}
          onConfirm={async () => {
            const from = revertingVersion
            const updated = await revertVersion.mutateAsync({
              pageId: page.id,
              versionNumber: from,
              body: { expected_version: page.current_version_number },
            })
            onReverted(from, updated.current_version_number)
          }}
          onClose={() => setRevertingVersion(null)}
        >
          <p>
            {t('activity.wiki.revertBody', {
              version: revertingVersion,
              next: page.current_version_number + 1,
            })}
          </p>
        </ConfirmDialog>
      )}
    </div>
  )
}

function WikiWorkspace({ wiki, courseId }: { readonly wiki: Wiki; readonly courseId: string }) {
  const { t, locale, formatNumber } = useI18n()
  const returnTo = useReturnToState()
  const activityId = wiki.activity.id
  const mutations = useWikiMutations(activityId)
  const [params, setParams] = useSearchParams()
  const [pageFilter, setPageFilter] = useState('')
  const [deletingPage, setDeletingPage] = useState<WikiPage | null>(null)
  const [notice, setNotice] = useState<string | null>(null)
  const [actionError, setActionError] = useState<string | null>(null)

  const activePageId = resolveActiveWikiPageId(wiki, params.get('page'))
  const tab: WikiTab = params.get('tab') === 'history' ? 'history' : 'read'
  const pageQuery = useWikiPageQuery(activityId, activePageId)
  const tabsId = `wiki-${activityId}`

  const filteredPages = useMemo(() => {
    const needle = pageFilter.trim().toLocaleLowerCase()
    if (needle === '') {
      return wiki.pages
    }
    return wiki.pages.filter(
      (p) =>
        p.title.toLocaleLowerCase().includes(needle) ||
        p.slug.toLocaleLowerCase().includes(needle),
    )
  }, [pageFilter, wiki.pages])

  const selectPage = (pageId: string) => {
    setNotice(null)
    setActionError(null)
    setParams(
      (current) => {
        const next = new URLSearchParams(current)
        next.set('page', pageId)
        next.delete('tab')
        return next
      },
      { replace: false, preventScrollReset: true },
    )
  }

  const selectTab = (nextTab: WikiTab) => {
    setParams(
      (current) => {
        const next = new URLSearchParams(current)
        if (nextTab === 'history') {
          next.set('tab', 'history')
        } else {
          next.delete('tab')
        }
        return next
      },
      { replace: true, preventScrollReset: true },
    )
  }

  const handleToggleWikiLock = async () => {
    setActionError(null)
    try {
      await mutations.updateWiki.mutateAsync({ locked: !wiki.locked })
    } catch (cause: unknown) {
      setActionError(toFormError(cause, undefined, undefined, locale).message)
    }
  }

  const handleTogglePageLock = async (page: WikiPage) => {
    setActionError(null)
    try {
      await mutations.setPageLock.mutateAsync({ pageId: page.id, locked: !page.locked })
    } catch (cause: unknown) {
      setActionError(toFormError(cause, undefined, undefined, locale).message)
    }
  }

  const pageCountLabel =
    wiki.pages.length === 1
      ? t('activity.wiki.pageCountOne')
      : t('activity.wiki.pageCount', { count: formatNumber(wiki.pages.length) })

  const page = pageQuery.data

  return (
    <div className="space-y-4">
      {wiki.locked && (
        <div
          role="status"
          className="rounded-sm border border-warning bg-warning-soft px-3.5 py-2.5 text-sm text-warning-foreground"
        >
          {t('activity.wiki.wikiLockedNotice')}
        </div>
      )}

      {notice !== null && (
        <div
          role="status"
          className="rounded-sm border border-success bg-success-soft px-3.5 py-2.5 text-sm text-success-foreground"
        >
          {notice}
        </div>
      )}

      {actionError !== null && <ErrorNotice message={actionError} />}

      <div className="grid gap-6 lg:grid-cols-[18rem_minmax(0,1fr)] lg:items-start">
        <aside
          aria-label={t('activity.wiki.pagesSidebarAria')}
          className="overflow-hidden rounded-md border border-border bg-surface shadow-card lg:sticky lg:top-20"
        >
          <div className="space-y-3 border-b border-border px-4 py-3.5">
            <div className="flex flex-wrap items-center justify-between gap-2">
              <div className="min-w-0">
                <h2 className="font-display text-base font-medium text-foreground">
                  {t('activity.wiki.pagesHeading')}
                </h2>
                <p className="text-xs tabular-nums text-text-muted">{pageCountLabel}</p>
              </div>
              {wiki.can_create_page && (
                <Link
                  to={newWikiPageRoute(courseId, activityId)}
                  state={returnTo}
                  className={buttonClassName('primary', 'sm')}
                >
                  <Plus className="h-3.5 w-3.5" aria-hidden="true" />
                  <span>{t('activity.wiki.newPage')}</span>
                </Link>
              )}
            </div>

            {wiki.can_manage && (
              <Button
                variant="secondary"
                size="sm"
                className="w-full justify-center"
                loading={mutations.updateWiki.isPending}
                onClick={() => void handleToggleWikiLock()}
              >
                {wiki.locked ? (
                  <Unlock className="h-3.5 w-3.5" aria-hidden="true" />
                ) : (
                  <Lock className="h-3.5 w-3.5" aria-hidden="true" />
                )}
                <span>
                  {wiki.locked ? t('activity.wiki.unlockWiki') : t('activity.wiki.lockWiki')}
                </span>
              </Button>
            )}

            {wiki.pages.length > 5 && (
              <Input
                type="search"
                label={t('activity.wiki.filterPagesPlaceholder')}
                placeholder={t('activity.wiki.filterPagesPlaceholder')}
                value={pageFilter}
                onChange={(event) => setPageFilter(event.target.value)}
                autoComplete="off"
              />
            )}
          </div>

          {filteredPages.length === 0 ? (
            <p className="px-4 py-4 text-xs text-text-muted">{t('activity.wiki.noPagesMatch')}</p>
          ) : (
            <ul className="divide-y divide-border">
              {filteredPages.map((item) => {
                const isActive = item.id === activePageId
                return (
                  <li key={item.id} className={cn('px-2 py-1.5', isActive && 'bg-surface-muted/75')}>
                    <button
                      type="button"
                      aria-current={isActive ? 'page' : undefined}
                      onClick={() => selectPage(item.id)}
                      className={cn(
                        'flex w-full cursor-pointer items-center gap-2 rounded-sm px-2 py-1.5 text-start text-sm transition-colors',
                        'focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-primary',
                        isActive
                          ? 'font-semibold text-foreground'
                          : 'text-text-muted hover:bg-surface-muted/60 hover:text-foreground',
                      )}
                    >
                      {item.is_home ? (
                        <Home className="h-3.5 w-3.5 shrink-0 text-primary" aria-hidden="true" />
                      ) : (
                        <FileText className="h-3.5 w-3.5 shrink-0" aria-hidden="true" />
                      )}
                      <span className="min-w-0 flex-1 truncate">{item.title}</span>
                      {item.locked && (
                        <Lock
                          className="h-3 w-3 shrink-0 text-warning"
                          aria-label={t('activity.wiki.lockedBadge')}
                        />
                      )}
                      <span className="font-mono text-xs tabular-nums text-text-muted">
                        {t('activity.wiki.versionTag', { version: item.current_version_number })}
                      </span>
                    </button>
                  </li>
                )
              })}
            </ul>
          )}
        </aside>

        <section className="min-w-0 space-y-5 rounded-md border border-border bg-surface p-5 shadow-card sm:p-6">
          {page === undefined ? (
            pageQuery.isError ? (
              <ErrorNotice
                message={toFormError(pageQuery.error, undefined, undefined, locale).message}
                onRetry={() => void pageQuery.refetch()}
              />
            ) : (
              <p role="status" aria-live="polite" className="text-sm text-text-muted">
                {t('activity.wiki.loadingPage')}
              </p>
            )
          ) : (
            <>
              <header className="space-y-3 border-b border-border pb-4">
                <div className="flex flex-wrap items-start justify-between gap-3">
                  <div className="min-w-0 space-y-1">
                    <div className="flex flex-wrap items-center gap-2">
                      <h2 className="font-display text-2xl font-medium wrap-anywhere text-foreground">
                        {page.title}
                      </h2>
                      {page.is_home && (
                        <StatusIndicator
                          label={t('activity.wiki.homeBadge')}
                          tone="neutral"
                          variant="badge"
                        />
                      )}
                      {page.locked && (
                        <StatusIndicator
                          label={t('activity.wiki.lockedBadge')}
                          tone="warning"
                          variant="badge"
                        />
                      )}
                    </div>
                    <p className="text-xs text-text-muted">
                      {t('activity.wiki.lastEditedBy', {
                        version: page.current_version_number,
                        name: page.author?.full_name ?? t('activity.wiki.authorGone'),
                        date: formatDateTime(page.updated_at, locale),
                      })}
                      {' · '}
                      <span className="font-mono">{page.slug}</span>
                    </p>
                  </div>

                  <div className="flex flex-wrap items-center gap-1.5">
                    {page.can_edit && (
                      <Link
                        to={editWikiPageRoute(courseId, activityId, page.id)}
                        state={returnTo}
                        className={buttonClassName('primary', 'sm')}
                      >
                        <Pencil className="h-3.5 w-3.5" aria-hidden="true" />
                        <span>{t('activity.wiki.editPage')}</span>
                      </Link>
                    )}
                    {page.can_lock && (
                      <Button
                        variant="secondary"
                        size="sm"
                        loading={mutations.setPageLock.isPending}
                        onClick={() => void handleTogglePageLock(page)}
                      >
                        {page.locked ? (
                          <Unlock className="h-3.5 w-3.5" aria-hidden="true" />
                        ) : (
                          <Lock className="h-3.5 w-3.5" aria-hidden="true" />
                        )}
                        <span>
                          {page.locked
                            ? t('activity.wiki.unlockPage')
                            : t('activity.wiki.lockPage')}
                        </span>
                      </Button>
                    )}
                    {page.can_delete && (
                      <Button
                        variant="ghost-danger"
                        size="sm"
                        onClick={() => setDeletingPage(page)}
                      >
                        <Trash2 className="h-3.5 w-3.5" aria-hidden="true" />
                        <span>{t('activity.wiki.deletePage')}</span>
                      </Button>
                    )}
                  </div>
                </div>

                {page.locked && !wiki.can_manage && (
                  <p className="text-xs text-warning-foreground">
                    {t('activity.wiki.pageLockedNotice')}
                  </p>
                )}

                <ViewTabs<WikiTab>
                  label={t('activity.wiki.tabsAria')}
                  id={tabsId}
                  value={tab}
                  onChange={selectTab}
                  tabs={[
                    { value: 'read', label: t('activity.wiki.tabRead') },
                    {
                      value: 'history',
                      label: t('activity.wiki.tabHistory', {
                        count: page.current_version_number,
                      }),
                    },
                  ]}
                />
              </header>

              <div id={`${tabsId}-panel`} role="tabpanel" aria-labelledby={`${tabsId}-tab-${tab}`}>
                {tab === 'read' ? (
                  page.content_html.trim() === '' ? (
                    <div className="space-y-3 py-4">
                      <p className="max-w-prose text-sm text-text-muted">
                        {page.can_edit
                          ? t('activity.wiki.emptyPageContent')
                          : t('activity.wiki.emptyPageReadOnly')}
                      </p>
                      {page.can_edit && (
                        <div>
                          <Link
                            to={editWikiPageRoute(courseId, activityId, page.id)}
                            state={returnTo}
                            className={buttonClassName('primary', 'sm')}
                          >
                            <Pencil className="h-3.5 w-3.5" aria-hidden="true" />
                            <span>{t('activity.wiki.editPage')}</span>
                          </Link>
                        </div>
                      )}
                    </div>
                  ) : (
                    <SafeContent content={page.content_html} format="html" />
                  )
                ) : (
                  <VersionHistoryPanel
                    key={page.id}
                    activityId={activityId}
                    page={page}
                    onReverted={(from, to) => {
                      setNotice(t('activity.wiki.revertedNotice', { from, to }))
                      selectTab('read')
                    }}
                  />
                )}
              </div>
            </>
          )}
        </section>
      </div>

      {deletingPage !== null && (
        <ConfirmDialog
          title={t('activity.wiki.deletePageTitle')}
          confirmLabel={t('activity.wiki.deletePageTitle')}
          pendingLabel={t('common.deleting')}
          errorByCode={{ wiki_home_page_protected: t('activity.wiki.errHomeProtected') }}
          onConfirm={async () => {
            await mutations.deletePage.mutateAsync(deletingPage.id)
            selectPage(wiki.home_page_id)
          }}
          onClose={() => setDeletingPage(null)}
        >
          <p>{t('activity.wiki.deletePageBody', { title: deletingPage.title })}</p>
        </ConfirmDialog>
      )}
    </div>
  )
}

/** Collaborative multi-page wiki with version history and revert. Lazy-loaded via ActivityRegistryView. */
export function WikiView({ courseId, activityId }: WikiViewProps) {
  const { t, locale } = useI18n()
  const query = useWikiQuery(activityId)
  const slotContext = useMemo(() => ({ courseId, activityId }), [courseId, activityId])

  if (query.data === undefined) {
    return query.isError ? (
      <ErrorNotice
        message={toFormError(query.error, undefined, undefined, locale).message}
        onRetry={() => void query.refetch()}
      />
    ) : (
      <p role="status" aria-live="polite" className="text-sm text-text-muted">
        {t('activity.wiki.loading')}
      </p>
    )
  }

  return (
    <div className="space-y-6">
      <WikiWorkspace wiki={query.data} courseId={courseId} />
      <ExtensionSlot name="activity.wiki.footer" context={slotContext} />
    </div>
  )
}
