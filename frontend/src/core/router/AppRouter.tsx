import { lazy, Suspense } from 'react'
import { BrowserRouter, Navigate, Route, Routes } from 'react-router'
import { AppShell } from '../../components/layout/AppShell.tsx'
import { ADMIN_HUB_CAPABILITIES } from '../auth/index.ts'
import { useI18n } from '../i18n/index.ts'
import { ProtectedRoute } from './ProtectedRoute.tsx'
import { RequireAnyCapability, RequireCapability } from './RequireCapability.tsx'

const LandingPage = lazy(async () => {
  const module = await import('../../features/portal/LandingPage.tsx')
  return { default: module.LandingPage }
})

const LoginPage = lazy(async () => {
  const module = await import('../../features/iam/pages/LoginPage.tsx')
  return { default: module.LoginPage }
})

const DashboardPage = lazy(async () => {
  const module = await import('../../features/iam/pages/DashboardPage.tsx')
  return { default: module.DashboardPage }
})

const MyCoursesPage = lazy(async () => {
  const module = await import('../../features/courses/pages/MyCoursesPage.tsx')
  return { default: module.MyCoursesPage }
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

// Also on demand, and outside the app shell: an exam runs without distractions.
const ExamRunnerPage = lazy(async () => {
  const module = await import('../../features/quizzes/pages/ExamRunnerPage.tsx')
  return { default: module.ExamRunnerPage }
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

const GeneralSettingsPage = lazy(async () => {
  const module = await import('../../features/admin/pages/GeneralSettingsPage.tsx')
  return { default: module.GeneralSettingsPage }
})

const ThemeCustomizerPage = lazy(async () => {
  const module = await import('../../features/theme/pages/ThemeCustomizerPage.tsx')
  return { default: module.ThemeCustomizerPage }
})

const UsersPage = lazy(async () => {
  const module = await import('../../features/iam/pages/UsersPage.tsx')
  return { default: module.UsersPage }
})

const CategoriesPage = lazy(async () => {
  const module = await import('../../features/courses/pages/CategoriesPage.tsx')
  return { default: module.CategoriesPage }
})

const SystemHealthPage = lazy(async () => {
  const module = await import('../../features/admin/pages/SystemHealthPage.tsx')
  return { default: module.SystemHealthPage }
})

function WorkspaceFallback({ label }: { readonly label?: string }) {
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
      {label !== undefined && <p className="text-xs text-text-muted">{label}</p>}
    </div>
  )
}

function FullscreenFallback({ label }: { readonly label: string }) {
  return (
    <div
      role="status"
      aria-live="polite"
      className="flex min-h-svh items-center justify-center bg-bg px-6"
    >
      <p className="text-sm text-text-muted">{label}</p>
    </div>
  )
}

export function AppRouter() {
  const { t } = useI18n()

  return (
    <BrowserRouter>
      <Routes>
        <Route
          path="/login"
          element={
            <Suspense fallback={<FullscreenFallback label={t('common.restoringSession')} />}>
              <LoginPage />
            </Suspense>
          }
        />

        {/* Distraction-free exam runner stays outside AppShell */}
        <Route element={<ProtectedRoute />}>
          <Route
            path="/courses/:courseId/quizzes/:quizId/attempts/:attemptId"
            element={
              <Suspense fallback={<FullscreenFallback label={t('common.loadingExam')} />}>
                <ExamRunnerPage />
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
              <Suspense fallback={<WorkspaceFallback label={t('catalog.loading')} />}>
                <CourseCatalogPage />
              </Suspense>
            }
          />
          <Route
            path="/courses/:id"
            element={
              <Suspense fallback={<WorkspaceFallback label={t('course.loading')} />}>
                <CourseWorkspacePage />
              </Suspense>
            }
          />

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
                <Suspense fallback={<WorkspaceFallback label={t('myCourses.loading')} />}>
                  <MyCoursesPage />
                </Suspense>
              }
            />
            <Route
              path="/courses/:courseId/activities/:activityId"
              element={
                <Suspense fallback={<WorkspaceFallback label={t('common.loadingActivity')} />}>
                  <ActivityDetailPage />
                </Suspense>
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
              <Route
                path="general"
                element={
                  <RequireCapability capability="system:manage">
                    <Suspense fallback={<WorkspaceFallback />}>
                      <GeneralSettingsPage />
                    </Suspense>
                  </RequireCapability>
                }
              />
              <Route
                path="theme"
                element={
                  <RequireCapability capability="system:manage">
                    <Suspense fallback={<WorkspaceFallback label={t('common.loadingThemeStudio')} />}>
                      <ThemeCustomizerPage />
                    </Suspense>
                  </RequireCapability>
                }
              />
              <Route
                path="users"
                element={
                  <RequireCapability capability="user:read">
                    <Suspense fallback={<WorkspaceFallback />}>
                      <UsersPage />
                    </Suspense>
                  </RequireCapability>
                }
              />
              <Route
                path="categories"
                element={
                  <RequireCapability capability="category:manage">
                    <Suspense fallback={<WorkspaceFallback />}>
                      <CategoriesPage />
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
      </Routes>
    </BrowserRouter>
  )
}
