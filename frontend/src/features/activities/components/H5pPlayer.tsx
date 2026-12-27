import { Maximize, Minimize } from 'lucide-react'
import { useRef } from 'react'
import { API_BASE_URL } from '../../../api/types.ts'
import { Button, cn } from '../../../components/ui/index.ts'
import { useI18n } from '../../../core/i18n/index.ts'
import type { SaveState } from '../h5p/statementQueue.ts'
import type { H5pDetail, H5pLaunch } from '../h5p/types.ts'
import { useH5pSession } from '../h5p/useH5pSession.ts'
import { useFullscreen } from '../hooks/useFullscreen.ts'
import { useNow } from '../hooks/useNow.ts'
import { packagePageUrl } from '../imscp/imscpLogic.ts'
import { delayUntil } from '../scorm/scormLogic.ts'
import { formatDateTime } from '../utils/format.ts'
import { H5pProgressStatus, H5pScore } from './H5pProgress.tsx'
import { LessonNotice } from './LessonNotice.tsx'
import { PackageFrame } from './PackageFrame.tsx'

/** Offers to load the content again this long before its files stop loading. */
const EXPIRY_NOTICE_MS = 5 * 60_000

function SaveIndicator({ save }: { readonly save: SaveState }) {
  const { t } = useI18n()
  const text =
    save.stop !== null
      ? t(`activity.h5p.saveStopped_${save.stop}`)
      : save.status === 'saving'
        ? t('activity.h5p.saving')
        : save.status === 'retrying'
          ? t('activity.h5p.saveRetrying')
          : save.status === 'saved'
            ? t('activity.h5p.saved')
            : t('activity.h5p.saveIdle')
  const alarming = save.status === 'retrying' || save.stop !== null || save.rejected
  return (
    <span role="status" className={cn(alarming ? 'text-danger' : 'text-text-muted')}>
      {text}
      {save.rejected && ` ${t('activity.h5p.saveRejected')}`}
    </span>
  )
}

export interface H5pPlayerProps {
  readonly detail: H5pDetail
  readonly launch: H5pLaunch
  /** Loads the content again with a new launch. */
  readonly onReload: () => void
  readonly reloading: boolean
}

/**
 * Plays H5P content and saves what it reports. Rendered with the nonce of the
 * launch as its key, since every launch is a session of its own.
 */
export function H5pPlayer({ detail, launch, onReload, reloading }: H5pPlayerProps) {
  const { t, locale } = useI18n()
  const playerRef = useRef<HTMLDivElement>(null)
  const frameRef = useRef<HTMLIFrameElement>(null)
  const fullscreen = useFullscreen(playerRef)
  const save = useH5pSession({ activityId: detail.activity.id, launch, frame: frameRef })
  const preview = launch.mode === 'browse'
  const closed = !preview && !detail.can_start
  const expiring = delayUntil(launch.expires_at, useNow(), EXPIRY_NOTICE_MS) === 0
  const title = detail.package.title

  const notice = closed ? (
    <LessonNotice tone="warning">
      <p>{t('activity.h5p.closedWhilePlaying')}</p>
    </LessonNotice>
  ) : expiring ? (
    <LessonNotice tone="warning">
      <div className="flex flex-wrap items-center gap-x-4 gap-y-2">
        <p>{t('activity.h5p.expiring', { time: formatDateTime(launch.expires_at, locale) })}</p>
        <Button size="sm" loading={reloading} onClick={onReload}>
          {t('activity.h5p.reload')}
        </Button>
      </div>
    </LessonNotice>
  ) : null

  return (
    <section
      ref={playerRef}
      aria-label={title}
      className={cn(
        'flex min-w-0 flex-col bg-surface',
        fullscreen.active
          ? 'h-full'
          : 'overflow-hidden rounded-md border border-border shadow-card',
      )}
    >
      <header className="flex flex-wrap items-center justify-between gap-x-5 gap-y-2 border-b border-border px-4 py-3">
        <div className="min-w-0 flex-1 basis-40">
          <h2 className="truncate text-base font-medium text-foreground">{title}</h2>
          <p className="text-xs">
            {preview ? (
              <span className="text-text-muted">{t('activity.h5p.previewNotice')}</span>
            ) : (
              <SaveIndicator save={save} />
            )}
          </p>
        </div>
        {!preview && (
          // On a phone below the title, so that a longer status moves nothing.
          <dl className="flex shrink-0 items-center gap-5 text-sm max-sm:order-last max-sm:basis-full">
            <div>
              <dt className="text-xs text-text-muted">{t('activity.h5p.colStatus')}</dt>
              <dd>
                <H5pProgressStatus result={detail.result} />
              </dd>
            </div>
            <div>
              <dt className="text-xs text-text-muted">{t('activity.h5p.bestScore')}</dt>
              <dd className="font-medium text-foreground tabular-nums">
                <H5pScore result={detail.result} />
              </dd>
            </div>
          </dl>
        )}
        {fullscreen.supported && (
          <Button variant="ghost" size="sm" onClick={() => void fullscreen.toggle()}>
            {fullscreen.active ? (
              <Minimize className="h-4 w-4" aria-hidden="true" />
            ) : (
              <Maximize className="h-4 w-4" aria-hidden="true" />
            )}
            <span className="max-sm:sr-only">
              {fullscreen.active ? t('activity.h5p.exitFullscreen') : t('activity.h5p.fullscreen')}
            </span>
          </Button>
        )}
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
  )
}
