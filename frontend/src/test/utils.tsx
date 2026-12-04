import type { ReactElement } from 'react'
import { render } from '@testing-library/react'
import { MemoryRouter, Route, Routes } from 'react-router'
import { AxiosError, AxiosHeaders, type AxiosResponse } from 'axios'
import { vi } from 'vitest'
import { AuthContext, type AuthContextValue } from '../context/auth-context'
import { ToastProvider } from '../context/ToastProvider'
import type { ShortURL, User } from '../types'

export const testUser: User = {
  id: 'u-1',
  email: 'ada@example.com',
  name: 'Ada Lovelace',
  created_at: '2026-01-01T00:00:00Z',
  updated_at: '2026-01-01T00:00:00Z',
}

export function makeAuth(overrides: Partial<AuthContextValue> = {}): AuthContextValue {
  return {
    user: testUser,
    status: 'authenticated',
    login: vi.fn().mockResolvedValue(testUser),
    register: vi.fn().mockResolvedValue(testUser),
    logout: vi.fn().mockResolvedValue(undefined),
    setUser: vi.fn(),
    ...overrides,
  }
}

interface Options {
  route?: string
  path?: string
  auth?: AuthContextValue
  /** Extra routes rendered alongside, e.g. a /login target for redirects. */
  extraRoutes?: { path: string; element: ReactElement }[]
}

/** Renders `ui` inside router, toast and (fake) auth providers. */
export function renderWithProviders(ui: ReactElement, { route = '/', path = '*', auth = makeAuth(), extraRoutes = [] }: Options = {}) {
  return render(
    <MemoryRouter initialEntries={[route]}>
      <ToastProvider>
        <AuthContext.Provider value={auth}>
          <Routes>
            <Route path={path} element={ui} />
            {extraRoutes.map((r) => (
              <Route key={r.path} path={r.path} element={r.element} />
            ))}
          </Routes>
        </AuthContext.Provider>
      </ToastProvider>
    </MemoryRouter>,
  )
}

/** Builds an AxiosError shaped like the API's error envelope. */
export function apiError(status: number, message: string, fields?: Record<string, string>) {
  const response = {
    status,
    statusText: '',
    headers: {},
    config: { headers: new AxiosHeaders() },
    data: { error: { code: 'x', message, fields } },
  } as AxiosResponse
  return new AxiosError(message, String(status), response.config, undefined, response)
}

export function makeUrl(overrides: Partial<ShortURL> = {}): ShortURL {
  return {
    id: 'url-1',
    short_code: 'abc1234',
    short_url: 'http://localhost:8080/abc1234',
    original_url: 'https://example.com/a/very/long/path',
    title: '',
    is_custom: false,
    is_active: true,
    is_public_stats: false,
    expires_at: null,
    max_clicks: null,
    click_count: 12,
    last_clicked_at: null,
    status: 'active',
    created_at: '2026-12-01T10:00:00Z',
    updated_at: '2026-12-01T10:00:00Z',
    ...overrides,
  }
}
