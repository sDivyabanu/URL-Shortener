import { isAxiosError } from 'axios'
import type { APIErrorBody } from '../types'

/** Extracts a user-facing message from any thrown value. */
export function getErrorMessage(err: unknown, fallback = 'Something went wrong. Please try again.'): string {
  if (isAxiosError<APIErrorBody>(err)) {
    if (!err.response) return 'Unable to reach the server. Check your connection and try again.'
    if (err.response.status === 429) return 'Too many requests — please wait a moment and try again.'
    const msg = err.response.data?.error?.message
    if (msg && err.response.status < 500) return capitalize(msg)
    if (err.response.status >= 500) return 'The server ran into a problem. Please try again shortly.'
  }
  if (err instanceof Error && err.message) return err.message
  return fallback
}

/** Field-level validation messages returned by the API (422). */
export function getFieldErrors(err: unknown): Record<string, string> {
  if (isAxiosError<APIErrorBody>(err)) {
    const fields = err.response?.data?.error?.fields
    if (fields) {
      return Object.fromEntries(Object.entries(fields).map(([k, v]) => [k, capitalize(v)]))
    }
  }
  return {}
}

export function getErrorStatus(err: unknown): number | undefined {
  return isAxiosError(err) ? err.response?.status : undefined
}

function capitalize(s: string) {
  return s.charAt(0).toUpperCase() + s.slice(1)
}
