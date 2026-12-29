import { ArrowLeft, LogIn, Pencil } from 'lucide-react'
import { lazy, Suspense, useEffect, useMemo } from 'react'
import { Link, useLocation, useParams, useSearchParams } from 'react-router'
import { ApiError } from '../../../api/types.ts'
import { SafeContent } from '../../../components/ui/SafeContent.tsx'
import { StatusIndicator, buttonClassName } from '../../../components/ui/index.ts'
import type { StatusTone } from '../../../components/ui/index.ts'
import { useAuthStore, useHasCapability } from '../../../core/auth/index.ts'
import { useEditMode, useRegisterCourseEditContext } from '../../../core/editmode/index.ts'
import { useI18n } from '../../../core/i18n/index.ts'
import { ExtensionSlot } from '../../../core/plugins/index.ts'
import {
  useCanEditGrades,
  useCanManageActivities,
  useCanManageQuizzes,
  useCanViewAllGrades,
  useIsStudentOf,
} from '../../activities/hooks/useActivityPermissions.ts'
import { useMyCourseCertificateQuery } from '../../certificates/hooks/useCertificateQueries.ts'
import { CourseActions } from '../components/CourseActions.tsx'
import { CourseCover } from '../components/CourseCover.tsx'
import { ErrorNotice } from '../components/Feedback.tsx'
import { ParticipantsPanel } from '../components/ParticipantsPanel.tsx'
import { SectionsPanel } from '../components/SectionsPanel.tsx'
import { SelfEnrolPanel } from '../components/SelfEnrolPanel.tsx'
import { WorkspaceTabs } from '../components/WorkspaceTabs.tsx'
import { GroupsSubNav, LearnerGroupsPanel } from '../groups/components/GroupsSubNav.tsx'
import { showsGroupsToLearners } from '../groups/utils.ts'
import { useCourseIndexSidebar } from '../hooks/useCourseIndexSidebar.tsx'
import { useCanDeleteCourse, useCanEditCourse } from '../hooks/useCoursePermissions.ts'
import { useCategoriesQuery, useCourseQuery } from '../hooks/useCourseQueries.ts'
import { PARTICIPANTS_PAGE_SIZE, useEnrollmentsQuery } from '../hooks/useEnrollmentQueries.ts'
import type { CourseDetail, CourseStatus } from '../types.ts'
import { buildCategoryTree } from '../utils/categoryTree.ts'
import { looksLikeHtml } from '../utils/courseDraft.ts'
import { formatDate, toFormError } from '../utils/format.ts'
import { recordLastCourse } from '../utils/lastCourse.ts'

const FIRST_PARTICIPANTS_PAGE = { limit: PARTICIPANTS_PAGE_SIZE, offset: 0 }

const STATUS_TONES: Readonly<Record<CourseStatus, StatusTone>> = {
  draft: 'warning',
  published: 'success',
  archived: 'neutral',
}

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

// Loaded on demand: only course staff with activity:manage open the completion matrix.
const CompletionReportPanel = lazy(async () => {
  const module = await import('../../completion/components/CompletionReportPanel.tsx')
  return { default: module.CompletionReportPanel }
})

// Loaded on demand; the template editor inside it is a further chunk.
const CertificatesPanel = lazy(async () => {
  const module = await import('../../certificates/components/CertificatesPanel.tsx')
  return { default: module.CertificatesPanel }
})

function BackToCatalog() {
  const { t } = useI18n()
  return (
    <Link to="/courses" className={buttonClassName('ghost', 'sm', '-ms-2.5')}>
      <ArrowLeft className="h-3.5 w-3.5" aria-hidden="true" />
      <span>{t('course.backToCatalog')}</span>
    </Link>
  )
}

function Unavailable({ error, onRetry }: { readonly error: Error; readonly onRetry: () => void }) {
  const { t, locale } = useI18n()
  const location = useLocation()
  const isSignedIn = useAuthStore((state) => state.status === 'authenticated')
  const status = error instanceof ApiError ? error.status : 0
  const missing = status === 403 || status === 404

  return (
    <div className="space-y-5">
      <BackToCatalog />
      {missing ? (
        <div className="space-y-3 rounded-md border border-border bg-surface p-6 shadow-card sm:p-8">
          <h1 className="font-display text-2xl font-medium text-foreground">
            {status === 403 ? t('course.forbiddenTitle') : t('course.notFoundTitle')}
          </h1>
          <p className="max-w-prose text-sm text-text-muted">
            {isSignedIn ? t('course.unavailableAuth') : t('course.unavailableGuest')}
          </p>
          {!isSignedIn && (
            <Link to="/login" state={{ from: location }} className={buttonClassName('primary')}>
              <LogIn className="h-4 w-4" aria-hidden="true" />
              <span>{t('nav.signIn')}</span>
            </Link>
          )}
        </div>
      ) : (
        <ErrorNotice message={toFormError(error, {}, {}, locale).message} onRetry={onRetry} />
      )}
    </div>
  )
}

function Workspace({ course }: { readonly course: CourseDetail }) {
  const { t, locale } = useI18n()
  const [params] = useSearchParams()
  const currentUserId = useAuthStore((state) => state.user?.id ?? null)
  const categoriesQuery = useCategoriesQuery(useHasCapability('category:manage'))
  const categories = useMemo(
    () => buildCategoryTree(categoriesQuery.data?.items ?? []),
    [categoriesQuery.data],
  )
  const category = categories.find((node) => node.category.id === course.category_id)

  // Register contextual Course Index in AppShell sidebar.
  useCourseIndexSidebar({ course })

  // Remember last opened course scoped strictly to the signed-in user.
  useEffect(() => {
    if (currentUserId === null) {
      return
    }
    recordLastCourse(currentUserId, { id: course.id, code: course.code, title: course.title })
  }, [course.code, course.id, course.title, currentUserId])

  // The server answers this only for people who may manage the course.
  const manageCheck = useEnrollmentsQuery(course.id, FIRST_PARTICIPANTS_PAGE)
  const canManage = manageCheck.isSuccess
  const categoryLineage = useMemo(
    () => category?.lineage ?? [course.category_id],
    [category?.lineage, course.category_id],
  )
  const canEditCourse = useCanEditCourse(course.id, categoryLineage)
  const canManageActivities = useCanManageActivities(course.id, course.category_id)
  const canManageQuizzes = useCanManageQuizzes(course.id, course.category_id)
  const canDelete = useCanDeleteCourse(course.id, categoryLineage)
  const canViewAllGrades = useCanViewAllGrades(course.id, course.category_id)
  const canEditGrades = useCanEditGrades(course.id, course.category_id)
  const isStudent = useIsStudentOf(course.id)
  const isParticipant = useAuthStore(
    (state) =>
      state.user?.roles.some(
        (role) => role.context_type === 'course' && role.context_id === course.id,
      ) ?? false,
  )
  // Participants who may not manage the course reach their groups from this tab.
  // Settled first, so that a manager never glimpses the learner view.
  const showLearnerGroups =
    !canManage &&
    !manageCheck.isLoading &&
    isParticipant &&
    showsGroupsToLearners(course.group_mode)
  const canViewGrades = canViewAllGrades || (course.show_grades && isStudent)
  const canManageCertificates = canEditCourse || canEditGrades
  // Students get the tab once they hold a certificate in this course.
  const ownCertificate = useMyCourseCertificateQuery(course.id, isStudent && !canManageCertificates)
  const hasCertificate = ownCertificate.data?.certificate !== undefined

  const hasCourseEditCapability =
    canManage || canEditCourse || canManageActivities || canManageQuizzes
  const courseEditContext = useMemo(
    () => ({
      courseId: course.id,
      createdBy: course.created_by,
      hasEditCapability: hasCourseEditCapability,
    }),
    [course.created_by, course.id, hasCourseEditCapability],
  )
  useRegisterCourseEditContext(courseEditContext)
  const { canEditHere, effectiveEditMode } = useEditMode()

  const tabs = [
    { id: 'sections', label: t('course.tabSections') },
    ...(canManageQuizzes ? [{ id: 'questions', label: t('course.tabQuestions') }] : []),
    ...(canViewGrades ? [{ id: 'grades', label: t('course.tabGrades') }] : []),
    ...(canManageActivities && course.completion_enabled
      ? [{ id: 'progress', label: t('course.tabProgress') }]
      : []),
    ...(canManageCertificates || hasCertificate
      ? [{ id: 'certificates', label: t('course.tabCertificates') }]
      : []),
    ...(canManage || showLearnerGroups
      ? [{ id: 'participants', label: t('course.tabParticipants') }]
      : []),
  ]
  const activeTab = params.get('tab') ?? 'sections'
  const statusLabel =
    course.status === 'published'
      ? t('myCourses.statusPublished')
      : course.status === 'archived'
        ? t('myCourses.statusArchived')
        : t('myCourses.statusDraft')

  const isOpenCourse =
    course.status === 'published' && course.visibility === 'public' && course.visible
  const scheduleLabel =
    course.start_date !== undefined && course.end_date !== undefined
      ? t('course.scheduleRange', {
          start: formatDate(course.start_date, locale),
          end: formatDate(course.end_date, locale),
        })
      : course.start_date !== undefined
        ? t('course.startsOn', { date: formatDate(course.start_date, locale) })
        : course.end_date !== undefined
          ? t('course.endsOn', { date: formatDate(course.end_date, locale) })
          : undefined

  return (
    <div className="space-y-6">
      <BackToCatalog />

      {/* Warm Studio Campus Course Banner Header Card */}
      <header className="overflow-hidden rounded-md border border-border bg-surface shadow-card">
        <CourseCover
          seed={`${course.id}:${course.category_id}:${course.code}`}
          code={course.code}
          imageUrl={course.image_url}
          isOpen={isOpenCourse}
          variant="banner"
        />
        <div className="space-y-4 p-6 sm:p-7">
          <div className="space-y-2">
            <h1 className="font-display text-2xl leading-tight font-medium tracking-tight break-words text-foreground sm:text-3xl">
              {course.title}
            </h1>
            <div className="flex flex-wrap items-center gap-x-4 gap-y-1 text-sm text-text-muted">
              {category !== undefined && (
                <span className="break-words">{category.category.name}</span>
              )}
              <StatusIndicator label={statusLabel} tone={STATUS_TONES[course.status]} />
              {!course.visible && (
                <StatusIndicator label={t('course.hiddenBadge')} tone="neutral" variant="quiet" />
              )}
              {canManage && (
                <span>
                  {course.visibility === 'public'
                    ? t('course.visibilityPublic')
                    : t('course.visibilityPrivate')}
                </span>
              )}
              {scheduleLabel !== undefined && <span>{scheduleLabel}</span>}
              {canManage && course.id_number !== undefined && course.id_number !== '' && (
                <span translate="no" className="font-mono text-xs tabular-nums">
                  {t('course.idNumberMeta', { id: course.id_number })}
                </span>
              )}
            </div>
            {course.summary !== '' && (
              <SafeContent
                content={course.summary}
                format={looksLikeHtml(course.summary) ? 'html' : 'markdown'}
                className="pt-1 text-sm leading-relaxed text-text-muted"
              />
            )}
            {course.tags.length > 0 && (
              <ul
                aria-label={t('course.tagsAria')}
                className="flex flex-wrap items-center gap-1.5 pt-1"
              >
                {course.tags.map((tag) => (
                  <li
                    key={tag}
                    className="rounded-sm bg-surface-muted px-2 py-0.5 text-xs text-text-muted"
                  >
                    {tag}
                  </li>
                ))}
              </ul>
            )}
          </div>
          {effectiveEditMode && (
            <div
              role="status"
              className="flex items-center gap-2 rounded-sm border border-border bg-accent-soft px-3 py-2 text-xs font-medium text-accent-foreground"
            >
              <Pencil className="h-3.5 w-3.5 shrink-0" aria-hidden="true" />
              <span>{t('editMode.courseBanner')}</span>
            </div>
          )}
          <CourseActions
            course={course}
            canEdit={canManage && effectiveEditMode}
            canDelete={canDelete && effectiveEditMode}
            categories={categories}
          />
        </div>
      </header>

      <SelfEnrolPanel course={course} />

      <WorkspaceTabs courseId={course.id} tabs={tabs} activeTab={activeTab} />

      <div className="pt-1">
        {activeTab === 'sections' ? (
          <SectionsPanel
            courseId={course.id}
            sections={course.sections}
            canEdit={canManage && effectiveEditMode}
            canManageActivities={canManageActivities && effectiveEditMode}
            canManageQuizzes={canManageQuizzes && effectiveEditMode}
            canEnableEditHint={canManage && canEditHere && !effectiveEditMode}
            completionEnabled={course.completion_enabled}
            showCompletionConditions={course.show_completion_conditions}
            isStaff={canManage || canManageActivities}
          />
        ) : activeTab === 'questions' && canManageQuizzes ? (
          <Suspense
            fallback={<p className="text-sm text-text-muted">{t('course.loadingQuestionBank')}</p>}
          >
            <QuestionBankPanel courseId={course.id} canEdit={canManageQuizzes && effectiveEditMode} />
          </Suspense>
        ) : activeTab === 'grades' && canViewGrades ? (
          <Suspense
            fallback={<p className="text-sm text-text-muted">{t('course.loadingGrades')}</p>}
          >
            <GradebookPanel
              courseId={course.id}
              courseCode={course.code}
              canViewAll={canViewAllGrades}
              canEdit={canEditGrades}
            />
          </Suspense>
        ) : activeTab === 'progress' && canManageActivities ? (
          <Suspense
            fallback={<p className="text-sm text-text-muted">{t('course.loadingProgress')}</p>}
          >
            <CompletionReportPanel courseId={course.id} />
          </Suspense>
        ) : activeTab === 'certificates' && (canManageCertificates || isStudent) ? (
          <Suspense
            fallback={<p className="text-sm text-text-muted">{t('course.loadingCertificates')}</p>}
          >
            <CertificatesPanel
              courseId={course.id}
              courseTitle={course.title}
              canManage={canManageCertificates}
              canEditTemplate={canEditCourse}
              canViewCompletion={canManageActivities && course.completion_enabled}
              completionEnabled={course.completion_enabled}
            />
          </Suspense>
        ) : activeTab === 'participants' && canManage ? (
          <div className="space-y-5">
            <GroupsSubNav courseId={course.id} showParticipants />
            <ParticipantsPanel
              courseId={course.id}
              canManageCohortSyncs={canEditHere ? effectiveEditMode : true}
              showCohortSyncEditHint={canEditHere && !effectiveEditMode}
            />
          </div>
        ) : activeTab === 'participants' && showLearnerGroups ? (
          <div className="space-y-5">
            <GroupsSubNav courseId={course.id} showParticipants={false} />
            <LearnerGroupsPanel courseId={course.id} />
          </div>
        ) : activeTab === 'participants' && manageCheck.isLoading ? (
          // Returning to ?tab=participants: wait for the check rather than flash "unavailable".
          <p aria-live="polite" className="text-sm text-text-muted">
            {t('course.participants.loading')}
          </p>
        ) : (
          <ExtensionSlot
            name="course.tabs.panel"
            context={{ courseId: course.id, activeTab }}
            fallback={<p className="text-sm text-text-muted">{t('course.tabUnavailable')}</p>}
          />
        )}
      </div>
    </div>
  )
}

export function CourseWorkspacePage() {
  const { t } = useI18n()
  const { id = '' } = useParams()
  const courseQuery = useCourseQuery(id)

  if (courseQuery.data !== undefined) {
    // Keyed so that dialogs and form state never carry over between courses.
    // `course.force_language` is synced globally for the course route by CourseLocaleSync.
    return <Workspace key={courseQuery.data.id} course={courseQuery.data} />
  }
  if (courseQuery.isError) {
    return <Unavailable error={courseQuery.error} onRetry={() => void courseQuery.refetch()} />
  }
  return (
    <p aria-live="polite" className="text-sm text-text-muted">
      {t('course.loading')}
    </p>
  )
}
