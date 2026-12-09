import { cn, StatusIndicator } from '../../../components/ui/index.ts'
import type { StatusTone } from '../../../components/ui/index.ts'
import { SafeContent } from '../../../components/ui/SafeContent.tsx'
import {
  useCanGradeQuizzes,
  useCanManageQuizzes,
  useIsStudentOf,
} from '../../activities/hooks/useActivityPermissions.ts'
import { useNow } from '../../activities/hooks/useNow.ts'
import { formatDateTime, formatScore } from '../../activities/utils/format.ts'
import { ErrorNotice } from '../../courses/components/Feedback.tsx'
import { toFormError } from '../../courses/utils/format.ts'
import { useQuizQuery } from '../hooks/useQuizQueries.ts'
import type { QuizDetail } from '../types.ts'
import { formatDuration, RESULTS_MODE_LABELS } from '../utils/format.ts'
import { QuizAttemptsPanel } from './QuizAttemptsPanel.tsx'
import { QuizQuestionsEditor } from './QuizQuestionsEditor.tsx'
import { QuizTakerPanel } from './QuizTakerPanel.tsx'
import type { QuizWindow } from './QuizTakerPanel.tsx'

/** The server's rule, for display: it decides again when an attempt starts. */
function quizWindow(quiz: QuizDetail, now: number): QuizWindow {
  if (quiz.open_at !== undefined && now < Date.parse(quiz.open_at)) {
    return 'upcoming'
  }
  if (quiz.close_at !== undefined && now >= Date.parse(quiz.close_at)) {
    return 'closed'
  }
  return 'open'
}

function windowStatus(
  quiz: QuizDetail,
  opening: QuizWindow,
): { readonly label: string; readonly tone: StatusTone } {
  if (quiz.question_count === 0) {
    return { label: 'Belum ada soal', tone: 'neutral' }
  }
  switch (opening) {
    case 'upcoming':
      return { label: 'Belum dibuka', tone: 'neutral' }
    case 'closed':
      return { label: 'Kuis sudah ditutup', tone: 'neutral' }
    case 'open':
      return { label: 'Kuis dibuka', tone: 'success' }
  }
}

function Fact({
  label,
  value,
  mono = false,
}: {
  readonly label: string
  readonly value: string
  readonly mono?: boolean
}) {
  return (
    <div>
      <dt className="text-xs text-text-muted">{label}</dt>
      <dd className={cn('text-sm text-foreground', mono && 'font-mono tabular-nums')}>{value}</dd>
    </div>
  )
}

function QuizFacts({ quiz }: { readonly quiz: QuizDetail }) {
  return (
    <dl className="grid gap-x-6 gap-y-3 border-y border-border py-4 sm:grid-cols-2 lg:grid-cols-3">
      <Fact
        label="Durasi"
        value={
          quiz.time_limit_seconds !== undefined
            ? formatDuration(quiz.time_limit_seconds)
            : 'Tanpa batas waktu'
        }
      />
      <Fact
        label="Soal"
        value={`${quiz.question_count} soal · ${formatScore(quiz.total_points)} poin`}
        mono
      />
      <Fact label="Nilai maksimal" value={formatScore(quiz.max_score)} mono />
      <Fact
        label="Dibuka"
        value={quiz.open_at !== undefined ? formatDateTime(quiz.open_at) : 'Kapan saja'}
        mono={quiz.open_at !== undefined}
      />
      <Fact
        label="Ditutup"
        value={quiz.close_at !== undefined ? formatDateTime(quiz.close_at) : 'Tanpa batas'}
        mono={quiz.close_at !== undefined}
      />
      <Fact
        label="Kesempatan"
        value={quiz.max_attempts === 1 ? '1 kali' : `${quiz.max_attempts} kali`}
      />
      <Fact label="Hasil untuk peserta" value={RESULTS_MODE_LABELS[quiz.show_results_mode]} />
    </dl>
  )
}

export interface QuizViewProps {
  readonly quizId: string
  readonly courseId: string
  readonly categoryId: string | undefined
}

/** A quiz's page: the facts, then what each viewer can do with it. */
export function QuizView({ quizId, courseId, categoryId }: QuizViewProps) {
  const query = useQuizQuery(quizId)
  const canManage = useCanManageQuizzes(courseId, categoryId)
  const canGrade = useCanGradeQuizzes(courseId, categoryId)
  const isStudent = useIsStudentOf(courseId)
  const now = useNow()
  const quiz = query.data

  if (quiz === undefined) {
    return query.isError ? (
      <ErrorNotice
        message={toFormError(query.error).message}
        onRetry={() => void query.refetch()}
      />
    ) : (
      <p aria-live="polite" className="text-sm text-text-muted">
        Memuat kuis…
      </p>
    )
  }

  const opening = quizWindow(quiz, now)
  const status = windowStatus(quiz, opening)
  // Staff who are not also students have no attempts of their own.
  const showTaker = !canGrade || isStudent || quiz.my_attempts.length > 0

  return (
    <div className="space-y-8">
      <div className="space-y-3">
        <StatusIndicator label={status.label} tone={status.tone} />
        <QuizFacts quiz={quiz} />
      </div>

      <section aria-labelledby="instructions-heading" className="space-y-3">
        <h2 id="instructions-heading" className="font-display text-xl font-semibold text-foreground">
          Petunjuk
        </h2>
        {quiz.instructions.trim() === '' ? (
          <p className="text-sm text-text-muted">Pengajar belum menulis petunjuk.</p>
        ) : (
          <SafeContent content={quiz.instructions} format="markdown" />
        )}
      </section>

      {showTaker && <QuizTakerPanel quiz={quiz} courseId={courseId} opening={opening} now={now} />}
      {canManage && quiz.questions !== undefined && (
        <QuizQuestionsEditor quiz={quiz} questions={quiz.questions} courseId={courseId} />
      )}
      {canGrade && <QuizAttemptsPanel quiz={quiz} />}
    </div>
  )
}
