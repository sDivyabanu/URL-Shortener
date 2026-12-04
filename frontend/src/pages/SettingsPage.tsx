import { useState, type FormEvent } from 'react'
import { PageHeader } from '../components/PageHeader'
import { Card, CardHeader, Alert } from '../components/ui/Feedback'
import { Input } from '../components/ui/Field'
import { Button } from '../components/ui/Button'
import { authService } from '../services/authService'
import { useAuth } from '../hooks/useAuth'
import { useToast } from '../hooks/useToast'
import { getErrorMessage, getFieldErrors } from '../utils/errors'
import { formatDate } from '../utils/format'
import { validateName, validatePassword } from '../utils/validation'

function ProfileForm() {
  const { user, setUser } = useAuth()
  const toast = useToast()
  const [name, setName] = useState(user?.name ?? '')
  const [error, setError] = useState<string>()
  const [saving, setSaving] = useState(false)

  const onSubmit = async (e: FormEvent) => {
    e.preventDefault()
    const v = validateName(name)
    setError(v)
    if (v) return
    setSaving(true)
    try {
      setUser(await authService.updateProfile(name.trim()))
      toast.success('Profile updated')
    } catch (err) {
      setError(getFieldErrors(err).name ?? getErrorMessage(err))
    } finally {
      setSaving(false)
    }
  }

  return (
    <Card>
      <CardHeader title="Profile" description={`Member since ${formatDate(user?.created_at)}`} />
      <form onSubmit={onSubmit} noValidate className="space-y-4 p-5 sm:p-6">
        <Input label="Name" value={name} onChange={(e) => setName(e.target.value)} error={error} autoComplete="name" />
        <Input label="Email" value={user?.email ?? ''} disabled hint="Email changes aren't supported yet." />
        <div className="flex justify-end">
          <Button type="submit" loading={saving} disabled={name.trim() === user?.name}>Save profile</Button>
        </div>
      </form>
    </Card>
  )
}

function PasswordForm() {
  const { setUser } = useAuth()
  const toast = useToast()
  const [form, setForm] = useState({ current: '', next: '', confirm: '' })
  const [errors, setErrors] = useState<Record<string, string>>({})
  const [formError, setFormError] = useState<string>()
  const [saving, setSaving] = useState(false)

  const onSubmit = async (e: FormEvent) => {
    e.preventDefault()
    const next: Record<string, string> = {}
    if (!form.current) next.current = 'Enter your current password'
    const pw = validatePassword(form.next)
    if (pw) next.next = pw
    if (form.next !== form.confirm) next.confirm = "Passwords don't match"
    setErrors(next)
    setFormError(undefined)
    if (Object.keys(next).length) return
    setSaving(true)
    try {
      setUser(await authService.changePassword(form.current, form.next))
      setForm({ current: '', next: '', confirm: '' })
      toast.success('Password changed. Other devices have been signed out.')
    } catch (err) {
      const f = getFieldErrors(err)
      const mapped = { current: f.current_password, next: f.new_password }
      if (mapped.current || mapped.next) setErrors(Object.fromEntries(Object.entries(mapped).filter(([, v]) => v)) as Record<string, string>)
      else setFormError(getErrorMessage(err))
    } finally {
      setSaving(false)
    }
  }

  return (
    <Card>
      <CardHeader title="Password" description="Changing your password signs you out everywhere else." />
      <form onSubmit={onSubmit} noValidate className="space-y-4 p-5 sm:p-6">
        {formError && <Alert>{formError}</Alert>}
        <Input label="Current password" type="password" autoComplete="current-password" value={form.current}
          onChange={(e) => setForm((f) => ({ ...f, current: e.target.value }))} error={errors.current} />
        <div className="grid gap-4 sm:grid-cols-2">
          <Input label="New password" type="password" autoComplete="new-password" value={form.next}
            onChange={(e) => setForm((f) => ({ ...f, next: e.target.value }))} error={errors.next} hint="8+ characters, a letter and a number." />
          <Input label="Confirm new password" type="password" autoComplete="new-password" value={form.confirm}
            onChange={(e) => setForm((f) => ({ ...f, confirm: e.target.value }))} error={errors.confirm} />
        </div>
        <div className="flex justify-end">
          <Button type="submit" loading={saving}>Change password</Button>
        </div>
      </form>
    </Card>
  )
}

export default function SettingsPage() {
  return (
    <>
      <PageHeader title="Settings" description="Manage your profile and account security." />
      <div className="grid max-w-3xl gap-6">
        <ProfileForm />
        <PasswordForm />
        <Card className="p-5 sm:p-6">
          <h3 className="text-sm font-semibold text-slate-900">Privacy</h3>
          <p className="mt-1 text-sm text-slate-500">
            Snip records only the time of each click, the referring site's domain, and coarse device, browser and OS categories.
            Visitor IP addresses, full user agents and full referrer URLs are never stored.
          </p>
        </Card>
      </div>
    </>
  )
}
