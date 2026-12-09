import type { LockReason } from '../../offline/examSession.ts'

const LOCK_COPY: Readonly<Record<LockReason, { readonly title: string; readonly body: string }>> = {
  time_expired: {
    title: 'Waktu ujian telah habis',
    body: 'Jawaban Anda dikunci. Jawaban terakhir dikirim ke server, lalu ujian ditutup otomatis. Hasilnya tampil di sini sebentar lagi.',
  },
  instructor: {
    title: 'Pengajar telah mengakhiri sesi ujian',
    body: 'Jawaban Anda dikunci. Jawaban yang sudah tersimpan di server tetap dinilai. Memuat hasil…',
  },
  submitted: {
    title: 'Ujian sudah dikumpulkan dari tab atau perangkat lain',
    body: 'Jawaban di tab ini dikunci. Memuat hasil ujian…',
  },
  closed: {
    title: 'Ujian sudah ditutup',
    body: 'Server tidak lagi menerima jawaban untuk ujian ini. Memuat status terbaru…',
  },
}

/** A calm notice that answering has stopped, and why. */
export function LockNotice({ reason }: { readonly reason: LockReason }) {
  const copy = LOCK_COPY[reason]
  return (
    <div
      role="status"
      aria-live="polite"
      data-lock-reason={reason}
      className="space-y-1 border-l-2 border-warning bg-surface-muted px-4 py-3"
    >
      <p className="font-display text-lg font-medium text-foreground">{copy.title}</p>
      <p className="max-w-prose text-sm text-text-muted">{copy.body}</p>
    </div>
  )
}
