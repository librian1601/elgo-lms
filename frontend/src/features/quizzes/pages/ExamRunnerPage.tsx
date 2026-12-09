import { ArrowLeft, ChevronLeft, ChevronRight, Send } from 'lucide-react'
import { useEffect, useMemo, useRef, useState } from 'react'
import type { ReactNode } from 'react'
import { Link, useParams, useSearchParams } from 'react-router'
import { ApiError } from '../../../api/types.ts'
import { Button, buttonClassName, StatusIndicator } from '../../../components/ui/index.ts'
import { SafeContent } from '../../../components/ui/SafeContent.tsx'
import { formatScore } from '../../activities/utils/format.ts'
import { ErrorNotice } from '../../courses/components/Feedback.tsx'
import { toFormError } from '../../courses/utils/format.ts'
import { AnswerControls } from '../components/exam/AnswerControls.tsx'
import { AttemptResultView } from '../components/exam/AttemptResultView.tsx'
import { ExamTimer } from '../components/exam/ExamTimer.tsx'
import { LockNotice } from '../components/exam/LockNotice.tsx'
import { NavigatorLegend, QuestionNavigator } from '../components/exam/QuestionNavigator.tsx'
import type { NavigatorItem } from '../components/exam/QuestionNavigator.tsx'
import { SubmitExamDialog } from '../components/exam/SubmitExamDialog.tsx'
import { SyncStatus } from '../components/exam/SyncStatus.tsx'
import { useQuizQuery } from '../hooks/useQuizQueries.ts'
import type { AnswerRecord } from '../offline/examDb.ts'
import type { ExamSession, ExamState } from '../offline/examSession.ts'
import { useExamSession } from '../offline/useExamSession.ts'
import type { Attempt } from '../types.ts'
import { isAnswered, QUESTION_KIND_LABELS } from '../utils/format.ts'

const QUESTION_PARAM = 'soal'

function SkipLink() {
  return (
    <a
      href="#exam-main"
      className="sr-only focus:not-sr-only focus:fixed focus:top-3 focus:left-3 focus:z-50 focus:rounded-sm focus:bg-primary focus:px-3 focus:py-2 focus:text-sm focus:font-medium focus:text-primary-foreground"
    >
      Langsung ke soal
    </a>
  )
}

/** A quiet page for everything but the exam itself. */
function Frame({ children }: { readonly children: ReactNode }) {
  return (
    <div className="min-h-svh bg-bg text-foreground">
      <SkipLink />
      <main id="exam-main" className="mx-auto w-full max-w-3xl px-5 py-8 sm:px-8 sm:py-12">
        {children}
      </main>
    </div>
  )
}

function AnswerState({ record }: { readonly record: AnswerRecord | undefined }) {
  if (record === undefined) {
    return null
  }
  if (record.rejected !== undefined && record.seq > record.syncedSeq) {
    return (
      <p role="alert" className="text-sm text-danger">
        Server menolak jawaban ini. Ubah jawaban Anda untuk mengirimnya lagi.
      </p>
    )
  }
  if (record.seq <= record.syncedSeq) {
    return isAnswered(record.answerPayload) ? (
      <StatusIndicator label="Tersimpan di server" tone="success" />
    ) : null
  }
  return (
    <StatusIndicator
      label={
        record.status === 'syncing'
          ? 'Tersimpan di perangkat, sedang dikirim…'
          : 'Tersimpan di perangkat, menunggu sinkronisasi'
      }
      tone="neutral"
    />
  )
}

function markOf(record: AnswerRecord | undefined): NavigatorItem['mark'] {
  if (record === undefined) {
    return 'unanswered'
  }
  if (record.rejected !== undefined && record.seq > record.syncedSeq) {
    return 'rejected'
  }
  if (!isAnswered(record.answerPayload)) {
    return 'unanswered'
  }
  return record.seq > record.syncedSeq ? 'unsynced' : 'answered'
}

interface ActiveExamProps {
  readonly session: ExamSession
  readonly state: ExamState
  readonly attempt: Attempt
  readonly title: string | null
  readonly backTo: string
}

function ActiveExam({ session, state, attempt, title, backTo }: ActiveExamProps) {
  const [params, setParams] = useSearchParams()
  const headingRef = useRef<HTMLHeadingElement>(null)
  const [confirming, setConfirming] = useState(false)
  const questions = attempt.questions
  const total = questions.length

  const requested = Number(params.get(QUESTION_PARAM) ?? '1')
  const activeIndex =
    Number.isInteger(requested) && requested >= 1 && requested <= total ? requested - 1 : 0
  const question = questions[activeIndex]

  const items = useMemo<readonly NavigatorItem[]>(
    () =>
      questions.map((item) => ({
        questionId: item.question_id,
        mark: markOf(state.answers.get(item.question_id)),
      })),
    [questions, state.answers],
  )
  const unansweredNumbers = items.flatMap((item, index) =>
    item.mark === 'unanswered' ? [index + 1] : [],
  )
  const answered = total - unansweredNumbers.length
  const locked = state.lock !== null || state.submitting

  // Answers on this device but not on the server would wait for the next visit.
  useEffect(() => {
    if (state.unsynced === 0) {
      return
    }
    const warn = (event: BeforeUnloadEvent) => {
      event.preventDefault()
    }
    window.addEventListener('beforeunload', warn)
    return () => window.removeEventListener('beforeunload', warn)
  }, [state.unsynced])

  const goTo = (index: number) => {
    setParams(
      (current) => {
        const next = new URLSearchParams(current)
        if (index === 0) {
          next.delete(QUESTION_PARAM)
        } else {
          next.set(QUESTION_PARAM, String(index + 1))
        }
        return next
      },
      { replace: true },
    )
    window.requestAnimationFrame(() => {
      window.scrollTo({ top: 0 })
      headingRef.current?.focus({ preventScroll: true })
    })
  }

  const record = question === undefined ? undefined : state.answers.get(question.question_id)

  return (
    <div className="min-h-svh bg-bg text-foreground">
      <SkipLink />
      <header className="sticky top-0 z-20 border-b border-border bg-surface/95 backdrop-blur-xs">
        <div className="mx-auto flex max-w-6xl items-center gap-3 px-4 py-2.5 sm:gap-6 sm:px-6">
          <Link
            to={backTo}
            aria-label="Keluar dari ujian. Jawaban tetap tersimpan."
            title="Keluar dari ujian"
            className={buttonClassName('ghost', 'sm', '-ml-2 shrink-0 px-2')}
          >
            <ArrowLeft className="h-4 w-4" aria-hidden="true" />
          </Link>
          <div className="min-w-0 flex-1 space-y-0.5">
            <h1
              className="truncate font-display text-lg leading-snug font-medium text-foreground sm:text-xl"
              title={title ?? undefined}
            >
              {title ?? 'Ujian'}
            </h1>
            <SyncStatus state={state} />
          </div>
          <ExamTimer deadlineMs={state.deadlineMs} serverNow={session.serverNow} />
          <Button
            variant="primary"
            className="shrink-0"
            disabled={locked}
            onClick={() => setConfirming(true)}
          >
            <Send className="h-4 w-4" aria-hidden="true" />
            <span className="sm:hidden">Kumpulkan</span>
            <span className="hidden sm:inline">Kumpulkan Ujian</span>
          </Button>
        </div>
        <nav aria-label="Navigasi soal" className="border-t border-border px-4 sm:px-6 lg:hidden">
          <QuestionNavigator
            layout="strip"
            items={items}
            activeIndex={activeIndex}
            onSelect={goTo}
          />
        </nav>
      </header>

      <main
        id="exam-main"
        className="mx-auto grid max-w-6xl gap-10 px-4 py-8 sm:px-6 lg:grid-cols-[minmax(0,1fr)_14rem] lg:py-10"
      >
        <div className="min-w-0 max-w-3xl space-y-8">
          {state.lock !== null && <LockNotice reason={state.lock} />}
          {state.fromCache && (
            <p role="status" className="text-sm text-text-muted">
              Menampilkan salinan ujian yang tersimpan di perangkat ini. Menghubungkan ke server…
            </p>
          )}
          {!state.persistent && (
            <p className="border-l-2 border-warning bg-warning-soft px-4 py-3 text-sm text-warning-foreground">
              Peramban ini tidak dapat menyimpan jawaban di perangkat. Jawaban tetap dikirim ke
              server, tetapi jangan tutup tab ini selama offline.
            </p>
          )}

          {question !== undefined && (
            <section aria-labelledby="question-heading" className="space-y-6">
              <header className="space-y-1">
                <h2
                  id="question-heading"
                  ref={headingRef}
                  tabIndex={-1}
                  className="font-display text-2xl font-medium text-foreground focus-visible:outline-2 focus-visible:outline-offset-4 focus-visible:outline-primary"
                >
                  Soal {activeIndex + 1}{' '}
                  <span className="text-lg font-normal text-text-muted">dari {total}</span>
                </h2>
                <p className="text-sm text-text-muted">
                  {QUESTION_KIND_LABELS[question.kind]}, {formatScore(question.points)} poin
                </p>
              </header>

              <SafeContent content={question.prompt} format="markdown" className="text-foreground" />

              <AnswerControls
                key={question.question_id}
                question={question}
                number={activeIndex + 1}
                answer={record?.answerPayload}
                disabled={locked}
                onChange={(answer) => session.setAnswer(question.question_id, answer)}
              />

              <div className="min-h-5" aria-live="polite">
                <AnswerState record={record} />
              </div>
            </section>
          )}

          <nav
            aria-label="Pindah soal"
            className="flex items-center justify-between gap-3 border-t border-border pt-5"
          >
            <Button disabled={activeIndex === 0} onClick={() => goTo(activeIndex - 1)}>
              <ChevronLeft className="h-4 w-4" aria-hidden="true" />
              <span>Sebelumnya</span>
            </Button>
            {activeIndex < total - 1 ? (
              <Button onClick={() => goTo(activeIndex + 1)}>
                <span>Berikutnya</span>
                <ChevronRight className="h-4 w-4" aria-hidden="true" />
              </Button>
            ) : (
              <Button variant="primary" disabled={locked} onClick={() => setConfirming(true)}>
                Selesai &amp; Kumpulkan
              </Button>
            )}
          </nav>
        </div>

        <aside aria-label="Daftar soal" className="hidden lg:block">
          <div className="sticky top-24 space-y-5">
            <p className="text-sm text-foreground">
              <span className="font-mono tabular-nums">{answered}</span> dari{' '}
              <span className="font-mono tabular-nums">{total}</span> soal terjawab
            </p>
            <nav aria-label="Navigasi soal">
              <QuestionNavigator
                layout="grid"
                items={items}
                activeIndex={activeIndex}
                onSelect={goTo}
              />
            </nav>
            <NavigatorLegend />
          </div>
        </aside>
      </main>

      {confirming && state.lock === null && (
        <SubmitExamDialog
          total={total}
          answered={answered}
          unansweredNumbers={unansweredNumbers}
          unsynced={state.unsynced}
          rejected={state.rejected}
          online={state.online}
          onSubmit={() => session.submit()}
          onClose={() => setConfirming(false)}
        />
      )}
    </div>
  )
}

interface ExamRunnerProps {
  readonly courseId: string
  readonly quizId: string
  readonly attemptId: string
}

function ExamRunner({ courseId, quizId, attemptId }: ExamRunnerProps) {
  const { session, state } = useExamSession(attemptId, quizId)
  const quiz = useQuizQuery(quizId)
  const quizTitle = quiz.data?.title
  const title = quizTitle ?? state.quizTitle
  const backTo = `/courses/${encodeURIComponent(courseId)}/activities/${encodeURIComponent(quizId)}`

  // The title is kept with the local snapshot, for a start without the network.
  useEffect(() => {
    if (quizTitle !== undefined) {
      session.setQuizTitle(quizTitle)
    }
  }, [quizTitle, session])

  useEffect(() => {
    const previous = document.title
    document.title = `${title ?? 'Ujian'} · elgo-lms`
    return () => {
      document.title = previous
    }
  }, [title])

  if (state.phase === 'final' && state.attempt !== null) {
    return (
      <Frame>
        <AttemptResultView
          attempt={state.attempt}
          quiz={quiz.data}
          title={title}
          lock={state.lock}
          backTo={backTo}
        />
      </Frame>
    )
  }

  if (state.phase === 'active' && state.attempt !== null) {
    return (
      <ActiveExam
        session={session}
        state={state}
        attempt={state.attempt}
        title={title}
        backTo={backTo}
      />
    )
  }

  if (state.phase === 'failed') {
    const status = state.loadError instanceof ApiError ? state.loadError.status : 0
    return (
      <Frame>
        <div className="space-y-5">
          <Link to={backTo} className={buttonClassName('ghost', 'sm', '-ml-2.5')}>
            <ArrowLeft className="h-3.5 w-3.5" aria-hidden="true" />
            <span>Kembali ke kuis</span>
          </Link>
          {status === 403 || status === 404 ? (
            <div className="space-y-2 border-y border-border py-8">
              <h1 className="font-display text-2xl font-medium text-foreground">
                Ujian tidak ditemukan
              </h1>
              <p className="max-w-prose text-sm text-text-muted">
                Percobaan ini bukan milik Anda atau sudah dihapus. Buka kuis untuk memulai atau
                melanjutkan ujian Anda.
              </p>
            </div>
          ) : (
            <ErrorNotice
              message={
                toFormError(state.loadError).message +
                ' Jawaban yang sudah tersimpan di perangkat ini tidak hilang.'
              }
              onRetry={() => session.retry()}
            />
          )}
        </div>
      </Frame>
    )
  }

  return (
    <Frame>
      <p aria-live="polite" className="text-sm text-text-muted">
        Memuat ujian…
      </p>
    </Frame>
  )
}

/** The distraction-free exam screen of one attempt, and its result afterwards. */
export function ExamRunnerPage() {
  const { courseId = '', quizId = '', attemptId = '' } = useParams()
  // Keyed: a session belongs to one attempt.
  return <ExamRunner key={attemptId} courseId={courseId} quizId={quizId} attemptId={attemptId} />
}
