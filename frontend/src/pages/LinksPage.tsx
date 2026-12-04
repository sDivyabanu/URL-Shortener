import { useState } from 'react'
import { useSearchParams } from 'react-router'
import { PageHeader } from '../components/PageHeader'
import { Card, EmptyState, ErrorState, Skeleton } from '../components/ui/Feedback'
import { Button } from '../components/ui/Button'
import { Icon } from '../components/ui/Icon'
import { Input, Select } from '../components/ui/Field'
import { Pagination } from '../components/ui/Pagination'
import { UrlTable } from '../components/UrlTable'
import { UrlFormModal } from '../components/UrlFormModal'
import { QRCodeModal } from '../components/QRCodeModal'
import { ConfirmDialog } from '../components/ConfirmDialog'
import { urlService } from '../services/urlService'
import { useFetch } from '../hooks/useFetch'
import { useDebounce } from '../hooks/useDebounce'
import { useToast } from '../hooks/useToast'
import { getErrorMessage } from '../utils/errors'
import { prettyUrl } from '../utils/format'
import type { ShortURL, SortField, SortOrder, StatusFilter } from '../types'

const PAGE_SIZE = 10
const sortOptions = {
  'created_at:desc': 'Newest first',
  'created_at:asc': 'Oldest first',
  'click_count:desc': 'Most clicks',
  'click_count:asc': 'Fewest clicks',
} as const

export default function LinksPage() {
  const toast = useToast()
  // Filters live in the URL so they survive reloads and can be shared.
  const [params, setParams] = useSearchParams()
  const page = Math.max(1, Number(params.get('page')) || 1)
  const status = (params.get('status') as StatusFilter) || 'all'
  const sortKey = (params.get('sort') || 'created_at:desc') as keyof typeof sortOptions
  const [sort, order] = sortKey.split(':') as [SortField, SortOrder]
  const [search, setSearch] = useState(params.get('q') ?? '')
  const debouncedSearch = useDebounce(search.trim(), 300)

  const update = (next: Record<string, string | undefined>) => {
    const p = new URLSearchParams(params)
    for (const [k, v] of Object.entries(next)) {
      if (v) p.set(k, v)
      else p.delete(k)
    }
    setParams(p, { replace: true })
  }

  const { data, error, loading, reload, setData } = useFetch(
    () => urlService.list({ search: debouncedSearch, status, sort, order, page, page_size: PAGE_SIZE }),
    [debouncedSearch, status, sort, order, page],
  )

  const [editing, setEditing] = useState<ShortURL | null>(null)
  const [creating, setCreating] = useState(false)
  const [qr, setQr] = useState<ShortURL | null>(null)
  const [deleting, setDeleting] = useState<ShortURL | null>(null)
  const [deleteBusy, setDeleteBusy] = useState(false)
  const [busyId, setBusyId] = useState<string | null>(null)

  const replaceItem = (u: ShortURL) =>
    setData((d) => d && { ...d, items: d.items.map((x) => (x.id === u.id ? u : x)) })

  const onToggle = async (u: ShortURL) => {
    setBusyId(u.id)
    try {
      const updated = await urlService.update(u.id, { is_active: !u.is_active })
      replaceItem(updated)
      toast.success(updated.is_active ? `Enabled /${u.short_code}` : `Disabled /${u.short_code}`)
    } catch (err) {
      toast.error(getErrorMessage(err))
    } finally {
      setBusyId(null)
    }
  }

  const onConfirmDelete = async () => {
    if (!deleting) return
    setDeleteBusy(true)
    try {
      await urlService.remove(deleting.id)
      toast.success(`Deleted /${deleting.short_code}`)
      setDeleting(null)
      if (data && data.items.length === 1 && page > 1) update({ page: String(page - 1) })
      else reload()
    } catch (err) {
      toast.error(getErrorMessage(err))
    } finally {
      setDeleteBusy(false)
    }
  }

  const filtered = Boolean(debouncedSearch) || status !== 'all'

  return (
    <>
      <PageHeader
        title="Links"
        description="Search, edit and manage every short link you've created."
        actions={<Button icon={<Icon name="plus" className="h-4 w-4" />} onClick={() => setCreating(true)}>New link</Button>}
      />

      <Card>
        <div className="flex flex-col gap-3 border-b border-slate-100 p-4 sm:flex-row sm:items-center sm:px-6">
          <Input
            className="flex-1"
            type="search"
            aria-label="Search links"
            placeholder="Search by destination, alias or title…"
            value={search}
            onChange={(e) => {
              setSearch(e.target.value)
              update({ q: e.target.value || undefined, page: undefined })
            }}
            leading={<Icon name="search" className="h-4 w-4" />}
          />
          <div className="flex gap-3">
            <Select label="Filter by status" hideLabel value={status} onChange={(e) => update({ status: e.target.value === 'all' ? undefined : e.target.value, page: undefined })}>
              <option value="all">All statuses</option>
              <option value="active">Active</option>
              <option value="inactive">Disabled</option>
              <option value="expired">Expired</option>
            </Select>
            <Select label="Sort links" hideLabel value={sortKey} onChange={(e) => update({ sort: e.target.value === 'created_at:desc' ? undefined : e.target.value, page: undefined })}>
              {Object.entries(sortOptions).map(([v, l]) => (
                <option key={v} value={v}>{l}</option>
              ))}
            </Select>
          </div>
        </div>

        {error ? (
          <ErrorState message={getErrorMessage(error)} onRetry={reload} />
        ) : loading && !data ? (
          <div className="space-y-4 p-6">{[0, 1, 2, 3].map((i) => <Skeleton key={i} className="h-14" />)}</div>
        ) : data && data.items.length === 0 ? (
          filtered ? (
            <EmptyState icon="search" title="No links match your filters" description="Try a different search term or status."
              action={<Button variant="outline" onClick={() => { setSearch(''); setParams({}, { replace: true }) }}>Clear filters</Button>} />
          ) : (
            <EmptyState title="No links yet" description="Create your first short link to start tracking clicks."
              action={<Button onClick={() => setCreating(true)} icon={<Icon name="plus" className="h-4 w-4" />}>Create link</Button>} />
          )
        ) : (
          data && (
            <div className={loading ? 'opacity-60 transition-opacity' : ''} aria-busy={loading}>
              <UrlTable urls={data.items} onEdit={setEditing} onDelete={setDeleting} onQr={setQr} onToggle={onToggle} busyId={busyId} />
              <Pagination page={data.page} totalPages={data.total_pages} totalItems={data.total_items} pageSize={data.page_size}
                onPageChange={(p) => update({ page: p > 1 ? String(p) : undefined })} />
            </div>
          )
        )}
      </Card>

      {creating && (
        <UrlFormModal open onClose={() => setCreating(false)} onSaved={(u) => {
          setCreating(false)
          toast.success(`Created ${prettyUrl(u.short_url)}`)
          reload()
        }} />
      )}
      {editing && (
        <UrlFormModal key={editing.id} open url={editing} onClose={() => setEditing(null)} onSaved={(u) => {
          setEditing(null)
          replaceItem(u)
          toast.success('Link updated')
        }} />
      )}
      <QRCodeModal url={qr} onClose={() => setQr(null)} />
      <ConfirmDialog open={Boolean(deleting)} title="Delete this link?" loading={deleteBusy} onCancel={() => setDeleting(null)} onConfirm={onConfirmDelete}>
        <p>
          <span className="font-medium text-slate-900">{deleting && prettyUrl(deleting.short_url)}</span> will stop redirecting immediately and
          its analytics will no longer be shown. The short code stays reserved and can't be reused.
        </p>
      </ConfirmDialog>
    </>
  )
}
