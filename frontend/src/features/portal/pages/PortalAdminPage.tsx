import { CalendarDays, Eye, EyeOff, Megaphone, Pin, PinOff, Plus } from 'lucide-react'
import { useId, useMemo, useRef, useState } from 'react'
import type { KeyboardEvent } from 'react'
import { Link, useSearchParams } from 'react-router'
import { useReturnToState } from '../../../components/layout/formPageNavigation.ts'
import {
  Button,
  StatusIndicator,
  Table,
  TableBody,
  TableCell,
  TableEmpty,
  TableHead,
  TableHeaderCell,
  TableRow,
  buttonClassName,
  cn,
} from '../../../components/ui/index.ts'
import { useAuthStore } from '../../../core/auth/index.ts'
import { useI18n } from '../../../core/i18n/index.ts'
import { ExtensionSlot } from '../../../core/plugins/index.ts'
import { formatDateTime } from '../../activities/utils/format.ts'
import { ConfirmDialog } from '../../courses/components/ConfirmDialog.tsx'
import { ErrorNotice } from '../../courses/components/Feedback.tsx'
import { Pagination } from '../../courses/components/Pagination.tsx'
import { plainTextSummary } from '../../courses/utils/courseDraft.ts'
import { toFormError } from '../../courses/utils/format.ts'
import {
  PORTAL_ADMIN_PAGE_SIZE,
  usePortalAgendaMutations,
  usePortalAgendaQuery,
  usePortalAnnouncementMutations,
  usePortalAnnouncementsQuery,
} from '../hooks/usePortalQueries.ts'
import type { PortalAgendaItem, PortalAnnouncement } from '../types.ts'
import {
  NEW_PORTAL_AGENDA_ROUTE,
  NEW_PORTAL_ANNOUNCEMENT_ROUTE,
  editPortalAgendaRoute,
  editPortalAnnouncementRoute,
} from '../utils/routes.ts'

type PortalAdminTab = 'announcements' | 'agenda'

const TABS: readonly PortalAdminTab[] = ['announcements', 'agenda']

function parseTab(value: string | null): PortalAdminTab {
  return value === 'agenda' ? 'agenda' : 'announcements'
}

/**
 * Site Administration hub for Portal Announcements and Academic Agenda
 * (`/admin/portal`). Lists published items and drafts together; all create and
 * edit flows open dedicated full pages guarded by `useBlocker`.
 */
export function PortalAdminPage() {
  const { t, locale, formatDate, formatNumber } = useI18n()
  const user = useAuthStore((state) => state.user)
  const returnTo = useReturnToState()
  const [searchParams, setSearchParams] = useSearchParams()
  const tab = parseTab(searchParams.get('tab'))
  const baseId = useId()
  const tabRefs = useRef<Partial<Record<PortalAdminTab, HTMLButtonElement | null>>>({})

  const [announcementsPage, setAnnouncementsPage] = useState(1)
  const [agendaPage, setAgendaPage] = useState(1)
  const [actionError, setActionError] = useState<string | null>(null)
  const [busyId, setBusyId] = useState<string | null>(null)
  const [deletingAnnouncement, setDeletingAnnouncement] = useState<PortalAnnouncement | null>(null)
  const [deletingAgenda, setDeletingAgenda] = useState<PortalAgendaItem | null>(null)

  const announcementsQuery = usePortalAnnouncementsQuery({
    limit: PORTAL_ADMIN_PAGE_SIZE,
    offset: (announcementsPage - 1) * PORTAL_ADMIN_PAGE_SIZE,
    includeUnpublished: true,
  })
  const agendaQuery = usePortalAgendaQuery({
    limit: PORTAL_ADMIN_PAGE_SIZE,
    offset: (agendaPage - 1) * PORTAL_ADMIN_PAGE_SIZE,
    includeUnpublished: true,
  })

  const announcementMutations = usePortalAnnouncementMutations()
  const agendaMutations = usePortalAgendaMutations()

  const slotContext = useMemo(
    () => ({
      section: 'admin-portal',
      tab,
      userId: user?.id ?? null,
    }),
    [tab, user?.id],
  )

  const selectTab = (next: PortalAdminTab) => {
    setActionError(null)
    setSearchParams(
      (current) => {
        const updated = new URLSearchParams(current)
        updated.set('tab', next)
        return updated
      },
      { replace: true },
    )
  }

  const handleTabKeyDown = (event: KeyboardEvent<HTMLButtonElement>, index: number) => {
    let nextIndex: number | null = null
    if (event.key === 'ArrowRight') {
      nextIndex = (index + 1) % TABS.length
    } else if (event.key === 'ArrowLeft') {
      nextIndex = (index - 1 + TABS.length) % TABS.length
    } else if (event.key === 'Home') {
      nextIndex = 0
    } else if (event.key === 'End') {
      nextIndex = TABS.length - 1
    }
    if (nextIndex === null) {
      return
    }
    const target = TABS[nextIndex]
    if (target === undefined) {
      return
    }
    event.preventDefault()
    selectTab(target)
    tabRefs.current[target]?.focus()
  }

  const toggleAnnouncementField = async (
    item: PortalAnnouncement,
    patch: { readonly published?: boolean; readonly pinned?: boolean },
  ) => {
    setActionError(null)
    setBusyId(item.id)
    try {
      await announcementMutations.update.mutateAsync({ id: item.id, body: patch })
    } catch {
      setActionError(t('portal.admin.actionError'))
    } finally {
      setBusyId(null)
    }
  }

  const toggleAgendaPublished = async (item: PortalAgendaItem) => {
    setActionError(null)
    setBusyId(item.id)
    try {
      await agendaMutations.update.mutateAsync({
        id: item.id,
        body: { published: !item.published },
      })
    } catch {
      setActionError(t('portal.admin.actionError'))
    } finally {
      setBusyId(null)
    }
  }

  const announcements = announcementsQuery.data?.items ?? []
  const announcementsTotal = announcementsQuery.data?.total ?? 0
  const agendaItems = agendaQuery.data?.items ?? []
  const agendaTotal = agendaQuery.data?.total ?? 0

  return (
    <div className="space-y-6">
      <header className="flex flex-wrap items-end justify-between gap-4 border-b border-border pb-5">
        <div className="space-y-1">
          <h1 className="font-display text-2xl font-medium tracking-tight text-foreground sm:text-3xl">
            {t('portal.admin.title')}
          </h1>
          <p className="max-w-prose text-sm text-text-muted">{t('portal.admin.subtitle')}</p>
        </div>

        <div className="flex flex-wrap items-center gap-2.5">
          <ExtensionSlot name="admin.portal.header" context={slotContext} />
          <Link
            to={tab === 'agenda' ? NEW_PORTAL_AGENDA_ROUTE : NEW_PORTAL_ANNOUNCEMENT_ROUTE}
            state={returnTo}
            className={buttonClassName('primary')}
          >
            <Plus className="h-4 w-4" aria-hidden="true" />
            <span>
              {tab === 'agenda'
                ? t('portal.admin.createAgenda')
                : t('portal.admin.createAnnouncement')}
            </span>
          </Link>
        </div>
      </header>

      {/* Section tabs */}
      <div
        role="tablist"
        aria-label={t('portal.admin.tabsAria')}
        className="flex flex-wrap items-center gap-1 border-b border-border pb-2"
      >
        {TABS.map((tabId, index) => {
          const active = tab === tabId
          const count = tabId === 'announcements' ? announcementsTotal : agendaTotal
          const loaded =
            tabId === 'announcements'
              ? announcementsQuery.data !== undefined
              : agendaQuery.data !== undefined
          const Icon = tabId === 'announcements' ? Megaphone : CalendarDays

          return (
            <button
              key={tabId}
              id={`${baseId}-tab-${tabId}`}
              ref={(node) => {
                tabRefs.current[tabId] = node
              }}
              type="button"
              role="tab"
              aria-selected={active}
              aria-controls={`${baseId}-panel-${tabId}`}
              tabIndex={active ? 0 : -1}
              onClick={() => selectTab(tabId)}
              onKeyDown={(event) => handleTabKeyDown(event, index)}
              className={cn(
                'inline-flex cursor-pointer items-center gap-2 rounded-sm px-3.5 py-2 text-sm font-medium transition-colors',
                'focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-primary',
                active
                  ? 'bg-primary text-primary-foreground'
                  : 'text-text-muted hover:bg-surface-muted hover:text-foreground',
              )}
            >
              <Icon className="h-4 w-4" aria-hidden="true" />
              <span>
                {tabId === 'announcements'
                  ? t('portal.admin.tabAnnouncements')
                  : t('portal.admin.tabAgenda')}
              </span>
              {loaded && (
                <span className="font-mono text-xs tabular-nums opacity-85">
                  ({formatNumber(count)})
                </span>
              )}
            </button>
          )
        })}
      </div>

      {actionError !== null && <ErrorNotice message={actionError} />}

      {tab === 'announcements' ? (
        <div
          id={`${baseId}-panel-announcements`}
          role="tabpanel"
          aria-labelledby={`${baseId}-tab-announcements`}
          className="space-y-4"
        >
          {announcementsQuery.data !== undefined && (
            <p className="text-xs tabular-nums text-text-muted">
              {announcementsTotal === 1
                ? t('portal.admin.announcementsCountOne')
                : t('portal.admin.announcementsCount', {
                    count: formatNumber(announcementsTotal),
                  })}
            </p>
          )}

          {announcementsQuery.isError && (
            <ErrorNotice
              message={toFormError(announcementsQuery.error, {}, {}, locale).message}
              onRetry={() => void announcementsQuery.refetch()}
            />
          )}

          <Table>
            <TableHead>
              <TableRow>
                <TableHeaderCell>{t('portal.admin.colTitle')}</TableHeaderCell>
                <TableHeaderCell>{t('portal.admin.colStatus')}</TableHeaderCell>
                <TableHeaderCell>{t('portal.admin.colUpdated')}</TableHeaderCell>
                <TableHeaderCell className="text-end">{t('portal.admin.colActions')}</TableHeaderCell>
              </TableRow>
            </TableHead>
            <TableBody>
              {announcementsQuery.isPending ? (
                <TableEmpty colSpan={4} message={t('portal.announcements.loading')} />
              ) : announcements.length === 0 ? (
                <TableEmpty colSpan={4} message={t('portal.admin.announcementsEmpty')} />
              ) : (
                announcements.map((item) => {
                  const excerpt = plainTextSummary(item.body_html)
                  const isBusy = busyId === item.id
                  return (
                    <TableRow key={item.id}>
                      <TableCell>
                        <div className="min-w-0 max-w-md space-y-0.5">
                          <div className="flex flex-wrap items-center gap-2">
                            <Link
                              to={editPortalAnnouncementRoute(item.id)}
                              state={returnTo}
                              className="font-medium wrap-anywhere text-foreground underline-offset-4 hover:text-primary hover:underline focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-primary"
                            >
                              {item.title}
                            </Link>
                            {item.pinned && (
                              <span className="inline-flex items-center gap-1 text-xs font-medium text-accent-foreground">
                                <Pin className="h-3 w-3" aria-hidden="true" />
                                <span>{t('portal.announcements.pinnedBadge')}</span>
                              </span>
                            )}
                          </div>
                          {excerpt !== '' && (
                            <p className="line-clamp-1 text-xs text-text-muted">{excerpt}</p>
                          )}
                        </div>
                      </TableCell>
                      <TableCell>
                        <StatusIndicator
                          label={
                            item.published
                              ? t('portal.admin.statusPublished')
                              : t('portal.admin.statusDraft')
                          }
                          tone={item.published ? 'success' : 'neutral'}
                        />
                      </TableCell>
                      <TableCell className="text-xs whitespace-nowrap text-text-muted">
                        {formatDate(item.published_at ?? item.updated_at)}
                      </TableCell>
                      <TableCell className="text-end whitespace-nowrap">
                        <Button
                          variant="ghost"
                          size="sm"
                          disabled={isBusy}
                          onClick={() =>
                            void toggleAnnouncementField(item, { published: !item.published })
                          }
                        >
                          {item.published ? (
                            <EyeOff className="h-3.5 w-3.5" aria-hidden="true" />
                          ) : (
                            <Eye className="h-3.5 w-3.5" aria-hidden="true" />
                          )}
                          <span>
                            {item.published
                              ? t('portal.admin.unpublishAction')
                              : t('portal.admin.publishAction')}
                          </span>
                        </Button>
                        <Button
                          variant="ghost"
                          size="sm"
                          disabled={isBusy}
                          onClick={() =>
                            void toggleAnnouncementField(item, { pinned: !item.pinned })
                          }
                        >
                          {item.pinned ? (
                            <PinOff className="h-3.5 w-3.5" aria-hidden="true" />
                          ) : (
                            <Pin className="h-3.5 w-3.5" aria-hidden="true" />
                          )}
                          <span>
                            {item.pinned
                              ? t('portal.admin.unpinAction')
                              : t('portal.admin.pinAction')}
                          </span>
                        </Button>
                        <Link
                          to={editPortalAnnouncementRoute(item.id)}
                          state={returnTo}
                          className={buttonClassName('ghost', 'sm')}
                        >
                          {t('common.edit')}
                        </Link>
                        <Button
                          variant="ghost-danger"
                          size="sm"
                          onClick={() => setDeletingAnnouncement(item)}
                        >
                          {t('common.delete')}
                        </Button>
                      </TableCell>
                    </TableRow>
                  )
                })
              )}
            </TableBody>
          </Table>

          <Pagination
            page={announcementsPage}
            pageSize={PORTAL_ADMIN_PAGE_SIZE}
            total={announcementsTotal}
            busy={announcementsQuery.isFetching}
            onPageChange={setAnnouncementsPage}
          />
        </div>
      ) : (
        <div
          id={`${baseId}-panel-agenda`}
          role="tabpanel"
          aria-labelledby={`${baseId}-tab-agenda`}
          className="space-y-4"
        >
          {agendaQuery.data !== undefined && (
            <p className="text-xs tabular-nums text-text-muted">
              {agendaTotal === 1
                ? t('portal.admin.agendaCountOne')
                : t('portal.admin.agendaCount', { count: formatNumber(agendaTotal) })}
            </p>
          )}

          {agendaQuery.isError && (
            <ErrorNotice
              message={toFormError(agendaQuery.error, {}, {}, locale).message}
              onRetry={() => void agendaQuery.refetch()}
            />
          )}

          <Table>
            <TableHead>
              <TableRow>
                <TableHeaderCell>{t('portal.admin.colTitle')}</TableHeaderCell>
                <TableHeaderCell>{t('portal.admin.colSchedule')}</TableHeaderCell>
                <TableHeaderCell>{t('portal.admin.colLocation')}</TableHeaderCell>
                <TableHeaderCell>{t('portal.admin.colStatus')}</TableHeaderCell>
                <TableHeaderCell className="text-end">{t('portal.admin.colActions')}</TableHeaderCell>
              </TableRow>
            </TableHead>
            <TableBody>
              {agendaQuery.isPending ? (
                <TableEmpty colSpan={5} message={t('portal.agenda.loading')} />
              ) : agendaItems.length === 0 ? (
                <TableEmpty colSpan={5} message={t('portal.admin.agendaEmpty')} />
              ) : (
                agendaItems.map((item) => {
                  const isBusy = busyId === item.id
                  return (
                    <TableRow key={item.id}>
                      <TableCell>
                        <div className="min-w-0 max-w-sm space-y-0.5">
                          <Link
                            to={editPortalAgendaRoute(item.id)}
                            state={returnTo}
                            className="font-medium wrap-anywhere text-foreground underline-offset-4 hover:text-primary hover:underline focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-primary"
                          >
                            {item.title}
                          </Link>
                          {item.description !== '' && (
                            <p className="line-clamp-1 text-xs text-text-muted">
                              {item.description}
                            </p>
                          )}
                        </div>
                      </TableCell>
                      <TableCell className="text-xs whitespace-nowrap text-text-muted">
                        <div>{formatDateTime(item.starts_at, locale)}</div>
                        {item.ends_at !== undefined && (
                          <div className="text-text-muted/80">
                            → {formatDateTime(item.ends_at, locale)}
                          </div>
                        )}
                      </TableCell>
                      <TableCell className="text-xs text-text-muted">
                        {item.location !== '' ? item.location : '—'}
                      </TableCell>
                      <TableCell>
                        <StatusIndicator
                          label={
                            item.published
                              ? t('portal.admin.statusPublished')
                              : t('portal.admin.statusDraft')
                          }
                          tone={item.published ? 'success' : 'neutral'}
                        />
                      </TableCell>
                      <TableCell className="text-end whitespace-nowrap">
                        <Button
                          variant="ghost"
                          size="sm"
                          disabled={isBusy}
                          onClick={() => void toggleAgendaPublished(item)}
                        >
                          {item.published ? (
                            <EyeOff className="h-3.5 w-3.5" aria-hidden="true" />
                          ) : (
                            <Eye className="h-3.5 w-3.5" aria-hidden="true" />
                          )}
                          <span>
                            {item.published
                              ? t('portal.admin.unpublishAction')
                              : t('portal.admin.publishAction')}
                          </span>
                        </Button>
                        <Link
                          to={editPortalAgendaRoute(item.id)}
                          state={returnTo}
                          className={buttonClassName('ghost', 'sm')}
                        >
                          {t('common.edit')}
                        </Link>
                        <Button
                          variant="ghost-danger"
                          size="sm"
                          onClick={() => setDeletingAgenda(item)}
                        >
                          {t('common.delete')}
                        </Button>
                      </TableCell>
                    </TableRow>
                  )
                })
              )}
            </TableBody>
          </Table>

          <Pagination
            page={agendaPage}
            pageSize={PORTAL_ADMIN_PAGE_SIZE}
            total={agendaTotal}
            busy={agendaQuery.isFetching}
            onPageChange={setAgendaPage}
          />
        </div>
      )}

      {deletingAnnouncement !== null && (
        <ConfirmDialog
          title={t('portal.admin.deleteAnnouncementTitle')}
          confirmLabel={t('portal.admin.deleteAnnouncementConfirm')}
          pendingLabel={t('common.deleting')}
          errorByStatus={{ 403: t('portal.admin.forbidden') }}
          onConfirm={() => announcementMutations.remove.mutateAsync(deletingAnnouncement.id)}
          onClose={() => setDeletingAnnouncement(null)}
        >
          <p>
            {t('portal.admin.deleteAnnouncementBody', { title: deletingAnnouncement.title })}
          </p>
        </ConfirmDialog>
      )}

      {deletingAgenda !== null && (
        <ConfirmDialog
          title={t('portal.admin.deleteAgendaTitle')}
          confirmLabel={t('portal.admin.deleteAgendaConfirm')}
          pendingLabel={t('common.deleting')}
          errorByStatus={{ 403: t('portal.admin.forbidden') }}
          onConfirm={() => agendaMutations.remove.mutateAsync(deletingAgenda.id)}
          onClose={() => setDeletingAgenda(null)}
        >
          <p>{t('portal.admin.deleteAgendaBody', { title: deletingAgenda.title })}</p>
        </ConfirmDialog>
      )}
    </div>
  )
}
