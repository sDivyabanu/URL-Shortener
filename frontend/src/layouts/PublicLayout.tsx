import { useState } from 'react'
import { Link, NavLink, Outlet } from 'react-router'
import { Logo } from '../components/ui/Logo'
import { Icon } from '../components/ui/Icon'
import { useAuth } from '../hooks/useAuth'

export function PublicLayout() {
  const { status } = useAuth()
  const [open, setOpen] = useState(false)
  const authed = status === 'authenticated'

  const navLink = ({ isActive }: { isActive: boolean }) =>
    `text-sm font-medium transition-colors ${isActive ? 'text-slate-900' : 'text-slate-600 hover:text-slate-900'}`

  return (
    <div className="flex min-h-screen flex-col">
      <a href="#main" className="sr-only focus:not-sr-only focus:absolute focus:top-2 focus:left-2 focus:z-50 focus:rounded-lg focus:bg-white focus:px-3 focus:py-2 focus:shadow">
        Skip to content
      </a>
      <header className="sticky top-0 z-40 border-b border-slate-200/70 bg-white/80 backdrop-blur-md">
        <div className="mx-auto flex h-16 max-w-6xl items-center justify-between px-4 sm:px-6">
          <Logo />
          <nav className="hidden items-center gap-8 md:flex" aria-label="Main">
            <a href="/#how-it-works" className="text-sm font-medium text-slate-600 hover:text-slate-900">
              How it works
            </a>
            <a href="/#features" className="text-sm font-medium text-slate-600 hover:text-slate-900">
              Features
            </a>
            <a href="/api/docs" className="text-sm font-medium text-slate-600 hover:text-slate-900">
              API
            </a>
          </nav>
          <div className="hidden items-center gap-2 md:flex">
            {authed ? (
              <Link to="/dashboard" className="inline-flex h-9 items-center gap-1.5 rounded-lg bg-brand-600 px-4 text-sm font-medium text-white hover:bg-brand-700">
                Dashboard <Icon name="arrowRight" className="h-4 w-4" />
              </Link>
            ) : (
              <>
                <NavLink to="/login" className={navLink}>
                  Log in
                </NavLink>
                <Link to="/register" className="ml-3 inline-flex h-9 items-center rounded-lg bg-slate-900 px-4 text-sm font-medium text-white hover:bg-slate-800">
                  Sign up free
                </Link>
              </>
            )}
          </div>
          <button
            className="rounded-lg p-2 text-slate-600 hover:bg-slate-100 md:hidden"
            onClick={() => setOpen((o) => !o)}
            aria-expanded={open}
            aria-controls="mobile-nav"
            aria-label={open ? 'Close menu' : 'Open menu'}
          >
            <Icon name={open ? 'close' : 'menu'} />
          </button>
        </div>
        {open && (
          <nav id="mobile-nav" className="border-t border-slate-100 bg-white px-4 py-4 md:hidden" aria-label="Mobile">
            <div className="flex flex-col gap-3" onClick={() => setOpen(false)}>
              <a href="/#how-it-works" className="text-sm font-medium text-slate-700">How it works</a>
              <a href="/#features" className="text-sm font-medium text-slate-700">Features</a>
              {authed ? (
                <Link to="/dashboard" className="mt-2 rounded-lg bg-brand-600 px-4 py-2.5 text-center text-sm font-medium text-white">
                  Go to dashboard
                </Link>
              ) : (
                <div className="mt-2 grid grid-cols-2 gap-2">
                  <Link to="/login" className="rounded-lg border border-slate-200 px-4 py-2.5 text-center text-sm font-medium text-slate-700">Log in</Link>
                  <Link to="/register" className="rounded-lg bg-slate-900 px-4 py-2.5 text-center text-sm font-medium text-white">Sign up</Link>
                </div>
              )}
            </div>
          </nav>
        )}
      </header>

      <main id="main" className="flex-1">
        <Outlet />
      </main>

      <footer className="border-t border-slate-200 bg-white">
        <div className="mx-auto flex max-w-6xl flex-col items-center justify-between gap-4 px-4 py-8 text-sm text-slate-500 sm:flex-row sm:px-6">
          <Logo />
          <p>Short links, honest analytics. No IP addresses stored.</p>
          <p>© {new Date().getFullYear()} Snip</p>
        </div>
      </footer>
    </div>
  )
}
