import { lazy, Suspense } from 'react'
import { BrowserRouter, Navigate, Route, Routes } from 'react-router'
import { AppShell } from '../../components/layout/AppShell.tsx'
import { AdminLayout } from '../../features/admin/layouts/AdminLayout.tsx'
import { AdminIndexPage } from '../../features/admin/pages/AdminIndexPage.tsx'
import { GeneralSettingsPage } from '../../features/admin/pages/GeneralSettingsPage.tsx'
import { SystemHealthPage } from '../../features/admin/pages/SystemHealthPage.tsx'
import { CategoriesPage } from '../../features/courses/pages/CategoriesPage.tsx'
import { CourseCatalogPage } from '../../features/courses/pages/CourseCatalogPage.tsx'
import { CourseWorkspacePage } from '../../features/courses/pages/CourseWorkspacePage.tsx'
import { MyCoursesPage } from '../../features/courses/pages/MyCoursesPage.tsx'
import { DashboardPage } from '../../features/iam/pages/DashboardPage.tsx'
import { LoginPage } from '../../features/iam/pages/LoginPage.tsx'
import { UsersPage } from '../../features/iam/pages/UsersPage.tsx'
import { LandingPage } from '../../features/portal/LandingPage.tsx'
import { ADMIN_HUB_CAPABILITIES } from '../auth/index.ts'
import { useI18n } from '../i18n/index.ts'
import { ProtectedRoute } from './ProtectedRoute.tsx'
import { RequireAnyCapability, RequireCapability } from './RequireCapability.tsx'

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

// Admin theme customizer studio: loaded on demand for system administrators.
const ThemeCustomizerPage = lazy(async () => {
  const module = await import('../../features/theme/pages/ThemeCustomizerPage.tsx')
  return { default: module.ThemeCustomizerPage }
})

export function AppRouter() {
  const { t } = useI18n()

  return (
    <BrowserRouter>
      <Routes>
        <Route path="/login" element={<LoginPage />} />

        {/* Distraction-free exam runner stays outside AppShell */}
        <Route element={<ProtectedRoute />}>
          <Route
            path="/courses/:courseId/quizzes/:quizId/attempts/:attemptId"
            element={
              <Suspense
                fallback={
                  <div className="flex min-h-svh items-center justify-center bg-bg px-6">
                    <p className="text-sm text-text-muted">{t('common.loadingExam')}</p>
                  </div>
                }
              >
                <ExamRunnerPage />
              </Suspense>
            }
          />
        </Route>

        {/* Unified Top Navigation Bar across Home, public catalog, workspace, and Site Admin Hub */}
        <Route element={<AppShell />}>
          <Route path="/" element={<LandingPage />} />
          <Route path="/courses" element={<CourseCatalogPage />} />
          <Route path="/courses/:id" element={<CourseWorkspacePage />} />

          <Route element={<ProtectedRoute />}>
            <Route path="/dashboard" element={<DashboardPage />} />
            <Route path="/my-courses" element={<MyCoursesPage />} />
            <Route
              path="/courses/:courseId/activities/:activityId"
              element={
                <Suspense
                  fallback={<p className="text-sm text-text-muted">{t('common.loadingActivity')}</p>}
                >
                  <ActivityDetailPage />
                </Suspense>
              }
            />

            {/* Site Administration Hub with Contextual Sidebar */}
            <Route path="/admin" element={<AdminLayout />}>
              <Route index element={<AdminIndexPage />} />
              <Route
                path="general"
                element={
                  <RequireCapability capability="system:manage">
                    <GeneralSettingsPage />
                  </RequireCapability>
                }
              />
              <Route
                path="theme"
                element={
                  <RequireCapability capability="system:manage">
                    <Suspense
                      fallback={
                        <p className="text-sm text-text-muted">{t('common.loadingThemeStudio')}</p>
                      }
                    >
                      <ThemeCustomizerPage />
                    </Suspense>
                  </RequireCapability>
                }
              />
              <Route
                path="users"
                element={
                  <RequireCapability capability="user:read">
                    <UsersPage />
                  </RequireCapability>
                }
              />
              <Route
                path="categories"
                element={
                  <RequireCapability capability="category:manage">
                    <CategoriesPage />
                  </RequireCapability>
                }
              />
              <Route
                path="system"
                element={
                  <RequireAnyCapability capabilities={ADMIN_HUB_CAPABILITIES}>
                    <SystemHealthPage />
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
