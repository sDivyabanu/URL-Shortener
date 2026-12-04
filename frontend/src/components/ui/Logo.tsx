import { Link } from 'react-router'

export function Logo({ to = '/', className = '' }: { to?: string; className?: string }) {
  return (
    <Link to={to} className={`inline-flex items-center gap-2 font-semibold tracking-tight text-slate-900 ${className}`} aria-label="Snip home">
      <span className="flex h-8 w-8 items-center justify-center rounded-lg bg-brand-600 text-white shadow-sm shadow-brand-600/30">
        <svg viewBox="0 0 24 24" className="h-4.5 w-4.5" fill="none" stroke="currentColor" strokeWidth={2.4} strokeLinecap="round" aria-hidden>
          <path d="M10 14l4-4M8.5 11.5l-1.5 1.5a3 3 0 004.2 4.2l1.5-1.5M15.5 12.5l1.5-1.5a3 3 0 00-4.2-4.2l-1.5 1.5" />
        </svg>
      </span>
      <span className="text-lg">snip</span>
    </Link>
  )
}
