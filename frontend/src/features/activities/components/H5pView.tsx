import { Clock, MousePointerClick } from 'lucide-react'
import { useMemo, useState } from 'react'
import { StatusIndicator } from '../../../components/ui/index.ts'
import type { StatusTone } from '../../../components/ui/index.ts'
import { useI18n } from '../../../core/i18n/index.ts'
import { ExtensionSlot } from '../../../core/plugins/index.ts'
import { ErrorNotice } from '../../courses/components/Feedback.tsx'
import { toFormError } from '../../courses/utils/format.ts'
import { feedbackWindowState } from '../feedback/guards.ts'
import type { FeedbackWindowState } from '../feedback/guards.ts'
import { contentTypeName, h5pStartBlocker } from '../h5p/h5pLogic.ts'
import type { H5pStartBlocker } from '../h5p/h5pLogic.ts'
import type { H5pDetail } from '../h5p/types.ts'
import { useH5pLaunchQuery, useH5pQuery } from '../h5p/useH5pQueries.ts'
import { useNow } from '../hooks/useNow.ts'
import { formatDuration } from '../scorm/scormLogic.ts'
import { formatDateTime } from '../utils/format.ts'
import { H5pPlayer } from './H5pPlayer.tsx'
import { H5pProgressStatus, H5pScore } from './H5pProgress.tsx'
import { H5pResultsPanel } from './H5pResultsPanel.tsx'
import { LessonNotice } from './LessonNotice.tsx'
import { ViewTabs } from './ViewTabs.tsx'

export interface H5pViewProps {
  readonly courseId: string
  readonly activityId: string
}

const WINDOW_TONES: Readonly<Record<FeedbackWindowState, StatusTone>> = {
  open: 'success',
  not_open: 'warning',
  closed: 'neutral',
}

function H5pMeta({ detail }: { readonly detail: H5pDetail }) {
  const { t, locale } = useI18n()
  const state = feedbackWindowState(detail, useNow())
  const facts = [
    { Icon: MousePointerClick, text: contentTypeName(detail.package.main_library) },
    ...(detail.open_at !== null
      ? [
          {
            Icon: Clock,
            text: t('activity.h5p.opensAt', { date: formatDateTime(detail.open_at, locale) }),
          },
        ]
      : []),
    ...(detail.close_at !== null
      ? [
          {
            Icon: Clock,
            text: t('activity.h5p.closesAt', { date: formatDateTime(detail.close_at, locale) }),
          },
        ]
      : []),
  ]

  return (
    <div className="flex flex-wrap items-center gap-x-4 gap-y-2 text-xs text-text-muted">
      <StatusIndicator
        label={t(`activity.h5p.window_${state}`)}
        tone={WINDOW_TONES[state]}
        variant="badge"
      />
      {facts.map(({ Icon, text }) => (
        <span key={text} className="inline-flex items-center gap-1.5">
          <Icon className="h-3.5 w-3.5" aria-hidden="true" />
          {text}
        </span>
      ))}
    </div>
  )
}

/** Takes the place of the player while the content cannot be opened. */
function Blocked({
  detail,
  blocker,
}: {
  readonly detail: H5pDetail
  readonly blocker: H5pStartBlocker
}) {
  const { t, locale } = useI18n()
  const { result } = detail
  return (
    <section className="space-y-5 rounded-md border border-border bg-surface p-5 shadow-card sm:p-6">
      <LessonNotice tone={blocker === 'participants_only' ? 'neutral' : 'warning'}>
        <p>{t(`activity.h5p.blocked_${blocker}`)}</p>
      </LessonNotice>
      {result !== null && (
        <>
          <h2 className="font-display text-lg font-semibold text-foreground">
            {t('activity.h5p.ownResult')}
          </h2>
          <dl className="grid grid-cols-2 gap-x-6 gap-y-3 text-sm sm:grid-cols-4">
            <div>
              <dt className="text-xs text-text-muted">{t('activity.h5p.colStatus')}</dt>
              <dd>
                <H5pProgressStatus result={result} />
              </dd>
            </div>
            <div>
              <dt className="text-xs text-text-muted">{t('activity.h5p.bestScore')}</dt>
              <dd className="font-medium text-foreground tabular-nums">
                <H5pScore result={result} />
              </dd>
            </div>
            <div>
              <dt className="text-xs text-text-muted">{t('activity.h5p.colDuration')}</dt>
              <dd className="font-medium text-foreground tabular-nums">
                {formatDuration(result.duration_seconds, locale)}
              </dd>
            </div>
          </dl>
        </>
      )}
    </section>
  )
}

/** Opens the content, or says why that is not possible. */
function Stage({ detail }: { readonly detail: H5pDetail }) {
  const { t, locale } = useI18n()
  const blocker = h5pStartBlocker(detail, useNow())
  const canOpen = detail.can_manage || blocker === null
  const launch = useH5pLaunchQuery(detail.activity.id, detail.package.revision_id, canOpen)
  const error = launch.isError ? (
    <ErrorNotice
      message={
        toFormError(
          launch.error,
          { 403: t('activity.h5p.blocked_participants_only') },
          {
            h5p_not_open: t('activity.h5p.blocked_not_open'),
            h5p_closed: t('activity.h5p.blocked_closed'),
            rate_limited: t('activity.h5p.errRateLimited'),
          },
          locale,
        ).message
      }
      onRetry={() => void launch.refetch()}
    />
  ) : null

  // Content that is open stays when the activity closes: the last answers
  // still arrive, and the player says that no more are saved.
  if (launch.data !== undefined) {
    return (
      <div className="space-y-4">
        {error}
        <H5pPlayer
          key={launch.data.nonce}
          detail={detail}
          launch={launch.data}
          onReload={() => void launch.refetch()}
          reloading={launch.isFetching}
        />
      </div>
    )
  }
  if (!canOpen && blocker !== null) {
    return <Blocked detail={detail} blocker={blocker} />
  }
  return (
    error ?? (
      <p role="status" aria-live="polite" className="text-sm text-text-muted">
        {t('activity.h5p.opening')}
      </p>
    )
  )
}

type TeacherTab = 'preview' | 'results'

function TeacherWorkspace({
  detail,
  onRefresh,
}: {
  readonly detail: H5pDetail
  readonly onRefresh: () => void
}) {
  const { t, formatNumber } = useI18n()
  const activityId = detail.activity.id
  const [tab, setTab] = useState<TeacherTab>('preview')
  const tabsId = `h5p-${activityId}`

  const handleTab = (next: TeacherTab) => {
    setTab(next)
    // The report is read anew when it opens, so the count on its tab is as well.
    if (next === 'results') onRefresh()
  }

  return (
    <div className="space-y-4">
      <ViewTabs<TeacherTab>
        label={t('activity.h5p.tabsAria')}
        id={tabsId}
        value={tab}
        onChange={handleTab}
        tabs={[
          { value: 'preview', label: t('activity.h5p.tabPreview') },
          {
            value: 'results',
            label: t('activity.h5p.tabResults', { count: formatNumber(detail.result_count ?? 0) }),
          },
        ]}
      />
      <div id={`${tabsId}-panel`} role="tabpanel" aria-labelledby={`${tabsId}-tab-${tab}`}>
        {tab === 'results' ? (
          <H5pResultsPanel activityId={activityId} />
        ) : (
          <Stage detail={detail} />
        )}
      </div>
    </div>
  )
}

/** H5P content: previewed and followed by teachers, played by participants. */
export function H5pView({ courseId, activityId }: H5pViewProps) {
  const { t, locale } = useI18n()
  const query = useH5pQuery(activityId)
  const slotContext = useMemo(() => ({ courseId, activityId }), [courseId, activityId])

  if (query.data === undefined) {
    return query.isError ? (
      <ErrorNotice
        message={toFormError(query.error, undefined, undefined, locale).message}
        onRetry={() => void query.refetch()}
      />
    ) : (
      <p role="status" aria-live="polite" className="text-sm text-text-muted">
        {t('activity.h5p.loading')}
      </p>
    )
  }

  const detail = query.data
  return (
    <div className="space-y-6">
      <H5pMeta detail={detail} />
      {detail.can_manage ? (
        <TeacherWorkspace detail={detail} onRefresh={() => void query.refetch()} />
      ) : (
        <Stage detail={detail} />
      )}
      <ExtensionSlot name="activity.h5p.footer" context={slotContext} />
    </div>
  )
}
