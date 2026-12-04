import { Icon } from './ui/Icon'
import { formatRelative, formatDateTime } from '../utils/format'
import type { ClickEvent } from '../types'

const deviceIcon = (d: string) => (d === 'mobile' || d === 'tablet' ? 'device' : d === 'bot' ? 'cursor' : 'globe')

export function RecentClicks({ clicks, showCode = true }: { clicks: ClickEvent[]; showCode?: boolean }) {
  return (
    <ul className="divide-y divide-slate-100">
      {clicks.map((c, i) => (
        <li key={`${c.clicked_at}-${i}`} className="flex items-center gap-3 py-2.5">
          <span className="flex h-8 w-8 shrink-0 items-center justify-center rounded-lg bg-slate-100 text-slate-500">
            <Icon name={deviceIcon(c.device_type)} className="h-4 w-4" />
          </span>
          <div className="min-w-0 flex-1">
            <p className="truncate text-sm text-slate-800">
              {showCode && c.short_code && <span className="font-mono font-medium text-brand-700">/{c.short_code}</span>}
              {showCode && c.short_code && <span className="text-slate-400"> · </span>}
              <span>{c.referrer === '' ? 'Direct' : c.referrer}</span>
            </p>
            <p className="text-xs text-slate-500 capitalize">
              {c.browser} · {c.os} · {c.device_type}
            </p>
          </div>
          <time dateTime={c.clicked_at} title={formatDateTime(c.clicked_at)} className="shrink-0 text-xs text-slate-400">
            {formatRelative(c.clicked_at)}
          </time>
        </li>
      ))}
    </ul>
  )
}
