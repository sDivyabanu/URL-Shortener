import { beforeEach, describe, expect, it, vi } from 'vitest'
import { screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import LinksPage from './LinksPage'
import { urlService } from '../services/urlService'
import { apiError, makeUrl, renderWithProviders } from '../test/utils'
import type { Page, ShortURL } from '../types'

vi.mock('../services/urlService', () => ({
  urlService: { list: vi.fn(), update: vi.fn(), remove: vi.fn(), create: vi.fn(), qrCodeUrl: vi.fn(() => '/qr.png') },
}))
const svc = vi.mocked(urlService)

const page = (items: ShortURL[], extra: Partial<Page<ShortURL>> = {}): Page<ShortURL> => ({
  items, page: 1, page_size: 10, total_items: items.length, total_pages: 1, ...extra,
})

const a = makeUrl({ id: 'a', short_code: 'alpha', short_url: 'http://localhost:8080/alpha', original_url: 'https://alpha.example.com', click_count: 5 })
const b = makeUrl({ id: 'b', short_code: 'bravo', short_url: 'http://localhost:8080/bravo', original_url: 'https://bravo.example.com', click_count: 9, is_custom: true })

describe('LinksPage', () => {
  beforeEach(() => vi.resetAllMocks())

  it('lists links with their details', async () => {
    svc.list.mockResolvedValue(page([a, b]))
    renderWithProviders(<LinksPage />)
    const table = await screen.findByRole('table')
    expect(within(table).getByText('localhost:8080/alpha')).toBeInTheDocument()
    expect(within(table).getByText('https://bravo.example.com')).toBeInTheDocument()
    expect(within(table).getByText('Alias')).toBeInTheDocument()
    expect(svc.list).toHaveBeenCalledWith({ search: '', status: 'all', sort: 'created_at', order: 'desc', page: 1, page_size: 10 })
  })

  it('searches, filters and sorts via the API', async () => {
    svc.list.mockResolvedValue(page([a]))
    renderWithProviders(<LinksPage />)
    await screen.findByRole('table')

    await userEvent.type(screen.getByLabelText('Search links'), 'alpha')
    await waitFor(() => expect(svc.list).toHaveBeenLastCalledWith(expect.objectContaining({ search: 'alpha' })))

    await userEvent.selectOptions(screen.getByLabelText('Filter by status'), 'expired')
    await waitFor(() => expect(svc.list).toHaveBeenLastCalledWith(expect.objectContaining({ status: 'expired' })))

    await userEvent.selectOptions(screen.getByLabelText('Sort links'), 'click_count:desc')
    await waitFor(() => expect(svc.list).toHaveBeenLastCalledWith(expect.objectContaining({ sort: 'click_count', order: 'desc' })))
  })

  it('paginates', async () => {
    svc.list.mockResolvedValue(page([a], { total_items: 25, total_pages: 3 }))
    renderWithProviders(<LinksPage />)
    await screen.findByRole('table')
    await userEvent.click(screen.getByRole('button', { name: 'Next page' }))
    await waitFor(() => expect(svc.list).toHaveBeenLastCalledWith(expect.objectContaining({ page: 2 })))
  })

  it('shows empty states', async () => {
    svc.list.mockResolvedValue(page([]))
    renderWithProviders(<LinksPage />)
    expect(await screen.findByText('No links yet')).toBeInTheDocument()
  })

  it('deletes a link after confirmation', async () => {
    svc.list.mockResolvedValueOnce(page([a, b])).mockResolvedValue(page([b]))
    svc.remove.mockResolvedValue()
    renderWithProviders(<LinksPage />)
    await screen.findByRole('table')
    await userEvent.click(screen.getAllByRole('button', { name: 'Delete /alpha' })[0])
    const dialog = screen.getByRole('dialog', { name: 'Delete this link?' })
    await userEvent.click(within(dialog).getByRole('button', { name: 'Delete' }))
    expect(svc.remove).toHaveBeenCalledWith('a')
    expect(await screen.findByText('Deleted /alpha')).toBeInTheDocument()
    await waitFor(() => expect(screen.queryByText('localhost:8080/alpha')).not.toBeInTheDocument())
  })

  it('disables a link and reports failures', async () => {
    svc.list.mockResolvedValue(page([a]))
    svc.update.mockResolvedValueOnce({ ...a, is_active: false, status: 'inactive' }).mockRejectedValueOnce(apiError(500, 'x'))
    renderWithProviders(<LinksPage />)
    await screen.findByRole('table')
    await userEvent.click(screen.getAllByRole('button', { name: 'Disable /alpha' })[0])
    expect(svc.update).toHaveBeenCalledWith('a', { is_active: false })
    expect(await screen.findByText('Disabled /alpha')).toBeInTheDocument()
    expect(within(screen.getByRole('table')).getByText('Disabled')).toBeInTheDocument()

    await userEvent.click(screen.getAllByRole('button', { name: 'Enable /alpha' })[0])
    expect(await screen.findByText('The server ran into a problem. Please try again shortly.')).toBeInTheDocument()
  })

  it('edits a link through the dialog', async () => {
    svc.list.mockResolvedValue(page([a]))
    svc.update.mockResolvedValue({ ...a, original_url: 'https://new.example.com' })
    renderWithProviders(<LinksPage />)
    await screen.findByRole('table')
    await userEvent.click(screen.getAllByRole('button', { name: 'Edit /alpha' })[0])
    const dialog = screen.getByRole('dialog', { name: 'Edit link' })
    const dest = within(dialog).getByLabelText('Destination URL')
    await userEvent.clear(dest)
    await userEvent.type(dest, 'https://new.example.com')
    await userEvent.click(within(dialog).getByRole('button', { name: 'Save changes' }))
    await waitFor(() => expect(svc.update).toHaveBeenCalledWith('a', expect.objectContaining({ original_url: 'https://new.example.com', is_active: true, expires_at: null, max_clicks: null })))
    expect(await within(screen.getByRole('table')).findByText('https://new.example.com')).toBeInTheDocument()
  })

  it('validates the create dialog before submitting', async () => {
    svc.list.mockResolvedValue(page([a]))
    renderWithProviders(<LinksPage />)
    await screen.findByRole('table')
    await userEvent.click(screen.getByRole('button', { name: 'New link' }))
    const dialog = screen.getByRole('dialog', { name: 'Create a short link' })
    await userEvent.type(within(dialog).getByLabelText('Destination URL'), 'https://example.com')
    await userEvent.type(within(dialog).getByLabelText('Custom alias'), 'api')
    await userEvent.click(within(dialog).getByRole('button', { name: 'Create link' }))
    expect(within(dialog).getByText('This alias is reserved')).toBeInTheDocument()
    expect(svc.create).not.toHaveBeenCalled()
  })
})
