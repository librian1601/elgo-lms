import { StatusIndicator } from '../../../../components/ui/index.ts'
import type { StatusTone } from '../../../../components/ui/index.ts'
import type { ExamState } from '../../offline/examSession.ts'

const TIME_FORMATTER = new Intl.DateTimeFormat('id-ID', { hour: '2-digit', minute: '2-digit' })

function describe(state: ExamState): { readonly label: string; readonly tone: StatusTone } {
  if (!state.online || state.socket === 'offline') {
    return {
      label:
        state.unsynced > 0
          ? `Offline — ${state.unsynced} jawaban tersimpan di perangkat`
          : 'Offline — semua jawaban sudah tersimpan di server',
      tone: 'warning',
    }
  }
  if (state.rejected > 0) {
    return { label: `${state.rejected} jawaban ditolak server, periksa kembali`, tone: 'danger' }
  }
  if (state.syncing || state.unsynced > 0) {
    return { label: 'Menyimpan…', tone: 'neutral' }
  }
  if (state.socket === 'reconnecting') {
    return { label: 'Menyambung ulang…', tone: 'warning' }
  }
  if (state.socket === 'connecting' || state.socket === 'idle') {
    return { label: 'Menghubungkan…', tone: 'neutral' }
  }
  return { label: 'Terhubung & tersimpan', tone: 'success' }
}

/** One line on the connection and on where the answers are. */
export function SyncStatus({ state }: { readonly state: ExamState }) {
  const { label, tone } = describe(state)
  return (
    <p
      role="status"
      aria-live="polite"
      className="flex min-w-0 flex-wrap items-center gap-x-3 gap-y-0.5"
      data-sync-state={tone}
    >
      <StatusIndicator label={label} tone={tone} className="min-w-0" />
      {state.lastSavedAt !== null && tone === 'success' && (
        <span className="hidden text-xs text-text-muted sm:inline">
          Terakhir tersimpan{' '}
          <span className="font-mono tabular-nums">{TIME_FORMATTER.format(state.lastSavedAt)}</span>
        </span>
      )}
    </p>
  )
}
