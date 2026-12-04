import type { ReactNode } from 'react'
import { Icon, type IconName } from './ui/Icon'
import { Skeleton } from './ui/Feedback'
import { formatCompact } from '../utils/format'

const accents = {
  brand: 'bg-brand-50 text-brand-600 ring-brand-100',
  green: 'bg-emerald-50 text-emerald-600 ring-emerald-100',
  amber: 'bg-amber-50 text-amber-600 ring-amber-100',
  sky: 'bg-sky-50 text-sky-600 ring-sky-100',
}

export interface StatCardProps {
  label: string
  value: number | undefined
  icon: IconName
  accent?: keyof typeof accents
  footnote?: ReactNode
  loading?: boolean
}

export function StatCard({ label, value, icon, accent = 'brand', footnote, loading }: StatCardProps) {
  return (
    <div className="rounded-2xl border border-slate-200/80 bg-white p-5 shadow-sm shadow-slate-900/[0.03]">
      <div className="flex items-center justify-between">
        <p className="text-sm font-medium text-slate-500">{label}</p>
        <span className={`flex h-9 w-9 items-center justify-center rounded-xl ring-1 ${accents[accent]}`}>
          <Icon name={icon} className="h-4.5 w-4.5" />
        </span>
      </div>
      {loading || value === undefined ? (
        <Skeleton className="mt-3 h-8 w-20" />
      ) : (
        <p className="mt-2 text-3xl font-semibold tracking-tight text-slate-900 tabular-nums" aria-label={`${label}: ${value}`}>
          {formatCompact(value)}
        </p>
      )}
      {footnote && <p className="mt-1 text-xs text-slate-500">{footnote}</p>}
    </div>
  )
}
