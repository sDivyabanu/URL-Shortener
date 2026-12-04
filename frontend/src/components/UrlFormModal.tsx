import { useState, type FormEvent } from 'react'
import { Modal } from './ui/Modal'
import { Input } from './ui/Field'
import { Switch } from './ui/Switch'
import { Button } from './ui/Button'
import { Alert } from './ui/Feedback'
import { urlService } from '../services/urlService'
import { getErrorMessage, getFieldErrors } from '../utils/errors'
import { validateAlias, validateUrl } from '../utils/validation'
import { fromLocalInput, toLocalInput } from '../utils/format'
import type { ShortURL, UpdateURLInput } from '../types'

export interface UrlFormModalProps {
  open: boolean
  onClose: () => void
  onSaved: (url: ShortURL, created: boolean) => void
  /** When provided the modal edits this link; otherwise it creates one. */
  url?: ShortURL | null
}

interface FormState {
  destination: string
  alias: string
  title: string
  expiresAt: string
  maxClicks: string
  isActive: boolean
  isPublicStats: boolean
}

function initialState(url?: ShortURL | null): FormState {
  return {
    destination: url?.original_url ?? '',
    alias: url?.short_code ?? '',
    title: url?.title ?? '',
    expiresAt: toLocalInput(url?.expires_at),
    maxClicks: url?.max_clicks ? String(url.max_clicks) : '',
    isActive: url?.is_active ?? true,
    isPublicStats: url?.is_public_stats ?? false,
  }
}

/** Create / edit dialog. Mount it with a `key` so state resets per link. */
export function UrlFormModal({ open, onClose, onSaved, url }: UrlFormModalProps) {
  const editing = Boolean(url)
  const [form, setForm] = useState<FormState>(() => initialState(url))
  const [errors, setErrors] = useState<Record<string, string>>({})
  const [formError, setFormError] = useState<string>()
  const [saving, setSaving] = useState(false)

  const set = <K extends keyof FormState>(k: K, v: FormState[K]) => setForm((f) => ({ ...f, [k]: v }))

  const validate = () => {
    const e: Record<string, string> = {}
    const u = validateUrl(form.destination)
    if (u) e.url = u
    const a = validateAlias(form.alias)
    if (a) e.alias = a
    if (form.expiresAt && new Date(form.expiresAt).getTime() <= Date.now()) e.expires_at = 'Choose a time in the future'
    if (form.maxClicks && (!/^\d+$/.test(form.maxClicks) || Number(form.maxClicks) < 1)) e.max_clicks = 'Enter a whole number of at least 1'
    if (form.title.length > 200) e.title = 'Keep titles under 200 characters'
    return e
  }

  const onSubmit = async (ev: FormEvent) => {
    ev.preventDefault()
    const e = validate()
    setErrors(e)
    setFormError(undefined)
    if (Object.keys(e).length) return
    setSaving(true)
    try {
      let saved: ShortURL
      if (editing && url) {
        const input: UpdateURLInput = {
          original_url: form.destination.trim(),
          title: form.title.trim(),
          is_active: form.isActive,
          is_public_stats: form.isPublicStats,
          expires_at: fromLocalInput(form.expiresAt) ?? null,
          max_clicks: form.maxClicks ? Number(form.maxClicks) : null,
        }
        if (form.alias.trim() && form.alias.trim() !== url.short_code) input.alias = form.alias.trim()
        saved = await urlService.update(url.id, input)
      } else {
        saved = await urlService.create({
          url: form.destination.trim(),
          alias: form.alias.trim() || undefined,
          title: form.title.trim() || undefined,
          expires_at: fromLocalInput(form.expiresAt),
          max_clicks: form.maxClicks ? Number(form.maxClicks) : undefined,
          is_public_stats: form.isPublicStats,
        })
      }
      onSaved(saved, !editing)
    } catch (err) {
      const fields = getFieldErrors(err)
      // Map server field names onto form fields.
      if (fields.original_url) fields.url = fields.original_url
      setErrors(fields)
      if (!Object.keys(fields).length) setFormError(getErrorMessage(err))
    } finally {
      setSaving(false)
    }
  }

  return (
    <Modal
      open={open}
      onClose={onClose}
      title={editing ? 'Edit link' : 'Create a short link'}
      description={editing ? 'Changes apply immediately to everyone using this link.' : 'Customise the alias, set an expiry or cap the number of visits.'}
      footer={
        <>
          <Button variant="outline" onClick={onClose}>
            Cancel
          </Button>
          <Button type="submit" form="url-form" loading={saving}>
            {editing ? 'Save changes' : 'Create link'}
          </Button>
        </>
      }
    >
      <form id="url-form" onSubmit={onSubmit} noValidate className="space-y-4">
        {formError && <Alert>{formError}</Alert>}
        <Input
          label="Destination URL"
          type="url"
          placeholder="https://example.com/landing-page"
          value={form.destination}
          onChange={(e) => set('destination', e.target.value)}
          error={errors.url}
          required
        />
        <div className="grid gap-4 sm:grid-cols-2">
          <Input
            label="Custom alias"
            placeholder="spring-sale"
            value={form.alias}
            onChange={(e) => set('alias', e.target.value)}
            error={errors.alias}
            hint={editing ? 'Changing it breaks the old link.' : 'Optional. Leave empty for a random code.'}
            autoComplete="off"
          />
          <Input
            label="Title"
            placeholder="Spring campaign"
            value={form.title}
            onChange={(e) => set('title', e.target.value)}
            error={errors.title}
            hint="Optional, only visible to you."
          />
          <Input
            label="Expires at"
            type="datetime-local"
            value={form.expiresAt}
            onChange={(e) => set('expiresAt', e.target.value)}
            error={errors.expires_at}
            hint="Optional. Leave empty to never expire."
          />
          <Input
            label="Click limit"
            type="number"
            min={1}
            inputMode="numeric"
            placeholder="Unlimited"
            value={form.maxClicks}
            onChange={(e) => set('maxClicks', e.target.value)}
            error={errors.max_clicks}
            hint="Optional. Link stops after this many visits."
          />
        </div>
        <div className="space-y-4 rounded-xl border border-slate-200 p-4">
          {editing && (
            <Switch
              label="Link active"
              description="Disabled links show a friendly 'link disabled' page."
              checked={form.isActive}
              onChange={(v) => set('isActive', v)}
            />
          )}
          <Switch
            label="Public statistics"
            description="Anyone with the stats page link can see total clicks for this link."
            checked={form.isPublicStats}
            onChange={(v) => set('isPublicStats', v)}
          />
        </div>
      </form>
    </Modal>
  )
}
