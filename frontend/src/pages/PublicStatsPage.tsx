import { useParams } from 'react-router'
import { Card, CardHeader, EmptyState, ErrorState } from '../components/ui/Feedback'
import { PageSpinner } from '../components/ui/Spinner'
import { ClicksAreaChart } from '../components/charts/Charts'
import { analyticsService } from '../services/analyticsService'
import { useFetch } from '../hooks/useFetch'
import { getErrorMessage, getErrorStatus } from '../utils/errors'
import { formatDate, formatNumber, prettyUrl } from '../utils/format'

/** Public statistics for links whose owners opted in. */
export default function PublicStatsPage() {
  const { code = '' } = useParams()
  const { data, error, loading, reload } = useFetch(() => analyticsService.publicStats(code), [code])

  return (
    <div className="mx-auto max-w-3xl px-4 py-12 sm:px-6">
      {loading ? (
        <PageSpinner />
      ) : error ? (
        <Card>
          {getErrorStatus(error) === 404 ? (
            <EmptyState icon="shield" title="Statistics aren't public" description="This link doesn't exist or its owner hasn't made its statistics public." />
          ) : (
            <ErrorState message={getErrorMessage(error)} onRetry={reload} />
          )}
        </Card>
      ) : (
        data && (
          <>
            <p className="text-sm font-medium text-brand-600">Public link statistics</p>
            <h1 className="mt-1 text-3xl font-semibold tracking-tight text-slate-900">{data.title || prettyUrl(data.short_url)}</h1>
            <p className="mt-2 truncate text-sm text-slate-500">
              <a href={data.short_url} className="font-medium text-brand-700 hover:underline">{prettyUrl(data.short_url)}</a> → {data.original_url}
            </p>
            <div className="mt-6 grid gap-4 sm:grid-cols-2">
              <Card className="p-5">
                <p className="text-sm text-slate-500">Total clicks</p>
                <p className="mt-1 text-3xl font-semibold text-slate-900 tabular-nums">{formatNumber(data.click_count)}</p>
              </Card>
              <Card className="p-5">
                <p className="text-sm text-slate-500">Created</p>
                <p className="mt-1 text-3xl font-semibold text-slate-900">{formatDate(data.created_at)}</p>
              </Card>
            </div>
            <Card className="mt-6">
              <CardHeader title="Clicks, last 30 days" />
              <div className="px-2 pt-4 pb-4 sm:px-4"><ClicksAreaChart data={data.daily} /></div>
            </Card>
          </>
        )
      )}
    </div>
  )
}
