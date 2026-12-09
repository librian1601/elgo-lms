import { useState } from 'react'
import { Button, Dialog } from '../../../../components/ui/index.ts'
import { ErrorNotice } from '../../../courses/components/Feedback.tsx'
import { toFormError } from '../../../courses/utils/format.ts'
import { SubmitBlockedError } from '../../offline/examSession.ts'

export interface SubmitExamDialogProps {
  readonly total: number
  readonly answered: number
  /** One-based numbers of the questions left empty. */
  readonly unansweredNumbers: readonly number[]
  readonly unsynced: number
  readonly rejected: number
  readonly online: boolean
  readonly onSubmit: () => Promise<void>
  readonly onClose: () => void
}

function blockedMessage(error: unknown): string {
  if (error instanceof SubmitBlockedError) {
    return `${error.unsynced} jawaban belum sampai ke server karena koneksi terputus. Jawaban tetap tersimpan di perangkat ini. Kumpulkan lagi setelah koneksi kembali.`
  }
  return toFormError(error, {
    403: 'Anda tidak dapat mengumpulkan ujian ini.',
    404: 'Ujian ini tidak ditemukan. Mungkin sudah dihapus pengajar.',
  }).message
}

export function SubmitExamDialog({
  total,
  answered,
  unansweredNumbers,
  unsynced,
  rejected,
  online,
  onSubmit,
  onClose,
}: SubmitExamDialogProps) {
  const [pending, setPending] = useState(false)
  const [error, setError] = useState<string | null>(null)

  const submit = async () => {
    setPending(true)
    setError(null)
    try {
      await onSubmit()
    } catch (cause: unknown) {
      setError(blockedMessage(cause))
      setPending(false)
    }
  }

  const empty = total - answered
  return (
    <Dialog
      open
      onClose={onClose}
      title="Kumpulkan ujian?"
      description="Setelah dikumpulkan, jawaban tidak dapat diubah lagi."
      size="sm"
      preventClose={pending}
      footer={
        <>
          <Button onClick={onClose} disabled={pending}>
            Kembali ke soal
          </Button>
          <Button variant="primary" loading={pending} onClick={() => void submit()}>
            {pending ? 'Mengirim jawaban…' : 'Kumpulkan Ujian'}
          </Button>
        </>
      }
    >
      <div className="space-y-4 text-sm text-foreground">
        {error !== null && <ErrorNotice message={error} />}

        <dl className="grid grid-cols-2 gap-x-6 gap-y-1 border-y border-border py-3">
          <dt className="text-text-muted">Terjawab</dt>
          <dd className="text-right font-mono tabular-nums">
            {answered} dari {total}
          </dd>
          <dt className="text-text-muted">Belum terjawab</dt>
          <dd className="text-right font-mono tabular-nums">{empty}</dd>
        </dl>

        {unansweredNumbers.length > 0 && (
          <p className="text-text-muted">
            Soal yang masih kosong:{' '}
            <span className="font-mono text-foreground tabular-nums">
              {unansweredNumbers.join(', ')}
            </span>
            . Soal kosong bernilai 0.
          </p>
        )}

        {unsynced > 0 && (
          <p
            role="note"
            className="border-l-2 border-warning bg-warning-soft px-3 py-2 text-warning-foreground"
          >
            {online
              ? `${unsynced} jawaban terakhir dikirim ke server lebih dulu sebelum ujian dikumpulkan.`
              : `Anda sedang offline. ${unsynced} jawaban masih tersimpan di perangkat dan belum tersinkronisasi. Pengumpulan membutuhkan koneksi: jawaban dikirim dulu, lalu ujian dikumpulkan.`}
          </p>
        )}

        {rejected > 0 && (
          <p role="note" className="border-l-2 border-danger bg-danger-soft px-3 py-2 text-danger-foreground">
            {rejected} jawaban ditolak server dan tidak ikut dinilai. Kembali ke soal bertanda merah
            untuk mengubahnya.
          </p>
        )}
      </div>
    </Dialog>
  )
}
