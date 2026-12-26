import { Clock, Download, EyeOff, UserCheck } from 'lucide-react'
import { useMemo, useState } from 'react'
import { Button, StatusIndicator } from '../../../components/ui/index.ts'
import type { StatusTone } from '../../../components/ui/index.ts'
import { useI18n } from '../../../core/i18n/index.ts'
import { ExtensionSlot } from '../../../core/plugins/index.ts'
import { ErrorNotice } from '../../courses/components/Feedback.tsx'
import { toFormError } from '../../courses/utils/format.ts'
import { saveFile } from '../../gradebook/utils/format.ts'
import { exportFeedbackCsv } from '../feedback/api.ts'
import { feedbackWindowState } from '../feedback/guards.ts'
import type { FeedbackWindowState } from '../feedback/guards.ts'
import type { Feedback } from '../feedback/types.ts'
import { useFeedbackQuery } from '../feedback/useFeedbackQueries.ts'
import { useNow } from '../hooks/useNow.ts'
import { formatDateTime } from '../utils/format.ts'
import { FeedbackQuestionsPanel } from './FeedbackQuestionsPanel.tsx'
import { FeedbackResponsesPanel } from './FeedbackResponsesPanel.tsx'
import { FeedbackSummaryPanel } from './FeedbackSummaryPanel.tsx'
import { FeedbackSurveyForm } from './FeedbackSurveyForm.tsx'
import { ViewTabs } from './ViewTabs.tsx'

export interface FeedbackViewProps {
  readonly courseId: string
  readonly activityId: string
}

const WINDOW_TONES: Readonly<Record<FeedbackWindowState, StatusTone>> = {
  open: 'success',
  not_open: 'warning',
  closed: 'neutral',
}

function FeedbackMeta({ feedback }: { readonly feedback: Feedback }) {
  const { t, locale } = useI18n()
  const state = feedbackWindowState(feedback, useNow())
  const labels: Readonly<Record<FeedbackWindowState, string>> = {
    open: t('activity.feedback.statusOpen'),
    not_open: t('activity.feedback.statusNotOpen'),
    closed: t('activity.feedback.statusClosed'),
  }
  const IdentityIcon = feedback.anonymous ? EyeOff : UserCheck

  return (
    <div className="flex flex-wrap items-center gap-x-4 gap-y-2 text-xs text-text-muted">
      <StatusIndicator label={labels[state]} tone={WINDOW_TONES[state]} variant="badge" />
      <span className="inline-flex items-center gap-1.5">
        <IdentityIcon className="h-3.5 w-3.5" aria-hidden="true" />
        {feedback.anonymous
          ? t('activity.feedback.metaAnonymous')
          : t('activity.feedback.metaNamed')}
      </span>
      {feedback.open_at !== null && (
        <span className="inline-flex items-center gap-1.5">
          <Clock className="h-3.5 w-3.5" aria-hidden="true" />
          {t('activity.feedback.windowOpenFrom', { date: formatDateTime(feedback.open_at, locale) })}
        </span>
      )}
      {feedback.close_at !== null && (
        <span className="inline-flex items-center gap-1.5">
          <Clock className="h-3.5 w-3.5" aria-hidden="true" />
          {t('activity.feedback.windowCloseAt', { date: formatDateTime(feedback.close_at, locale) })}
        </span>
      )}
    </div>
  )
}

type TeacherTab = 'questions' | 'summary' | 'responses'

function TeacherWorkspace({
  feedback,
  courseId,
}: {
  readonly feedback: Feedback
  readonly courseId: string
}) {
  const { t, locale } = useI18n()
  const activityId = feedback.activity.id
  const [tab, setTab] = useState<TeacherTab>('questions')
  const [exporting, setExporting] = useState(false)
  const [exportError, setExportError] = useState<string | null>(null)
  const tabsId = `feedback-${activityId}`

  const handleExport = async () => {
    setExporting(true)
    setExportError(null)
    try {
      const file = await exportFeedbackCsv(activityId)
      saveFile(file.blob, file.filename ?? `feedback-${activityId}.csv`)
    } catch (cause: unknown) {
      setExportError(
        toFormError(cause, { 403: t('activity.feedback.exportForbidden') }, undefined, locale)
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
          label={t('activity.feedback.tabsAria')}
          id={tabsId}
          value={tab}
          onChange={setTab}
          tabs={[
            { value: 'questions', label: t('activity.feedback.tabQuestions') },
            { value: 'summary', label: t('activity.feedback.tabSummary') },
            {
              value: 'responses',
              label: t('activity.feedback.tabResponses', { count: feedback.response_count ?? 0 }),
            },
          ]}
        />
        <Button size="sm" loading={exporting} onClick={() => void handleExport()}>
          <Download className="h-4 w-4" aria-hidden="true" />
          <span>
            {exporting ? t('activity.feedback.exportingCsv') : t('activity.feedback.exportCsv')}
          </span>
        </Button>
      </div>

      {exportError !== null && <ErrorNotice message={exportError} />}

      <div id={`${tabsId}-panel`} role="tabpanel" aria-labelledby={`${tabsId}-tab-${tab}`}>
        {tab === 'questions' ? (
          <FeedbackQuestionsPanel feedback={feedback} courseId={courseId} />
        ) : tab === 'summary' ? (
          <FeedbackSummaryPanel activityId={activityId} canExport />
        ) : (
          <FeedbackResponsesPanel activityId={activityId} questions={feedback.questions} />
        )}
      </div>
    </div>
  )
}

/** A feedback survey: filled in by participants, built and read by teachers. */
export function FeedbackView({ courseId, activityId }: FeedbackViewProps) {
  const { t, locale } = useI18n()
  const query = useFeedbackQuery(activityId)
  const slotContext = useMemo(() => ({ courseId, activityId }), [courseId, activityId])

  if (query.data === undefined) {
    return query.isError ? (
      <ErrorNotice
        message={toFormError(query.error, undefined, undefined, locale).message}
        onRetry={() => void query.refetch()}
      />
    ) : (
      <p role="status" aria-live="polite" className="text-sm text-text-muted">
        {t('activity.feedback.loading')}
      </p>
    )
  }

  const feedback = query.data
  return (
    <div className="space-y-6">
      <FeedbackMeta feedback={feedback} />
      {feedback.can_manage ? (
        <TeacherWorkspace feedback={feedback} courseId={courseId} />
      ) : (
        <>
          <FeedbackSurveyForm feedback={feedback} />
          {feedback.can_view_summary && (
            <FeedbackSummaryPanel activityId={activityId} canExport={false} />
          )}
        </>
      )}
      <ExtensionSlot name="activity.feedback.footer" context={slotContext} />
    </div>
  )
}
