import { describe, expect, it } from 'vitest'
import { AxiosError } from 'axios'
import { passwordStrength, validateAlias, validateEmail, validatePassword, validateUrl } from './validation'
import { getErrorMessage, getFieldErrors } from './errors'
import { formatBucket, formatCompact, formatRelative, hostname, prettyUrl } from './format'
import { apiError } from '../test/utils'

describe('validation', () => {
  it('validates URLs', () => {
    expect(validateUrl('https://example.com/x')).toBeUndefined()
    expect(validateUrl('')).toMatch(/Enter a URL/)
    expect(validateUrl('ftp://example.com')).toMatch(/http and https/)
    expect(validateUrl('data:text/html,hi')).toMatch(/http and https/)
    expect(validateUrl('http://localhost')).toMatch(/valid domain/)
    expect(validateUrl('not a url')).toMatch(/full URL/)
  })

  it('validates aliases', () => {
    expect(validateAlias('')).toBeUndefined()
    expect(validateAlias('my-link_1')).toBeUndefined()
    expect(validateAlias('ab')).toMatch(/3–32/)
    expect(validateAlias('has space')).toMatch(/3–32/)
    expect(validateAlias('Dashboard')).toBe('This alias is reserved')
  })

  it('validates credentials', () => {
    expect(validateEmail('a@b.co')).toBeUndefined()
    expect(validateEmail('nope')).toBeDefined()
    expect(validatePassword('password1')).toBeUndefined()
    expect(validatePassword('short1')).toMatch(/8 characters/)
    expect(validatePassword('a'.repeat(73) + '1')).toMatch(/72/)
    expect(passwordStrength('')).toBe(0)
    expect(passwordStrength('Abcdefgh1!xyz')).toBe(3)
  })
})

describe('errors', () => {
  it('extracts API messages and fields', () => {
    const err = apiError(422, 'please correct the highlighted fields', { url: 'only http and https URLs are allowed' })
    expect(getErrorMessage(err)).toBe('Please correct the highlighted fields')
    expect(getFieldErrors(err)).toEqual({ url: 'Only http and https URLs are allowed' })
  })

  it('hides server internals and handles network failures', () => {
    expect(getErrorMessage(apiError(500, 'pq: relation does not exist'))).not.toMatch(/pq/)
    expect(getErrorMessage(new AxiosError('Network Error'))).toMatch(/reach the server/)
    expect(getErrorMessage('weird')).toMatch(/Something went wrong/)
    expect(getFieldErrors(new Error('x'))).toEqual({})
  })
})

describe('format', () => {
  it('formats values for display', () => {
    expect(prettyUrl('https://sho.rt/abc/')).toBe('sho.rt/abc')
    expect(hostname('https://www.example.com/x')).toBe('example.com')
    expect(formatCompact(1234)).toBe('1,234')
    expect(formatCompact(25_300)).toBe('25.3K')
    expect(formatBucket('2026-12-04')).toBe('Dec 4')
    const now = new Date('2026-12-04T12:00:00Z')
    expect(formatRelative('2026-12-04T11:57:00Z', now)).toBe('3 minutes ago')
    expect(formatRelative('2026-12-06T12:00:00Z', now)).toBe('in 2 days')
    expect(formatRelative(null)).toBe('—')
  })
})
