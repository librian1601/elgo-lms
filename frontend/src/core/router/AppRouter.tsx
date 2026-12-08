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
          <Route element={<AppShell />}>
            <Route path="/dashboard" element={<DashboardPage />} />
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
          </Route>
        </Route>
        <Route path="*" element={<Navigate to="/" replace />} />
      </Routes>
    </BrowserRouter>
  )
}
