import axios, { AxiosError, type InternalAxiosRequestConfig } from 'axios'
import type { AuthResponse } from '../types'

/**
 * Shared Axios client.
 *
 * - The access token lives only in memory (never localStorage) and is sent
 *   as a Bearer header.
 * - The refresh token is an HTTP-only cookie scoped to /api/v1/auth, so
 *   JavaScript can never read it.
 * - On a 401 the client refreshes once (concurrent requests share one
 *   refresh) and replays the original request.
 */
export const api = axios.create({
  baseURL: import.meta.env.VITE_API_BASE_URL ?? '/api/v1',
  withCredentials: true,
  timeout: 15_000,
  headers: { 'Content-Type': 'application/json' },
})

let accessToken: string | null = null
let onSessionExpired: (() => void) | null = null
let refreshing: Promise<AuthResponse> | null = null

export const tokenStore = {
  get: () => accessToken,
  set: (t: string | null) => {
    accessToken = t
  },
}

/** Registers a callback fired when the session cannot be refreshed. */
export function setSessionExpiredHandler(fn: (() => void) | null) {
  onSessionExpired = fn
}

/** Calls /auth/refresh, de-duplicating concurrent calls. */
export function refreshSession(): Promise<AuthResponse> {
  if (!refreshing) {
    refreshing = api
      .post<AuthResponse>('/auth/refresh', undefined, { skipAuthRefresh: true } as RetryConfig)
      .then((r) => {
        tokenStore.set(r.data.access_token)
        return r.data
      })
      .finally(() => {
        refreshing = null
      })
  }
  return refreshing
}

interface RetryConfig extends InternalAxiosRequestConfig {
  _retried?: boolean
  skipAuthRefresh?: boolean
}

api.interceptors.request.use((config) => {
  if (accessToken) config.headers.set('Authorization', `Bearer ${accessToken}`)
  return config
})

const AUTH_ENDPOINTS = ['/auth/login', '/auth/register', '/auth/refresh', '/auth/logout']

api.interceptors.response.use(
  (res) => res,
  async (error: AxiosError) => {
    const config = error.config as RetryConfig | undefined
    const isAuthEndpoint = AUTH_ENDPOINTS.some((p) => config?.url?.endsWith(p))
    if (error.response?.status !== 401 || !config || config._retried || config.skipAuthRefresh || isAuthEndpoint) {
      return Promise.reject(error)
    }
    config._retried = true
    try {
      await refreshSession()
      config.headers.set('Authorization', `Bearer ${accessToken}`)
      return api(config)
    } catch {
      tokenStore.set(null)
      onSessionExpired?.()
      return Promise.reject(error)
    }
  },
)
