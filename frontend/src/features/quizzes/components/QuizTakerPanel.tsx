import { Play } from 'lucide-react'
import { useState } from 'react'
import { Link, useNavigate } from 'react-router'
import { ApiError } from '../../../api/types.ts'
import {
  Button,
  buttonClassName,
  StatusIndicator,
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeaderCell,
  TableRow,
} from '../../../components/ui/index.ts'
import { formatDateTime, formatScore } from '../../activities/utils/format.ts'
import { ConfirmDialog } from '../../courses/components/ConfirmDialog.tsx'
import { ErrorNotice } from '../../courses/components/Feedback.tsx'
import { toFormError } from '../../courses/utils/format.ts'
import { useStartAttemptMutation } from '../hooks/useQuizQueries.ts'
import type { AttemptSummary, QuizDetail } from '../types.ts'
import { ATTEMPT_STATUS, attemptRoute, formatDuration, isFinalStatus } from '../utils/format.ts'

export type QuizWindow = 'upcoming' | 'open' | 'closed'

const START_ERRORS_BY_STATUS: Readonly<Record<number, string>> = {
  403: 'Kuis hanya bisa dikerjakan peserta yang terdaftar aktif di kelas ini.',
}

const START_ERRORS_BY_CODE: Readonly<Record<string, string>> = {
  quiz_not_open: 'Kuis belum dibuka. Coba lagi saat waktunya tiba.',
  quiz_closed: 'Kuis sudah ditutup.',
  no_attempts_left: 'Kesempatan mengerjakan kuis ini sudah habis.',
  quiz_empty: 'Kuis ini belum memiliki soal.',
  attempt_closed: 'Percobaan sebelumnya sedang ditutup. Coba lagi beberapa detik lagi.',
}

function isRunning(attempt: AttemptSummary, now: number): boolean {
  return (
    attempt.status === 'in_progress' &&
    (attempt.deadline_at === undefined || Date.parse(attempt.deadline_at) > now)
  )
}

/** Why a new attempt cannot start, or null when it can. */
function startBlocker(quiz: QuizDetail, opening: QuizWindow, used: number): string | null {
  if (quiz.question_count === 0) {
    return 'Pengajar belum menambahkan soal ke kuis ini.'
  }
  if (opening === 'upcoming' && quiz.open_at !== undefined) {
    return `Kuis dibuka pada ${formatDateTime(quiz.open_at)}.`
  }
  if (opening === 'closed') {
    return 'Kuis sudah ditutup.'
  }
  if (used >= quiz.max_attempts) {
    return 'Kesempatan mengerjakan kuis ini sudah habis.'
  }
  return null
}

function scoreText(attempt: AttemptSummary): string {
  if (attempt.score !== undefined) {
    return `${formatScore(attempt.score)} / ${formatScore(attempt.max_score)}`
  }
  if (attempt.status === 'grading') {
    return 'Menunggu esai dinilai'
  }
  return isFinalStatus(attempt.status) ? 'Belum ditampilkan' : '–'
}

export interface QuizTakerPanelProps {
  readonly quiz: QuizDetail
  readonly courseId: string
  readonly opening: QuizWindow
  readonly now: number
}

/** A student's side of a quiz: start or resume, and earlier attempts. */
export function QuizTakerPanel({ quiz, courseId, opening, now }: QuizTakerPanelProps) {
  const navigate = useNavigate()
  const start = useStartAttemptMutation(quiz.id)
  const [confirming, setConfirming] = useState(false)
  const [error, setError] = useState<string | null>(null)
  const attempts = [...quiz.my_attempts].sort((a, b) => b.attempt_number - a.attempt_number)
  const running = attempts.find((attempt) => isRunning(attempt, now))
  const used = attempts.reduce((highest, attempt) => Math.max(highest, attempt.attempt_number), 0)
  const blocker = running === undefined ? startBlocker(quiz, opening, used) : null
  const left = Math.max(0, quiz.max_attempts - used)

  /** The server resumes an open attempt rather than starting another. */
  const enter = async () => {
    try {
      const attempt = await start.mutateAsync()
      await navigate(attemptRoute(courseId, quiz.id, attempt.id))
    } catch (cause: unknown) {
      if (!(cause instanceof ApiError) && running !== undefined) {
        // Offline: the exam page carries on from what this device saved.
        await navigate(attemptRoute(courseId, quiz.id, running.id))
        return
      }
      throw cause
    }
  }

  const resume = async () => {
    setError(null)
    try {
      await enter()
    } catch (cause: unknown) {
      setError(toFormError(cause, START_ERRORS_BY_STATUS, START_ERRORS_BY_CODE).message)
    }
  }

  return (
    <section aria-labelledby="attempt-heading" className="space-y-4 border-t border-border pt-6">
      <div className="space-y-1">
        <h2 id="attempt-heading" className="font-display text-xl font-semibold text-foreground">
          Kerjakan Kuis
        </h2>
        <p className="text-sm text-text-muted">
          {running !== undefined
            ? 'Anda punya ujian yang belum selesai. Waktunya tetap berjalan meski halaman ditutup.'
            : blocker ?? `Sisa kesempatan: ${left} dari ${quiz.max_attempts}.`}
        </p>
      </div>

      {error !== null && <ErrorNotice message={error} />}

      {running !== undefined ? (
        <Button variant="primary" loading={start.isPending} onClick={() => void resume()}>
          <Play className="h-4 w-4" aria-hidden="true" />
          <span>{start.isPending ? 'Membuka ujian…' : 'Lanjutkan Ujian'}</span>
        </Button>
      ) : (
        blocker === null && (
          <Button variant="primary" onClick={() => setConfirming(true)}>
            <Play className="h-4 w-4" aria-hidden="true" />
            <span>Mulai Ujian</span>
          </Button>
        )
      )}

      {attempts.length > 0 && (
        <div className="space-y-2 pt-2">
          <h3 className="text-sm font-medium text-foreground">Riwayat percobaan</h3>
          <Table>
            <TableHead>
              <TableRow>
                <TableHeaderCell>Percobaan</TableHeaderCell>
                <TableHeaderCell>Dimulai</TableHeaderCell>
                <TableHeaderCell>Status</TableHeaderCell>
                <TableHeaderCell>Nilai</TableHeaderCell>
                <TableHeaderCell className="text-right">Aksi</TableHeaderCell>
              </TableRow>
            </TableHead>
            <TableBody>
              {attempts.map((attempt) => {
                const status = ATTEMPT_STATUS[attempt.status]
                const live = isRunning(attempt, now)
                return (
                  <TableRow key={attempt.id}>
                    <TableCell mono>ke-{attempt.attempt_number}</TableCell>
                    <TableCell mono className="whitespace-nowrap text-text-muted">
                      {formatDateTime(attempt.started_at)}
                    </TableCell>
                    <TableCell>
                      <StatusIndicator label={status.label} tone={status.tone} />
                    </TableCell>
                    <TableCell
                      mono={attempt.score !== undefined}
                      className="whitespace-nowrap"
                      data-score={attempt.score}
                    >
                      {scoreText(attempt)}
                    </TableCell>
                    <TableCell className="text-right">
                      {!live && (
                        <Link
                          to={attemptRoute(courseId, quiz.id, attempt.id)}
                          aria-label={`Lihat hasil percobaan ke-${attempt.attempt_number}`}
                          className={buttonClassName('ghost', 'sm')}
                        >
                          Lihat hasil
                        </Link>
                      )}
                    </TableCell>
                  </TableRow>
                )
              })}
            </TableBody>
          </Table>
        </div>
      )}

      {confirming && (
        <ConfirmDialog
          title="Mulai ujian sekarang?"
          confirmLabel="Mulai"
          pendingLabel="Menyiapkan ujian…"
          tone="primary"
          errorByStatus={START_ERRORS_BY_STATUS}
          errorByCode={START_ERRORS_BY_CODE}
          onConfirm={enter}
          onClose={() => setConfirming(false)}
        >
          <p>
            {quiz.time_limit_seconds !== undefined
              ? `Waktu ${formatDuration(quiz.time_limit_seconds)} mulai berjalan begitu Anda menekan Mulai, dan tidak berhenti meski halaman ditutup.`
              : 'Kuis ini tanpa batas waktu, tetapi tetap harus dikumpulkan sebelum kuis ditutup.'}
          </p>
          <p className="text-text-muted">
            Ini percobaan ke-{used + 1} dari {quiz.max_attempts}. Jawaban tersimpan otomatis, juga
            saat koneksi terputus.
          </p>
        </ConfirmDialog>
      )}
    </section>
  )
}
