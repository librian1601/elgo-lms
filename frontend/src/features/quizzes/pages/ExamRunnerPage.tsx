import { ArrowLeft, ChevronLeft, ChevronRight, Clock, Send, X } from 'lucide-react'
import { useCallback, useEffect, useMemo, useRef, useState } from 'react'
import type { ReactNode } from 'react'
import { Link, useBlocker, useParams, useSearchParams } from 'react-router'
import type { BlockerFunction } from 'react-router'
import { ApiError } from '../../../api/types.ts'
import { Button, buttonClassName, cn, StatusIndicator } from '../../../components/ui/index.ts'
import { SafeContent } from '../../../components/ui/SafeContent.tsx'
import { useI18n } from '../../../core/i18n/index.ts'
import { formatScore } from '../../activities/utils/format.ts'
import { ErrorNotice } from '../../courses/components/Feedback.tsx'
import { toFormError } from '../../courses/utils/format.ts'
import { AnswerControls } from '../components/exam/AnswerControls.tsx'
import { AttemptResultView } from '../components/exam/AttemptResultView.tsx'
import { ExamTimer } from '../components/exam/ExamTimer.tsx'
import { FlagToggle } from '../components/exam/FlagToggle.tsx'
import {
  FullscreenOverlay,
  FullscreenUnsupportedNotice,
} from '../components/exam/FullscreenGate.tsx'
import { LeaveBlockedDialog } from '../components/exam/LeaveBlockedDialog.tsx'
import { LockNotice } from '../components/exam/LockNotice.tsx'
import { NavigatorLegend, QuestionNavigator } from '../components/exam/QuestionNavigator.tsx'
import type { NavigatorItem } from '../components/exam/QuestionNavigator.tsx'
import { SubmitExamDialog } from '../components/exam/SubmitExamDialog.tsx'
import { PreviewBanner } from '../components/exam/PreviewBanner.tsx'
import { SyncStatus } from '../components/exam/SyncStatus.tsx'
import { useIsFullscreen } from '../hooks/useFullscreen.ts'
import { useQuizQuery } from '../hooks/useQuizQueries.ts'
import type { AnswerRecord } from '../offline/examDb.ts'
import type { ExamSession, ExamState } from '../offline/examSession.ts'
import { useExamSession } from '../offline/useExamSession.ts'
import type { Attempt, AttemptQuestion } from '../types.ts'
import { blocksExamExit, leavesExamPage } from '../utils/examExit.ts'
import { firstFlaggedIndex, flaggedNumbers } from '../utils/examFlags.ts'
import { getQuestionKindLabel, isAnswered } from '../utils/format.ts'
import {
  enterFullscreen,
  exitFullscreen,
  fullscreenGate,
  fullscreenSupported,
  isStrictExam,
} from '../utils/fullscreen.ts'
import { hasRichTextContent } from '../utils/questionCategories.ts'
import { sectionTitleOf } from '../utils/quizSections.ts'
import { attemptPage, attemptPages } from '../utils/quizSlots.ts'

const QUESTION_PARAM = 'soal'

function SkipLink() {
  const { t } = useI18n()
  return (
    <a
      href="#exam-main"
      className="sr-only focus:not-sr-only focus:fixed focus:top-3 focus:start-3 focus:z-50 focus:rounded-sm focus:bg-primary focus:px-3 focus:py-2 focus:text-sm focus:font-medium focus:text-primary-foreground"
    >
      {t('exam.skipToQuestion')}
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
  const { t } = useI18n()
  if (record === undefined) {
    return null
  }
  if (record.rejected !== undefined && record.seq > record.syncedSeq) {
    return (
      <p role="alert" className="text-sm text-danger">
        {t('exam.answerState.rejected')}
      </p>
    )
  }
  if (record.seq <= record.syncedSeq) {
    return isAnswered(record.answerPayload) ? (
      <StatusIndicator label={t('exam.answerState.synced')} tone="success" />
    ) : null
  }
  return (
    <StatusIndicator
      label={
        record.status === 'syncing'
          ? t('exam.answerState.syncing')
          : t('exam.answerState.pending')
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

interface QuestionCardProps {
  readonly session: ExamSession
  readonly question: AttemptQuestion
  readonly index: number
  readonly total: number
  readonly record: AnswerRecord | undefined
  readonly locked: boolean
  readonly flagged: boolean
  /** Shows the "ragu-ragu" toggle in the card, for pages of several questions. */
  readonly flagInCard: boolean
  /**
   * Off in an exam that mixes its sub-tests, and below a question of the same
   * sub-test, which names it already.
   */
  readonly showSection: boolean
  readonly headingRef?: (node: HTMLHeadingElement | null) => void
}

/** One question of the exam with its answer, and whether the answer is saved. */
function QuestionCard({
  session,
  question,
  index,
  total,
  record,
  locked,
  flagged,
  flagInCard,
  showSection,
  headingRef,
}: QuestionCardProps) {
  const { t, locale, formatNumber } = useI18n()
  const headingId = `question-heading-${index + 1}`
  const sectionTitle = showSection ? sectionTitleOf(question) : null
  const card = (
    <section
      id={`question-${index + 1}`}
      aria-labelledby={headingId}
      className="scroll-mt-40 space-y-6 rounded-md border border-border bg-surface p-6 shadow-card sm:p-8"
    >
      <header className="space-y-1.5 border-b border-border pb-4">
        <h2
          id={headingId}
          ref={headingRef}
          tabIndex={-1}
          className="font-display text-2xl font-medium text-foreground focus-visible:outline-2 focus-visible:outline-offset-4 focus-visible:outline-primary"
        >
          {t('quiz.questionNumber', { number: index + 1 })}{' '}
          <span className="text-lg font-normal text-text-muted">
            {t('exam.ofTotal', { total: formatNumber(total) })}
          </span>
        </h2>
        <p className="text-sm text-text-muted">
          {t('exam.questionMeta', {
            kind: getQuestionKindLabel(question.kind, locale),
            points: formatScore(question.points, locale),
          })}
        </p>
      </header>

      <SafeContent
        content={question.prompt}
        format="markdown"
        className="text-base leading-relaxed text-foreground"
      />

      <AnswerControls
        key={question.question_id}
        question={question}
        number={index + 1}
        answer={record?.answerPayload}
        disabled={locked}
        onChange={(answer) => session.setAnswer(question.question_id, answer)}
      />

      <div className="flex flex-wrap items-center justify-between gap-3 pt-1">
        <div className="min-h-5" aria-live="polite">
          <AnswerState record={record} />
        </div>
        {flagInCard && (
          <FlagToggle
            number={index + 1}
            flagged={flagged}
            disabled={locked}
            onToggle={() => session.toggleFlag(question.question_id)}
          />
        )}
      </div>
    </section>
  )
  return sectionTitle === null ? (
    card
  ) : (
    <div className="space-y-2">
      <p className="text-sm wrap-anywhere text-text-muted">
        {t('exam.sectionLabel', { title: sectionTitle })}
      </p>
      {card}
    </div>
  )
}

interface ActiveExamProps {
  readonly session: ExamSession
  readonly state: ExamState
  readonly attempt: Attempt
  readonly title: string | null
  readonly instructions: string | undefined
  readonly backTo: string
}

function ActiveExam({ session, state, attempt, title, instructions, backTo }: ActiveExamProps) {
  const { t, formatNumber } = useI18n()
  const [params, setParams] = useSearchParams()
  const headingRef = useRef<HTMLHeadingElement>(null)
  const [confirming, setConfirming] = useState(false)
  const questions = attempt.questions
  const total = questions.length
  // One list without the names of the sub-tests, which a grader's preview
  // still receives.
  const mixed = attempt.mix_sections

  const requested = Number(params.get(QUESTION_PARAM) ?? '1')
  const activeIndex =
    Number.isInteger(requested) && requested >= 1 && requested <= total ? requested - 1 : 0
  const question = questions[activeIndex]
  // A quiz on more than one page shows a page at a time; on one page, a
  // question at a time.
  const pages = useMemo(() => attemptPages(questions), [questions])
  const paged = pages.length > 1
  const currentPage = question === undefined ? 1 : attemptPage(question)
  const pageIndex = Math.max(0, pages.indexOf(currentPage))
  const onPage = questions.flatMap((item, index) =>
    attemptPage(item) === currentPage ? [{ item, index }] : [],
  )
  const headings = useRef(new Map<number, HTMLHeadingElement>())

  const items = useMemo<readonly NavigatorItem[]>(
    () =>
      questions.map((item) => ({
        questionId: item.question_id,
        mark: markOf(state.answers.get(item.question_id)),
        flagged: state.flagged.has(item.question_id),
        sectionId: item.section_id ?? null,
        sectionTitle: sectionTitleOf(item),
      })),
    [questions, state.answers, state.flagged],
  )
  const unsureNumbers = useMemo(
    () => flaggedNumbers(questions, state.flagged),
    [questions, state.flagged],
  )
  const unansweredNumbers = items.flatMap((item, index) =>
    item.mark === 'unanswered' ? [index + 1] : [],
  )
  const answered = total - unansweredNumbers.length
  const progressPct = total > 0 ? Math.round((answered / total) * 100) : 0
  const locked = state.lock !== null || state.submitting

  // A strict exam keeps the participant on the exam page and in fullscreen.
  // A teacher's preview is never locked in.
  const strict = isStrictExam(attempt)
  const fullscreen = useIsFullscreen()
  const [supported] = useState(() => fullscreenSupported())
  const [refused, setRefused] = useState(false)
  const gate = fullscreenGate({ strict, active: true, supported, fullscreen, refused })
  const covered = gate === 'required'
  const requestFullscreen = () => {
    // Called straight from the click: browsers grant fullscreen only to a gesture.
    void enterFullscreen().then((entered) => {
      if (!entered) {
        // Never lock a participant out for good: warn and let them go on.
        setRefused(true)
      }
    })
  }

  // Answers on this device but not on the server would wait for the next visit,
  // and a strict exam is not to be left while it runs.
  const guardLeave = state.unsynced > 0 || strict
  useEffect(() => {
    if (!guardLeave) {
      return
    }
    const warn = (event: BeforeUnloadEvent) => {
      event.preventDefault()
    }
    window.addEventListener('beforeunload', warn)
    return () => window.removeEventListener('beforeunload', warn)
  }, [guardLeave])

  /** Shows a question: on its page when paged, scrolled to unless it opens the page. */
  const goTo = (index: number, toTop = !paged) => {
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
      const heading = paged ? headings.current.get(index) : headingRef.current
      if (toTop) {
        window.scrollTo({ top: 0 })
        heading?.focus({ preventScroll: true })
      } else {
        document.getElementById(`question-${index + 1}`)?.scrollIntoView({ block: 'start' })
        heading?.focus({ preventScroll: true })
      }
    })
  }

  const goToPage = (page: number | undefined) => {
    const first = questions.findIndex((item) => attemptPage(item) === page)
    if (first >= 0) {
      goTo(first, true)
    }
  }

  const reviewFlagged = () => {
    setConfirming(false)
    const first = firstFlaggedIndex(questions, state.flagged)
    if (first >= 0) {
      goTo(first)
    }
  }

  const record = question === undefined ? undefined : state.answers.get(question.question_id)

  return (
    <div className="min-h-svh bg-bg text-foreground">
      {!covered && <SkipLink />}
      <header
        inert={covered}
        className="sticky top-0 z-20 border-b border-border bg-surface/95 backdrop-blur-xs"
      >
        <div className="mx-auto flex max-w-6xl items-center gap-3 px-4 py-2.5 sm:gap-6 sm:px-6">
          {!strict && (
            <Link
              to={backTo}
              aria-label={t('exam.exitAria')}
              title={t('exam.exitTitle')}
              className={buttonClassName('ghost', 'sm', '-ms-2 shrink-0 px-2')}
            >
              <ArrowLeft className="h-4 w-4" aria-hidden="true" />
            </Link>
          )}
          <div className="min-w-0 flex-1 space-y-0.5">
            <h1
              className="truncate font-display text-lg leading-snug font-medium text-foreground sm:text-xl"
              title={title ?? undefined}
            >
              {title ?? t('exam.defaultTitle')}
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
            <span className="sm:hidden">{t('exam.submitShort')}</span>
            <span className="hidden sm:inline">{t('exam.submitFull')}</span>
          </Button>
        </div>

        {/* Thin answered-questions progress bar */}
        <div
          role="progressbar"
          aria-valuenow={answered}
          aria-valuemin={0}
          aria-valuemax={total}
          aria-label={t('exam.progressAria', {
            answered: formatNumber(answered),
            total: formatNumber(total),
          })}
          className="h-1 w-full bg-surface-muted"
        >
          <div
            className={cn(
              'h-full transition-all duration-300',
              answered === total && total > 0 ? 'bg-primary' : 'bg-accent',
            )}
            style={{ width: `${progressPct}%` }}
          />
        </div>

        <nav
          aria-label={t('exam.navQuestionsAria')}
          className="border-t border-border px-4 sm:px-6 lg:hidden"
        >
          <QuestionNavigator
            layout="strip"
            mixed={mixed}
            items={items}
            activeIndex={activeIndex}
            onSelect={goTo}
          />
        </nav>
      </header>

      <main
        id="exam-main"
        inert={covered}
        className="mx-auto grid max-w-6xl gap-8 px-4 py-8 sm:px-6 lg:grid-cols-[minmax(0,1fr)_15.5rem] lg:py-10"
      >
        <div className="min-w-0 max-w-3xl space-y-6">
          {attempt.is_preview === true && (
            <PreviewBanner
              quizId={attempt.quiz_id}
              attemptId={attempt.id}
              backTo={backTo}
              strict={attempt.exam_mode === 'strict'}
            />
          )}
          {gate === 'unsupported' && <FullscreenUnsupportedNotice />}
          {state.lock !== null && <LockNotice reason={state.lock} />}
          {state.timeExtended !== null && state.lock === null && (
            <div
              role="status"
              aria-live="polite"
              className="flex items-start justify-between gap-3 border-s-2 border-accent bg-accent-soft px-4 py-3 text-sm text-accent-foreground"
            >
              <span className="flex items-start gap-2.5">
                <Clock className="mt-0.5 h-4 w-4 shrink-0" aria-hidden="true" />
                <span>
                  {t('exam.timeExtendedNotice', {
                    minutes: formatNumber(state.timeExtended.deltaMinutes),
                  })}
                </span>
              </span>
              <button
                type="button"
                aria-label={t('exam.timeExtendedDismissAria')}
                onClick={() => session.dismissTimeExtended()}
                className="shrink-0 rounded-sm p-1 text-accent-foreground/80 transition-colors hover:bg-surface/50 hover:text-accent-foreground focus-visible:outline-2 focus-visible:outline-primary"
              >
                <X className="h-4 w-4" aria-hidden="true" />
              </button>
            </div>
          )}
          {state.fromCache && (
            <p role="status" className="text-sm text-text-muted">
              {t('exam.fromCacheNotice')}
            </p>
          )}
          {!state.persistent && (
            <p className="border-s-2 border-warning bg-warning-soft px-4 py-3 text-sm text-warning-foreground">
              {t('exam.nonPersistentWarning')}
            </p>
          )}

          {instructions !== undefined && hasRichTextContent(instructions) && (
            <details className="rounded-md border border-border bg-surface px-5 py-3 shadow-card">
              <summary className="cursor-pointer text-sm font-medium text-foreground focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-primary">
                {t('exam.instructionsToggle')}
              </summary>
              <div className="mt-3 border-t border-border pt-3">
                <SafeContent content={instructions} format="markdown" className="text-sm" />
              </div>
            </details>
          )}

          {paged ? (
            <>
              <h2 className="text-sm font-medium text-text-muted tabular-nums">
                {t('exam.pageOf', {
                  page: formatNumber(pageIndex + 1),
                  total: formatNumber(pages.length),
                })}
              </h2>
              {onPage.map(({ item, index }, at) => (
                <QuestionCard
                  key={item.question_id}
                  session={session}
                  question={item}
                  index={index}
                  total={total}
                  record={state.answers.get(item.question_id)}
                  locked={locked}
                  flagged={state.flagged.has(item.question_id)}
                  flagInCard
                  showSection={!mixed && onPage[at - 1]?.item.section_id !== item.section_id}
                  headingRef={(node) => {
                    if (node === null) {
                      headings.current.delete(index)
                    } else {
                      headings.current.set(index, node)
                    }
                  }}
                />
              ))}
              <nav
                aria-label={t('exam.movePageAria')}
                className="flex items-center justify-between gap-3 pt-1"
              >
                <Button disabled={pageIndex === 0} onClick={() => goToPage(pages[pageIndex - 1])}>
                  <ChevronLeft className="h-4 w-4" aria-hidden="true" />
                  <span>{t('exam.previousPage')}</span>
                </Button>
                {pageIndex < pages.length - 1 ? (
                  <Button onClick={() => goToPage(pages[pageIndex + 1])}>
                    <span>{t('exam.nextPage')}</span>
                    <ChevronRight className="h-4 w-4" aria-hidden="true" />
                  </Button>
                ) : (
                  <Button variant="primary" disabled={locked} onClick={() => setConfirming(true)}>
                    {t('exam.finishAndSubmit')}
                  </Button>
                )}
              </nav>
            </>
          ) : (
            <>
              {question !== undefined && (
                <QuestionCard
                  session={session}
                  question={question}
                  index={activeIndex}
                  total={total}
                  record={record}
                  locked={locked}
                  flagged={state.flagged.has(question.question_id)}
                  flagInCard={false}
                  showSection={!mixed}
                  headingRef={(node) => {
                    headingRef.current = node
                  }}
                />
              )}

              <nav
                aria-label={t('exam.moveQuestionAria')}
                className="flex items-center justify-between gap-3 pt-1"
              >
                <Button disabled={activeIndex === 0} onClick={() => goTo(activeIndex - 1)}>
                  <ChevronLeft className="h-4 w-4" aria-hidden="true" />
                  <span className="sr-only sm:not-sr-only">{t('common.previous')}</span>
                </Button>
                {question !== undefined && (
                  <FlagToggle
                    number={activeIndex + 1}
                    flagged={state.flagged.has(question.question_id)}
                    disabled={locked}
                    onToggle={() => session.toggleFlag(question.question_id)}
                  />
                )}
                {activeIndex < total - 1 ? (
                  <Button onClick={() => goTo(activeIndex + 1)}>
                    <span className="sr-only sm:not-sr-only">{t('common.next')}</span>
                    <ChevronRight className="h-4 w-4" aria-hidden="true" />
                  </Button>
                ) : (
                  <Button variant="primary" disabled={locked} onClick={() => setConfirming(true)}>
                    <span className="sm:hidden">{t('exam.submitShort')}</span>
                    <span className="hidden sm:inline">{t('exam.finishAndSubmit')}</span>
                  </Button>
                )}
              </nav>
            </>
          )}
        </div>

        <aside aria-label={t('exam.sidebarAria')} className="hidden lg:block">
          <div className="sticky top-24 space-y-5 rounded-md border border-border bg-surface p-5 shadow-card">
            <div className="space-y-2">
              <div className="flex items-baseline justify-between gap-2 text-xs">
                <span className="font-medium text-foreground">
                  {t('exam.answeredCount', {
                    answered: formatNumber(answered),
                    total: formatNumber(total),
                  })}
                </span>
                <span className="font-mono text-text-muted tabular-nums">{progressPct}%</span>
              </div>
              <div aria-hidden="true" className="h-1.5 w-full overflow-hidden rounded-full bg-surface-muted">
                <div
                  className={cn(
                    'h-full rounded-full transition-all duration-300',
                    answered === total && total > 0 ? 'bg-primary' : 'bg-accent',
                  )}
                  style={{ width: `${progressPct}%` }}
                />
              </div>
            </div>
            <nav aria-label={t('exam.navQuestionsAria')}>
              <QuestionNavigator
                layout="grid"
                mixed={mixed}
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
          flaggedNumbers={unsureNumbers}
          unsynced={state.unsynced}
          rejected={state.rejected}
          online={state.online}
          onSubmit={() => session.submit()}
          onClose={() => setConfirming(false)}
          onReviewFlagged={reviewFlagged}
        />
      )}

      {covered && (
        <FullscreenOverlay
          onEnter={requestFullscreen}
          timer={<ExamTimer deadlineMs={state.deadlineMs} serverNow={session.serverNow} />}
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
  const { t, locale } = useI18n()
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

  // The exam is over: leave fullscreen, so the result and the way back are usable.
  useEffect(() => {
    if (state.phase === 'final') {
      void exitFullscreen()
    }
  }, [state.phase])

  // A participant's strict attempt holds every in-app way off the exam page
  // (Back, Alt+Left, a swipe back) until it is over. The only page-wide
  // blocker: the router supports one at a time.
  const holdExit = blocksExamExit({
    examMode: state.attempt?.exam_mode,
    status: state.attempt?.status,
    isPreview: state.attempt?.is_preview === true,
    locked: state.lock !== null,
  })
  const shouldBlock = useCallback<BlockerFunction>(
    ({ currentLocation, nextLocation }) => holdExit && leavesExamPage(currentLocation, nextLocation),
    [holdExit],
  )
  const blocker = useBlocker(shouldBlock)
  // Over while the notice is up: let the participant go next time they try.
  useEffect(() => {
    if (!holdExit && blocker.state === 'blocked') {
      blocker.reset()
    }
  }, [holdExit, blocker])
  const leaveNotice =
    blocker.state === 'blocked' ? <LeaveBlockedDialog onStay={() => blocker.reset?.()} /> : null

  const fallbackExamTitle = t('exam.defaultTitle')
  useEffect(() => {
    const previous = document.title
    document.title = `${title ?? fallbackExamTitle} · elgo-lms`
    return () => {
      document.title = previous
    }
  }, [title, fallbackExamTitle])

  if (state.phase === 'final' && state.attempt !== null) {
    return (
      <Frame>
        {state.attempt.is_preview === true && (
          <div className="mb-6">
            <PreviewBanner quizId={quizId} attemptId={attemptId} backTo={backTo} />
          </div>
        )}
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
      <>
        <ActiveExam
          session={session}
          state={state}
          attempt={state.attempt}
          title={title}
          instructions={quiz.data?.instructions}
          backTo={backTo}
        />
        {leaveNotice}
      </>
    )
  }

  if (state.phase === 'failed') {
    const status = state.loadError instanceof ApiError ? state.loadError.status : 0
    return (
      <Frame>
        <div className="space-y-5">
          <Link to={backTo} className={buttonClassName('ghost', 'sm', '-ms-2.5')}>
            <ArrowLeft className="h-3.5 w-3.5" aria-hidden="true" />
            <span>{t('exam.backToQuiz')}</span>
          </Link>
          {status === 403 || status === 404 ? (
            <div className="space-y-2 rounded-md border border-border bg-surface p-8 shadow-card">
              <h1 className="font-display text-2xl font-medium text-foreground">
                {t('exam.notFoundTitle')}
              </h1>
              <p className="max-w-prose text-sm text-text-muted">{t('exam.notFoundBody')}</p>
            </div>
          ) : (
            <ErrorNotice
              message={
                toFormError(state.loadError, undefined, undefined, locale).message +
                t('exam.offlineDataSafeSuffix')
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
        {t('exam.loading')}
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
