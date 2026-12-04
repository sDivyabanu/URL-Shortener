import { useState } from 'react'
import { Link, useNavigate, useParams } from 'react-router'
import { Card, CardHeader, EmptyState, ErrorState, Skeleton, StatusBadge } from '../components/ui/Feedback'
import { Button } from '../components/ui/Button'
import { Icon } from '../components/ui/Icon'
import { Pagination } from '../components/ui/Pagination'
import { PageSpinner } from '../components/ui/Spinner'
import { CopyButton } from '../components/CopyButton'
import { DaysSelect } from '../components/DaysSelect'
import { StatCard } from '../components/StatCard'
import { BreakdownBarChart, ClicksAreaChart, DonutChart, WeeklyBarChart } from '../components/charts/Charts'
import { RecentClicks } from '../components/RecentClicks'
import { UrlFormModal } from '../components/UrlFormModal'
import { QRCodeModal } from '../components/QRCodeModal'
import { analyticsService } from '../services/analyticsService'
import { useFetch } from '../hooks/useFetch'
import { useToast } from '../hooks/useToast'
import { getErrorMessage, getErrorStatus } from '../utils/errors'
import { formatDate, formatDateTime, formatNumber, formatRelative, prettyUrl } from '../utils/format'
import type { LabelCount } from '../types'

function Breakdown({ title, data, kind }: { title: string; data: LabelCount[] | undefined; kind: 'bar' | 'donut' }) {
  return (
    <Card>
      <CardHeader title={title} />
      <div className="px-5 pt-4 pb-5 sm:px-6">
        {!data ? (
          <Skeleton className="h-40" />
        ) : data.length === 0 ? (
          <p className="py-10 text-center text-sm text-slate-500">No data for this period.</p>
        ) : kind === 'donut' ? (
          <DonutChart data={data} />
        ) : (
          <BreakdownBarChart data={data} />
        )}
      </div>
    </Card>
  )
}

export default function LinkDetailPage() {
  const { id = '' } = useParams()
  const navigate = useNavigate()
  const toast = useToast()
  const [days, setDays] = useState(30)
  const [clickPage, setClickPage] = useState(1)
  const [editing, setEditing] = useState(false)
  const [showQr, setShowQr] = useState(false)

  const stats = useFetch(() => analyticsService.forUrl(id, days), [id, days])
  const clicks = useFetch(() => analyticsService.clicks(id, clickPage, 10), [id, clickPage])

  if (stats.error) {
    const notFound = getErrorStatus(stats.error) === 404
    return (
      <Card>
        {notFound ? (
          <EmptyState icon="search" title="Link not found" description="It may have been deleted, or it belongs to another account."
            action={<Button variant="outline" onClick={() => navigate('/dashboard/links')}>Back to links</Button>} />
        ) : (
          <ErrorState message={getErrorMessage(stats.error)} onRetry={stats.reload} />
        )}
      </Card>
    )
  }
  if (!stats.data) return <PageSpinner label="Loading link analytics" />

  const { url } = stats.data
  const d = stats.loading ? undefined : stats.data

  return (
    <>
      <Link to="/dashboard/links" className="mb-4 inline-flex items-center gap-1.5 text-sm font-medium text-slate-500 hover:text-slate-800">
        <Icon name="arrowLeft" className="h-4 w-4" /> All links
      </Link>

      <Card className="mb-6 p-5 sm:p-6">
        <div className="flex flex-col gap-5 lg:flex-row lg:items-center lg:justify-between">
          <div className="min-w-0">
            <div className="flex flex-wrap items-center gap-2">
              <h1 className="truncate text-xl font-semibold tracking-tight text-slate-900 sm:text-2xl">{url.title || prettyUrl(url.short_url)}</h1>
              <StatusBadge status={url.status} />
            </div>
            <a href={url.short_url} target="_blank" rel="noreferrer" className="mt-1 inline-flex items-center gap-1 font-medium text-brand-700 hover:underline">
              {prettyUrl(url.short_url)} <Icon name="external" className="h-3.5 w-3.5" />
            </a>
            <p className="mt-1 truncate text-sm text-slate-500" title={url.original_url}>→ {url.original_url}</p>
            <p className="mt-2 text-xs text-slate-400">
              Created {formatDateTime(url.created_at)}
              {url.expires_at && ` · ${new Date(url.expires_at) > new Date() ? 'Expires' : 'Expired'} ${formatDateTime(url.expires_at)}`}
              {url.max_clicks && ` · Limit ${formatNumber(url.max_clicks)} clicks`}
              {url.last_clicked_at && ` · Last click ${formatRelative(url.last_clicked_at)}`}
            </p>
          </div>
          <div className="flex flex-wrap gap-2">
            <CopyButton text={url.short_url} />
            <Button variant="outline" icon={<Icon name="qr" className="h-4 w-4" />} onClick={() => setShowQr(true)}>QR code</Button>
            <Button variant="outline" icon={<Icon name="edit" className="h-4 w-4" />} onClick={() => setEditing(true)}>Edit</Button>
            {url.is_public_stats && (
              <Link to={`/stats/${url.short_code}`} target="_blank" className="inline-flex h-10 items-center gap-2 rounded-lg border border-slate-200 bg-white px-4 text-sm font-medium text-slate-700 hover:bg-slate-50">
                <Icon name="globe" className="h-4 w-4" /> Public page
              </Link>
            )}
          </div>
        </div>
      </Card>

      <div className="mb-4 flex items-center justify-between">
        <h2 className="text-base font-semibold text-slate-900">Performance</h2>
        <DaysSelect value={days} onChange={setDays} />
      </div>

      <div className="grid gap-4 sm:grid-cols-3">
        <StatCard label="All-time clicks" value={url.click_count} icon="cursor" />
        <StatCard label={`Clicks · last ${days}d`} value={d?.clicks_in_period} icon="chart" accent="sky" loading={!d} />
        <StatCard label="Daily average" value={d ? Math.round((d.clicks_in_period / days) * 10) / 10 : undefined} icon="clock" accent="green" loading={!d} />
      </div>

      <div className="mt-6 grid gap-6 xl:grid-cols-3">
        <Card className="xl:col-span-2">
          <CardHeader title="Clicks over time" description={`Daily, last ${days} days (UTC)`} />
          <div className="px-2 pt-4 pb-4 sm:px-4">{d ? <ClicksAreaChart data={d.daily} /> : <Skeleton className="mx-3 h-[260px]" />}</div>
        </Card>
        <Card>
          <CardHeader title="Weekly activity" description="Last 12 weeks" />
          <div className="px-2 pt-4 pb-4 sm:px-4">{d ? <WeeklyBarChart data={d.weekly} height={260} /> : <Skeleton className="mx-3 h-[260px]" />}</div>
        </Card>
        <Breakdown title="Top referrers" data={d?.referrers} kind="bar" />
        <Breakdown title="Devices" data={d?.devices} kind="donut" />
        <Breakdown title="Browsers" data={d?.browsers} kind="bar" />
      </div>

      <Card className="mt-6">
        <CardHeader title="Click log" description="Most recent first. No IP addresses or personal data are stored." />
        {clicks.error ? (
          <ErrorState message={getErrorMessage(clicks.error)} onRetry={clicks.reload} />
        ) : !clicks.data ? (
          <div className="space-y-3 p-6">{[0, 1, 2].map((i) => <Skeleton key={i} className="h-10" />)}</div>
        ) : clicks.data.items.length === 0 ? (
          <EmptyState icon="cursor" title="No clicks yet" description="Share your link — every visit will show up here." />
        ) : (
          <>
            <div className="px-5 sm:px-6"><RecentClicks clicks={clicks.data.items} showCode={false} /></div>
            <Pagination page={clicks.data.page} totalPages={clicks.data.total_pages} totalItems={clicks.data.total_items} pageSize={clicks.data.page_size} onPageChange={setClickPage} />
          </>
        )}
      </Card>

      {editing && (
        <UrlFormModal key={url.updated_at} open url={url} onClose={() => setEditing(false)} onSaved={(u) => {
          setEditing(false)
          toast.success('Link updated')
          if (u.id !== id) navigate(`/dashboard/links/${u.id}`)
          stats.reload()
        }} />
      )}
      {showQr && <QRCodeModal url={url} onClose={() => setShowQr(false)} />}
      <p className="sr-only">Analytics generated {formatDate(new Date().toISOString())}</p>
    </>
  )
}
