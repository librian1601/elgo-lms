import { ArrowLeft, LogIn } from 'lucide-react'
import { lazy, Suspense, useMemo } from 'react'
import { Link, useLocation, useParams, useSearchParams } from 'react-router'
import { ApiError } from '../../../api/types.ts'
import { buttonClassName, StatusIndicator } from '../../../components/ui/index.ts'
import { useAuthStore, useHasCapability } from '../../../core/auth/index.ts'
import { ExtensionSlot } from '../../../core/plugins/index.ts'
import {
  useCanEditGrades,
  useCanManageActivities,
  useCanManageQuizzes,
  useCanViewAllGrades,
  useIsStudentOf,
} from '../../activities/hooks/useActivityPermissions.ts'
import { CourseActions } from '../components/CourseActions.tsx'
import { ErrorNotice } from '../components/Feedback.tsx'
import { ParticipantsPanel } from '../components/ParticipantsPanel.tsx'
import { SectionsPanel } from '../components/SectionsPanel.tsx'
import { SelfEnrolPanel } from '../components/SelfEnrolPanel.tsx'
import { WorkspaceTabs } from '../components/WorkspaceTabs.tsx'
import { useCategoriesQuery, useCourseQuery } from '../hooks/useCourseQueries.ts'
import { useCanDeleteCourse } from '../hooks/useCoursePermissions.ts'
import { PARTICIPANTS_PAGE_SIZE, useEnrollmentsQuery } from '../hooks/useEnrollmentQueries.ts'
import type { CourseDetail } from '../types.ts'
import { buildCategoryTree } from '../utils/categoryTree.ts'
import { COURSE_STATUS, toFormError, VISIBILITY_LABELS } from '../utils/format.ts'

const FIRST_PARTICIPANTS_PAGE = { limit: PARTICIPANTS_PAGE_SIZE, offset: 0 }

// Loaded on demand: it brings the content renderer, which most visits never need.
const QuestionBankPanel = lazy(async () => {
  const module = await import('../../quizzes/components/QuestionBankPanel.tsx')
  return { default: module.QuestionBankPanel }
})

// Loaded on demand as well: only teachers and enrolled students open it.
const GradebookPanel = lazy(async () => {
  const module = await import('../../gradebook/components/GradebookPanel.tsx')
  return { default: module.GradebookPanel }
})

function BackToCatalog() {
  return (
    <Link to="/courses" className={buttonClassName('ghost', 'sm', '-ml-2.5')}>
      <ArrowLeft className="h-3.5 w-3.5" aria-hidden="true" />
      <span>Katalog kelas</span>
    </Link>
  )
}

function Unavailable({ error, onRetry }: { readonly error: Error; readonly onRetry: () => void }) {
  const location = useLocation()
  const isSignedIn = useAuthStore((state) => state.status === 'authenticated')
  const status = error instanceof ApiError ? error.status : 0
  const missing = status === 403 || status === 404

  return (
    <div className="space-y-5">
      <BackToCatalog />
      {missing ? (
        <div className="space-y-3 border-y border-border py-8">
          <h1 className="font-display text-2xl font-medium text-foreground">
            {status === 403 ? 'Anda belum punya akses ke kelas ini' : 'Kelas tidak ditemukan'}
          </h1>
          <p className="max-w-prose text-sm text-text-muted">
            {isSignedIn
              ? 'Minta pengajar mendaftarkan Anda, atau pilih kelas lain di katalog.'
              : 'Kelas privat atau belum terbit hanya terlihat setelah Anda masuk dengan akun yang terdaftar.'}
          </p>
          {!isSignedIn && (
            <Link to="/login" state={{ from: location }} className={buttonClassName('primary')}>
              <LogIn className="h-4 w-4" aria-hidden="true" />
              <span>Masuk</span>
            </Link>
          )}
        </div>
      ) : (
        <ErrorNotice message={toFormError(error).message} onRetry={onRetry} />
      )}
    </div>
  )
}

function Workspace({ course }: { readonly course: CourseDetail }) {
  const [params] = useSearchParams()
  const categoriesQuery = useCategoriesQuery(useHasCapability('category:manage'))
  const categories = useMemo(
    () => buildCategoryTree(categoriesQuery.data?.items ?? []),
    [categoriesQuery.data],
  )
  const category = categories.find((node) => node.category.id === course.category_id)

  // The server answers this only for people who may manage the course.
  const canManage = useEnrollmentsQuery(course.id, FIRST_PARTICIPANTS_PAGE).isSuccess
  const canManageActivities = useCanManageActivities(course.id, course.category_id)
  const canManageQuizzes = useCanManageQuizzes(course.id, course.category_id)
  const canDelete = useCanDeleteCourse(course.id, category?.lineage ?? [course.category_id])
  const canViewAllGrades = useCanViewAllGrades(course.id, course.category_id)
  const canEditGrades = useCanEditGrades(course.id, course.category_id)
  const canViewGrades = useIsStudentOf(course.id) || canViewAllGrades

  const tabs = [
    { id: 'sections', label: 'Materi & Silabus' },
    ...(canManageQuizzes ? [{ id: 'questions', label: 'Bank Soal' }] : []),
    ...(canViewGrades ? [{ id: 'grades', label: 'Nilai' }] : []),
    ...(canManage ? [{ id: 'participants', label: 'Peserta' }] : []),
  ]
  const activeTab = params.get('tab') ?? 'sections'
  const status = COURSE_STATUS[course.status]

  return (
    <div className="space-y-6">
      <BackToCatalog />

      <header className="space-y-4">
        <div className="space-y-2">
          <p translate="no" className="font-mono text-sm text-text-muted tabular-nums">
            {course.code}
          </p>
          <h1 className="font-display text-3xl leading-tight font-medium tracking-tight break-words text-foreground">
            {course.title}
          </h1>
          <div className="flex flex-wrap items-center gap-x-5 gap-y-1 text-sm text-text-muted">
            {category !== undefined && <span className="break-words">{category.category.name}</span>}
            <StatusIndicator label={status.label} tone={status.tone} />
            {canManage && <span>{VISIBILITY_LABELS[course.visibility]}</span>}
          </div>
          {course.summary !== '' && (
            <p className="max-w-prose text-sm break-words whitespace-pre-line text-foreground">
              {course.summary}
            </p>
          )}
        </div>
        <CourseActions
          course={course}
          categories={categories}
          canEdit={canManage}
          canDelete={canDelete}
        />
      </header>

      <SelfEnrolPanel course={course} />

      <WorkspaceTabs courseId={course.id} tabs={tabs} activeTab={activeTab} />

      {activeTab === 'sections' ? (
        <SectionsPanel
          courseId={course.id}
          sections={course.sections}
          canEdit={canManage}
          canManageActivities={canManageActivities}
        />
      ) : activeTab === 'questions' && canManageQuizzes ? (
        <Suspense fallback={<p className="text-sm text-text-muted">Memuat bank soal…</p>}>
          <QuestionBankPanel courseId={course.id} />
        </Suspense>
      ) : activeTab === 'grades' && canViewGrades ? (
        <Suspense fallback={<p className="text-sm text-text-muted">Memuat nilai…</p>}>
          <GradebookPanel
            courseId={course.id}
            courseCode={course.code}
            canViewAll={canViewAllGrades}
            canEdit={canEditGrades}
          />
        </Suspense>
      ) : activeTab === 'participants' && canManage ? (
        <ParticipantsPanel courseId={course.id} />
      ) : (
        <ExtensionSlot
          name="course.tabs.panel"
          context={{ courseId: course.id, activeTab }}
          fallback={<p className="text-sm text-text-muted">Tab ini tidak tersedia.</p>}
        />
      )}
    </div>
  )
}

export function CourseWorkspacePage() {
  const { id = '' } = useParams()
  const courseQuery = useCourseQuery(id)

  if (courseQuery.data !== undefined) {
    // Keyed so that dialogs and form state never carry over between courses.
    return <Workspace key={courseQuery.data.id} course={courseQuery.data} />
  }
  if (courseQuery.isError) {
    return <Unavailable error={courseQuery.error} onRetry={() => void courseQuery.refetch()} />
  }
  return (
    <p aria-live="polite" className="text-sm text-text-muted">
      Memuat kelas…
    </p>
  )
}
