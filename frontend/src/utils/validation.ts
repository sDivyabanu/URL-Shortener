// Client-side validation mirrors the server rules for instant feedback.
// The server remains the source of truth.

export function validateUrl(value: string): string | undefined {
  const v = value.trim()
  if (!v) return 'Enter a URL to shorten'
  let parsed: URL
  try {
    parsed = new URL(v)
  } catch {
    return 'Enter a full URL, including https://'
  }
  if (parsed.protocol !== 'http:' && parsed.protocol !== 'https:') return 'Only http and https links are supported'
  if (!parsed.hostname.includes('.')) return 'Enter a URL with a valid domain'
  if (v.length > 2048) return 'URL is too long (max 2048 characters)'
  return undefined
}

const RESERVED = new Set([
  'api', 'health', 'ready', 'docs', 'swagger', 'openapi', 'admin', 'administrator', 'root', 'login', 'logout',
  'register', 'signup', 'signin', 'auth', 'dashboard', 'settings', 'profile', 'account', 'static', 'assets',
  'public', 'favicon', 'robots', 'sitemap', 'stats', 'analytics', 'links', 'urls', 'help', 'support', 'about',
  'terms', 'privacy', 'security', 'status', 'www', 'mail', 'null', 'undefined', 'unavailable', 'qr',
])

export function validateAlias(value: string): string | undefined {
  const v = value.trim()
  if (!v) return undefined
  if (!/^[A-Za-z0-9_-]{3,32}$/.test(v)) return '3–32 characters: letters, numbers, - or _'
  if (RESERVED.has(v.toLowerCase())) return 'This alias is reserved'
  return undefined
}

export function validateEmail(value: string): string | undefined {
  const v = value.trim()
  if (!v) return 'Email is required'
  if (!/^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(v)) return 'Enter a valid email address'
  return undefined
}

export function validatePassword(value: string): string | undefined {
  if (value.length < 8) return 'Use at least 8 characters'
  if (new TextEncoder().encode(value).length > 72) return 'Use at most 72 characters'
  if (!/[A-Za-z]/.test(value) || !/\d/.test(value)) return 'Include at least one letter and one number'
  return undefined
}

export function validateName(value: string): string | undefined {
  const v = value.trim()
  if (!v) return 'Name is required'
  if (v.length > 100) return 'Name is too long'
  return undefined
}

export function passwordStrength(pw: string): 0 | 1 | 2 | 3 {
  let score = 0
  if (pw.length >= 8) score++
  if (pw.length >= 12) score++
  if (/[A-Z]/.test(pw) && /[a-z]/.test(pw) && /\d/.test(pw) && /[^A-Za-z0-9]/.test(pw)) score++
  return Math.min(score, 3) as 0 | 1 | 2 | 3
}
