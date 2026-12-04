import { beforeEach, describe, expect, it, vi } from 'vitest'
import { screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { ShortenForm } from './ShortenForm'
import { urlService } from '../services/urlService'
import { apiError, makeAuth, makeUrl, renderWithProviders } from '../test/utils'

vi.mock('../services/urlService', () => ({
  urlService: { create: vi.fn(), qrCodeUrl: vi.fn(() => '/qr.png') },
}))

const create = vi.mocked(urlService.create)

describe('ShortenForm', () => {
  beforeEach(() => {
    create.mockReset()
  })

  it('rejects invalid URLs without calling the API', async () => {
    renderWithProviders(<ShortenForm />)
    const input = screen.getByLabelText('Long URL')
    await userEvent.type(input, 'javascript:alert(1)')
    await userEvent.click(screen.getByRole('button', { name: 'Shorten' }))
    expect(screen.getByRole('alert')).toHaveTextContent('Only http and https links are supported')
    expect(create).not.toHaveBeenCalled()

    await userEvent.clear(input)
    await userEvent.type(input, 'example.com')
    await userEvent.click(screen.getByRole('button', { name: 'Shorten' }))
    expect(screen.getByRole('alert')).toHaveTextContent('including https://')
  })

  it('creates a short link and shows the result for guests', async () => {
    create.mockResolvedValue(makeUrl({ expires_at: '2027-01-01T00:00:00Z' }))
    renderWithProviders(<ShortenForm />, { auth: makeAuth({ status: 'anonymous', user: null }) })
    await userEvent.type(screen.getByLabelText('Long URL'), 'https://example.com/a/very/long/path')
    await userEvent.click(screen.getByRole('button', { name: 'Shorten' }))

    expect(create).toHaveBeenCalledWith({ url: 'https://example.com/a/very/long/path' })
    const result = await screen.findByTestId('shorten-result')
    expect(result).toHaveTextContent('localhost:8080/abc1234')
    expect(result).toHaveTextContent('Guest links expire')
    expect(screen.getByRole('button', { name: 'Copy' })).toBeInTheDocument()
    expect(screen.getByLabelText('Long URL')).toHaveValue('')
  })

  it('does not show the guest notice to signed-in users', async () => {
    create.mockResolvedValue(makeUrl())
    renderWithProviders(<ShortenForm />)
    await userEvent.type(screen.getByLabelText('Long URL'), 'https://example.com')
    await userEvent.click(screen.getByRole('button', { name: 'Shorten' }))
    expect(await screen.findByTestId('shorten-result')).not.toHaveTextContent('Guest links expire')
  })

  it('shows server-side validation errors', async () => {
    create.mockImplementation(() => Promise.reject(apiError(422, 'please correct the highlighted fields', { url: 'URLs pointing to private or local addresses are not allowed' })))
    renderWithProviders(<ShortenForm />)
    await userEvent.type(screen.getByLabelText('Long URL'), 'https://intranet.example.com')
    await userEvent.click(screen.getByRole('button', { name: 'Shorten' }))
    expect(await screen.findByRole('alert')).toHaveTextContent('private or local addresses')
  })

  it('shows a friendly message for rate limiting', async () => {
    create.mockImplementation(() => Promise.reject(apiError(429, 'too many requests')))
    renderWithProviders(<ShortenForm />)
    await userEvent.type(screen.getByLabelText('Long URL'), 'https://example.com')
    await userEvent.click(screen.getByRole('button', { name: 'Shorten' }))
    expect(await screen.findByRole('alert')).toHaveTextContent('Too many requests')
  })
})
