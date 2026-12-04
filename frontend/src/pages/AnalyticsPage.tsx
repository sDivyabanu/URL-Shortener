import { useState, type ReactNode } from 'react'
import { Link } from 'react-router'
import { PageHeader } from '../components/PageHeader'
import { Card, CardHeader, ErrorState, Skeleton } from '../components/ui/Feedback'
import { DaysSelect } from '../components/DaysSelect'
import { StatCard } from '../components/StatCard'
import { BreakdownBarChart, ClicksAreaChart, DonutChart, WeeklyBarChart } from '../components/charts/Charts'
import { RecentClicks } from '../components/RecentClicks'
import { analyticsService } from '../services/analyticsService'
import { useFetch } from '../hooks/useFetch'
import { getErrorMessage } from '../utils/errors'
import { formatNumber, prettyUrl } from '../utils/format'
import type { LabelCount } from '../types'

function Panel({ title, description, children, className = '' }: { title: string; description?: string; children: ReactNode; className?: string }) {
  return (
    <Card className={className}>
      <CardHeader title={title} description={description} />
      <div className="px-5 pt-4 pb-5 sm:px-6">{children}</div>
    </Card>
  )
}

function BreakdownBody({ data, kind }: { data: LabelCount[] | undefined; kind: 'bar' | 'donut' }) {
  if (!data) return <Skeleton className="h-40" />
  if (data.length === 0) return <p className="py-10 text-center text-sm text-slate-500">No clicks in this period.</p>
  return kind === 'donut' ? <DonutChart data={data} /> : <BreakdownBarChart data={data} />
}

export default function AnalyticsPage() {
  const [days, setDays] = useState(30)
  const { data, error, loading, reload } = useFetch(() => analyticsService.overview(days), [days])
  const d = loading ? undefined : data

  return (
    <>
      <PageHeader title="Analytics" description="Aggregated, privacy-friendly insights across all of your links." actions={<DaysSelect value={days} onChange={setDays} />} />
      {error ? (
        <Card><ErrorState message={getErrorMessage(error)} onRetry={reload} /></Card>
      ) : (
        <>
          <div className="grid gap-4 sm:grid-cols-2 xl:grid-cols-4">
            <StatCard label={`Clicks · last ${days}d`} value={d?.clicks_in_period} icon="cursor" loading={!d} />
            <StatCard label="All-time clicks" value={d?.total_clicks} icon="chart" accent="sky" loading={!d} />
            <StatCard label="Daily average" value={d ? Math.round((d.clicks_in_period / days) * 10) / 10 : undefined} icon="clock" accent="green" loading={!d} />
            <StatCard label="Links with clicks" value={d?.top_urls.length} icon="link" accent="amber" loading={!d} footnote="Top 5 shown below" />
          </div>

          <div className="mt-6 grid gap-6 xl:grid-cols-3">
            <Panel title="Daily clicks" description={`Last ${days} days (UTC)`} className="xl:col-span-2">
              {d ? <ClicksAreaChart data={d.daily} height={280} /> : <Skeleton className="h-[280px]" />}
            </Panel>
            <Panel title="Weekly activity" description="Last 12 weeks">
              {d ? <WeeklyBarChart data={d.weekly} height={280} /> : <Skeleton className="h-[280px]" />}
            </Panel>

            <Panel title="Most popular links" description="All-time clicks">
              {!d ? <Skeleton className="h-40" /> : d.top_urls.length === 0 ? (
                <p className="py-10 text-center text-sm text-slate-500">No clicks yet.</p>
              ) : (
                <ol className="space-y-3">
                  {d.top_urls.map((t, i) => (
                    <li key={t.id} className="flex items-center gap-3">
                      <span className="flex h-7 w-7 shrink-0 items-center justify-center rounded-lg bg-brand-50 text-xs font-semibold text-brand-700">{i + 1}</span>
                      <div className="min-w-0 flex-1">
                        <Link to={`/dashboard/links/${t.id}`} className="block truncate text-sm font-medium text-slate-900 hover:text-brand-700">
                          {t.title || `/${t.short_code}`}
                        </Link>
                        <p className="truncate text-xs text-slate-500">{prettyUrl(t.original_url)}</p>
                      </div>
                      <span className="text-sm font-semibold text-slate-900 tabular-nums">{formatNumber(t.click_count)}</span>
                    </li>
                  ))}
                </ol>
              )}
            </Panel>
            <Panel title="Top referrers" description={`Last ${days} days`}><BreakdownBody data={d?.referrers} kind="bar" /></Panel>
            <Panel title="Devices" description={`Last ${days} days`}><BreakdownBody data={d?.devices} kind="donut" /></Panel>
            <Panel title="Browsers" description={`Last ${days} days`}><BreakdownBody data={d?.browsers} kind="bar" /></Panel>
            <Panel title="Operating systems" description={`Last ${days} days`}><BreakdownBody data={d?.os} kind="bar" /></Panel>
            <Panel title="Recent clicks" description="Across all links">
              {!d ? <Skeleton className="h-40" /> : d.recent_clicks.length === 0 ? (
                <p className="py-10 text-center text-sm text-slate-500">No clicks recorded yet.</p>
              ) : <RecentClicks clicks={d.recent_clicks} />}
            </Panel>
          </div>
        </>
      )}
    </>
  )
}
