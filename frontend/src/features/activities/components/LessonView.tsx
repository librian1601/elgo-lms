import { Clock, Download, GraduationCap, Repeat } from 'lucide-react'
import { useMemo, useState } from 'react'
import { Button, StatusIndicator } from '../../../components/ui/index.ts'
import type { StatusTone } from '../../../components/ui/index.ts'
import { useI18n } from '../../../core/i18n/index.ts'
import { ExtensionSlot } from '../../../core/plugins/index.ts'
import { ErrorNotice } from '../../courses/components/Feedback.tsx'
import { toFormError } from '../../courses/utils/format.ts'
import { saveFile } from '../../gradebook/utils/format.ts'
import { feedbackWindowState } from '../feedback/guards.ts'
import type { FeedbackWindowState } from '../feedback/guards.ts'
import { useNow } from '../hooks/useNow.ts'
import { exportLessonAttemptsCsv } from '../lesson/api.ts'
import type { Lesson } from '../lesson/types.ts'
import { useLessonQuery } from '../lesson/useLessonQueries.ts'
import { formatDateTime, formatScore } from '../utils/format.ts'
import { LessonAttemptsPanel } from './LessonAttemptsPanel.tsx'
import { LessonOverview } from './LessonOverview.tsx'
import { LessonPagesPanel } from './LessonPagesPanel.tsx'
import { ViewTabs } from './ViewTabs.tsx'

export interface LessonViewProps {
  readonly courseId: string
  readonly activityId: string
}

const WINDOW_TONES: Readonly<Record<FeedbackWindowState, StatusTone>> = {
  open: 'success',
  not_open: 'warning',
  closed: 'neutral',
}

function LessonMeta({ lesson }: { readonly lesson: Lesson }) {
  const { t, locale } = useI18n()
  const state = feedbackWindowState(lesson, useNow())
  const labels: Readonly<Record<FeedbackWindowState, string>> = {
    open: t('activity.lesson.statusOpen'),
    not_open: t('activity.lesson.statusNotOpen'),
    closed: t('activity.lesson.statusClosed'),
  }

  return (
    <div className="flex flex-wrap items-center gap-x-4 gap-y-2 text-xs text-text-muted">
      <StatusIndicator label={labels[state]} tone={WINDOW_TONES[state]} variant="badge" />
      <span className="inline-flex items-center gap-1.5">
        <GraduationCap className="h-3.5 w-3.5" aria-hidden="true" />
        {t('activity.lesson.metaScore', {
          max: formatScore(lesson.max_score, locale),
          method: t(`activity.lesson.grading_${lesson.grading_method}`).toLowerCase(),
        })}
      </span>
      <span className="inline-flex items-center gap-1.5">
        <Repeat className="h-3.5 w-3.5" aria-hidden="true" />
        {lesson.max_attempts === null
          ? t('activity.lesson.metaUnlimited')
          : t('activity.lesson.metaAttempts', { count: lesson.max_attempts })}
      </span>
      {lesson.open_at !== null && (
        <span className="inline-flex items-center gap-1.5">
          <Clock className="h-3.5 w-3.5" aria-hidden="true" />
          {t('activity.lesson.windowOpenFrom', { date: formatDateTime(lesson.open_at, locale) })}
        </span>
      )}
      {lesson.close_at !== null && (
        <span className="inline-flex items-center gap-1.5">
          <Clock className="h-3.5 w-3.5" aria-hidden="true" />
          {t('activity.lesson.windowCloseAt', { date: formatDateTime(lesson.close_at, locale) })}
        </span>
      )}
    </div>
  )
}

type TeacherTab = 'pages' | 'attempts'

function TeacherWorkspace({
  lesson,
  courseId,
}: {
  readonly lesson: Lesson
  readonly courseId: string
}) {
  const { t, locale } = useI18n()
  const activityId = lesson.activity.id
  const [tab, setTab] = useState<TeacherTab>('pages')
  const [exporting, setExporting] = useState(false)
  const [exportError, setExportError] = useState<string | null>(null)
  const tabsId = `lesson-${activityId}`

  const handleExport = async () => {
    setExporting(true)
    setExportError(null)
    try {
      const file = await exportLessonAttemptsCsv(activityId)
      saveFile(file.blob, file.filename ?? `lesson-${activityId}.csv`)
    } catch (cause: unknown) {
      setExportError(
        toFormError(cause, { 403: t('activity.lesson.exportForbidden') }, undefined, locale)
          .message,
      )
    } finally {
      setExporting(false)
    }
  }

  return (
    <div className="space-y-4">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <ViewTabs<TeacherTab>
          label={t('activity.lesson.tabsAria')}
          id={tabsId}
          value={tab}
          onChange={setTab}
          tabs={[
            { value: 'pages', label: t('activity.lesson.tabPages', { count: lesson.page_count }) },
            {
              value: 'attempts',
              label: t('activity.lesson.tabAttempts', { count: lesson.attempt_count ?? 0 }),
            },
          ]}
        />
        <Button size="sm" loading={exporting} onClick={() => void handleExport()}>
          <Download className="h-4 w-4" aria-hidden="true" />
          <span>
            {exporting ? t('activity.lesson.exportingCsv') : t('activity.lesson.exportCsv')}
          </span>
        </Button>
      </div>

      {exportError !== null && <ErrorNotice message={exportError} />}

      <div id={`${tabsId}-panel`} role="tabpanel" aria-labelledby={`${tabsId}-tab-${tab}`}>
        {tab === 'pages' ? (
          <LessonPagesPanel courseId={courseId} activityId={activityId} />
        ) : (
          <LessonAttemptsPanel lesson={lesson} />
        )}
      </div>
    </div>
  )
}

/** A branching lesson: built and followed by teachers, taken by participants. */
export function LessonView({ courseId, activityId }: LessonViewProps) {
  const { t, locale } = useI18n()
  const query = useLessonQuery(activityId)
  const slotContext = useMemo(() => ({ courseId, activityId }), [courseId, activityId])

  if (query.data === undefined) {
    return query.isError ? (
      <ErrorNotice
        message={toFormError(query.error, undefined, undefined, locale).message}
        onRetry={() => void query.refetch()}
      />
    ) : (
      <p role="status" aria-live="polite" className="text-sm text-text-muted">
        {t('activity.lesson.loading')}
      </p>
    )
  }

  const lesson = query.data
  return (
    <div className="space-y-6">
      <LessonMeta lesson={lesson} />
      {lesson.can_manage ? (
        <TeacherWorkspace lesson={lesson} courseId={courseId} />
      ) : (
        <LessonOverview lesson={lesson} />
      )}
      <ExtensionSlot name="activity.lesson.footer" context={slotContext} />
    </div>
  )
}
