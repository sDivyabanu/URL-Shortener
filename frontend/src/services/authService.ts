import { api, refreshSession, tokenStore } from './api'
import type { AuthResponse, User } from '../types'

export interface RegisterPayload {
  name: string
  email: string
  password: string
}

export const authService = {
  async register(payload: RegisterPayload): Promise<User> {
    const { data } = await api.post<AuthResponse>('/auth/register', payload)
    tokenStore.set(data.access_token)
    return data.user
  },

  async login(email: string, password: string): Promise<User> {
    const { data } = await api.post<AuthResponse>('/auth/login', { email, password })
    tokenStore.set(data.access_token)
    return data.user
  },

  /** Restores a session from the refresh cookie (e.g. after a page reload). */
  async restore(): Promise<User> {
    const data = await refreshSession()
    return data.user
  },

  async logout(): Promise<void> {
    try {
      await api.post('/auth/logout')
    } finally {
      tokenStore.set(null)
    }
  },

  async me(): Promise<User> {
    const { data } = await api.get<{ user: User }>('/auth/me')
    return data.user
  },

  async updateProfile(name: string): Promise<User> {
    const { data } = await api.patch<{ user: User }>('/auth/me', { name })
    return data.user
  },

  async changePassword(currentPassword: string, newPassword: string): Promise<User> {
    const { data } = await api.put<AuthResponse>('/auth/password', {
      current_password: currentPassword,
      new_password: newPassword,
    })
    tokenStore.set(data.access_token)
    return data.user
  },
}
