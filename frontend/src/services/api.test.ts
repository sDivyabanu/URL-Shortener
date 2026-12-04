import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { AxiosError, AxiosHeaders, type AxiosAdapter, type AxiosResponse, type InternalAxiosRequestConfig } from 'axios'
import { api, setSessionExpiredHandler, tokenStore } from './api'

type Handler = (config: InternalAxiosRequestConfig) => { status: number; data?: unknown }

/** Installs a fake transport so interceptors run for real without a network. */
function mockTransport(handler: Handler) {
  const calls: InternalAxiosRequestConfig[] = []
  const adapter: AxiosAdapter = async (config) => {
    calls.push(config)
    const { status, data } = handler(config)
    const response: AxiosResponse = { status, statusText: '', data, headers: {}, config }
    if (status >= 400) throw new AxiosError('fail', String(status), config, undefined, response)
    return response
  }
  api.defaults.adapter = adapter
  return calls
}

const authBody = (token: string) => ({ user: { id: 'u' }, access_token: token, token_type: 'Bearer', expires_at: '' })

describe('api client', () => {
  const originalAdapter = api.defaults.adapter
  beforeEach(() => tokenStore.set('expired-token'))
  afterEach(() => {
    api.defaults.adapter = originalAdapter
    setSessionExpiredHandler(null)
    tokenStore.set(null)
  })

  it('sends the in-memory access token as a Bearer header', async () => {
    const calls = mockTransport(() => ({ status: 200, data: {} }))
    await api.get('/urls')
    expect(AxiosHeaders.from(calls[0].headers).get('Authorization')).toBe('Bearer expired-token')
    expect(calls[0].withCredentials).toBe(true)
  })

  it('refreshes once on 401 and replays the request with the new token', async () => {
    const calls = mockTransport((c) => {
      if (c.url === '/auth/refresh') return { status: 200, data: authBody('fresh-token') }
      const auth = AxiosHeaders.from(c.headers).get('Authorization')
      return auth === 'Bearer fresh-token' ? { status: 200, data: { ok: true } } : { status: 401 }
    })
    const res = await api.get('/urls')
    expect(res.data).toEqual({ ok: true })
    expect(calls.map((c) => c.url)).toEqual(['/urls', '/auth/refresh', '/urls'])
    expect(tokenStore.get()).toBe('fresh-token')
  })

  it('shares a single refresh between concurrent 401s', async () => {
    const calls = mockTransport((c) => {
      if (c.url === '/auth/refresh') return { status: 200, data: authBody('fresh-token') }
      return AxiosHeaders.from(c.headers).get('Authorization') === 'Bearer fresh-token' ? { status: 200, data: c.url } : { status: 401 }
    })
    await Promise.all([api.get('/a'), api.get('/b'), api.get('/c')])
    expect(calls.filter((c) => c.url === '/auth/refresh')).toHaveLength(1)
  })

  it('signals session expiry when the refresh fails', async () => {
    const expired = vi.fn()
    setSessionExpiredHandler(expired)
    mockTransport(() => ({ status: 401 }))
    await expect(api.get('/urls')).rejects.toBeInstanceOf(AxiosError)
    expect(expired).toHaveBeenCalledOnce()
    expect(tokenStore.get()).toBeNull()
  })

  it('does not try to refresh for failed logins', async () => {
    const calls = mockTransport(() => ({ status: 401 }))
    await expect(api.post('/auth/login', {})).rejects.toBeInstanceOf(AxiosError)
    expect(calls.map((c) => c.url)).toEqual(['/auth/login'])
  })

  it('passes through non-401 errors untouched', async () => {
    const calls = mockTransport(() => ({ status: 422, data: { error: { code: 'validation_error', message: 'bad' } } }))
    await expect(api.post('/urls', {})).rejects.toMatchObject({ response: { status: 422 } })
    expect(calls).toHaveLength(1)
  })
})
