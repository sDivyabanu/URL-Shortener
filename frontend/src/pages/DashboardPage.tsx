import { useState } from 'react'
import { Link } from 'react-router'
import { PageHeader } from '../components/PageHeader'
import { StatCard } from '../components/StatCard'
import { Card, CardHeader, EmptyState, ErrorState, Skeleton, StatusBadge } from '../components/ui/Feedback'
import { Button } from '../components/ui/Button'
import { Icon } from '../components/ui/Icon'
import { CopyButton } from '../components/CopyButton'
import { ClicksAreaChart } from '../components/charts/Charts'
import { RecentClicks } from '../components/RecentClicks'
import { UrlFormModal } from '../components/UrlFormModal'
import { analyticsService } from '../services/analyticsService'
import { useFetch } from '../hooks/useFetch'
import { useAuth } from '../hooks/useAuth'
import { useToast } from '../hooks/useToast'
import { getErrorMessage } from '../utils/errors'
import { formatNumber, formatRelative, prettyUrl } from '../utils/format'

export default function DashboardPage() {
  const { user } = useAuth()
  const toast = useToast()
  const [creating, setCreating] = useState(false)
  const { data, error, loading, reload } = useFetch(() => analyticsService.overview(30), [])

  const firstName = user?.name.split(' ')[0] ?? 'there'
  const empty = data && data.total_urls === 0

  return (
    <>
      <PageHeader
        title={`Hi, ${firstName}`}
        description="Here's how your links performed over the last 30 days."
        actions={
          <Button icon={<Icon name="plus" className="h-4 w-4" />} onClick={() => setCreating(true)}>
            New link
          </Button>
        }
      />

      {error ? (
        <Card>
          <ErrorState message={getErrorMessage(error)} onRetry={reload} />
        </Card>
      ) : (
        <>
          <section aria-label="Summary" className="grid gap-4 sm:grid-cols-2 xl:grid-cols-4">
            <StatCard label="Total links" value={data?.total_urls} icon="link" loading={loading} />
            <StatCard label="Total clicks" value={data?.total_clicks} icon="cursor" accent="sky" loading={loading}
              footnote={data && `${formatNumber(data.clicks_in_period)} in the last 30 days`} />
            <StatCard label="Active links" value={data?.active_urls} icon="bolt" accent="green" loading={loading}
              footnote={data && data.inactive_urls > 0 ? `${data.inactive_urls} disabled` : undefined} />
            <StatCard label="Expired links" value={data?.expired_urls} icon="clock" accent="amber" loading={loading}
              footnote="Past expiry or click limit" />
          </section>

          {empty ? (
            <Card className="mt-6">
              <EmptyState
                title="Create your first short link"
                description="Shorten a URL to start collecting clicks. Your analytics will appear here."
                action={<Button onClick={() => setCreating(true)} icon={<Icon name="plus" className="h-4 w-4" />}>Create link</Button>}
              />
            </Card>
          ) : (
            <div className="mt-6 grid gap-6 xl:grid-cols-3">
              <Card className="xl:col-span-2">
                <CardHeader
                  title="Clicks over time"
                  description="Daily clicks, last 30 days (UTC)"
                  action={<Link to="/dashboard/analytics" className="text-sm font-medium text-brand-600 hover:text-brand-700">Full analytics →</Link>}
                />
                <div className="px-2 pt-4 pb-4 sm:px-4">
                  {loading || !data ? <Skeleton className="mx-3 h-[260px]" /> : <ClicksAreaChart data={data.daily} />}
                </div>
              </Card>

              <Card>
                <CardHeader title="Top links" description="By total clicks" />
                <div className="px-5 pt-3 pb-4 sm:px-6">
                  {loading || !data ? (
                    <div className="space-y-3">{[0, 1, 2].map((i) => <Skeleton key={i} className="h-10" />)}</div>
                  ) : data.top_urls.length === 0 ? (
                    <p className="py-8 text-center text-sm text-slate-500">No clicks yet — share a link to see it here.</p>
                  ) : (
                    <ol className="space-y-1">
                      {data.top_urls.map((t, i) => {
                        const max = data.top_urls[0].click_count || 1
                        return (
                          <li key={t.id}>
                            <Link to={`/dashboard/links/${t.id}`} className="group block rounded-lg px-2 py-2 hover:bg-slate-50">
                              <div className="flex items-center justify-between gap-3 text-sm">
                                <span className="flex min-w-0 items-center gap-2">
                                  <span className="w-4 text-xs text-slate-400 tabular-nums">{i + 1}</span>
                                  <span className="truncate font-medium text-slate-800 group-hover:text-brand-700">{t.title || `/${t.short_code}`}</span>
                                </span>
                                <span className="text-slate-500 tabular-nums">{formatNumber(t.click_count)}</span>
                              </div>
                              <div className="mt-1.5 ml-6 h-1.5 rounded-full bg-slate-100">
                                <div className="h-1.5 rounded-full bg-brand-500" style={{ width: `${(t.click_count / max) * 100}%` }} />
                              </div>
                            </Link>
                          </li>
                        )
                      })}
                    </ol>
                  )}
                </div>
              </Card>

              <Card className="xl:col-span-2">
                <CardHeader
                  title="Recently created"
                  action={<Link to="/dashboard/links" className="text-sm font-medium text-brand-600 hover:text-brand-700">All links →</Link>}
                />
                <div className="px-5 pt-2 pb-3 sm:px-6">
                  {loading || !data ? (
                    <div className="space-y-3 py-2">{[0, 1, 2].map((i) => <Skeleton key={i} className="h-12" />)}</div>
                  ) : (
                    <ul className="divide-y divide-slate-100">
                      {data.recent_urls.map((u) => (
                        <li key={u.id} className="flex items-center gap-3 py-3">
                          <div className="min-w-0 flex-1">
                            <div className="flex items-center gap-2">
                              <Link to={`/dashboard/links/${u.id}`} className="truncate font-medium text-slate-900 hover:text-brand-700">
                                {prettyUrl(u.short_url)}
                              </Link>
                              <StatusBadge status={u.status} />
                            </div>
                            <p className="truncate text-sm text-slate-500">{u.original_url}</p>
                          </div>
                          <span className="hidden text-xs text-slate-400 sm:block">{formatRelative(u.created_at)}</span>
                          <CopyButton text={u.short_url} compact />
                        </li>
                      ))}
                    </ul>
                  )}
                </div>
              </Card>

              <Card>
                <CardHeader title="Recent activity" description="Latest clicks across all links" />
                <div className="px-5 pt-2 pb-3 sm:px-6">
                  {loading || !data ? (
                    <div className="space-y-3 py-2">{[0, 1, 2].map((i) => <Skeleton key={i} className="h-10" />)}</div>
                  ) : data.recent_clicks.length === 0 ? (
                    <p className="py-8 text-center text-sm text-slate-500">No clicks recorded yet.</p>
                  ) : (
                    <RecentClicks clicks={data.recent_clicks} />
                  )}
                </div>
              </Card>
            </div>
          )}
        </>
      )}

      {creating && (
        <UrlFormModal
          open
          onClose={() => setCreating(false)}
          onSaved={(u) => {
            setCreating(false)
            toast.success(`Created ${prettyUrl(u.short_url)}`)
            reload()
          }}
        />
      )}
    </>
  )
}
