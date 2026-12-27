import { Clock, GraduationCap, PackageCheck, Repeat } from 'lucide-react'
import { useCallback, useMemo, useState } from 'react'
import { Button, StatusIndicator } from '../../../components/ui/index.ts'
import type { StatusTone } from '../../../components/ui/index.ts'
import { useI18n } from '../../../core/i18n/index.ts'
import { ExtensionSlot } from '../../../core/plugins/index.ts'
import { ErrorNotice } from '../../courses/components/Feedback.tsx'
import { toFormError } from '../../courses/utils/format.ts'
import { feedbackWindowState } from '../feedback/guards.ts'
import type { FeedbackWindowState } from '../feedback/guards.ts'
import { useNow } from '../hooks/useNow.ts'
import type { ScormDetail, ScormLaunch } from '../scorm/types.ts'
import { useScormLaunchMutation, useScormQuery, useScormRefresh } from '../scorm/useScormQueries.ts'
import { formatDateTime, formatScore } from '../utils/format.ts'
import { ScormAttemptsPanel } from './ScormAttemptsPanel.tsx'
import { ScormOverview } from './ScormOverview.tsx'
import { ScormPlayer } from './ScormPlayer.tsx'
import { ViewTabs } from './ViewTabs.tsx'

export interface ScormViewProps {
  readonly courseId: string
  readonly activityId: string
}

const WINDOW_TONES: Readonly<Record<FeedbackWindowState, StatusTone>> = {
  open: 'success',
  not_open: 'warning',
  closed: 'neutral',
}

function ScormMeta({ detail }: { readonly detail: ScormDetail }) {
  const { t, locale, formatNumber } = useI18n()
  const { settings } = detail
  const state = feedbackWindowState({ is_open: detail.is_open, open_at: settings.open_at }, useNow())
  const facts = [
    {
      Icon: PackageCheck,
      text: `${t('activity.scorm.version', { version: detail.package.version })}, ${t(
        'activity.scorm.metaScos',
        { count: formatNumber(detail.package.sco_count) },
      )}`,
    },
    {
      Icon: GraduationCap,
      text: t('activity.scorm.metaScore', {
        max: formatScore(settings.max_score, locale),
        method: t(`activity.scorm.grading_${settings.grading_method}`).toLowerCase(),
      }),
    },
    {
      Icon: Repeat,
      text:
        settings.max_attempts === null
          ? t('activity.scorm.metaUnlimited')
          : t('activity.scorm.metaAttempts', { count: formatNumber(settings.max_attempts) }),
    },
    ...(settings.open_at !== null
      ? [
          {
            Icon: Clock,
            text: t('activity.scorm.opensAt', { date: formatDateTime(settings.open_at, locale) }),
          },
        ]
      : []),
    ...(settings.close_at !== null
      ? [
          {
            Icon: Clock,
            text: t('activity.scorm.closesAt', { date: formatDateTime(settings.close_at, locale) }),
          },
        ]
      : []),
  ]

  return (
    <div className="flex flex-wrap items-center gap-x-4 gap-y-2 text-xs text-text-muted">
      <StatusIndicator
        label={t(`activity.scorm.window_${state}`)}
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

/** The launch in the player, and the ways to get and leave it. */
function useScormPlay(courseId: string, activityId: string) {
  const { t, locale } = useI18n()
  const { mutateAsync, isPending } = useScormLaunchMutation(activityId)
  const refresh = useScormRefresh(courseId, activityId)
  const [launch, setLaunch] = useState<ScormLaunch | null>(null)
  const [error, setError] = useState<string | null>(null)

  const open = useCallback(
    async (scoId?: string) => {
      setError(null)
      try {
        setLaunch(await mutateAsync(scoId))
      } catch (cause: unknown) {
        // The item before this one has ended, so there is nothing to go back to.
        setLaunch(null)
        setError(
          toFormError(
            cause,
            { 403: t('activity.scorm.blocked_participants_only') },
            {
              scorm_not_open: t('activity.scorm.blocked_not_open'),
              scorm_closed: t('activity.scorm.blocked_closed'),
              scorm_attempts_exhausted: t('activity.scorm.blocked_exhausted'),
              rate_limited: t('activity.scorm.errRateLimited'),
            },
            locale,
          ).message,
        )
        void refresh()
      }
    },
    [mutateAsync, refresh, t, locale],
  )
  const exit = useCallback(() => setLaunch(null), [])

  return { launch, error, opening: isPending, open, exit }
}

type ScormPlay = ReturnType<typeof useScormPlay>

function OpenButton({ play, label }: { readonly play: ScormPlay; readonly label: string }) {
  const { t } = useI18n()
  return (
    <div className="space-y-3">
      {play.error !== null && <ErrorNotice message={play.error} />}
      <Button variant="primary" loading={play.opening} onClick={() => void play.open()}>
        {play.opening ? t('activity.scorm.opening') : label}
      </Button>
    </div>
  )
}

interface WorkspaceProps {
  readonly courseId: string
  readonly detail: ScormDetail
}

function Player({ courseId, detail, play }: WorkspaceProps & { readonly play: ScormPlay }) {
  return play.launch === null ? null : (
    <ScormPlayer
      key={play.launch.nonce}
      courseId={courseId}
      detail={detail}
      launch={play.launch}
      onOpen={play.open}
      onExit={play.exit}
    />
  )
}

function ParticipantWorkspace({ courseId, detail }: WorkspaceProps) {
  const { t } = useI18n()
  const play = useScormPlay(courseId, detail.activity.id)
  if (play.launch !== null) {
    return <Player courseId={courseId} detail={detail} play={play} />
  }
  const label =
    detail.open_attempt_id !== null
      ? t('activity.scorm.resume')
      : detail.attempts.length > 0
        ? t('activity.scorm.startAgain')
        : t('activity.scorm.start')
  return <ScormOverview detail={detail} action={<OpenButton play={play} label={label} />} />
}

type TeacherTab = 'preview' | 'attempts'

function TeacherWorkspace({
  courseId,
  detail,
  onRefresh,
}: WorkspaceProps & { readonly onRefresh: () => void }) {
  const { t, formatNumber } = useI18n()
  const activityId = detail.activity.id
  const [tab, setTab] = useState<TeacherTab>('preview')
  const play = useScormPlay(courseId, activityId)
  const tabsId = `scorm-${activityId}`

  const handleTab = (next: TeacherTab) => {
    setTab(next)
    // The report is read anew when it opens, so the count on its tab is as well.
    if (next === 'attempts') onRefresh()
  }

  return (
    <div className="space-y-4">
      <ViewTabs<TeacherTab>
        label={t('activity.scorm.tabsAria')}
        id={tabsId}
        value={tab}
        onChange={handleTab}
        tabs={[
          { value: 'preview', label: t('activity.scorm.tabPreview') },
          {
            value: 'attempts',
            label: t('activity.scorm.tabAttempts', {
              count: formatNumber(detail.attempt_count ?? 0),
            }),
          },
        ]}
      />
      <div id={`${tabsId}-panel`} role="tabpanel" aria-labelledby={`${tabsId}-tab-${tab}`}>
        {tab === 'attempts' ? (
          <ScormAttemptsPanel detail={detail} />
        ) : play.launch !== null ? (
          <Player courseId={courseId} detail={detail} play={play} />
        ) : (
          <section className="space-y-4 rounded-md border border-border bg-surface p-5 shadow-card sm:p-6">
            <h2 className="font-display text-lg font-semibold text-foreground">
              {t('activity.scorm.previewHeading')}
            </h2>
            <p className="max-w-prose text-sm text-text-muted">
              {t('activity.scorm.previewDesc')}
            </p>
            <OpenButton play={play} label={t('activity.scorm.openPreview')} />
          </section>
        )}
      </div>
    </div>
  )
}

/** A SCORM package: previewed and followed by teachers, taken by participants. */
export function ScormView({ courseId, activityId }: ScormViewProps) {
  const { t, locale } = useI18n()
  const query = useScormQuery(activityId)
  const slotContext = useMemo(() => ({ courseId, activityId }), [courseId, activityId])

  if (query.data === undefined) {
    return query.isError ? (
      <ErrorNotice
        message={toFormError(query.error, undefined, undefined, locale).message}
        onRetry={() => void query.refetch()}
      />
    ) : (
      <p role="status" aria-live="polite" className="text-sm text-text-muted">
        {t('activity.scorm.loading')}
      </p>
    )
  }

  const detail = query.data
  return (
    <div className="space-y-6">
      <ScormMeta detail={detail} />
      {detail.can_manage ? (
        <TeacherWorkspace
          courseId={courseId}
          detail={detail}
          onRefresh={() => void query.refetch()}
        />
      ) : (
        <ParticipantWorkspace courseId={courseId} detail={detail} />
      )}
      <ExtensionSlot name="activity.scorm.footer" context={slotContext} />
    </div>
  )
}
