import { lazy, Suspense } from 'react'
import { Route, Routes } from 'react-router'
import { PublicLayout } from '../layouts/PublicLayout'
import { DashboardLayout } from '../layouts/DashboardLayout'
import { GuestOnlyRoute, ProtectedRoute } from './guards'
import { PageSpinner } from '../components/ui/Spinner'
import LandingPage from '../pages/LandingPage'
import { LoginPage, RegisterPage } from '../pages/AuthPages'
import NotFoundPage from '../pages/NotFoundPage'

// Pages that pull in Recharts are split into separate chunks.
const PublicStatsPage = lazy(() => import('../pages/PublicStatsPage'))
const DashboardPage = lazy(() => import('../pages/DashboardPage'))
const LinksPage = lazy(() => import('../pages/LinksPage'))
const LinkDetailPage = lazy(() => import('../pages/LinkDetailPage'))
const AnalyticsPage = lazy(() => import('../pages/AnalyticsPage'))
const SettingsPage = lazy(() => import('../pages/SettingsPage'))

export function AppRoutes() {
  return (
    <Suspense fallback={<PageSpinner />}>
      <Routes>
        <Route element={<PublicLayout />}>
          <Route index element={<LandingPage />} />
          <Route path="stats/:code" element={<PublicStatsPage />} />
          <Route element={<GuestOnlyRoute />}>
            <Route path="login" element={<LoginPage />} />
            <Route path="register" element={<RegisterPage />} />
          </Route>
          <Route path="*" element={<NotFoundPage />} />
        </Route>

        <Route path="dashboard" element={<ProtectedRoute />}>
          <Route element={<DashboardLayout />}>
            <Route index element={<DashboardPage />} />
            <Route path="links" element={<LinksPage />} />
            <Route path="links/:id" element={<LinkDetailPage />} />
            <Route path="analytics" element={<AnalyticsPage />} />
            <Route path="settings" element={<SettingsPage />} />
          </Route>
        </Route>
      </Routes>
    </Suspense>
  )
}
