import { createContext } from 'react'
import type { User } from '../types'
import type { RegisterPayload } from '../services/authService'

export type AuthStatus = 'loading' | 'authenticated' | 'anonymous'

export interface AuthContextValue {
  user: User | null
  status: AuthStatus
  login: (email: string, password: string) => Promise<User>
  register: (payload: RegisterPayload) => Promise<User>
  logout: () => Promise<void>
  setUser: (u: User) => void
}

export const AuthContext = createContext<AuthContextValue | null>(null)
