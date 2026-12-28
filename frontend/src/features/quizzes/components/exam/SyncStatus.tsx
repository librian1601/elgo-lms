import { StatusIndicator } from '../../../../components/ui/index.ts'
import type { StatusTone } from '../../../../components/ui/index.ts'
import { useI18n } from '../../../../core/i18n/index.ts'
import type { ExamState } from '../../offline/examSession.ts'

/** One line on the connection and on where the answers are. */
export function SyncStatus({ state }: { readonly state: ExamState }) {
  const { t, formatDate, formatNumber } = useI18n()

  let label: string
  let tone: StatusTone
  if (!state.online || state.socket === 'offline') {
    label =
      state.unsynced > 0
        ? t('exam.sync.offlineUnsynced', { count: formatNumber(state.unsynced) })
        : t('exam.sync.offlineSynced')
    tone = 'warning'
  } else if (state.rejected > 0) {
    label = t('exam.sync.rejected', { count: formatNumber(state.rejected) })
    tone = 'danger'
  } else if (state.syncing || state.unsynced > 0) {
    label = t('exam.sync.saving')
    tone = 'neutral'
  } else if (state.socket === 'reconnecting') {
    label = t('exam.sync.reconnecting')
    tone = 'warning'
  } else if (state.socket === 'connecting' || state.socket === 'idle') {
    label = t('exam.sync.connecting')
    tone = 'neutral'
  } else {
    label = t('exam.sync.connected')
    tone = 'success'
  }

  return (
    <p
      role="status"
      aria-live="polite"
      className="flex min-w-0 flex-wrap items-center gap-x-3 gap-y-0.5"
      data-testid="exam-sync-status"
      data-sync-state={tone}
      data-online={state.online ? 'true' : 'false'}
      data-unsynced={state.unsynced}
    >
      <StatusIndicator label={label} tone={tone} className="min-w-0" />
      {state.lastSavedAt !== null && tone === 'success' && (
        <span className="hidden text-xs text-text-muted sm:inline">
          {t('exam.sync.lastSaved')}{' '}
          <span className="tabular-nums">
            {formatDate(new Date(state.lastSavedAt), { hour: '2-digit', minute: '2-digit' })}
          </span>
        </span>
      )}
    </p>
  )
}
