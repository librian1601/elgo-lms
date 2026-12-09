import { useId, useState } from 'react'
import type { FormEvent } from 'react'
import { Button, Dialog, Input, StatusIndicator, Textarea } from '../../../components/ui/index.ts'
import { SafeContent } from '../../../components/ui/SafeContent.tsx'
import { formatDateTime, formatScore, invalidField } from '../../activities/utils/format.ts'
import { ErrorNotice } from '../../courses/components/Feedback.tsx'
import { focusFirstInvalid, NO_FIELD_ERRORS, toFormError } from '../../courses/utils/format.ts'
import type { FormError } from '../../courses/utils/format.ts'
import { useAttemptQuery, useGradeResponseMutation } from '../hooks/useQuizQueries.ts'
import type { Attempt, AttemptQuestion, AttemptResponse, AttemptSummary } from '../types.ts'
import {
  ATTEMPT_STATUS,
  participantLabel,
  QUESTION_KIND_LABELS,
  SUBMIT_REASON_LABELS,
} from '../utils/format.ts'
import { AnswerKeyText, AnswerText, ResponseOutcome } from './AnswerSummary.tsx'

const MAX_FEEDBACK = 20_000

/** Points a grader gives: from 0 to the question's points, two decimals. */
function parseAward(input: string, limit: number): number | null {
  const normalized = input.trim().replace(',', '.')
  if (!/^\d+(?:\.\d{1,2})?$/.test(normalized)) {
    return null
  }
  const value = Number(normalized)
  return value <= limit ? value : null
}

interface EssayGradeFormProps {
  readonly quizId: string
  readonly attemptId: string
  readonly question: AttemptQuestion
  readonly response: AttemptResponse | undefined
  readonly number: number
}

function EssayGradeForm({ quizId, attemptId, question, response, number }: EssayGradeFormProps) {
  const formId = useId()
  const grade = useGradeResponseMutation(quizId, attemptId)
  const [points, setPoints] = useState(
    response?.points_awarded === undefined ? '' : String(response.points_awarded),
  )
  const [feedback, setFeedback] = useState(response?.feedback ?? '')
  const [error, setError] = useState<FormError | null>(null)
  const [saved, setSaved] = useState(false)
  const fields = error?.fields ?? NO_FIELD_ERRORS

  const save = async (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault()
    setError(null)
    setSaved(false)
    try {
      const value = parseAward(points, question.points)
      if (value === null) {
        throw invalidField(
          'points_awarded',
          `Isi angka dari 0 sampai ${formatScore(question.points)}, maksimal dua desimal.`,
        )
      }
      await grade.mutateAsync({
        questionId: question.question_id,
        body: { points_awarded: value, feedback },
      })
      setSaved(true)
    } catch (cause: unknown) {
      setError(
        toFormError(
          cause,
          { 403: 'Anda tidak berwenang menilai kuis ini.' },
          { attempt_not_submitted: 'Peserta belum mengumpulkan ujian ini.' },
        ),
      )
      focusFirstInvalid(formId)
    }
  }

  return (
    <form
      id={formId}
      noValidate
      aria-label={`Nilai esai soal ${number}`}
      onSubmit={(event) => void save(event)}
      className="space-y-3 border-l-2 border-accent bg-surface-muted px-4 py-4"
    >
      {error !== null && <ErrorNotice message={error.message} />}
      <div className="sm:w-56">
        <Input
          label={`Poin (0–${formatScore(question.points)})`}
          name="points_awarded"
          inputMode="decimal"
          mono
          value={points}
          onChange={(event) => {
            setPoints(event.target.value)
            setSaved(false)
          }}
          error={fields['points_awarded']}
          autoComplete="off"
          required
        />
      </div>
      <Textarea
        label="Umpan balik (opsional)"
        name="feedback"
        rows={4}
        value={feedback}
        onChange={(event) => {
          setFeedback(event.target.value)
          setSaved(false)
        }}
        error={fields['feedback']}
        maxLength={MAX_FEEDBACK}
      />
      <div className="flex flex-wrap items-center gap-3">
        <Button type="submit" variant="primary" size="sm" loading={grade.isPending}>
          {grade.isPending ? 'Menyimpan…' : 'Simpan nilai esai'}
        </Button>
        {saved && (
          <p role="status" className="text-sm font-medium text-success-foreground">
            Nilai tersimpan.
          </p>
        )}
      </div>
    </form>
  )
}

function ReviewBody({ attempt, quizId }: { readonly attempt: Attempt; readonly quizId: string }) {
  const responses = new Map(attempt.responses.map((response) => [response.question_id, response]))
  const status = ATTEMPT_STATUS[attempt.status]
  const gradable = attempt.status === 'grading' || attempt.status === 'graded'

  return (
    <div className="space-y-6">
      <div className="space-y-2">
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
        <p className="font-mono text-foreground tabular-nums" data-score={attempt.score}>
          {attempt.score !== undefined ? (
            <>
              <span className="text-2xl font-medium">{formatScore(attempt.score)}</span>
              <span className="text-text-muted"> / {formatScore(attempt.max_score)}</span>
            </>
          ) : (
            <span className="font-sans text-sm text-text-muted">
              {attempt.status === 'in_progress'
                ? 'Peserta masih mengerjakan. Jawaban di bawah adalah yang sudah tersimpan di server.'
                : 'Nilai akhir muncul setelah semua esai dinilai.'}
            </span>
          )}
        </p>
      </div>

      <ol className="divide-y divide-border border-y border-border">
        {attempt.questions.map((question, index) => {
          const response = responses.get(question.question_id)
          const number = index + 1
          const rubric = question.answer_key?.rubric
          return (
            <li key={question.question_id} className="space-y-4 py-5">
              <div className="flex flex-wrap items-baseline justify-between gap-x-4 gap-y-1">
                <h3 className="font-display text-lg font-medium text-foreground">
                  Soal {number}
                  <span className="ml-3 font-sans text-xs font-normal text-text-muted">
                    {QUESTION_KIND_LABELS[question.kind]}
                  </span>
                </h3>
                <p className="font-mono text-sm text-foreground tabular-nums">
                  {response?.points_awarded !== undefined
                    ? formatScore(response.points_awarded)
                    : '–'}
                  <span className="text-text-muted"> / {formatScore(question.points)} poin</span>
                </p>
              </div>
              <SafeContent content={question.prompt} format="markdown" />
              <dl className="grid gap-x-6 gap-y-3 text-sm sm:grid-cols-[9rem_minmax(0,1fr)]">
                <dt className="text-text-muted">Jawaban peserta</dt>
                <dd className="min-w-0">
                  <AnswerText question={question} answer={response?.answer_payload} />
                </dd>
                {attempt.status !== 'in_progress' && (
                  <>
                    <dt className="text-text-muted">Hasil</dt>
                    <dd>
                      <ResponseOutcome question={question} response={response} />
                    </dd>
                  </>
                )}
                {question.answer_key !== undefined && question.kind !== 'essay' && (
                  <>
                    <dt className="text-text-muted">Kunci jawaban</dt>
                    <dd className="min-w-0">
                      <AnswerKeyText question={question} answerKey={question.answer_key} />
                    </dd>
                  </>
                )}
                {question.kind === 'essay' && rubric !== undefined && rubric.trim() !== '' && (
                  <>
                    <dt className="text-text-muted">Rubrik penilaian</dt>
                    <dd className="min-w-0">
                      <SafeContent content={rubric} format="markdown" className="text-sm" />
                    </dd>
                  </>
                )}
              </dl>
              {question.kind === 'essay' && gradable && (
                <EssayGradeForm
                  quizId={quizId}
                  attemptId={attempt.id}
                  question={question}
                  response={response}
                  number={number}
                />
              )}
            </li>
          )
        })}
      </ol>
    </div>
  )
}

export interface AttemptReviewDialogProps {
  readonly quizId: string
  readonly attempt: AttemptSummary
  readonly onClose: () => void
}

/** One student's attempt in full, with the essays to grade. */
export function AttemptReviewDialog({ quizId, attempt, onClose }: AttemptReviewDialogProps) {
  const query = useAttemptQuery(attempt.id)

  return (
    <Dialog
      open
      onClose={onClose}
      title="Periksa Jawaban"
      description={participantLabel(attempt)}
      size="lg"
      closeOnBackdrop={false}
      footer={<Button onClick={onClose}>Tutup</Button>}
    >
      {query.data !== undefined ? (
        <ReviewBody attempt={query.data} quizId={quizId} />
      ) : query.isError ? (
        <ErrorNotice
          message={toFormError(query.error).message}
          onRetry={() => void query.refetch()}
        />
      ) : (
        <p aria-live="polite" className="text-sm text-text-muted">
          Memuat jawaban…
        </p>
      )}
    </Dialog>
  )
}
