import type { ReactNode } from 'react'
import { Icon, type IconName } from './Icon'
import type { LinkStatus } from '../../types'

export function Card({ children, className = '' }: { children: ReactNode; className?: string }) {
  return <div className={`rounded-2xl border border-slate-200/80 bg-white shadow-sm shadow-slate-900/[0.03] ${className}`}>{children}</div>
}

export function CardHeader({ title, description, action }: { title: string; description?: string; action?: ReactNode }) {
  return (
    <div className="flex flex-wrap items-start justify-between gap-3 px-5 pt-5 sm:px-6">
      <div>
        <h3 className="text-sm font-semibold text-slate-900">{title}</h3>
        {description && <p className="mt-0.5 text-xs text-slate-500">{description}</p>}
      </div>
      {action}
    </div>
  )
}

const tones = {
  green: 'bg-emerald-50 text-emerald-700 ring-emerald-600/15',
  gray: 'bg-slate-100 text-slate-600 ring-slate-500/15',
  amber: 'bg-amber-50 text-amber-700 ring-amber-600/20',
  red: 'bg-rose-50 text-rose-700 ring-rose-600/15',
  brand: 'bg-brand-50 text-brand-700 ring-brand-600/15',
}

export function Badge({ tone = 'gray', children }: { tone?: keyof typeof tones; children: ReactNode }) {
  return (
    <span className={`inline-flex items-center gap-1 rounded-full px-2 py-0.5 text-xs font-medium ring-1 ring-inset ${tones[tone]}`}>
      {children}
    </span>
  )
}

const statusMeta: Record<LinkStatus, { tone: keyof typeof tones; label: string }> = {
  active: { tone: 'green', label: 'Active' },
  inactive: { tone: 'gray', label: 'Disabled' },
  expired: { tone: 'amber', label: 'Expired' },
  limit_reached: { tone: 'red', label: 'Limit reached' },
}

export function StatusBadge({ status }: { status: LinkStatus }) {
  const m = statusMeta[status]
  return (
    <Badge tone={m.tone}>
      <span className={`h-1.5 w-1.5 rounded-full ${status === 'active' ? 'bg-emerald-500' : 'bg-current opacity-60'}`} />
      {m.label}
    </Badge>
  )
}

export function Alert({ tone = 'error', title, children, action }: { tone?: 'error' | 'info' | 'success'; title?: string; children: ReactNode; action?: ReactNode }) {
  const s = {
    error: ['border-rose-200 bg-rose-50 text-rose-800', 'alert'],
    info: ['border-brand-200 bg-brand-50 text-brand-800', 'info'],
    success: ['border-emerald-200 bg-emerald-50 text-emerald-800', 'check'],
  } as const
  const [cls, icon] = s[tone]
  return (
    <div role={tone === 'error' ? 'alert' : 'status'} className={`flex items-start gap-3 rounded-xl border px-4 py-3 text-sm ${cls}`}>
      <Icon name={icon === 'info' ? 'sparkles' : icon} className="mt-0.5 h-4 w-4 shrink-0" />
      <div className="flex-1">
        {title && <p className="font-semibold">{title}</p>}
        <div>{children}</div>
      </div>
      {action}
    </div>
  )
}

export function EmptyState({ icon = 'link', title, description, action }: { icon?: IconName; title: string; description?: string; action?: ReactNode }) {
  return (
    <div className="flex flex-col items-center justify-center px-6 py-14 text-center">
      <div className="mb-4 flex h-12 w-12 items-center justify-center rounded-2xl bg-brand-50 text-brand-600 ring-1 ring-brand-100">
        <Icon name={icon} className="h-6 w-6" />
      </div>
      <h3 className="text-sm font-semibold text-slate-900">{title}</h3>
      {description && <p className="mt-1 max-w-sm text-sm text-slate-500">{description}</p>}
      {action && <div className="mt-5">{action}</div>}
    </div>
  )
}

export function ErrorState({ message, onRetry }: { message: string; onRetry?: () => void }) {
  return (
    <div className="flex flex-col items-center justify-center px-6 py-14 text-center">
      <div className="mb-4 flex h-12 w-12 items-center justify-center rounded-2xl bg-rose-50 text-rose-600 ring-1 ring-rose-100">
        <Icon name="alert" className="h-6 w-6" />
      </div>
      <h3 className="text-sm font-semibold text-slate-900">Couldn't load this data</h3>
      <p className="mt-1 max-w-sm text-sm text-slate-500">{message}</p>
      {onRetry && (
        <button onClick={onRetry} className="mt-4 inline-flex items-center gap-1.5 text-sm font-medium text-brand-600 hover:text-brand-700">
          <Icon name="refresh" className="h-4 w-4" /> Try again
        </button>
      )}
    </div>
  )
}

export function Skeleton({ className = '' }: { className?: string }) {
  return <div className={`animate-pulse rounded-md bg-slate-200/70 ${className}`} />
}
