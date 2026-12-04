import { beforeEach, describe, expect, it, vi } from 'vitest'
import { screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import DashboardPage from './DashboardPage'
import { analyticsService } from '../services/analyticsService'
import { apiError, makeUrl, renderWithProviders } from '../test/utils'
import type { Overview } from '../types'

vi.mock('../services/analyticsService', () => ({ analyticsService: { overview: vi.fn() } }))
const overview = vi.mocked(analyticsService.overview)

function makeOverview(o: Partial<Overview> = {}): Overview {
  return {
    total_urls: 3, total_clicks: 1234, active_urls: 2, expired_urls: 1, inactive_urls: 0,
    days: 30, clicks_in_period: 87,
    daily: [{ date: '2026-12-03', count: 5 }, { date: '2026-12-04', count: 9 }],
    weekly: [{ date: '2026-11-30', count: 14 }],
    top_urls: [{ id: 'url-1', short_code: 'promo', original_url: 'https://example.com', title: 'Spring promo', click_count: 900 }],
    recent_clicks: [{ clicked_at: new Date().toISOString(), referrer: 'news.ycombinator.com', device_type: 'mobile', browser: 'Safari', os: 'iOS', short_code: 'promo' }],
    recent_urls: [makeUrl({ short_code: 'promo', short_url: 'http://localhost:8080/promo' })],
    referrers: [], devices: [], browsers: [], os: [],
    ...o,
  }
}

describe('DashboardPage', () => {
  beforeEach(() => {
    overview.mockReset()
  })

  it('renders summary stats, top links and activity', async () => {
    overview.mockResolvedValue(makeOverview())
    renderWithProviders(<DashboardPage />)
    expect(screen.getByRole('heading', { name: 'Hi, Ada' })).toBeInTheDocument()
    expect(await screen.findByLabelText('Total clicks: 1234')).toHaveTextContent('1,234')
    expect(screen.getByLabelText('Total links: 3')).toBeInTheDocument()
    expect(screen.getByLabelText('Active links: 2')).toBeInTheDocument()
    expect(screen.getByLabelText('Expired links: 1')).toBeInTheDocument()
    expect(screen.getByText('87 in the last 30 days')).toBeInTheDocument()
    expect(screen.getByText('Spring promo')).toBeInTheDocument()
    expect(screen.getByText('news.ycombinator.com')).toBeInTheDocument()
    expect(screen.getByRole('link', { name: 'localhost:8080/promo' })).toBeInTheDocument()
    expect(overview).toHaveBeenCalledWith(30)
  })

  it('shows an empty state for new accounts', async () => {
    overview.mockResolvedValue(makeOverview({ total_urls: 0, total_clicks: 0, active_urls: 0, expired_urls: 0, top_urls: [], recent_urls: [], recent_clicks: [] }))
    renderWithProviders(<DashboardPage />)
    expect(await screen.findByText('Create your first short link')).toBeInTheDocument()
  })

  it('shows an error state and retries', async () => {
    overview.mockRejectedValueOnce(apiError(500, 'boom')).mockResolvedValueOnce(makeOverview())
    renderWithProviders(<DashboardPage />)
    expect(await screen.findByText("Couldn't load this data")).toBeInTheDocument()
    expect(screen.getByText('The server ran into a problem. Please try again shortly.')).toBeInTheDocument()
    await userEvent.click(screen.getByRole('button', { name: /try again/i }))
    expect(await screen.findByText('Spring promo')).toBeInTheDocument()
    expect(overview).toHaveBeenCalledTimes(2)
  })
})
