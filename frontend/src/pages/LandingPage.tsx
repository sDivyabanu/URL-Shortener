import { Link } from 'react-router'
import { ShortenForm } from '../components/ShortenForm'
import { Icon, type IconName } from '../components/ui/Icon'
import { useAuth } from '../hooks/useAuth'

const steps: { title: string; body: string; icon: IconName }[] = [
  { title: 'Paste your long link', body: 'Drop in any http or https URL. We validate it and block unsafe destinations.', icon: 'link' },
  { title: 'Get a short, shareable URL', body: 'A random 7-character code — or your own custom alias — ready to copy or scan as a QR code.', icon: 'sparkles' },
  { title: 'Watch the clicks roll in', body: 'Every visit is counted. See trends, top referrers and devices on your dashboard.', icon: 'chart' },
]

const features: { title: string; body: string; icon: IconName }[] = [
  { title: 'Lightning-fast redirects', body: 'Links are served from a Redis cache with automatic PostgreSQL fallback, so redirects stay quick even under load.', icon: 'bolt' },
  { title: 'Custom aliases', body: 'Turn sho.rt/x7Kq2Lm into sho.rt/spring-sale. Reserved words and lookalikes are blocked.', icon: 'edit' },
  { title: 'Expiry & click limits', body: 'Schedule a link to stop on a date or after N visits — perfect for promos and one-time downloads.', icon: 'clock' },
  { title: 'Real analytics', body: 'Daily and weekly trends, top links, referrers, browsers and device types in interactive charts.', icon: 'chart' },
  { title: 'QR codes built in', body: 'Every link gets a crisp, downloadable QR code. Scans are tracked like any other click.', icon: 'qr' },
  { title: 'Privacy first', body: 'We never store visitor IP addresses or full user agents — only coarse, anonymous categories.', icon: 'shield' },
]

export default function LandingPage() {
  const { status } = useAuth()
  const authed = status === 'authenticated'
  return (
    <>
      {/* Hero */}
      <section className="relative overflow-hidden">
        <div className="bg-grid absolute inset-0 [mask-image:radial-gradient(ellipse_at_top,black_40%,transparent_75%)]" aria-hidden />
        <div className="absolute -top-40 left-1/2 h-[480px] w-[880px] -translate-x-1/2 rounded-full bg-gradient-to-tr from-brand-200/50 via-sky-100/40 to-transparent blur-3xl" aria-hidden />
        <div className="relative mx-auto max-w-3xl px-4 pt-20 pb-16 text-center sm:px-6 sm:pt-28">
          <span className="inline-flex items-center gap-2 rounded-full border border-brand-200 bg-white/80 px-3 py-1 text-xs font-medium text-brand-700 shadow-sm">
            <span className="h-1.5 w-1.5 rounded-full bg-brand-500" /> Free link shortener with analytics
          </span>
          <h1 className="mt-6 text-4xl font-semibold tracking-tight text-balance text-slate-900 sm:text-6xl">
            Short links that <span className="bg-gradient-to-r from-brand-600 to-sky-500 bg-clip-text text-transparent">tell you something</span>
          </h1>
          <p className="mx-auto mt-5 max-w-xl text-lg text-pretty text-slate-600">
            Shorten any URL in a second, share it anywhere, and see exactly how it performs — without tracking your visitors.
          </p>
          <div className="mx-auto mt-10 max-w-2xl">
            <ShortenForm />
          </div>
          <p className="mt-4 text-sm text-slate-500">
            {authed ? (
              <>
                Links you create here also appear in your{' '}
                <Link to="/dashboard/links" className="font-medium text-brand-700 hover:underline">dashboard</Link>.
              </>
            ) : (
              'No account needed. Sign up to manage links, set aliases and unlock analytics.'
            )}
          </p>
        </div>
      </section>

      {/* How it works */}
      <section id="how-it-works" className="scroll-mt-20 border-t border-slate-200/70 bg-white py-20">
        <div className="mx-auto max-w-6xl px-4 sm:px-6">
          <div className="mx-auto max-w-2xl text-center">
            <p className="text-sm font-semibold text-brand-600">How it works</p>
            <h2 className="mt-2 text-3xl font-semibold tracking-tight text-slate-900">From long link to insight in three steps</h2>
          </div>
          <ol className="mt-12 grid gap-6 md:grid-cols-3">
            {steps.map((s, i) => (
              <li key={s.title} className="relative rounded-2xl border border-slate-200 bg-slate-50/50 p-6">
                <span className="absolute top-6 right-6 font-mono text-sm text-slate-300">0{i + 1}</span>
                <span className="flex h-10 w-10 items-center justify-center rounded-xl bg-brand-600 text-white shadow-sm shadow-brand-600/30">
                  <Icon name={s.icon} />
                </span>
                <h3 className="mt-5 font-semibold text-slate-900">{s.title}</h3>
                <p className="mt-2 text-sm leading-relaxed text-slate-600">{s.body}</p>
              </li>
            ))}
          </ol>
        </div>
      </section>

      {/* Features */}
      <section id="features" className="scroll-mt-20 py-20">
        <div className="mx-auto max-w-6xl px-4 sm:px-6">
          <div className="mx-auto max-w-2xl text-center">
            <p className="text-sm font-semibold text-brand-600">Features</p>
            <h2 className="mt-2 text-3xl font-semibold tracking-tight text-slate-900">Everything you need to share links with confidence</h2>
          </div>
          <div className="mt-12 grid gap-x-8 gap-y-10 sm:grid-cols-2 lg:grid-cols-3">
            {features.map((f) => (
              <div key={f.title} className="flex gap-4">
                <span className="flex h-10 w-10 shrink-0 items-center justify-center rounded-xl bg-white text-brand-600 shadow-sm ring-1 ring-slate-200">
                  <Icon name={f.icon} />
                </span>
                <div>
                  <h3 className="font-semibold text-slate-900">{f.title}</h3>
                  <p className="mt-1.5 text-sm leading-relaxed text-slate-600">{f.body}</p>
                </div>
              </div>
            ))}
          </div>
        </div>
      </section>

      {/* CTA */}
      <section className="px-4 pb-20 sm:px-6">
        <div className="relative mx-auto max-w-5xl overflow-hidden rounded-3xl bg-slate-900 px-6 py-14 text-center sm:px-12">
          <div className="absolute -top-24 -right-24 h-72 w-72 rounded-full bg-brand-500/30 blur-3xl" aria-hidden />
          <div className="absolute -bottom-24 -left-24 h-72 w-72 rounded-full bg-sky-500/20 blur-3xl" aria-hidden />
          <h2 className="relative text-3xl font-semibold tracking-tight text-white">Ready to see where your clicks come from?</h2>
          <p className="relative mx-auto mt-3 max-w-xl text-slate-300">Create a free account to manage every link in one place, with analytics, QR codes and custom aliases.</p>
          <div className="relative mt-8 flex flex-col justify-center gap-3 sm:flex-row">
            {authed ? (
              <Link to="/dashboard" className="inline-flex h-12 items-center justify-center rounded-xl bg-white px-6 font-medium text-slate-900 hover:bg-slate-100">
                Open your dashboard
              </Link>
            ) : (
              <>
                <Link to="/register" className="inline-flex h-12 items-center justify-center rounded-xl bg-white px-6 font-medium text-slate-900 hover:bg-slate-100">
                  Create free account
                </Link>
                <Link to="/login" className="inline-flex h-12 items-center justify-center rounded-xl border border-white/20 px-6 font-medium text-white hover:bg-white/10">
                  Log in
                </Link>
              </>
            )}
          </div>
        </div>
      </section>
    </>
  )
}
