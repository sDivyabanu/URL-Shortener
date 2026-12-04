import { useState, type FormEvent } from 'react'
import { Link } from 'react-router'
import { Button } from './ui/Button'
import { Icon } from './ui/Icon'
import { CopyButton } from './CopyButton'
import { urlService } from '../services/urlService'
import { useAuth } from '../hooks/useAuth'
import { getErrorMessage, getFieldErrors } from '../utils/errors'
import { validateUrl } from '../utils/validation'
import { formatDate, prettyUrl } from '../utils/format'
import type { ShortURL } from '../types'

/**
 * Quick shortening form used on the landing page. Works for guests
 * (basic links) and signed-in users (links appear in their dashboard).
 */
export function ShortenForm() {
  const { status } = useAuth()
  const [url, setUrl] = useState('')
  const [error, setError] = useState<string>()
  const [loading, setLoading] = useState(false)
  const [result, setResult] = useState<ShortURL>()

  const onSubmit = async (e: FormEvent) => {
    e.preventDefault()
    const v = validateUrl(url)
    if (v) {
      setError(v)
      return
    }
    setError(undefined)
    setLoading(true)
    try {
      setResult(await urlService.create({ url: url.trim() }))
      setUrl('')
    } catch (err) {
      setError(getFieldErrors(err).url ?? getErrorMessage(err))
    } finally {
      setLoading(false)
    }
  }

  return (
    <div className="w-full">
      <form onSubmit={onSubmit} noValidate className="rounded-2xl border border-slate-200 bg-white p-2 shadow-xl shadow-brand-900/5 sm:flex sm:items-center sm:gap-2">
        <label htmlFor="shorten-url" className="sr-only">
          Long URL
        </label>
        <div className="relative flex-1">
          <Icon name="link" className="pointer-events-none absolute top-1/2 left-3.5 h-5 w-5 -translate-y-1/2 text-slate-400" />
          <input
            id="shorten-url"
            type="url"
            inputMode="url"
            autoComplete="off"
            placeholder="Paste a long URL, e.g. https://example.com/very/long/path"
            value={url}
            onChange={(e) => setUrl(e.target.value)}
            aria-invalid={error ? true : undefined}
            aria-describedby={error ? 'shorten-error' : undefined}
            className="h-12 w-full rounded-xl border-0 bg-transparent pr-3 pl-11 text-base text-slate-900 placeholder:text-slate-400 focus:ring-0 focus:outline-none"
          />
        </div>
        <Button type="submit" size="lg" loading={loading} className="mt-2 w-full sm:mt-0 sm:w-auto">
          Shorten
        </Button>
      </form>
      {error && (
        <p id="shorten-error" role="alert" className="mt-3 text-left text-sm font-medium text-rose-600">
          {error}
        </p>
      )}

      {result && (
        <div className="mt-4 rounded-2xl border border-emerald-200 bg-emerald-50/60 p-4 text-left" data-testid="shorten-result">
          <div className="flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between">
            <div className="min-w-0">
              <p className="text-xs font-medium tracking-wide text-emerald-700 uppercase">Your short link is ready</p>
              <a href={result.short_url} target="_blank" rel="noreferrer" className="mt-1 block truncate text-lg font-semibold text-slate-900 hover:text-brand-700">
                {prettyUrl(result.short_url)}
              </a>
              <p className="truncate text-sm text-slate-500" title={result.original_url}>
                → {result.original_url}
              </p>
            </div>
            <div className="flex shrink-0 items-center gap-2">
              <a
                href={urlService.qrCodeUrl(result.short_code, 512, true)}
                className="inline-flex h-10 items-center gap-2 rounded-lg border border-slate-200 bg-white px-3 text-sm font-medium text-slate-700 hover:bg-slate-50"
              >
                <Icon name="qr" className="h-4 w-4" /> QR
              </a>
              <CopyButton text={result.short_url} />
            </div>
          </div>
          {status !== 'authenticated' && (
            <p className="mt-3 border-t border-emerald-200/70 pt-3 text-sm text-slate-600">
              Guest links expire on {formatDate(result.expires_at)}.{' '}
              <Link to="/register" className="font-medium text-brand-700 hover:underline">
                Create a free account
              </Link>{' '}
              for custom aliases, analytics and links that last.
            </p>
          )}
        </div>
      )}
    </div>
  )
}
