import { api } from './api'
import type { ClickEvent, Overview, Page, PublicStats, URLAnalytics } from '../types'

export const analyticsService = {
  async overview(days = 30): Promise<Overview> {
    const { data } = await api.get<Overview>('/analytics/overview', { params: { days } })
    return data
  },

  async forUrl(id: string, days = 30): Promise<URLAnalytics> {
    const { data } = await api.get<URLAnalytics>(`/analytics/urls/${encodeURIComponent(id)}`, { params: { days } })
    return data
  },

  async clicks(id: string, page = 1, pageSize = 10): Promise<Page<ClickEvent>> {
    const { data } = await api.get<Page<ClickEvent>>(`/analytics/urls/${encodeURIComponent(id)}/clicks`, {
      params: { page, page_size: pageSize },
    })
    return data
  },

  async publicStats(code: string): Promise<PublicStats> {
    const { data } = await api.get<PublicStats>(`/public/stats/${encodeURIComponent(code)}`)
    return data
  },
}
