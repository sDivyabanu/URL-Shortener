import { useCallback, useEffect, useMemo, useState, type ReactNode } from 'react'
import { AuthContext, type AuthContextValue, type AuthStatus } from './auth-context'
import { authService, type RegisterPayload } from '../services/authService'
import { setSessionExpiredHandler } from '../services/api'
import type { User } from '../types'

export function AuthProvider({ children }: { children: ReactNode }) {
  const [user, setUserState] = useState<User | null>(null)
  const [status, setStatus] = useState<AuthStatus>('loading')

  const setUser = useCallback((u: User) => {
    setUserState(u)
    setStatus('authenticated')
  }, [])

  // Restore the session from the HTTP-only refresh cookie on first load.
  useEffect(() => {
    let cancelled = false
    authService
      .restore()
      .then((u) => !cancelled && setUser(u))
      .catch(() => {
        if (!cancelled) {
          setUserState(null)
          setStatus('anonymous')
        }
      })
    return () => {
      cancelled = true
    }
  }, [setUser])

  // If a background refresh fails, drop to the anonymous state.
  useEffect(() => {
    setSessionExpiredHandler(() => {
      setUserState(null)
      setStatus('anonymous')
    })
    return () => setSessionExpiredHandler(null)
  }, [])

  const login = useCallback(
    async (email: string, password: string) => {
      const u = await authService.login(email, password)
      setUser(u)
      return u
    },
    [setUser],
  )

  const register = useCallback(
    async (payload: RegisterPayload) => {
      const u = await authService.register(payload)
      setUser(u)
      return u
    },
    [setUser],
  )

  const logout = useCallback(async () => {
    try {
      await authService.logout()
    } finally {
      setUserState(null)
      setStatus('anonymous')
    }
  }, [])

  const value = useMemo<AuthContextValue>(
    () => ({ user, status, login, register, logout, setUser }),
    [user, status, login, register, logout, setUser],
  )
  return <AuthContext.Provider value={value}>{children}</AuthContext.Provider>
}
