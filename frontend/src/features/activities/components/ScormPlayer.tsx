import { LogOut, Maximize, Minimize } from 'lucide-react'
import { useCallback, useEffect, useMemo, useRef, useState } from 'react'
import { useBlocker } from 'react-router'
import type { BlockerFunction } from 'react-router'
import { API_BASE_URL } from '../../../api/types.ts'
import { Button, cn } from '../../../components/ui/index.ts'
import { useI18n } from '../../../core/i18n/index.ts'
import { useFullscreen } from '../hooks/useFullscreen.ts'
import { useNow } from '../hooks/useNow.ts'
import { packagePageUrl } from '../imscp/imscpLogic.ts'
import type { SaveState } from '../scorm/saveQueue.ts'
import { delayUntil, flattenItems, nextItem, progressOf } from '../scorm/scormLogic.ts'
import type { ScormRow } from '../scorm/scormLogic.ts'
import type { ScormDetail, ScormLaunch, ScormScoState } from '../scorm/types.ts'
import { useScormRefresh } from '../scorm/useScormQueries.ts'
import { useScormSession } from '../scorm/useScormSession.ts'
import { formatDateTime, formatScore } from '../utils/format.ts'
import { LessonNotice } from './LessonNotice.tsx'
import { PackageFrame } from './PackageFrame.tsx'
import { ScormProgressStatus } from './ScormProgress.tsx'

/** Offers to open the item again this long before its pages stop loading. */
const EXPIRY_NOTICE_MS = 5 * 60_000

const leavesPage: BlockerFunction = ({ currentLocation, nextLocation }) =>
  currentLocation.pathname !== nextLocation.pathname

/** Indents deeper levels alike: a phone has no room for more. */
const DEPTH_CLASSES = ['ps-3', 'ps-7', 'ps-11', 'ps-14'] as const

interface ScoListProps {
  readonly rows: readonly ScormRow[]
  readonly states: readonly ScormScoState[]
  readonly activeId: string
  readonly showStates: boolean
  readonly disabled: boolean
  readonly onSelect: (id: string) => void
}

function ScoList({ rows, states, activeId, showStates, disabled, onSelect }: ScoListProps) {
  const { t } = useI18n()
  return (
    <nav
      aria-label={t('activity.scorm.scoList')}
      className="flex min-h-0 flex-col border-b border-border lg:border-e lg:border-b-0"
    >
      <h2 className="border-b border-border px-4 py-3 font-display text-base font-medium text-foreground">
        {t('activity.scorm.scoList')}
      </h2>
      <ol className="min-h-0 flex-1 space-y-0.5 overflow-y-auto overscroll-y-contain p-2 max-lg:max-h-48">
        {rows.map((row) => {
          const indent = DEPTH_CLASSES[Math.min(row.depth, DEPTH_CLASSES.length - 1)]
          if (!row.launchable) {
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
          return (
            <li key={row.id}>
              <button
                type="button"
                aria-current={active ? 'step' : undefined}
                disabled={disabled || active}
                onClick={() => onSelect(row.id)}
                className={cn(
                  'flex w-full flex-col gap-0.5 rounded-sm py-2 pe-3 text-start text-sm leading-snug transition-colors',
                  'enabled:cursor-pointer enabled:hover:bg-surface-muted/70',
                  'focus-visible:outline-2 focus-visible:-outline-offset-2 focus-visible:outline-primary',
                  indent,
                  active ? 'bg-surface-muted font-semibold text-primary' : 'text-foreground',
                  disabled && !active && 'text-text-muted',
                )}
              >
                <span className="wrap-anywhere">{row.title}</span>
                {showStates && row.isSco && (
                  <span className="text-xs font-normal">
                    <ScormProgressStatus
                      progress={progressOf(states.find((state) => state.sco_id === row.id))}
                    />
                  </span>
                )}
              </button>
            </li>
          )
        })}
      </ol>
    </nav>
  )
}

function SaveIndicator({ save }: { readonly save: SaveState }) {
  const { t } = useI18n()
  const text =
    save.stop !== null
      ? t(`activity.scorm.saveStopped_${save.stop}`)
      : save.status === 'idle'
        ? t('activity.scorm.saveIdle')
        : save.status === 'saving'
          ? t('activity.scorm.saving')
          : save.status === 'retrying'
            ? t('activity.scorm.saveRetrying')
            : t('activity.scorm.saved')
  const alarming =
    save.status === 'retrying' || (save.stop !== null && save.stop !== 'completed') || save.rejected
  return (
    <span role="status" className={cn(alarming ? 'text-danger' : 'text-text-muted')}>
      {text}
      {save.rejected && ` ${t('activity.scorm.saveRejected')}`}
    </span>
  )
}

interface UnsavedEnd {
  readonly proceed: () => void
  /** False when the server refused the session, so that trying again is no use. */
  readonly canRetry: boolean
}

export interface ScormPlayerProps {
  readonly courseId: string
  readonly detail: ScormDetail
  readonly launch: ScormLaunch
  /** Opens another item, or the same one again, after this one has ended. */
  readonly onOpen: (scoId: string) => Promise<void>
  readonly onExit: () => void
}

/**
 * Plays one item of a SCORM package. Rendered with the launch as its key, since
 * every launch is a session of its own.
 */
export function ScormPlayer({ courseId, detail, launch, onOpen, onExit }: ScormPlayerProps) {
  const { t, locale } = useI18n()
  const { settings } = detail
  const rows = useMemo(() => flattenItems(detail.scos), [detail.scos])
  const current = rows.find((row) => row.id === launch.sco_id)
  const preview = launch.mode === 'browse'
  const recording = !preview && current?.isSco !== false

  const playerRef = useRef<HTMLDivElement>(null)
  const frameRef = useRef<HTMLIFrameElement>(null)
  const fullscreen = useFullscreen(playerRef)
  const refresh = useScormRefresh(courseId, detail.activity.id)
  const onTerminated = useCallback(() => void refresh(), [refresh])
  const { save, attempt, endedBySco, end, isPending } = useScormSession({
    activityId: detail.activity.id,
    launch,
    recording,
    frame: frameRef,
    onTerminated,
  })

  const [ending, setEnding] = useState(false)
  /** What was to happen next when the last changes could not be saved. */
  const [unsaved, setUnsaved] = useState<UnsavedEnd | null>(null)
  const next = useRef<(() => void) | null>(null)

  const blocker = useBlocker(recording ? leavesPage : false)
  const { state: blockerState, proceed: leavePage, reset: stayOnPage } = blocker

  const finish = useCallback(
    async (proceed: () => void) => {
      // Asked again while the session is ending: the last wish counts.
      const busy = next.current !== null
      next.current = proceed
      if (busy) {
        return
      }
      setUnsaved(null)
      setEnding(true)
      const result = await end()
      if (result === 'saved' && recording) {
        await refresh()
      }
      const go = next.current ?? proceed
      next.current = null
      if (result === 'saved') {
        go()
        return
      }
      setEnding(false)
      setUnsaved({ proceed: go, canRetry: result === 'unsaved' })
    },
    [end, recording, refresh],
  )

  // Leaving for another page of the app ends the session first.
  const leaving = useRef(false)
  useEffect(() => {
    if (blockerState === 'blocked' && !leaving.current) {
      leaving.current = true
      void finish(leavePage)
    }
  }, [blockerState, leavePage, finish])

  // The work still counts if it arrives just after the activity closes.
  useEffect(() => {
    const delay = recording ? delayUntil(settings.close_at, Date.now()) : null
    if (delay === null) {
      return
    }
    const timer = window.setTimeout(() => void finish(onExit), delay)
    return () => window.clearTimeout(timer)
  }, [recording, settings.close_at, finish, onExit])

  useEffect(() => {
    if (!recording) {
      return
    }
    const warn = (event: BeforeUnloadEvent) => {
      if (!endedBySco || isPending()) {
        event.preventDefault()
      }
    }
    window.addEventListener('beforeunload', warn)
    return () => window.removeEventListener('beforeunload', warn)
  }, [recording, endedBySco, isPending])

  const attemptDone = attempt?.status === 'completed'
  const expiring = delayUntil(launch.expires_at, useNow(), EXPIRY_NOTICE_MS) === 0
  const following = nextItem(rows, launch.sco_id)
  const open = (scoId: string) => void finish(() => void onOpen(scoId))
  const hasList = rows.filter((row) => row.launchable).length > 1
  const title = current?.title ?? detail.activity.title

  const stay = () => {
    setUnsaved(null)
    leaving.current = false
    stayOnPage?.()
  }

  const notice =
    unsaved !== null ? (
      <LessonNotice tone="warning" title={t('activity.scorm.unsavedTitle')}>
        <p>
          {unsaved.canRetry ? t('activity.scorm.unsavedBody') : t('activity.scorm.refusedBody')}
        </p>
        <div className="flex flex-wrap gap-2 pt-1">
          {unsaved.canRetry && (
            <>
              <Button size="sm" variant="primary" onClick={() => void finish(unsaved.proceed)}>
                {t('activity.scorm.retrySave')}
              </Button>
              <Button size="sm" onClick={stay}>
                {t('activity.scorm.stay')}
              </Button>
            </>
          )}
          <Button size="sm" variant="ghost-danger" onClick={unsaved.proceed}>
            {t('activity.scorm.leaveUnsaved')}
          </Button>
        </div>
      </LessonNotice>
    ) : attemptDone && !ending ? (
      <LessonNotice tone="success" title={t('activity.scorm.attemptDoneTitle')}>
        <div className="flex flex-wrap items-center gap-x-4 gap-y-2">
          <ScormProgressStatus progress={progressOf(attempt)} />
          {attempt.score !== null && (
            <span className="tabular-nums">
              {t('activity.scorm.scoreOf', {
                score: formatScore(attempt.score, locale),
                max: formatScore(settings.max_score, locale),
              })}
            </span>
          )}
          <Button size="sm" onClick={() => void finish(onExit)}>
            {t('activity.scorm.viewResult')}
          </Button>
        </div>
      </LessonNotice>
    ) : endedBySco && !ending ? (
      <LessonNotice tone="neutral">
        <div className="flex flex-wrap items-center gap-x-4 gap-y-2">
          <p>{t('activity.scorm.scoEnded')}</p>
          {following !== null && (
            <Button size="sm" variant="primary" onClick={() => open(following.id)}>
              {t('activity.scorm.openNext', { title: following.title })}
            </Button>
          )}
        </div>
      </LessonNotice>
    ) : expiring && !ending ? (
      <LessonNotice tone="warning">
        <div className="flex flex-wrap items-center gap-x-4 gap-y-2">
          <p>
            {t('activity.scorm.expiring', { time: formatDateTime(launch.expires_at, locale) })}
          </p>
          <Button size="sm" onClick={() => open(launch.sco_id)}>
            {t('activity.scorm.reopen')}
          </Button>
        </div>
      </LessonNotice>
    ) : null

  return (
    <div
      ref={playerRef}
      className={cn(
        'grid bg-surface',
        hasList && 'lg:grid-cols-[17rem_minmax(0,1fr)]',
        fullscreen.active
          ? cn('h-full', hasList && 'max-lg:grid-rows-[auto_minmax(0,1fr)]')
          : 'overflow-hidden rounded-md border border-border shadow-card',
      )}
    >
      {hasList && (
        <ScoList
          rows={rows}
          states={detail.sco_states}
          activeId={launch.sco_id}
          showStates={!preview}
          // Another item would start a new attempt once this one is complete.
          disabled={ending || attemptDone}
          onSelect={open}
        />
      )}
      <section className="flex min-h-0 min-w-0 flex-col" aria-label={title}>
        <header className="flex flex-wrap items-center justify-between gap-x-3 gap-y-2 border-b border-border px-4 py-3">
          <div className="min-w-0 flex-1 basis-40">
            <h2 className="truncate text-base font-medium text-foreground">{title}</h2>
            <p className="text-xs">
              {preview ? (
                <span className="text-text-muted">{t('activity.scorm.previewNotice')}</span>
              ) : recording ? (
                <SaveIndicator save={save} />
              ) : (
                <span className="text-text-muted">{t('activity.scorm.assetNotice')}</span>
              )}
            </p>
          </div>
          <div className="flex shrink-0 items-center gap-2">
            {fullscreen.supported && (
              <Button variant="ghost" size="sm" onClick={() => void fullscreen.toggle()}>
                {fullscreen.active ? (
                  <Minimize className="h-4 w-4" aria-hidden="true" />
                ) : (
                  <Maximize className="h-4 w-4" aria-hidden="true" />
                )}
                <span className="max-sm:sr-only">
                  {fullscreen.active
                    ? t('activity.scorm.exitFullscreen')
                    : t('activity.scorm.fullscreen')}
                </span>
              </Button>
            )}
            <Button size="sm" loading={ending} onClick={() => void finish(onExit)}>
              <LogOut className="h-4 w-4 rtl:rotate-180" aria-hidden="true" />
              {preview
                ? t('activity.scorm.closePreview')
                : ending
                  ? t('activity.scorm.endingSession')
                  : t('activity.scorm.endSession')}
            </Button>
          </div>
        </header>

        {notice !== null && <div className="border-b border-border px-4 py-3">{notice}</div>}

        <div className={fullscreen.active ? 'min-h-0 flex-1' : 'h-[75svh] min-h-80'}>
          <PackageFrame
            ref={frameRef}
            src={packagePageUrl(API_BASE_URL, launch, launch.href)}
            title={title}
          />
        </div>
      </section>
    </div>
  )
}
