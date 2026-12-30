import { lazy, Suspense } from 'react'
import { createBrowserRouter, createRoutesFromElements, Navigate, Outlet, Route } from 'react-router'
import { RouterProvider } from 'react-router/dom'
import { AppShell } from '../../components/layout/AppShell.tsx'
import { ADMIN_HUB_CAPABILITIES } from '../auth/index.ts'
import { useI18n } from '../i18n/index.ts'
import type { TranslationKey } from '../i18n/index.ts'
import { INSTALL_PATH, SetupModeGuard } from '../setup/index.ts'
import { ADMIN_NAV, sectionCapabilities } from '../../features/admin/navigation/adminNav.ts'
import {
  AUTH_SETTINGS_ROUTE,
  LEGAL_PAGES_ROUTE,
  SMTP_ROUTE,
} from '../../features/admin/utils/routes.ts'
import {
  ACCOUNT_PROFILE_ROUTE,
  CHANGE_PASSWORD_ROUTE,
  FORGOT_PASSWORD_ROUTE,
  IMPORT_USERS_ROUTE,
  OAUTH_CALLBACK_ROUTE,
  REGISTER_ROUTE,
  RESET_PASSWORD_ROUTE,
  VERIFY_EMAIL_ROUTE,
} from '../../features/iam/utils/routes.ts'
import {
  MY_CERTIFICATES_ROUTE,
  VERIFY_CERTIFICATE_CODE_ROUTE,
  VERIFY_CERTIFICATE_ROUTE,
} from '../../features/certificates/routes.ts'
import { PRIVACY_ROUTE, TERMS_ROUTE } from '../../features/legal/routes.ts'
import { HOMEPAGE_BUILDER_ROUTE } from '../../features/portal/utils/routes.ts'
import { CourseLocaleSync } from './CourseLocaleSync.tsx'
import { PasswordChangeGuard } from './PasswordChangeGuard.tsx'
import { ProtectedRoute } from './ProtectedRoute.tsx'
import { RequireAnyCapability, RequireCapability } from './RequireCapability.tsx'
import { RouteErrorPage } from './RouteErrorPage.tsx'

const InstallPage = lazy(async () => {
  const module = await import('../../features/installer/InstallPage.tsx')
  return { default: module.InstallPage }
})

const LandingPage = lazy(async () => {
  const module = await import('../../features/portal/LandingPage.tsx')
  return { default: module.LandingPage }
})

const LoginPage = lazy(async () => {
  const module = await import('../../features/iam/pages/LoginPage.tsx')
  return { default: module.LoginPage }
})

const RegisterPage = lazy(async () => {
  const module = await import('../../features/iam/pages/RegisterPage.tsx')
  return { default: module.RegisterPage }
})

const OAuthCallbackPage = lazy(async () => {
  const module = await import('../../features/iam/pages/OAuthCallbackPage.tsx')
  return { default: module.OAuthCallbackPage }
})

const VerifyEmailPage = lazy(async () => {
  const module = await import('../../features/iam/pages/VerifyEmailPage.tsx')
  return { default: module.VerifyEmailPage }
})

const ForgotPasswordPage = lazy(async () => {
  const module = await import('../../features/iam/pages/ForgotPasswordPage.tsx')
  return { default: module.ForgotPasswordPage }
})

const ResetPasswordPage = lazy(async () => {
  const module = await import('../../features/iam/pages/ResetPasswordPage.tsx')
  return { default: module.ResetPasswordPage }
})

const LegalPage = lazy(async () => {
  const module = await import('../../features/legal/pages/LegalPage.tsx')
  return { default: module.LegalPage }
})

const LegalPagesSettingsPage = lazy(async () => {
  const module = await import('../../features/legal/pages/LegalPagesSettingsPage.tsx')
  return { default: module.LegalPagesSettingsPage }
})

const ChangePasswordPage = lazy(async () => {
  const module = await import('../../features/iam/pages/ChangePasswordPage.tsx')
  return { default: module.ChangePasswordPage }
})

const AccountProfilePage = lazy(async () => {
  const module = await import('../../features/iam/pages/AccountProfilePage.tsx')
  return { default: module.AccountProfilePage }
})

const DashboardPage = lazy(async () => {
  const module = await import('../../features/iam/pages/DashboardPage.tsx')
  return { default: module.DashboardPage }
})

const MyCoursesPage = lazy(async () => {
  const module = await import('../../features/courses/pages/MyCoursesPage.tsx')
  return { default: module.MyCoursesPage }
})

const VerifyCertificatePage = lazy(async () => {
  const module = await import('../../features/certificates/pages/VerifyCertificatePage.tsx')
  return { default: module.VerifyCertificatePage }
})

const MyCertificatesPage = lazy(async () => {
  const module = await import('../../features/certificates/pages/MyCertificatesPage.tsx')
  return { default: module.MyCertificatesPage }
})

const CalendarPage = lazy(async () => {
  const module = await import('../../features/calendar/pages/CalendarPage.tsx')
  return { default: module.CalendarPage }
})

const NotificationsPage = lazy(async () => {
  const module = await import('../../features/notifications/pages/NotificationsPage.tsx')
  return { default: module.NotificationsPage }
})

const CourseCatalogPage = lazy(async () => {
  const module = await import('../../features/courses/pages/CourseCatalogPage.tsx')
  return { default: module.CourseCatalogPage }
})

const CourseWorkspacePage = lazy(async () => {
  const module = await import('../../features/courses/pages/CourseWorkspacePage.tsx')
  return { default: module.CourseWorkspacePage }
})

// Loaded on demand: only this screen needs the markdown parser and sanitizer.
const ActivityDetailPage = lazy(async () => {
  const module = await import('../../features/activities/pages/ActivityDetailPage.tsx')
  return { default: module.ActivityDetailPage }
})

// Form pages: each insert or update form has its own address, so nothing typed
// is lost to a stray click or Esc, and a reload lands back on the same form.
const CourseCreatePage = lazy(async () => {
  const module = await import('../../features/courses/pages/CourseCreatePage.tsx')
  return { default: module.CourseCreatePage }
})

const CourseSettingsPage = lazy(async () => {
  const module = await import('../../features/courses/pages/CourseSettingsPage.tsx')
  return { default: module.CourseSettingsPage }
})

const SectionFormPage = lazy(async () => {
  const module = await import('../../features/courses/pages/SectionFormPage.tsx')
  return { default: module.SectionFormPage }
})

const ParticipantAddPage = lazy(async () => {
  const module = await import('../../features/courses/pages/ParticipantAddPage.tsx')
  return { default: module.ParticipantAddPage }
})

const ParticipantEditPage = lazy(async () => {
  const module = await import('../../features/courses/pages/ParticipantEditPage.tsx')
  return { default: module.ParticipantEditPage }
})

// Course groups: loaded on demand, from the Participants tab.
const GroupsPage = lazy(async () => {
  const module = await import('../../features/courses/groups/pages/GroupsPage.tsx')
  return { default: module.GroupsPage }
})

const GroupFormPage = lazy(async () => {
  const module = await import('../../features/courses/groups/pages/GroupFormPage.tsx')
  return { default: module.GroupFormPage }
})

const GroupMembersPage = lazy(async () => {
  const module = await import('../../features/courses/groups/pages/GroupMembersPage.tsx')
  return { default: module.GroupMembersPage }
})

const ActivityCreatePage = lazy(async () => {
  const module = await import('../../features/activities/pages/ActivityCreatePage.tsx')
  return { default: module.ActivityCreatePage }
})

const ActivityEditPage = lazy(async () => {
  const module = await import('../../features/activities/pages/ActivityEditPage.tsx')
  return { default: module.ActivityEditPage }
})

const BookChapterFormPage = lazy(async () => {
  const module = await import('../../features/activities/pages/BookChapterFormPage.tsx')
  return { default: module.BookChapterFormPage }
})

const ForumThreadPage = lazy(async () => {
  const module = await import('../../features/activities/pages/ForumThreadPage.tsx')
  return { default: module.ForumThreadPage }
})

const ForumThreadFormPage = lazy(async () => {
  const module = await import('../../features/activities/pages/ForumThreadFormPage.tsx')
  return { default: module.ForumThreadFormPage }
})

const AttendanceSessionFormPage = lazy(async () => {
  const module = await import('../../features/activities/pages/AttendanceSessionFormPage.tsx')
  return { default: module.AttendanceSessionFormPage }
})

const AttendanceTakePage = lazy(async () => {
  const module = await import('../../features/activities/pages/AttendanceTakePage.tsx')
  return { default: module.AttendanceTakePage }
})

const FeedbackQuestionFormPage = lazy(async () => {
  const module = await import('../../features/activities/pages/FeedbackQuestionFormPage.tsx')
  return { default: module.FeedbackQuestionFormPage }
})

const GlossaryEntryFormPage = lazy(async () => {
  const module = await import('../../features/activities/pages/GlossaryEntryFormPage.tsx')
  return { default: module.GlossaryEntryFormPage }
})

const WikiPageFormPage = lazy(async () => {
  const module = await import('../../features/activities/pages/WikiPageFormPage.tsx')
  return { default: module.WikiPageFormPage }
})

const LessonPageFormPage = lazy(async () => {
  const module = await import('../../features/activities/pages/LessonPageFormPage.tsx')
  return { default: module.LessonPageFormPage }
})

const LessonPlayerPage = lazy(async () => {
  const module = await import('../../features/activities/pages/LessonPlayerPage.tsx')
  return { default: module.LessonPlayerPage }
})

const WorkshopSubmissionFormPage = lazy(async () => {
  const module = await import('../../features/activities/pages/WorkshopSubmissionFormPage.tsx')
  return { default: module.WorkshopSubmissionFormPage }
})

const WorkshopAssessmentPage = lazy(async () => {
  const module = await import('../../features/activities/pages/WorkshopAssessmentPage.tsx')
  return { default: module.WorkshopAssessmentPage }
})

const DatabaseEntryViewPage = lazy(async () => {
  const module = await import('../../features/activities/pages/DatabaseEntryViewPage.tsx')
  return { default: module.DatabaseEntryViewPage }
})

const DatabaseEntryFormPage = lazy(async () => {
  const module = await import('../../features/activities/pages/DatabaseEntryFormPage.tsx')
  return { default: module.DatabaseEntryFormPage }
})

const SubmissionGradePage = lazy(async () => {
  const module = await import('../../features/activities/pages/SubmissionGradePage.tsx')
  return { default: module.SubmissionGradePage }
})

const QuizEditPage = lazy(async () => {
  const module = await import('../../features/quizzes/pages/QuizEditPage.tsx')
  return { default: module.QuizEditPage }
})

const QuestionFormPage = lazy(async () => {
  const module = await import('../../features/quizzes/pages/QuestionFormPage.tsx')
  return { default: module.QuestionFormPage }
})

const QuestionCategoryFormPage = lazy(async () => {
  const module = await import('../../features/quizzes/pages/QuestionCategoryFormPage.tsx')
  return { default: module.QuestionCategoryFormPage }
})

const QuestionImportPage = lazy(async () => {
  const module = await import('../../features/quizzes/pages/QuestionImportPage.tsx')
  return { default: module.QuestionImportPage }
})

const QuestionExportPage = lazy(async () => {
  const module = await import('../../features/quizzes/pages/QuestionExportPage.tsx')
  return { default: module.QuestionExportPage }
})

const AttemptReviewPage = lazy(async () => {
  const module = await import('../../features/quizzes/pages/AttemptReviewPage.tsx')
  return { default: module.AttemptReviewPage }
})

const QuizProctoringPage = lazy(async () => {
  const module = await import('../../features/quizzes/proctoring/QuizProctoringPage.tsx')
  return { default: module.QuizProctoringPage }
})

const GradebookSettingsPage = lazy(async () => {
  const module = await import('../../features/gradebook/pages/GradebookSettingsPage.tsx')
  return { default: module.GradebookSettingsPage }
})

const GradebookEntryPage = lazy(async () => {
  const module = await import('../../features/gradebook/pages/GradebookEntryPage.tsx')
  return { default: module.GradebookEntryPage }
})

// Also on demand, and outside the app shell: an exam runs without distractions.
const ExamRunnerPage = lazy(async () => {
  const module = await import('../../features/quizzes/pages/ExamRunnerPage.tsx')
  return { default: module.ExamRunnerPage }
})

const QuestionPreviewPage = lazy(async () => {
  const module = await import('../../features/quizzes/pages/QuestionPreviewPage.tsx')
  return { default: module.QuestionPreviewPage }
})

// Site Administration Hub & sub-pages: loaded on demand for staff/administrators.
const AdminLayout = lazy(async () => {
  const module = await import('../../features/admin/layouts/AdminLayout.tsx')
  return { default: module.AdminLayout }
})

const AdminIndexPage = lazy(async () => {
  const module = await import('../../features/admin/pages/AdminIndexPage.tsx')
  return { default: module.AdminIndexPage }
})

const AdminSectionPage = lazy(async () => {
  const module = await import('../../features/admin/pages/AdminSectionPage.tsx')
  return { default: module.AdminSectionPage }
})

const AdminTabbedPage = lazy(async () => {
  const module = await import('../../features/admin/layouts/AdminTabbedPage.tsx')
  return { default: module.AdminTabbedPage }
})

const SmtpSettingsPage = lazy(async () => {
  const module = await import('../../features/admin/settings/SmtpSettingsPage.tsx')
  return { default: module.SmtpSettingsPage }
})

const AuthSettingsPage = lazy(async () => {
  const module = await import('../../features/admin/settings/AuthSettingsPage.tsx')
  return { default: module.AuthSettingsPage }
})

const GeneralSettingsPage = lazy(async () => {
  const module = await import('../../features/admin/pages/GeneralSettingsPage.tsx')
  return { default: module.GeneralSettingsPage }
})

const LanguagesPage = lazy(async () => {
  const module = await import('../../features/admin/languages/LanguagesPage.tsx')
  return { default: module.LanguagesPage }
})

const LanguageImportPage = lazy(async () => {
  const module = await import('../../features/admin/languages/LanguageImportPage.tsx')
  return { default: module.LanguageImportPage }
})

const TrashStoragePage = lazy(async () => {
  const module = await import('../../features/admin/trash/TrashStoragePage.tsx')
  return { default: module.TrashStoragePage }
})

const AuditLogsPage = lazy(async () => {
  const module = await import('../../features/admin/audit/AuditLogsPage.tsx')
  return { default: module.AuditLogsPage }
})

// The homepage builder brings @dnd-kit along; the home page itself never loads it.
const HomepageBuilderPage = lazy(async () => {
  const module = await import('../../features/homepage/builder/HomepageBuilderPage.tsx')
  return { default: module.HomepageBuilderPage }
})

const ThemeCustomizerPage = lazy(async () => {
  const module = await import('../../features/theme/pages/ThemeCustomizerPage.tsx')
  return { default: module.ThemeCustomizerPage }
})

const PortalAdminPage = lazy(async () => {
  const module = await import('../../features/portal/pages/PortalAdminPage.tsx')
  return { default: module.PortalAdminPage }
})

const PortalAnnouncementFormPage = lazy(async () => {
  const module = await import('../../features/portal/pages/PortalAnnouncementFormPage.tsx')
  return { default: module.PortalAnnouncementFormPage }
})

const PortalAgendaFormPage = lazy(async () => {
  const module = await import('../../features/portal/pages/PortalAgendaFormPage.tsx')
  return { default: module.PortalAgendaFormPage }
})

const UsersPage = lazy(async () => {
  const module = await import('../../features/iam/pages/UsersPage.tsx')
  return { default: module.UsersPage }
})

const UserCreatePage = lazy(async () => {
  const module = await import('../../features/iam/pages/UserCreatePage.tsx')
  return { default: module.UserCreatePage }
})

const UserImportPage = lazy(async () => {
  const module = await import('../../features/iam/pages/UserImportPage.tsx')
  return { default: module.UserImportPage }
})

const UserEditPage = lazy(async () => {
  const module = await import('../../features/iam/pages/UserEditPage.tsx')
  return { default: module.UserEditPage }
})

const UserRolesPage = lazy(async () => {
  const module = await import('../../features/iam/pages/UserRolesPage.tsx')
  return { default: module.UserRolesPage }
})

const CohortsPage = lazy(async () => {
  const module = await import('../../features/cohorts/pages/CohortsPage.tsx')
  return { default: module.CohortsPage }
})

const CohortFormPage = lazy(async () => {
  const module = await import('../../features/cohorts/pages/CohortFormPage.tsx')
  return { default: module.CohortFormPage }
})

const CohortMembersPage = lazy(async () => {
  const module = await import('../../features/cohorts/pages/CohortMembersPage.tsx')
  return { default: module.CohortMembersPage }
})

const CategoriesPage = lazy(async () => {
  const module = await import('../../features/courses/pages/CategoriesPage.tsx')
  return { default: module.CategoriesPage }
})

const CategoryFormPage = lazy(async () => {
  const module = await import('../../features/courses/pages/CategoryFormPage.tsx')
  return { default: module.CategoryFormPage }
})

const SystemHealthPage = lazy(async () => {
  const module = await import('../../features/admin/pages/SystemHealthPage.tsx')
  return { default: module.SystemHealthPage }
})

function WorkspaceFallback({ labelKey }: { readonly labelKey?: TranslationKey }) {
  const { t } = useI18n()
  return (
    <div
      role="status"
      aria-live="polite"
      className="space-y-6 py-4"
    >
      <div className="space-y-2.5">
        <div className="h-7 w-56 animate-pulse rounded-sm bg-surface-muted" />
        <div className="h-4 w-80 max-w-full animate-pulse rounded-sm bg-surface-muted" />
      </div>
      <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-3">
        <div className="h-36 animate-pulse rounded-md border border-border bg-surface shadow-card" />
        <div className="h-36 animate-pulse rounded-md border border-border bg-surface shadow-card" />
        <div className="hidden h-36 animate-pulse rounded-md border border-border bg-surface shadow-card lg:block" />
      </div>
      {labelKey !== undefined && <p className="text-xs text-text-muted">{t(labelKey)}</p>}
    </div>
  )
}

function FormFallback() {
  const { t } = useI18n()
  return (
    <div role="status" aria-live="polite" className="mx-auto w-full max-w-3xl space-y-6">
      <div className="space-y-3">
        <div className="h-4 w-48 animate-pulse rounded-sm bg-surface-muted" />
        <div className="h-8 w-72 max-w-full animate-pulse rounded-sm bg-surface-muted" />
      </div>
      <div className="h-80 animate-pulse rounded-md border border-border bg-surface shadow-card" />
      <p className="sr-only">{t('formPage.loading')}</p>
    </div>
  )
}

function FullscreenFallback({ labelKey }: { readonly labelKey: TranslationKey }) {
  const { t } = useI18n()
  return (
    <div
      role="status"
      aria-live="polite"
      className="flex min-h-svh items-center justify-center bg-bg px-6"
    >
      <p className="text-sm text-text-muted">{t(labelKey)}</p>
    </div>
  )
}

/*
 * A data router, so that form pages can hold any navigation away from unsaved
 * changes (useBlocker). It is created once; the providers it relies on (query
 * client, i18n, theme, auth) wrap it in App and need no route context.
 */
const router = createBrowserRouter(
  createRoutesFromElements(
    <Route errorElement={<RouteErrorPage />}>
      <Route element={<SetupModeGuard />}>
      {/* A session that must change its password is held at the change */}
      <Route element={<PasswordChangeGuard />}>
      {/* Syncs course.force_language across the shell and every course route */}
      <Route element={<CourseLocaleSync />}>
        <Route
          path={INSTALL_PATH}
          element={
            <Suspense fallback={<FullscreenFallback labelKey="install.checkingServer" />}>
              <InstallPage />
            </Suspense>
          }
        />

        <Route
          path="/login"
        element={
          <Suspense fallback={<FullscreenFallback labelKey="common.restoringSession" />}>
            <LoginPage />
          </Suspense>
        }
      />
      <Route
        path={REGISTER_ROUTE}
        element={
          <Suspense fallback={<FullscreenFallback labelKey="register.loading" />}>
            <RegisterPage />
          </Suspense>
        }
      />
      <Route
        path={VERIFY_EMAIL_ROUTE}
        element={
          <Suspense fallback={<FullscreenFallback labelKey="verify.checking" />}>
            <VerifyEmailPage />
          </Suspense>
        }
      />
      <Route
        path={FORGOT_PASSWORD_ROUTE}
        element={
          <Suspense fallback={<FullscreenFallback labelKey="auth.forgot.loading" />}>
            <ForgotPasswordPage />
          </Suspense>
        }
      />
      <Route
        path={RESET_PASSWORD_ROUTE}
        element={
          <Suspense fallback={<FullscreenFallback labelKey="auth.reset.loading" />}>
            <ResetPasswordPage />
          </Suspense>
        }
      />
      <Route
        path={OAUTH_CALLBACK_ROUTE}
        element={
          <Suspense fallback={<FullscreenFallback labelKey="oauth.completing" />}>
            <OAuthCallbackPage />
          </Suspense>
        }
      />

      {/* Distraction-free exam runner & exam-style question preview stay outside AppShell */}
      <Route element={<ProtectedRoute />}>
        <Route
          path="/courses/:courseId/quizzes/:quizId/attempts/:attemptId"
          element={
            <Suspense fallback={<FullscreenFallback labelKey="common.loadingExam" />}>
              <ExamRunnerPage />
            </Suspense>
          }
        />
        <Route
          path="/courses/:courseId/questions/:questionId/preview"
          element={
            <Suspense fallback={<FullscreenFallback labelKey="quiz.questionPreview.loading" />}>
              <QuestionPreviewPage />
            </Suspense>
          }
        />
        {/* Outside AppShell too: a session held here can open nothing else */}
        <Route
          path={CHANGE_PASSWORD_ROUTE}
          element={
            <Suspense fallback={<FullscreenFallback labelKey="common.restoringSession" />}>
              <ChangePasswordPage />
            </Suspense>
          }
        />
      </Route>

      {/* Unified Top Navigation Bar across Home, public catalog, workspace, and Site Admin Hub */}
      <Route element={<AppShell />}>
        <Route
          path="/"
          element={
            <Suspense fallback={<WorkspaceFallback />}>
              <LandingPage />
            </Suspense>
          }
        />
        <Route
          path="/courses"
          element={
            <Suspense fallback={<WorkspaceFallback labelKey="catalog.loading" />}>
              <CourseCatalogPage />
            </Suspense>
          }
        />
        <Route
          path="/courses/:id"
          element={
            <Suspense fallback={<WorkspaceFallback labelKey="course.loading" />}>
              <CourseWorkspacePage />
            </Suspense>
          }
        />
        <Route
          path={PRIVACY_ROUTE}
          element={
            <Suspense fallback={<WorkspaceFallback labelKey="legal.loading" />}>
              <LegalPage slug="privacy" />
            </Suspense>
          }
        />
        <Route
          path={TERMS_ROUTE}
          element={
            <Suspense fallback={<WorkspaceFallback labelKey="legal.loading" />}>
              <LegalPage slug="terms" />
            </Suspense>
          }
        />
        {[VERIFY_CERTIFICATE_ROUTE, VERIFY_CERTIFICATE_CODE_ROUTE].map((path) => (
          <Route
            key={path}
            path={path}
            element={
              <Suspense fallback={<WorkspaceFallback labelKey="certificates.loading" />}>
                <VerifyCertificatePage />
              </Suspense>
            }
          />
        ))}

        <Route element={<ProtectedRoute />}>
          <Route
            path="/dashboard"
            element={
              <Suspense fallback={<WorkspaceFallback />}>
                <DashboardPage />
              </Suspense>
            }
          />
          <Route
            path="/my-courses"
            element={
              <Suspense fallback={<WorkspaceFallback labelKey="myCourses.loading" />}>
                <MyCoursesPage />
              </Suspense>
            }
          />
          <Route
            path={MY_CERTIFICATES_ROUTE}
            element={
              <Suspense fallback={<WorkspaceFallback labelKey="certificates.loading" />}>
                <MyCertificatesPage />
              </Suspense>
            }
          />
          <Route
            path="/calendar"
            element={
              <Suspense fallback={<WorkspaceFallback labelKey="calendar.loading" />}>
                <CalendarPage />
              </Suspense>
            }
          />
          <Route
            path="/notifications"
            element={
              <Suspense fallback={<WorkspaceFallback labelKey="notifications.loading" />}>
                <NotificationsPage />
              </Suspense>
            }
          />
          <Route
            path={ACCOUNT_PROFILE_ROUTE}
            element={
              <Suspense fallback={<FormFallback />}>
                <AccountProfilePage />
              </Suspense>
            }
          />
          <Route
            path="/courses/:courseId/activities/:activityId"
            element={
              <Suspense fallback={<WorkspaceFallback labelKey="common.loadingActivity" />}>
                <ActivityDetailPage />
              </Suspense>
            }
          />

          {/* Dedicated form pages: permission is checked on each page against the course */}
          <Route
            path="/courses/new"
            element={
              <Suspense fallback={<FormFallback />}>
                <CourseCreatePage />
              </Suspense>
            }
          />
          <Route
            path="/courses/:courseId/settings"
            element={
              <Suspense fallback={<FormFallback />}>
                <CourseSettingsPage />
              </Suspense>
            }
          />
          <Route
            path="/courses/:courseId/sections/new"
            element={
              <Suspense fallback={<FormFallback />}>
                <SectionFormPage />
              </Suspense>
            }
          />
          <Route
            path="/courses/:courseId/sections/:sectionId/edit"
            element={
              <Suspense fallback={<FormFallback />}>
                <SectionFormPage />
              </Suspense>
            }
          />
          <Route
            path="/courses/:courseId/participants/new"
            element={
              <Suspense fallback={<FormFallback />}>
                <ParticipantAddPage />
              </Suspense>
            }
          />
          <Route
            path="/courses/:courseId/participants/:userId/edit"
            element={
              <Suspense fallback={<FormFallback />}>
                <ParticipantEditPage />
              </Suspense>
            }
          />
          <Route
            path="/courses/:courseId/groups"
            element={
              <Suspense fallback={<FormFallback />}>
                <GroupsPage />
              </Suspense>
            }
          />
          <Route
            path="/courses/:courseId/groups/new"
            element={
              <Suspense fallback={<FormFallback />}>
                <GroupFormPage />
              </Suspense>
            }
          />
          <Route
            path="/courses/:courseId/groups/:groupId/edit"
            element={
              <Suspense fallback={<FormFallback />}>
                <GroupFormPage />
              </Suspense>
            }
          />
          <Route
            path="/courses/:courseId/groups/:groupId/members"
            element={
              <Suspense fallback={<FormFallback />}>
                <GroupMembersPage />
              </Suspense>
            }
          />
          <Route
            path="/courses/:courseId/sections/:sectionId/activities/new"
            element={
              <Suspense fallback={<FormFallback />}>
                <ActivityCreatePage />
              </Suspense>
            }
          />
          <Route
            path="/courses/:courseId/activities/:activityId/edit"
            element={
              <Suspense fallback={<FormFallback />}>
                <ActivityEditPage />
              </Suspense>
            }
          />
          <Route
            path="/courses/:courseId/activities/:activityId/chapters/new"
            element={
              <Suspense fallback={<FormFallback />}>
                <BookChapterFormPage />
              </Suspense>
            }
          />
          <Route
            path="/courses/:courseId/activities/:activityId/chapters/:chapterId/edit"
            element={
              <Suspense fallback={<FormFallback />}>
                <BookChapterFormPage />
              </Suspense>
            }
          />
          <Route
            path="/courses/:courseId/activities/:activityId/threads/new"
            element={
              <Suspense fallback={<FormFallback />}>
                <ForumThreadFormPage />
              </Suspense>
            }
          />
          <Route
            path="/courses/:courseId/activities/:activityId/threads/:threadId"
            element={
              <Suspense fallback={<WorkspaceFallback labelKey="activity.forum.loadingThread" />}>
                <ForumThreadPage />
              </Suspense>
            }
          />
          <Route
            path="/courses/:courseId/activities/:activityId/threads/:threadId/edit"
            element={
              <Suspense fallback={<FormFallback />}>
                <ForumThreadFormPage />
              </Suspense>
            }
          />
          <Route
            path="/courses/:courseId/activities/:activityId/attendance/sessions/new"
            element={
              <Suspense fallback={<FormFallback />}>
                <AttendanceSessionFormPage />
              </Suspense>
            }
          />
          <Route
            path="/courses/:courseId/activities/:activityId/attendance/sessions/:sessionId/edit"
            element={
              <Suspense fallback={<FormFallback />}>
                <AttendanceSessionFormPage />
              </Suspense>
            }
          />
          <Route
            path="/courses/:courseId/activities/:activityId/attendance/sessions/:sessionId/take"
            element={
              <Suspense fallback={<FormFallback />}>
                <AttendanceTakePage />
              </Suspense>
            }
          />
          <Route
            path="/courses/:courseId/activities/:activityId/questions/new"
            element={
              <Suspense fallback={<FormFallback />}>
                <FeedbackQuestionFormPage />
              </Suspense>
            }
          />
          <Route
            path="/courses/:courseId/activities/:activityId/questions/:questionId/edit"
            element={
              <Suspense fallback={<FormFallback />}>
                <FeedbackQuestionFormPage />
              </Suspense>
            }
          />
          <Route
            path="/courses/:courseId/activities/:activityId/entries/new"
            element={
              <Suspense fallback={<FormFallback />}>
                <GlossaryEntryFormPage />
              </Suspense>
            }
          />
          <Route
            path="/courses/:courseId/activities/:activityId/entries/:entryId/edit"
            element={
              <Suspense fallback={<FormFallback />}>
                <GlossaryEntryFormPage />
              </Suspense>
            }
          />
          <Route
            path="/courses/:courseId/activities/:activityId/wiki/pages/new"
            element={
              <Suspense fallback={<FormFallback />}>
                <WikiPageFormPage />
              </Suspense>
            }
          />
          <Route
            path="/courses/:courseId/activities/:activityId/wiki/pages/:pageId/edit"
            element={
              <Suspense fallback={<FormFallback />}>
                <WikiPageFormPage />
              </Suspense>
            }
          />
          <Route
            path="/courses/:courseId/activities/:activityId/lesson/pages/new"
            element={
              <Suspense fallback={<FormFallback />}>
                <LessonPageFormPage />
              </Suspense>
            }
          />
          <Route
            path="/courses/:courseId/activities/:activityId/lesson/pages/:pageId/edit"
            element={
              <Suspense fallback={<FormFallback />}>
                <LessonPageFormPage />
              </Suspense>
            }
          />
          <Route
            path="/courses/:courseId/activities/:activityId/lesson/attempts/:attemptId"
            element={
              <Suspense fallback={<FormFallback />}>
                <LessonPlayerPage />
              </Suspense>
            }
          />
          <Route
            path="/courses/:courseId/activities/:activityId/workshop/submission"
            element={
              <Suspense fallback={<FormFallback />}>
                <WorkshopSubmissionFormPage />
              </Suspense>
            }
          />
          <Route
            path="/courses/:courseId/activities/:activityId/workshop/assessments/:assessmentId"
            element={
              <Suspense fallback={<FormFallback />}>
                <WorkshopAssessmentPage />
              </Suspense>
            }
          />
          <Route
            path="/courses/:courseId/activities/:activityId/database/entries/new"
            element={
              <Suspense fallback={<FormFallback />}>
                <DatabaseEntryFormPage />
              </Suspense>
            }
          />
          <Route
            path="/courses/:courseId/activities/:activityId/database/entries/:entryId"
            element={
              <Suspense fallback={<WorkspaceFallback labelKey="activity.database.loadingEntry" />}>
                <DatabaseEntryViewPage />
              </Suspense>
            }
          />
          <Route
            path="/courses/:courseId/activities/:activityId/database/entries/:entryId/edit"
            element={
              <Suspense fallback={<FormFallback />}>
                <DatabaseEntryFormPage />
              </Suspense>
            }
          />
          <Route
            path="/courses/:courseId/activities/:activityId/submissions/:submissionId"
            element={
              <Suspense fallback={<FormFallback />}>
                <SubmissionGradePage />
              </Suspense>
            }
          />
          <Route
            path="/courses/:courseId/quizzes/:quizId/edit"
            element={
              <Suspense fallback={<FormFallback />}>
                <QuizEditPage />
              </Suspense>
            }
          />
          <Route
            path="/courses/:courseId/questions/new"
            element={
              <Suspense fallback={<FormFallback />}>
                <QuestionFormPage />
              </Suspense>
            }
          />
          <Route
            path="/courses/:courseId/questions/:questionId/edit"
            element={
              <Suspense fallback={<FormFallback />}>
                <QuestionFormPage />
              </Suspense>
            }
          />
          <Route
            path="/courses/:courseId/questions/import"
            element={
              <Suspense fallback={<FormFallback />}>
                <QuestionImportPage />
              </Suspense>
            }
          />
          <Route
            path="/courses/:courseId/questions/export"
            element={
              <Suspense fallback={<FormFallback />}>
                <QuestionExportPage />
              </Suspense>
            }
          />
          <Route
            path="/courses/:courseId/question-categories/new"
            element={
              <Suspense fallback={<FormFallback />}>
                <QuestionCategoryFormPage />
              </Suspense>
            }
          />
          <Route
            path="/courses/:courseId/question-categories/:categoryId/edit"
            element={
              <Suspense fallback={<FormFallback />}>
                <QuestionCategoryFormPage />
              </Suspense>
            }
          />
          {/* Inside the shell, unlike the exam runner one level up */}
          <Route
            path="/courses/:courseId/quizzes/:quizId/attempts/:attemptId/review"
            element={
              <Suspense fallback={<FormFallback />}>
                <AttemptReviewPage />
              </Suspense>
            }
          />
          <Route
            path="/courses/:courseId/quizzes/:quizId/proctor"
            element={
              <Suspense fallback={<WorkspaceFallback labelKey="quiz.proctor.loading" />}>
                <QuizProctoringPage />
              </Suspense>
            }
          />
          <Route
            path="/courses/:courseId/gradebook/settings"
            element={
              <Suspense fallback={<FormFallback />}>
                <GradebookSettingsPage />
              </Suspense>
            }
          />
          <Route
            path="/courses/:courseId/gradebook/entries/:itemId/:studentId"
            element={
              <Suspense fallback={<FormFallback />}>
                <GradebookEntryPage />
              </Suspense>
            }
          />

          {/* Part of Site Administration, but without its sidebar: it needs the width */}
          <Route
            path={HOMEPAGE_BUILDER_ROUTE}
            element={
              <RequireCapability capability="system:manage">
                <Suspense
                  fallback={
                    <div className="px-5 py-4 sm:px-8">
                      <WorkspaceFallback labelKey="homepage.builder.loading" />
                    </div>
                  }
                >
                  <HomepageBuilderPage />
                </Suspense>
              </RequireCapability>
            }
          />

          {/* Site Administration Hub with Contextual Sidebar */}
          <Route
            path="/admin"
            element={
              <Suspense fallback={<WorkspaceFallback />}>
                <AdminLayout />
              </Suspense>
            }
          >
            <Route
              index
              element={
                <Suspense fallback={<WorkspaceFallback />}>
                  <AdminIndexPage />
                </Suspense>
              }
            />
            {/* The sidebar's sections, each a landing page that lists its pages */}
            {ADMIN_NAV.map((section) => (
              <Route
                key={section.id}
                path={section.path}
                element={
                  <RequireAnyCapability capabilities={sectionCapabilities(section)}>
                    <Suspense fallback={<WorkspaceFallback />}>
                      <AdminSectionPage sectionId={section.id} />
                    </Suspense>
                  </RequireAnyCapability>
                }
              />
            ))}
            {/* General & Language: one page in two tabs */}
            <Route
              element={
                <RequireCapability capability="system:manage">
                  <Suspense fallback={<WorkspaceFallback />}>
                    <AdminTabbedPage />
                  </Suspense>
                </RequireCapability>
              }
            >
              <Route
                path="general/language"
                element={
                  <Suspense fallback={<WorkspaceFallback />}>
                    <GeneralSettingsPage />
                  </Suspense>
                }
              />
              <Route
                path="languages"
                element={
                  <Suspense fallback={<WorkspaceFallback labelKey="admin.languages.loading" />}>
                    <LanguagesPage />
                  </Suspense>
                }
              />
            </Route>
            <Route
              path="languages/import"
              element={
                <RequireCapability capability="system:manage">
                  <Suspense fallback={<FormFallback />}>
                    <LanguageImportPage />
                  </Suspense>
                </RequireCapability>
              }
            />
            <Route
              path={SMTP_ROUTE}
              element={
                <RequireCapability capability="system:manage">
                  <Suspense fallback={<WorkspaceFallback labelKey="admin.smtp.loading" />}>
                    <SmtpSettingsPage />
                  </Suspense>
                </RequireCapability>
              }
            />
            <Route
              path={LEGAL_PAGES_ROUTE}
              element={
                <RequireCapability capability="system:manage">
                  <Suspense fallback={<WorkspaceFallback labelKey="admin.legal.loading" />}>
                    <LegalPagesSettingsPage />
                  </Suspense>
                </RequireCapability>
              }
            />
            <Route
              path={AUTH_SETTINGS_ROUTE}
              element={
                <RequireCapability capability="system:manage">
                  <Suspense fallback={<WorkspaceFallback labelKey="admin.auth.loading" />}>
                    <AuthSettingsPage />
                  </Suspense>
                </RequireCapability>
              }
            />
            <Route
              path="theme"
              element={
                <RequireCapability capability="system:manage">
                  <Suspense fallback={<WorkspaceFallback labelKey="common.loadingThemeStudio" />}>
                    <ThemeCustomizerPage />
                  </Suspense>
                </RequireCapability>
              }
            />
            <Route
              path="portal"
              element={
                <RequireCapability capability="system:manage">
                  <Outlet />
                </RequireCapability>
              }
            >
              <Route
                index
                element={
                  <Suspense fallback={<WorkspaceFallback />}>
                    <PortalAdminPage />
                  </Suspense>
                }
              />
              <Route
                path="announcements/new"
                element={
                  <Suspense fallback={<FormFallback />}>
                    <PortalAnnouncementFormPage />
                  </Suspense>
                }
              />
              <Route
                path="announcements/:announcementId/edit"
                element={
                  <Suspense fallback={<FormFallback />}>
                    <PortalAnnouncementFormPage />
                  </Suspense>
                }
              />
              <Route
                path="agenda/new"
                element={
                  <Suspense fallback={<FormFallback />}>
                    <PortalAgendaFormPage />
                  </Suspense>
                }
              />
              <Route
                path="agenda/:agendaId/edit"
                element={
                  <Suspense fallback={<FormFallback />}>
                    <PortalAgendaFormPage />
                  </Suspense>
                }
              />
            </Route>
            {/* The forms keep the capability their dialogs had: the list's, then their own */}
            <Route
              path="users"
              element={
                <RequireCapability capability="user:read">
                  <Outlet />
                </RequireCapability>
              }
            >
              <Route
                index
                element={
                  <Suspense fallback={<WorkspaceFallback />}>
                    <UsersPage />
                  </Suspense>
                }
              />
              <Route
                path="new"
                element={
                  <RequireCapability capability="user:manage">
                    <Suspense fallback={<FormFallback />}>
                      <UserCreatePage />
                    </Suspense>
                  </RequireCapability>
                }
              />
              <Route
                path="import"
                element={
                  <RequireCapability capability="user:manage">
                    <Suspense fallback={<FormFallback />}>
                      <UserImportPage />
                    </Suspense>
                  </RequireCapability>
                }
              />
              <Route path="upload" element={<Navigate to={IMPORT_USERS_ROUTE} replace />} />
              <Route
                path=":userId/edit"
                element={
                  <RequireCapability capability="user:manage">
                    <Suspense fallback={<FormFallback />}>
                      <UserEditPage />
                    </Suspense>
                  </RequireCapability>
                }
              />
              <Route
                path=":userId/roles"
                element={
                  <RequireCapability capability="role:assign">
                    <Suspense fallback={<FormFallback />}>
                      <UserRolesPage />
                    </Suspense>
                  </RequireCapability>
                }
              />
            </Route>
            <Route
              path="cohorts"
              element={
                <RequireAnyCapability capabilities={['cohort:view', 'cohort:manage']}>
                  <Outlet />
                </RequireAnyCapability>
              }
            >
              <Route
                index
                element={
                  <Suspense fallback={<WorkspaceFallback />}>
                    <CohortsPage />
                  </Suspense>
                }
              />
              <Route
                path="new"
                element={
                  <RequireCapability capability="cohort:manage">
                    <Suspense fallback={<FormFallback />}>
                      <CohortFormPage />
                    </Suspense>
                  </RequireCapability>
                }
              />
              <Route
                path=":cohortId/edit"
                element={
                  <RequireCapability capability="cohort:manage">
                    <Suspense fallback={<FormFallback />}>
                      <CohortFormPage />
                    </Suspense>
                  </RequireCapability>
                }
              />
              <Route
                path=":cohortId/members"
                element={
                  <Suspense fallback={<WorkspaceFallback />}>
                    <CohortMembersPage />
                  </Suspense>
                }
              />
            </Route>
            <Route
              path="categories"
              element={
                <RequireCapability capability="category:manage">
                  <Outlet />
                </RequireCapability>
              }
            >
              <Route
                index
                element={
                  <Suspense fallback={<WorkspaceFallback />}>
                    <CategoriesPage />
                  </Suspense>
                }
              />
              <Route
                path="new"
                element={
                  <Suspense fallback={<FormFallback />}>
                    <CategoryFormPage />
                  </Suspense>
                }
              />
              <Route
                path=":categoryId/edit"
                element={
                  <Suspense fallback={<FormFallback />}>
                    <CategoryFormPage />
                  </Suspense>
                }
              />
            </Route>
            <Route
              path="trash"
              element={
                <RequireCapability capability="system:manage">
                  <Suspense fallback={<WorkspaceFallback labelKey="admin.trash.loading" />}>
                    <TrashStoragePage />
                  </Suspense>
                </RequireCapability>
              }
            />
            <Route
              path="audit-logs"
              element={
                <RequireCapability capability="system:manage">
                  <Suspense fallback={<WorkspaceFallback labelKey="admin.audit.loading" />}>
                    <AuditLogsPage />
                  </Suspense>
                </RequireCapability>
              }
            />
            <Route
              path="system"
              element={
                <RequireAnyCapability capabilities={ADMIN_HUB_CAPABILITIES}>
                  <Suspense fallback={<WorkspaceFallback />}>
                    <SystemHealthPage />
                  </Suspense>
                </RequireAnyCapability>
              }
            />
          </Route>
        </Route>
      </Route>

        <Route path="*" element={<Navigate to="/" replace />} />
      </Route>
      </Route>
      </Route>
    </Route>,
  ),
)

export function AppRouter() {
  return <RouterProvider router={router} />
}
