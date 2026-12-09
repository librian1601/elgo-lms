import { ArrowLeft } from 'lucide-react'
import { Link } from 'react-router'
import { buttonClassName, StatusIndicator } from '../../../../components/ui/index.ts'
import { SafeContent } from '../../../../components/ui/SafeContent.tsx'
import { formatDateTime, formatScore } from '../../../activities/utils/format.ts'
import type { LockReason } from '../../offline/examSession.ts'
import type { Attempt, QuizDetail } from '../../types.ts'
import { ATTEMPT_STATUS, QUESTION_KIND_LABELS, SUBMIT_REASON_LABELS } from '../../utils/format.ts'
import { AnswerKeyText, AnswerText, ResponseOutcome } from '../AnswerSummary.tsx'

export interface AttemptResultViewProps {
  readonly attempt: Attempt
  readonly quiz: QuizDetail | undefined
  readonly title: string | null
  /** Why the exam closed while open in this tab, if it did. */
  readonly lock: LockReason | null
  readonly backTo: string
}

const ENDED_NOTICE: Readonly<Record<LockReason, string>> = {
  time_expired: 'Waktu ujian habis. Jawaban yang tersimpan di server sudah dikumpulkan otomatis.',
  instructor: 'Pengajar mengakhiri sesi ujian. Jawaban yang tersimpan di server sudah dikumpulkan.',
  submitted: 'Ujian ini sudah dikumpulkan dari tab atau perangkat lain.',
  closed: 'Ujian ini sudah ditutup.',
}

function hiddenResultsText(quiz: QuizDetail | undefined): string {
  if (quiz?.show_results_mode === 'after_close' && quiz.close_at !== undefined) {
    return `Nilai dan pembahasan tampil setelah kuis ditutup pada ${formatDateTime(quiz.close_at)}.`
  }
  if (quiz?.show_results_mode === 'never') {
    return 'Pengajar tidak menampilkan nilai kuis ini kepada peserta.'
  }
  return 'Nilai dan pembahasan belum dibuka oleh pengajar.'
}

/** The end of an attempt: the score and review when the quiz shows them. */
export function AttemptResultView({ attempt, quiz, title, lock, backTo }: AttemptResultViewProps) {
  const status = ATTEMPT_STATUS[attempt.status]
  const responses = new Map(attempt.responses.map((response) => [response.question_id, response]))
  const notice = lock !== null ? ENDED_NOTICE[lock] : null
  const visible = attempt.results_visible

  return (
    <article className="space-y-8" data-attempt-status={attempt.status}>
      <div className="space-y-4">
        <Link to={backTo} className={buttonClassName('ghost', 'sm', '-ml-2.5')}>
          <ArrowLeft className="h-3.5 w-3.5" aria-hidden="true" />
          <span>Kembali ke kuis</span>
        </Link>
        <header className="space-y-2">
          <h1 className="font-display text-3xl leading-tight font-medium tracking-tight wrap-anywhere text-foreground">
            {title ?? 'Hasil ujian'}
          </h1>
          <p className="flex flex-wrap items-center gap-x-4 gap-y-1 text-sm text-text-muted">
            <span>Percobaan ke-{attempt.attempt_number}</span>
            <StatusIndicator label={status.label} tone={status.tone} />
            {attempt.submit_reason !== undefined && (
              <span>{SUBMIT_REASON_LABELS[attempt.submit_reason]}</span>
            )}
            {attempt.submitted_at !== undefined && (
              <span className="font-mono tabular-nums">{formatDateTime(attempt.submitted_at)}</span>
            )}
          </p>
        </header>
      </div>

      {notice !== null && (
        <p role="status" className="border-l-2 border-warning bg-surface-muted px-4 py-3 text-sm text-foreground">
          {notice}
        </p>
      )}

      <section aria-labelledby="score-heading" className="space-y-2 border-y border-border py-6">
        <h2 id="score-heading" className="text-sm text-text-muted">
          Nilai
        </h2>
        {!visible ? (
          <p className="max-w-prose text-base text-foreground">
            Jawaban Anda sudah dikumpulkan. {hiddenResultsText(quiz)}
          </p>
        ) : attempt.score !== undefined ? (
          <p className="font-mono text-foreground tabular-nums" data-score={attempt.score}>
            <span className="text-5xl font-medium">{formatScore(attempt.score)}</span>
            <span className="text-2xl text-text-muted"> / {formatScore(attempt.max_score)}</span>
          </p>
        ) : (
          <p className="max-w-prose text-base text-foreground">
            Nilai akhir muncul setelah pengajar menilai jawaban esai Anda.
          </p>
        )}
      </section>

      {visible && (
        <section aria-labelledby="review-heading" className="space-y-3">
          <h2 id="review-heading" className="font-display text-xl font-semibold text-foreground">
            Pembahasan
          </h2>
          <ol className="divide-y divide-border border-y border-border">
            {attempt.questions.map((question, index) => {
              const response = responses.get(question.question_id)
              return (
                <li key={question.question_id} className="space-y-4 py-6">
                  <div className="flex flex-wrap items-baseline justify-between gap-x-4 gap-y-1">
                    <h3 className="font-display text-lg font-medium text-foreground">
                      Soal {index + 1}
                      <span className="ml-3 font-sans text-xs font-normal text-text-muted">
                        {QUESTION_KIND_LABELS[question.kind]}
                      </span>
                    </h3>
                    <p className="font-mono text-sm tabular-nums text-foreground">
                      {response?.points_awarded !== undefined ? formatScore(response.points_awarded) : '–'}
                      <span className="text-text-muted"> / {formatScore(question.points)} poin</span>
                    </p>
                  </div>
                  <SafeContent content={question.prompt} format="markdown" />
                  <dl className="grid gap-x-6 gap-y-3 text-sm sm:grid-cols-[9rem_minmax(0,1fr)]">
                    <dt className="text-text-muted">Jawaban Anda</dt>
                    <dd className="min-w-0">
                      <AnswerText question={question} answer={response?.answer_payload} />
                    </dd>
                    <dt className="text-text-muted">Hasil</dt>
                    <dd>
                      <ResponseOutcome question={question} response={response} />
                    </dd>
                    {question.answer_key !== undefined && question.kind !== 'essay' && (
                      <>
                        <dt className="text-text-muted">Kunci jawaban</dt>
                        <dd className="min-w-0">
                          <AnswerKeyText question={question} answerKey={question.answer_key} />
                        </dd>
                      </>
                    )}
                    {response?.feedback !== undefined && response.feedback.trim() !== '' && (
                      <>
                        <dt className="text-text-muted">Umpan balik</dt>
                        <dd className="min-w-0">
                          <SafeContent content={response.feedback} format="text" className="text-base" />
                        </dd>
                      </>
                    )}
                  </dl>
                </li>
              )
            })}
          </ol>
        </section>
      )}
    </article>
  )
}
