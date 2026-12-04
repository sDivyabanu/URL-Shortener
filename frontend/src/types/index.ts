// Types mirroring the Go API's JSON responses.

export interface User {
  id: string
  email: string
  name: string
  created_at: string
  updated_at: string
}

export interface AuthResponse {
  user: User
  access_token: string
  token_type: 'Bearer'
  expires_at: string
}

export type LinkStatus = 'active' | 'inactive' | 'expired' | 'limit_reached'

export interface ShortURL {
  id: string
  short_code: string
  short_url: string
  original_url: string
  title: string
  is_custom: boolean
  is_active: boolean
  is_public_stats: boolean
  expires_at: string | null
  max_clicks: number | null
  click_count: number
  last_clicked_at: string | null
  status: LinkStatus
  created_at: string
  updated_at: string
}

export interface Page<T> {
  items: T[]
  page: number
  page_size: number
  total_items: number
  total_pages: number
}

export interface CreateURLInput {
  url: string
  alias?: string
  title?: string
  expires_at?: string
  max_clicks?: number
  is_public_stats?: boolean
}

/** Omitted fields are unchanged; null clears expires_at / max_clicks. */
export interface UpdateURLInput {
  original_url?: string
  alias?: string
  title?: string
  is_active?: boolean
  is_public_stats?: boolean
  expires_at?: string | null
  max_clicks?: number | null
}

export type StatusFilter = 'all' | 'active' | 'inactive' | 'expired'
export type SortField = 'created_at' | 'click_count'
export type SortOrder = 'asc' | 'desc'

export interface ListParams {
  search?: string
  status?: StatusFilter
  sort?: SortField
  order?: SortOrder
  page?: number
  page_size?: number
}

export interface DayCount {
  date: string
  count: number
}

export interface LabelCount {
  label: string
  count: number
}

export interface ClickEvent {
  clicked_at: string
  referrer: string
  device_type: string
  browser: string
  os: string
  short_code?: string
}

export interface Breakdowns {
  referrers: LabelCount[]
  devices: LabelCount[]
  browsers: LabelCount[]
  os: LabelCount[]
}

export interface TopURL {
  id: string
  short_code: string
  original_url: string
  title: string
  click_count: number
}

export interface Overview extends Breakdowns {
  total_urls: number
  total_clicks: number
  active_urls: number
  expired_urls: number
  inactive_urls: number
  days: number
  clicks_in_period: number
  daily: DayCount[]
  weekly: DayCount[]
  top_urls: TopURL[]
  recent_clicks: ClickEvent[]
  recent_urls: ShortURL[]
}

export interface URLAnalytics extends Breakdowns {
  url: ShortURL
  days: number
  clicks_in_period: number
  daily: DayCount[]
  weekly: DayCount[]
}

export interface PublicStats {
  short_code: string
  short_url: string
  original_url: string
  title: string
  click_count: number
  created_at: string
  daily: DayCount[]
}

export interface APIErrorBody {
  error: {
    code: string
    message: string
    reason?: string
    fields?: Record<string, string>
  }
}
