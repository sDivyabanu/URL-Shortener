import { api } from './api'
import type { CreateURLInput, ListParams, Page, ShortURL, UpdateURLInput } from '../types'

const apiBase = (import.meta.env.VITE_API_BASE_URL ?? '/api/v1') as string

export const urlService = {
  async create(input: CreateURLInput): Promise<ShortURL> {
    const { data } = await api.post<ShortURL>('/urls', input)
    return data
  },

  async list(params: ListParams): Promise<Page<ShortURL>> {
    const query = Object.fromEntries(Object.entries(params).filter(([, v]) => v !== undefined && v !== ''))
    const { data } = await api.get<Page<ShortURL>>('/urls', { params: query })
    return data
  },

  async get(id: string): Promise<ShortURL> {
    const { data } = await api.get<ShortURL>(`/urls/${encodeURIComponent(id)}`)
    return data
  },

  async update(id: string, input: UpdateURLInput): Promise<ShortURL> {
    const { data } = await api.put<ShortURL>(`/urls/${encodeURIComponent(id)}`, input)
    return data
  },

  async remove(id: string): Promise<void> {
    await api.delete(`/urls/${encodeURIComponent(id)}`)
  },

  qrCodeUrl(code: string, size = 256, download = false): string {
    const q = new URLSearchParams({ size: String(size) })
    if (download) q.set('download', '1')
    return `${apiBase}/qr/${encodeURIComponent(code)}?${q}`
  },
}
