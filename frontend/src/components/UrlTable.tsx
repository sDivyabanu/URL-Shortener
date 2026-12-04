import { Link } from 'react-router'
import { StatusBadge } from './ui/Feedback'
import { Icon, type IconName } from './ui/Icon'
import { CopyButton } from './CopyButton'
import { formatDate, formatNumber, formatRelative, prettyUrl } from '../utils/format'
import type { ShortURL } from '../types'

export interface UrlTableProps {
  urls: ShortURL[]
  onEdit: (u: ShortURL) => void
  onDelete: (u: ShortURL) => void
  onQr: (u: ShortURL) => void
  onToggle: (u: ShortURL) => void
  busyId?: string | null
}

function ActionButton({ icon, label, onClick, danger, disabled }: { icon: IconName; label: string; onClick: () => void; danger?: boolean; disabled?: boolean }) {
  return (
    <button
      type="button"
      onClick={onClick}
      disabled={disabled}
      title={label}
      aria-label={label}
      className={`inline-flex h-8 w-8 items-center justify-center rounded-lg text-slate-400 transition-colors disabled:opacity-40 ${danger ? 'hover:bg-rose-50 hover:text-rose-600' : 'hover:bg-slate-100 hover:text-slate-700'}`}
    >
      <Icon name={icon} className="h-4 w-4" />
    </button>
  )
}

function Meta({ u }: { u: ShortURL }) {
  const bits: string[] = []
  if (u.expires_at) bits.push(`${new Date(u.expires_at) > new Date() ? 'Expires' : 'Expired'} ${formatDate(u.expires_at)}`)
  if (u.max_clicks) bits.push(`${formatNumber(u.click_count)}/${formatNumber(u.max_clicks)} clicks`)
  if (u.is_public_stats) bits.push('Public stats')
  return bits.length ? <p className="mt-1 text-xs text-slate-400">{bits.join(' · ')}</p> : null
}

/** Responsive list of links: a table on desktop, cards on mobile. */
export function UrlTable({ urls, onEdit, onDelete, onQr, onToggle, busyId }: UrlTableProps) {
  const actions = (u: ShortURL) => (
    <div className="flex items-center justify-end gap-0.5">
      <CopyButton text={u.short_url} compact />
      <ActionButton icon="qr" label={`QR code for /${u.short_code}`} onClick={() => onQr(u)} />
      <Link
        to={`/dashboard/links/${u.id}`}
        title="Analytics"
        aria-label={`Analytics for /${u.short_code}`}
        className="inline-flex h-8 w-8 items-center justify-center rounded-lg text-slate-400 hover:bg-slate-100 hover:text-slate-700"
      >
        <Icon name="chart" className="h-4 w-4" />
      </Link>
      <ActionButton icon={u.is_active ? 'eyeOff' : 'eye'} label={u.is_active ? `Disable /${u.short_code}` : `Enable /${u.short_code}`} onClick={() => onToggle(u)} disabled={busyId === u.id} />
      <ActionButton icon="edit" label={`Edit /${u.short_code}`} onClick={() => onEdit(u)} />
      <ActionButton icon="trash" label={`Delete /${u.short_code}`} onClick={() => onDelete(u)} danger />
    </div>
  )

  return (
    <>
      {/* Desktop */}
      <div className="hidden overflow-x-auto md:block">
        <table className="w-full text-left text-sm">
          <thead>
            <tr className="border-b border-slate-100 text-xs font-medium tracking-wide text-slate-500 uppercase">
              <th scope="col" className="px-6 py-3">Link</th>
              <th scope="col" className="px-3 py-3">Status</th>
              <th scope="col" className="px-3 py-3 text-right">Clicks</th>
              <th scope="col" className="px-3 py-3">Created</th>
              <th scope="col" className="px-6 py-3 text-right"><span className="sr-only">Actions</span></th>
            </tr>
          </thead>
          <tbody className="divide-y divide-slate-100">
            {urls.map((u) => (
              <tr key={u.id} className="group hover:bg-slate-50/60">
                <td className="max-w-0 px-6 py-3.5">
                  <div className="flex items-center gap-2">
                    <a href={u.short_url} target="_blank" rel="noreferrer" className="truncate font-medium text-slate-900 hover:text-brand-700">
                      {prettyUrl(u.short_url)}
                    </a>
                    {u.is_custom && <span className="rounded bg-brand-50 px-1.5 py-0.5 text-[10px] font-semibold tracking-wide text-brand-700 uppercase">Alias</span>}
                  </div>
                  {u.title && <p className="truncate text-xs font-medium text-slate-600">{u.title}</p>}
                  <p className="truncate text-slate-500" title={u.original_url}>{u.original_url}</p>
                  <Meta u={u} />
                </td>
                <td className="px-3 py-3.5 whitespace-nowrap"><StatusBadge status={u.status} /></td>
                <td className="px-3 py-3.5 text-right font-medium text-slate-900 tabular-nums">{formatNumber(u.click_count)}</td>
                <td className="px-3 py-3.5 whitespace-nowrap text-slate-500" title={formatDate(u.created_at)}>{formatRelative(u.created_at)}</td>
                <td className="px-6 py-3.5">{actions(u)}</td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>

      {/* Mobile */}
      <ul className="divide-y divide-slate-100 md:hidden">
        {urls.map((u) => (
          <li key={u.id} className="px-4 py-4">
            <div className="flex items-start justify-between gap-3">
              <div className="min-w-0">
                <a href={u.short_url} target="_blank" rel="noreferrer" className="block truncate font-medium text-slate-900">
                  {prettyUrl(u.short_url)}
                </a>
                <p className="truncate text-sm text-slate-500">{u.original_url}</p>
                <Meta u={u} />
              </div>
              <StatusBadge status={u.status} />
            </div>
            <div className="mt-2 flex items-center justify-between">
              <span className="text-sm text-slate-600"><span className="font-semibold text-slate-900 tabular-nums">{formatNumber(u.click_count)}</span> clicks · {formatRelative(u.created_at)}</span>
              {actions(u)}
            </div>
          </li>
        ))}
      </ul>
    </>
  )
}
