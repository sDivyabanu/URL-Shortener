import { useState, type FormEvent, type ReactNode } from 'react'
import { Link, useLocation, useNavigate } from 'react-router'
import { Input } from '../components/ui/Field'
import { Button } from '../components/ui/Button'
import { Alert } from '../components/ui/Feedback'
import { Icon } from '../components/ui/Icon'
import { Logo } from '../components/ui/Logo'
import { useAuth } from '../hooks/useAuth'
import { useToast } from '../hooks/useToast'
import { getErrorMessage, getFieldErrors } from '../utils/errors'
import { passwordStrength, validateEmail, validateName, validatePassword } from '../utils/validation'

function AuthShell({ title, subtitle, children, footer }: { title: string; subtitle: string; children: ReactNode; footer: ReactNode }) {
  return (
    <div className="flex min-h-[calc(100vh-4rem)] items-center justify-center px-4 py-12">
      <div className="w-full max-w-md">
        <div className="mb-8 flex flex-col items-center text-center">
          <Logo className="mb-6" />
          <h1 className="text-2xl font-semibold tracking-tight text-slate-900">{title}</h1>
          <p className="mt-1.5 text-sm text-slate-500">{subtitle}</p>
        </div>
        <div className="rounded-2xl border border-slate-200 bg-white p-6 shadow-sm sm:p-8">{children}</div>
        <p className="mt-6 text-center text-sm text-slate-500">{footer}</p>
      </div>
    </div>
  )
}

function PasswordInput(props: { label: string; value: string; onChange: (v: string) => void; error?: string; autoComplete: string; hint?: ReactNode }) {
  const [show, setShow] = useState(false)
  return (
    <Input
      label={props.label}
      type={show ? 'text' : 'password'}
      value={props.value}
      onChange={(e) => props.onChange(e.target.value)}
      error={props.error}
      hint={props.hint}
      autoComplete={props.autoComplete}
      leading={<Icon name="lock" className="h-4 w-4" />}
      trailing={
        <button
          type="button"
          onClick={() => setShow((s) => !s)}
          className="rounded-md p-1.5 text-slate-400 hover:text-slate-600"
          aria-label={show ? 'Hide password' : 'Show password'}
        >
          <Icon name={show ? 'eyeOff' : 'eye'} className="h-4 w-4" />
        </button>
      }
    />
  )
}

export function LoginPage() {
  const { login } = useAuth()
  const navigate = useNavigate()
  const location = useLocation()
  const toast = useToast()
  const [email, setEmail] = useState('')
  const [password, setPassword] = useState('')
  const [errors, setErrors] = useState<Record<string, string>>({})
  const [formError, setFormError] = useState<string>()
  const [loading, setLoading] = useState(false)
  const from = (location.state as { from?: string } | null)?.from ?? '/dashboard'

  const onSubmit = async (e: FormEvent) => {
    e.preventDefault()
    const next: Record<string, string> = {}
    const em = validateEmail(email)
    if (em) next.email = em
    if (!password) next.password = 'Password is required'
    setErrors(next)
    setFormError(undefined)
    if (Object.keys(next).length) return
    setLoading(true)
    try {
      const u = await login(email.trim(), password)
      toast.success(`Welcome back, ${u.name.split(' ')[0]}!`)
      navigate(from.startsWith('/') && !from.startsWith('//') ? from : '/dashboard', { replace: true })
    } catch (err) {
      setFormError(getErrorMessage(err))
    } finally {
      setLoading(false)
    }
  }

  return (
    <AuthShell
      title="Welcome back"
      subtitle="Log in to manage your links and analytics."
      footer={
        <>
          Don't have an account?{' '}
          <Link to="/register" className="font-medium text-brand-700 hover:underline">
            Sign up free
          </Link>
        </>
      }
    >
      <form onSubmit={onSubmit} noValidate className="space-y-4" aria-label="Log in">
        {formError && <Alert>{formError}</Alert>}
        <Input
          label="Email"
          type="email"
          autoComplete="email"
          value={email}
          onChange={(e) => setEmail(e.target.value)}
          error={errors.email}
          leading={<Icon name="user" className="h-4 w-4" />}
        />
        <PasswordInput label="Password" value={password} onChange={setPassword} error={errors.password} autoComplete="current-password" />
        <Button type="submit" className="w-full" size="lg" loading={loading}>
          Log in
        </Button>
      </form>
    </AuthShell>
  )
}

const strengthLabel = ['Too weak', 'Fair', 'Good', 'Strong']
const strengthColor = ['bg-rose-400', 'bg-amber-400', 'bg-sky-500', 'bg-emerald-500']

export function RegisterPage() {
  const { register } = useAuth()
  const navigate = useNavigate()
  const toast = useToast()
  const [form, setForm] = useState({ name: '', email: '', password: '' })
  const [errors, setErrors] = useState<Record<string, string>>({})
  const [formError, setFormError] = useState<string>()
  const [loading, setLoading] = useState(false)
  const set = (k: keyof typeof form) => (v: string) => setForm((f) => ({ ...f, [k]: v }))
  const strength = passwordStrength(form.password)

  const onSubmit = async (e: FormEvent) => {
    e.preventDefault()
    const next: Record<string, string> = {}
    const n = validateName(form.name)
    if (n) next.name = n
    const em = validateEmail(form.email)
    if (em) next.email = em
    const pw = validatePassword(form.password)
    if (pw) next.password = pw
    setErrors(next)
    setFormError(undefined)
    if (Object.keys(next).length) return
    setLoading(true)
    try {
      await register({ name: form.name.trim(), email: form.email.trim(), password: form.password })
      toast.success('Your account is ready. Welcome to Snip!')
      navigate('/dashboard', { replace: true })
    } catch (err) {
      const fields = getFieldErrors(err)
      setErrors(fields)
      if (!Object.keys(fields).length) setFormError(getErrorMessage(err))
    } finally {
      setLoading(false)
    }
  }

  return (
    <AuthShell
      title="Create your account"
      subtitle="Free forever. Custom aliases, analytics and QR codes included."
      footer={
        <>
          Already have an account?{' '}
          <Link to="/login" className="font-medium text-brand-700 hover:underline">
            Log in
          </Link>
        </>
      }
    >
      <form onSubmit={onSubmit} noValidate className="space-y-4" aria-label="Create account">
        {formError && <Alert>{formError}</Alert>}
        <Input label="Name" autoComplete="name" value={form.name} onChange={(e) => set('name')(e.target.value)} error={errors.name} leading={<Icon name="user" className="h-4 w-4" />} />
        <Input label="Email" type="email" autoComplete="email" value={form.email} onChange={(e) => set('email')(e.target.value)} error={errors.email} leading={<Icon name="globe" className="h-4 w-4" />} />
        <div>
          <PasswordInput
            label="Password"
            value={form.password}
            onChange={set('password')}
            error={errors.password}
            autoComplete="new-password"
            hint="At least 8 characters with a letter and a number."
          />
          {form.password && (
            <div className="mt-2 flex items-center gap-2" aria-live="polite">
              <div className="flex flex-1 gap-1">
                {[0, 1, 2].map((i) => (
                  <span key={i} className={`h-1 flex-1 rounded-full ${i < strength ? strengthColor[strength] : 'bg-slate-200'}`} />
                ))}
              </div>
              <span className="text-xs text-slate-500">{strengthLabel[strength]}</span>
            </div>
          )}
        </div>
        <Button type="submit" className="w-full" size="lg" loading={loading}>
          Create account
        </Button>
      </form>
    </AuthShell>
  )
}
