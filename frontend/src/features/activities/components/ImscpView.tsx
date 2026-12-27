import {
  Check,
  ChevronDown,
  ChevronLeft,
  ChevronRight,
  Maximize,
  Minimize,
} from 'lucide-react'
import { useEffect, useId, useMemo, useRef, useState } from 'react'
import { API_BASE_URL } from '../../../api/types.ts'
import { Button, cn } from '../../../components/ui/index.ts'
import { useI18n } from '../../../core/i18n/index.ts'
import { ExtensionSlot } from '../../../core/plugins/index.ts'
import { ErrorNotice } from '../../courses/components/Feedback.tsx'
import { toFormError } from '../../courses/utils/format.ts'
import { useNow } from '../hooks/useNow.ts'
import {
  countVisited,
  flattenToc,
  packagePageUrl,
  resolvePage,
  selectLaunch,
  tocPages,
} from '../imscp/imscpLogic.ts'
import type { TocRow } from '../imscp/imscpLogic.ts'
import type { ImscpDetail, PackageLaunch } from '../imscp/types.ts'
import {
  useImscpLaunchQuery,
  useImscpQuery,
  useRecordImscpProgress,
} from '../imscp/useImscpQueries.ts'
import { PackageFrame } from './PackageFrame.tsx'

export interface ImscpViewProps {
  readonly courseId: string
  readonly activityId: string
}

/** Indents deeper levels alike: a phone has no room for more. */
const DEPTH_CLASSES = ['ps-3', 'ps-7', 'ps-11', 'ps-14'] as const

interface TocListProps {
  readonly rows: readonly TocRow[]
  readonly activeId: string
  readonly visited: ReadonlySet<string>
  readonly onSelect: (id: string) => void
}

function TocList({ rows, activeId, visited, onSelect }: TocListProps) {
  const { t } = useI18n()
  return (
    <ol className="space-y-0.5 p-2">
      {rows.map((row) => {
        const indent = DEPTH_CLASSES[Math.min(row.depth, DEPTH_CLASSES.length - 1)]
        if (row.href === null) {
          return (
            <li
              key={row.id}
              className={cn(
                'pe-3 pt-3 pb-1 text-xs font-semibold wrap-anywhere text-text-muted',
                indent,
              )}
            >
              {row.title}
            </li>
          )
        }
        const active = row.id === activeId
        const seen = visited.has(row.id)
        return (
          <li key={row.id}>
            <button
              type="button"
              aria-current={active ? 'page' : undefined}
              onClick={() => onSelect(row.id)}
              className={cn(
                'flex w-full cursor-pointer items-start gap-2 rounded-sm py-2 pe-3 text-start text-sm leading-snug transition-colors',
                'focus-visible:outline-2 focus-visible:-outline-offset-2 focus-visible:outline-primary',
                indent,
                active
                  ? 'bg-surface-muted font-semibold text-primary'
                  : 'text-foreground hover:bg-surface-muted/70',
              )}
            >
              <span className="min-w-0 flex-1 wrap-anywhere">{row.title}</span>
              {seen && (
                <>
                  <Check className="mt-0.5 h-3.5 w-3.5 shrink-0 text-success" aria-hidden="true" />
                  <span className="sr-only">{t('activity.imscp.visited')}</span>
                </>
              )}
            </button>
          </li>
        )
      })}
    </ol>
  )
}

/** Whether the element fills the screen, and a way to change that. */
function useFullscreen(target: React.RefObject<HTMLElement | null>) {
  const [active, setActive] = useState(false)
  useEffect(() => {
    const update = () =>
      setActive(document.fullscreenElement !== null && document.fullscreenElement === target.current)
    document.addEventListener('fullscreenchange', update)
    return () => document.removeEventListener('fullscreenchange', update)
  }, [target])

  const toggle = async () => {
    try {
      if (document.fullscreenElement === null) {
        await target.current?.requestFullscreen()
      } else {
        await document.exitFullscreen()
      }
    } catch {
      // The browser said no; the page stays readable as it is.
    }
  }
  // Safari on iPhone has no fullscreen for elements.
  return { active, supported: document.fullscreenEnabled, toggle }
}

function PackagePlayer({ detail }: { readonly detail: ImscpDetail }) {
  const { t, locale, formatNumber } = useI18n()
  const activityId = detail.activity.id
  const rows = useMemo(() => flattenToc(detail.toc), [detail.toc])
  const pages = useMemo(() => tocPages(rows), [rows])
  const visited = useMemo(
    () => new Set(detail.progress.visited_item_ids),
    [detail.progress.visited_item_ids],
  )
  // Where the reader left off, as of opening; later progress must not move them.
  const [resumeId] = useState(detail.progress.last_item_id)
  const [chosenId, setChosenId] = useState<string | null>(null)
  const [tocOpen, setTocOpen] = useState(false)
  const tocId = useId()
  const playerRef = useRef<HTMLDivElement>(null)
  const fullscreen = useFullscreen(playerRef)
  const now = useNow()

  const launchQuery = useImscpLaunchQuery(activityId, detail.package.revision_id)
  const { mutate: recordProgress, isError: progressFailed } = useRecordImscpProgress(activityId)
  const latest = launchQuery.data
  const [inUse, setInUse] = useState<PackageLaunch | null>(null)
  const launch = latest === undefined ? inUse : selectLaunch(inUse, latest, now)
  if (launch !== inUse) {
    setInUse(launch)
  }

  const position = resolvePage(pages, chosenId, resumeId)
  if (position === null) {
    return <ErrorNotice message={t('activity.imscp.empty')} />
  }
  const { current, previous, next, index } = position
  const visitedCount = countVisited(pages, detail.progress.visited_item_ids)

  const open = (id: string) => {
    setChosenId(id)
    setTocOpen(false)
    // Turning the page is the moment to move on to a renewed token.
    if (latest !== undefined) {
      setInUse(latest)
    }
  }

  const pageLabel = t('activity.imscp.pagePosition', {
    current: formatNumber(index + 1),
    total: formatNumber(pages.length),
  })

  return (
    <div
      ref={playerRef}
      className={cn(
        'grid bg-surface lg:grid-cols-[18rem_minmax(0,1fr)]',
        fullscreen.active
          ? 'h-full grid-rows-[auto_minmax(0,1fr)] lg:grid-rows-[minmax(0,1fr)]'
          : 'overflow-hidden rounded-md border border-border shadow-card',
      )}
    >
      <nav
        aria-label={t('activity.imscp.tocTitle')}
        className="flex min-h-0 flex-col border-b border-border lg:border-e lg:border-b-0"
      >
        <div className="space-y-2 border-b border-border px-4 py-3">
          <div className="flex items-center justify-between gap-2">
            <h2 className="font-display text-base font-medium text-foreground">
              {t('activity.imscp.tocTitle')}
            </h2>
            <Button
              variant="ghost"
              size="sm"
              className="lg:hidden"
              aria-expanded={tocOpen}
              aria-controls={tocId}
              onClick={() => setTocOpen((value) => !value)}
            >
              {tocOpen ? t('activity.imscp.hideToc') : t('activity.imscp.showToc')}
              <ChevronDown
                className={cn('h-4 w-4 transition-transform', tocOpen && 'rotate-180')}
                aria-hidden="true"
              />
            </Button>
          </div>
          <div
            role="progressbar"
            aria-label={t('activity.imscp.progressLabel')}
            aria-valuemin={0}
            aria-valuemax={pages.length}
            aria-valuenow={visitedCount}
            className="h-1.5 overflow-hidden rounded-full bg-surface-muted"
          >
            <div
              className="h-full rounded-full bg-success transition-[width] motion-reduce:transition-none"
              style={{ width: `${(visitedCount / pages.length) * 100}%` }}
            />
          </div>
          <p className="text-xs tabular-nums text-text-muted">
            {t('activity.imscp.progress', {
              visited: formatNumber(visitedCount),
              total: formatNumber(pages.length),
            })}
          </p>
          {progressFailed && (
            <p role="alert" className="text-xs text-danger">
              {t('activity.imscp.progressFailed')}
            </p>
          )}
        </div>
        <div
          id={tocId}
          className={cn(
            'min-h-0 flex-1 overflow-y-auto overscroll-y-contain max-lg:max-h-[50svh] lg:block',
            !fullscreen.active && 'lg:max-h-[70svh]',
            !tocOpen && 'hidden',
          )}
        >
          <TocList rows={rows} activeId={current.id} visited={visited} onSelect={open} />
        </div>
      </nav>

      <section className="flex min-h-0 min-w-0 flex-col" aria-label={current.title}>
        <header className="flex items-center justify-between gap-3 border-b border-border px-4 py-3">
          <div className="min-w-0">
            <p className="text-xs tabular-nums text-text-muted">{pageLabel}</p>
            <h2 className="truncate text-base font-medium text-foreground">{current.title}</h2>
          </div>
          {fullscreen.supported && (
            <Button
              variant="ghost"
              size="sm"
              className="shrink-0"
              onClick={() => void fullscreen.toggle()}
            >
              {fullscreen.active ? (
                <Minimize className="h-4 w-4" aria-hidden="true" />
              ) : (
                <Maximize className="h-4 w-4" aria-hidden="true" />
              )}
              <span className="max-sm:sr-only">
                {fullscreen.active
                  ? t('activity.imscp.exitFullscreen')
                  : t('activity.imscp.fullscreen')}
              </span>
            </Button>
          )}
        </header>

        <div className={fullscreen.active ? 'min-h-0 flex-1' : 'h-[70svh] min-h-80'}>
          {launch !== null ? (
            <PackageFrame
              src={packagePageUrl(API_BASE_URL, launch, current.href)}
              title={current.title}
              onLoad={() => {
                if (detail.progress.last_item_id !== current.id || !visited.has(current.id)) {
                  recordProgress(current.id)
                }
              }}
            />
          ) : launchQuery.isError ? (
            <div className="p-4">
              <ErrorNotice
                message={toFormError(launchQuery.error, undefined, undefined, locale).message}
                onRetry={() => void launchQuery.refetch()}
              />
            </div>
          ) : (
            <p role="status" className="p-4 text-sm text-text-muted">
              {t('activity.imscp.opening')}
            </p>
          )}
        </div>

        <footer className="flex items-center justify-between gap-3 border-t border-border px-4 py-3">
          <Button
            variant="secondary"
            size="sm"
            disabled={previous === null}
            onClick={() => previous !== null && open(previous.id)}
          >
            <ChevronLeft className="h-4 w-4 shrink-0 rtl:rotate-180" aria-hidden="true" />
            {t('activity.imscp.previous')}
          </Button>
          <Button
            variant="secondary"
            size="sm"
            disabled={next === null}
            onClick={() => next !== null && open(next.id)}
          >
            {t('activity.imscp.next')}
            <ChevronRight className="h-4 w-4 shrink-0 rtl:rotate-180" aria-hidden="true" />
          </Button>
        </footer>
      </section>
    </div>
  )
}

/** Reads an uploaded IMS Content Package page by page. */
export function ImscpView({ courseId, activityId }: ImscpViewProps) {
  const { t, locale } = useI18n()
  const query = useImscpQuery(activityId)
  const slotContext = useMemo(() => ({ courseId, activityId }), [courseId, activityId])

  if (query.data === undefined) {
    return query.isError ? (
      <ErrorNotice
        message={toFormError(query.error, undefined, undefined, locale).message}
        onRetry={() => void query.refetch()}
      />
    ) : (
      <p role="status" aria-live="polite" className="text-sm text-text-muted">
        {t('activity.imscp.loading')}
      </p>
    )
  }

  return (
    <div className="space-y-4">
      {/* Keyed so that a replaced package starts over with its own pages. */}
      <PackagePlayer key={query.data.package.revision_id} detail={query.data} />
      <ExtensionSlot name="imscp.view" context={slotContext} />
    </div>
  )
}
