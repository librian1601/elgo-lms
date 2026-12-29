import { Radio } from 'lucide-react'
import { lazy, Suspense } from 'react'
import type { KeyboardEvent, ReactNode } from 'react'
import { Link, useSearchParams } from 'react-router'
import { buttonClassName, cn, StatusIndicator } from '../../../components/ui/index.ts'
import type { StatusTone } from '../../../components/ui/index.ts'
import { useI18n } from '../../../core/i18n/index.ts'
import { ExtensionSlot } from '../../../core/plugins/index.ts'
import type { ActivityHeaderSlots } from '../../activities/components/ActivityHeaderCard.tsx'
import {
  useCanGradeQuizzes,
  useCanManageQuizzes,
  useCanProctorQuizzes,
  useIsStudentOf,
} from '../../activities/hooks/useActivityPermissions.ts'
import { useNow } from '../../activities/hooks/useNow.ts'
import { ErrorNotice } from '../../courses/components/Feedback.tsx'
import { toFormError } from '../../courses/utils/format.ts'
import { useQuizQuery } from '../hooks/useQuizQueries.ts'
import type { QuizDetail } from '../types.ts'
import { isQuizTab, proctorQuizRoute } from '../utils/routes.ts'
import type { QuizTab } from '../utils/routes.ts'
import { QuizOverviewTab } from './QuizOverviewTab.tsx'
import { QuizQuestionsTab } from './QuizQuestionsTab.tsx'
import { QuizResultsTab } from './QuizResultsTab.tsx'
import { QuizSettingsTab } from './QuizSettingsTab.tsx'
import type { QuizWindow } from './QuizTakerPanel.tsx'

// Lazy-loaded so psychometric report & export UI never bloats the main bundle.
const QuizAnalysisTab = lazy(async () => {
  const module = await import('./QuizAnalysisTab.tsx')
  return { default: module.QuizAnalysisTab }
})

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

function QuizTabs({
  quizId,
  tabs,
  active,
  embedded = false,
}: {
  readonly quizId: string
  readonly tabs: readonly { readonly id: QuizTab; readonly label: string }[]
  readonly active: QuizTab
  readonly embedded?: boolean
}) {
  const { t } = useI18n()
  const [params] = useSearchParams()

  /** Keeps the other parameters, such as filters, that belong to no tab in particular. */
  const searchFor = (tab: QuizTab): string => {
    const next = new URLSearchParams()
    if (tab !== 'quiz') {
      next.set('tab', tab)
    }
    if (tab === 'results') {
      for (const key of ['status', 'group', 'page']) {
        const value = params.get(key)
        if (value !== null) {
          next.set(key, value)
        }
      }
    }
    const query = next.toString()
    return query === '' ? '' : `?${query}`
  }

  /** Supports Left/Right/Home/End focus movement across tab links in addition to Tab/Enter. */
  const handleKeyDown = (event: KeyboardEvent<HTMLElement>) => {
    const { key } = event
    if (key !== 'ArrowRight' && key !== 'ArrowLeft' && key !== 'Home' && key !== 'End') {
      return
    }
    const links = Array.from(event.currentTarget.querySelectorAll<HTMLAnchorElement>('a[href]'))
    if (links.length <= 1) {
      return
    }
    const focused = document.activeElement
    const currentIndex = links.findIndex((link) => link === focused)
    if (currentIndex < 0) {
      return
    }
    event.preventDefault()
    const isRtl = getComputedStyle(event.currentTarget).direction === 'rtl'
    let nextIndex = currentIndex
    if (key === 'Home') {
      nextIndex = 0
    } else if (key === 'End') {
      nextIndex = links.length - 1
    } else {
      const forward = isRtl ? key === 'ArrowLeft' : key === 'ArrowRight'
      nextIndex = (currentIndex + (forward ? 1 : -1) + links.length) % links.length
    }
    links[nextIndex]?.focus()
  }

  return (
    <nav
      aria-label={t('quiz.tabs.aria')}
      onKeyDown={handleKeyDown}
      className={cn(
        'flex gap-6 overflow-x-auto',
        !embedded && 'shadow-[inset_0_-1px_0_var(--color-border)]',
      )}
    >
      {tabs.map((tab) => (
        <Link
          key={tab.id}
          to={{ search: searchFor(tab.id) }}
          replace
          aria-current={active === tab.id ? 'page' : undefined}
          className={cn(
            'shrink-0 border-b-2 text-sm font-medium transition-colors',
            embedded ? 'py-3' : 'py-2.5',
            'focus-visible:outline-2 focus-visible:-outline-offset-2 focus-visible:outline-primary',
            active === tab.id
              ? 'border-primary text-foreground'
              : 'border-transparent text-text-muted hover:text-foreground',
          )}
        >
          {tab.label}
        </Link>
      ))}
      <ExtensionSlot name="quiz.tabs" context={{ quizId, activeTab: active }} className="contents" />
    </nav>
  )
}

export interface QuizViewProps {
  readonly quizId: string
  readonly courseId: string
  readonly categoryId: string | undefined
  readonly renderHeader?: (slots?: ActivityHeaderSlots) => ReactNode
}

/** A quiz's page: header with status, proctoring shortcut & tabs, then the active tab panel. */
export function QuizView({ quizId, courseId, categoryId, renderHeader }: QuizViewProps) {
  const { t, locale } = useI18n()
  const [params] = useSearchParams()
  const query = useQuizQuery(quizId)
  const canManage = useCanManageQuizzes(courseId, categoryId)
  const canGrade = useCanGradeQuizzes(courseId, categoryId)
  const canProctor = useCanProctorQuizzes(courseId, categoryId)
  const isStudent = useIsStudentOf(courseId)
  const now = useNow()
  const quiz = query.data

  if (quiz === undefined) {
    return (
      <div className="space-y-6">
        {renderHeader?.()}
        {query.isError ? (
          <ErrorNotice
            message={toFormError(query.error, undefined, undefined, locale).message}
            onRetry={() => void query.refetch()}
          />
        ) : (
          <p aria-live="polite" className="text-sm text-text-muted">
            {t('quiz.view.loading')}
          </p>
        )}
      </div>
    )
  }

  const opening = quizWindow(quiz, now)
  const status: { readonly label: string; readonly tone: StatusTone } =
    quiz.question_count === 0
      ? { label: t('quiz.view.statusEmpty'), tone: 'neutral' }
      : opening === 'upcoming'
        ? { label: t('quiz.view.statusUpcoming'), tone: 'neutral' }
        : opening === 'closed'
          ? { label: t('quiz.view.statusClosed'), tone: 'neutral' }
          : { label: t('quiz.view.statusOpen'), tone: 'success' }
  // Staff who are not also students have no attempts of their own.
  const showTaker = !canGrade || isStudent || quiz.my_attempts.length > 0
  // The author's fields come only with quiz:manage.
  const manages = canManage && quiz.questions !== undefined

  const tabs: { readonly id: QuizTab; readonly label: string }[] = [
    { id: 'quiz', label: t('quiz.tabs.quiz') },
    ...(manages ? [{ id: 'settings' as const, label: t('quiz.tabs.settings') }] : []),
    ...(manages ? [{ id: 'questions' as const, label: t('quiz.tabs.questions') }] : []),
    // The attempts and their figures are served to graders only.
    ...(canGrade ? [{ id: 'results' as const, label: t('quiz.tabs.results') }] : []),
    ...(canGrade || canManage
      ? [{ id: 'analysis' as const, label: t('quiz.tabs.analysis') }]
      : []),
  ]
  const requested = params.get('tab')
  // A tab the viewer may not open, or no tab at all, shows the quiz.
  const active: QuizTab =
    isQuizTab(requested) && tabs.some((tab) => tab.id === requested) ? requested : 'quiz'

  const headerAside = (
    <div className="flex flex-wrap items-center gap-3 sm:justify-end">
      <StatusIndicator label={status.label} tone={status.tone} />
      {canProctor && (
        <Link
          to={proctorQuizRoute(courseId, quiz.id)}
          className={buttonClassName('secondary', 'sm')}
        >
          <Radio className="h-4 w-4" aria-hidden="true" />
          <span>{t('quiz.view.liveProctoring')}</span>
        </Link>
      )}
    </div>
  )

  const headerFooter =
    tabs.length > 1 ? (
      <QuizTabs quizId={quiz.id} tabs={tabs} active={active} embedded={renderHeader !== undefined} />
    ) : undefined

  return (
    <div className="space-y-6">
      {renderHeader !== undefined ? (
        renderHeader({ aside: headerAside, footer: headerFooter })
      ) : (
        <>
          <div className="flex flex-wrap items-center justify-between gap-3">
            <StatusIndicator label={status.label} tone={status.tone} />
            {canProctor && (
              <Link
                to={proctorQuizRoute(courseId, quiz.id)}
                className={buttonClassName('secondary', 'sm')}
              >
                <Radio className="h-4 w-4" aria-hidden="true" />
                <span>{t('quiz.view.liveProctoring')}</span>
              </Link>
            )}
          </div>
          {headerFooter}
        </>
      )}

      <div>
        {active === 'quiz' && (
          <QuizOverviewTab
            quiz={quiz}
            courseId={courseId}
            opening={opening}
            status={status}
            now={now}
            canPreview={manages}
            showTaker={showTaker}
          />
        )}
        {active === 'settings' && (
          <QuizSettingsTab key={quiz.id} quiz={quiz} courseId={courseId} categoryId={categoryId} />
        )}
        {active === 'questions' && <QuizQuestionsTab quiz={quiz} courseId={courseId} />}
        {active === 'results' && <QuizResultsTab quiz={quiz} courseId={courseId} />}
        {active === 'analysis' && (
          <Suspense
            fallback={
              <p aria-live="polite" className="py-6 text-sm text-text-muted">
                {t('quiz.analysis.loading')}
              </p>
            }
          >
            <QuizAnalysisTab quiz={quiz} courseId={courseId} />
          </Suspense>
        )}
        <ExtensionSlot
          name="quiz.tabs.panel"
          context={{ quizId: quiz.id, courseId, activeTab: active }}
        />
      </div>
    </div>
  )
}
