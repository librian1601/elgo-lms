import { lazy, Suspense } from 'react'
import { BrowserRouter, Navigate, Route, Routes } from 'react-router'
import { AppShell } from '../../components/layout/AppShell.tsx'
import { CatalogLayout } from '../../components/layout/CatalogLayout.tsx'
import { CategoriesPage } from '../../features/courses/pages/CategoriesPage.tsx'
import { CourseCatalogPage } from '../../features/courses/pages/CourseCatalogPage.tsx'
import { CourseWorkspacePage } from '../../features/courses/pages/CourseWorkspacePage.tsx'
import { DashboardPage } from '../../features/iam/pages/DashboardPage.tsx'
import { LoginPage } from '../../features/iam/pages/LoginPage.tsx'
import { UsersPage } from '../../features/iam/pages/UsersPage.tsx'
import { LandingPage } from '../../features/portal/LandingPage.tsx'
import { ProtectedRoute } from './ProtectedRoute.tsx'
import { RequireCapability } from './RequireCapability.tsx'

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
  return (
    <BrowserRouter>
      <Routes>
        <Route path="/" element={<LandingPage />} />
        <Route path="/login" element={<LoginPage />} />
        <Route element={<CatalogLayout />}>
          <Route path="/courses" element={<CourseCatalogPage />} />
          <Route path="/courses/:id" element={<CourseWorkspacePage />} />
        </Route>
        <Route element={<ProtectedRoute />}>
          <Route
            path="/courses/:courseId/quizzes/:quizId/attempts/:attemptId"
            element={
              <Suspense
                fallback={
                  <div className="flex min-h-svh items-center justify-center bg-bg px-6">
                    <p className="text-sm text-text-muted">Menyiapkan ujian…</p>
                  </div>
                }
              >
                <ExamRunnerPage />
              </Suspense>
            }
          />
          <Route element={<AppShell />}>
            <Route path="/dashboard" element={<DashboardPage />} />
            <Route
              path="/courses/:courseId/activities/:activityId"
              element={
                <Suspense fallback={<p className="text-sm text-text-muted">Memuat materi…</p>}>
                  <ActivityDetailPage />
                </Suspense>
              }
            />
            <Route
              path="/admin/users"
              element={
                <RequireCapability capability="user:read">
                  <UsersPage />
                </RequireCapability>
              }
            />
            <Route
              path="/admin/categories"
              element={
                <RequireCapability capability="category:manage">
                  <CategoriesPage />
                </RequireCapability>
              }
            />
            <Route
              path="/admin/theme"
              element={
                <RequireCapability capability="system:manage">
                  <Suspense fallback={<p className="text-sm text-text-muted">Memuat studio tema…</p>}>
                    <ThemeCustomizerPage />
                  </Suspense>
                </RequireCapability>
              }
            />
          </Route>
        </Route>
        <Route path="*" element={<Navigate to="/" replace />} />
      </Routes>
    </BrowserRouter>
  )
}
