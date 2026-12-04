import { describe, expect, it } from 'vitest'
import { render, screen } from '@testing-library/react'
import { MemoryRouter, Route, Routes, useLocation } from 'react-router'
import { GuestOnlyRoute, ProtectedRoute } from './guards'
import { AuthContext } from '../context/auth-context'
import { makeAuth } from '../test/utils'
import type { AuthStatus } from '../context/auth-context'

function LoginProbe() {
  const location = useLocation()
  return <p>Login page (from {(location.state as { from?: string } | null)?.from ?? 'none'})</p>
}

function renderAt(path: string, status: AuthStatus) {
  return render(
    <MemoryRouter initialEntries={[path]}>
      <AuthContext.Provider value={makeAuth({ status, user: status === 'authenticated' ? makeAuth().user : null })}>
        <Routes>
          <Route path="/dashboard" element={<ProtectedRoute />}>
            <Route path="links" element={<p>Secret links</p>} />
          </Route>
          <Route element={<GuestOnlyRoute />}>
            <Route path="/login" element={<LoginProbe />} />
          </Route>
          <Route path="/dashboard" element={<p>Dashboard</p>} />
        </Routes>
      </AuthContext.Provider>
    </MemoryRouter>,
  )
}

describe('route guards', () => {
  it('redirects anonymous users to login and remembers where they were going', () => {
    renderAt('/dashboard/links?page=2', 'anonymous')
    expect(screen.getByText('Login page (from /dashboard/links?page=2)')).toBeInTheDocument()
    expect(screen.queryByText('Secret links')).not.toBeInTheDocument()
  })

  it('renders protected content for authenticated users', () => {
    renderAt('/dashboard/links', 'authenticated')
    expect(screen.getByText('Secret links')).toBeInTheDocument()
  })

  it('shows a spinner while the session is being restored', () => {
    renderAt('/dashboard/links', 'loading')
    expect(screen.getByRole('status')).toHaveTextContent('Checking your session')
    expect(screen.queryByText('Secret links')).not.toBeInTheDocument()
  })

  it('keeps signed-in users away from the login page', () => {
    renderAt('/login', 'authenticated')
    expect(screen.queryByText(/Login page/)).not.toBeInTheDocument()
  })
})
