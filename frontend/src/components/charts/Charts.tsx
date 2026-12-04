import {
  Area,
  AreaChart,
  Bar,
  BarChart,
  CartesianGrid,
  Cell,
  Pie,
  PieChart,
  ResponsiveContainer,
  Tooltip,
  XAxis,
  YAxis,
} from 'recharts'
import type { DayCount, LabelCount } from '../../types'
import { formatBucket, formatNumber } from '../../utils/format'

const BRAND = '#4f46e5'
const PALETTE = ['#4f46e5', '#0ea5e9', '#10b981', '#f59e0b', '#f43f5e', '#8b5cf6', '#64748b', '#14b8a6']

function ChartTooltip({ active, payload, label, unit = 'clicks', labelFormatter }: {
  active?: boolean
  payload?: { value: number; name?: string; payload?: { label?: string } }[]
  label?: string
  unit?: string
  labelFormatter?: (l: string) => string
}) {
  if (!active || !payload?.length) return null
  const title = label !== undefined ? (labelFormatter ? labelFormatter(label) : label) : payload[0].payload?.label
  return (
    <div className="rounded-lg border border-slate-200 bg-white px-3 py-2 text-xs shadow-lg">
      <p className="font-medium text-slate-500">{title}</p>
      <p className="mt-0.5 text-sm font-semibold text-slate-900">
        {formatNumber(payload[0].value)} {unit}
      </p>
    </div>
  )
}

/** Clicks over time. `bucket` controls the axis labels ("day" or "week"). */
export function ClicksAreaChart({ data, height = 260, bucket = 'day' }: { data: DayCount[]; height?: number; bucket?: 'day' | 'week' }) {
  const fmt = (d: string) => (bucket === 'week' ? `Wk of ${formatBucket(d)}` : formatBucket(d))
  return (
    <div style={{ height }} role="img" aria-label={`Clicks per ${bucket}: ${data.map((d) => `${d.date} ${d.count}`).join(', ')}`}>
      <ResponsiveContainer width="100%" height="100%">
        <AreaChart data={data} margin={{ top: 8, right: 8, left: -18, bottom: 0 }}>
          <defs>
            <linearGradient id={`fill-${bucket}`} x1="0" y1="0" x2="0" y2="1">
              <stop offset="0%" stopColor={BRAND} stopOpacity={0.22} />
              <stop offset="100%" stopColor={BRAND} stopOpacity={0} />
            </linearGradient>
          </defs>
          <CartesianGrid strokeDasharray="3 3" stroke="#e2e8f0" vertical={false} />
          <XAxis dataKey="date" tickFormatter={formatBucket} tick={{ fontSize: 11, fill: '#64748b' }} tickLine={false} axisLine={false} minTickGap={24} />
          <YAxis allowDecimals={false} tick={{ fontSize: 11, fill: '#64748b' }} tickLine={false} axisLine={false} width={44} />
          <Tooltip content={<ChartTooltip labelFormatter={fmt} />} cursor={{ stroke: '#c7d2fe', strokeWidth: 1 }} />
          <Area type="monotone" dataKey="count" stroke={BRAND} strokeWidth={2} fill={`url(#fill-${bucket})`} activeDot={{ r: 4, strokeWidth: 0 }} />
        </AreaChart>
      </ResponsiveContainer>
    </div>
  )
}

/** Weekly activity as columns. */
export function WeeklyBarChart({ data, height = 220 }: { data: DayCount[]; height?: number }) {
  return (
    <div style={{ height }} role="img" aria-label={`Clicks per week: ${data.map((d) => `${d.date} ${d.count}`).join(', ')}`}>
      <ResponsiveContainer width="100%" height="100%">
        <BarChart data={data} margin={{ top: 8, right: 8, left: -18, bottom: 0 }}>
          <CartesianGrid strokeDasharray="3 3" stroke="#e2e8f0" vertical={false} />
          <XAxis dataKey="date" tickFormatter={formatBucket} tick={{ fontSize: 11, fill: '#64748b' }} tickLine={false} axisLine={false} minTickGap={16} />
          <YAxis allowDecimals={false} tick={{ fontSize: 11, fill: '#64748b' }} tickLine={false} axisLine={false} width={44} />
          <Tooltip content={<ChartTooltip labelFormatter={(d) => `Week of ${formatBucket(d)}`} />} cursor={{ fill: '#eef2ff' }} />
          <Bar dataKey="count" fill={BRAND} radius={[6, 6, 0, 0]} maxBarSize={32} />
        </BarChart>
      </ResponsiveContainer>
    </div>
  )
}

/** Ranked horizontal bars for referrers / browsers / OS. */
export function BreakdownBarChart({ data, height }: { data: LabelCount[]; height?: number }) {
  const h = height ?? Math.max(120, data.length * 36)
  return (
    <div style={{ height: h }} role="img" aria-label={data.map((d) => `${d.label}: ${d.count}`).join(', ')}>
      <ResponsiveContainer width="100%" height="100%">
        <BarChart data={data} layout="vertical" margin={{ top: 0, right: 16, left: 0, bottom: 0 }}>
          <XAxis type="number" hide allowDecimals={false} />
          <YAxis type="category" dataKey="label" width={120} tick={{ fontSize: 12, fill: '#334155' }} tickLine={false} axisLine={false} />
          <Tooltip content={<ChartTooltip />} cursor={{ fill: '#f1f5f9' }} />
          <Bar dataKey="count" radius={[0, 6, 6, 0]} maxBarSize={20}>
            {data.map((_, i) => (
              <Cell key={i} fill={PALETTE[i % PALETTE.length]} />
            ))}
          </Bar>
        </BarChart>
      </ResponsiveContainer>
    </div>
  )
}

/** Donut chart with a legend, used for device categories. */
export function DonutChart({ data, height = 200 }: { data: LabelCount[]; height?: number }) {
  const total = data.reduce((s, d) => s + d.count, 0)
  return (
    <div className="flex flex-col items-center gap-4 sm:flex-row">
      <div style={{ height, width: height }} className="relative shrink-0" role="img" aria-label={data.map((d) => `${d.label}: ${d.count}`).join(', ')}>
        <ResponsiveContainer width="100%" height="100%">
          <PieChart>
            <Pie data={data} dataKey="count" nameKey="label" innerRadius="62%" outerRadius="95%" paddingAngle={2} stroke="none">
              {data.map((_, i) => (
                <Cell key={i} fill={PALETTE[i % PALETTE.length]} />
              ))}
            </Pie>
            <Tooltip content={<ChartTooltip />} />
          </PieChart>
        </ResponsiveContainer>
        <div className="pointer-events-none absolute inset-0 flex flex-col items-center justify-center">
          <span className="text-xl font-semibold text-slate-900 tabular-nums">{formatNumber(total)}</span>
          <span className="text-xs text-slate-500">clicks</span>
        </div>
      </div>
      <ul className="w-full space-y-2 text-sm">
        {data.map((d, i) => (
          <li key={d.label} className="flex items-center justify-between gap-3">
            <span className="flex items-center gap-2 capitalize text-slate-700">
              <span className="h-2.5 w-2.5 rounded-full" style={{ background: PALETTE[i % PALETTE.length] }} />
              {d.label}
            </span>
            <span className="text-slate-500 tabular-nums">
              {formatNumber(d.count)} · {total ? Math.round((d.count / total) * 100) : 0}%
            </span>
          </li>
        ))}
      </ul>
    </div>
  )
}
