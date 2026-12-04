import { useCallback, useMemo, useRef, useState, type ReactNode } from 'react'
import { ToastContext, type Toast, type ToastVariant } from './toast-context'

const styles: Record<ToastVariant, string> = {
  success: 'border-emerald-200 bg-white text-slate-800 [&_svg]:text-emerald-500',
  error: 'border-rose-200 bg-white text-slate-800 [&_svg]:text-rose-500',
  info: 'border-slate-200 bg-white text-slate-800 [&_svg]:text-brand-500',
}

const icons: Record<ToastVariant, string> = {
  success: 'M5 13l4 4L19 7',
  error: 'M12 9v4m0 4h.01M10.3 3.9L1.8 18a2 2 0 001.7 3h17a2 2 0 001.7-3L13.7 3.9a2 2 0 00-3.4 0z',
  info: 'M13 16h-1v-4h-1m1-4h.01M21 12a9 9 0 11-18 0 9 9 0 0118 0z',
}

export function ToastProvider({ children }: { children: ReactNode }) {
  const [toasts, setToasts] = useState<Toast[]>([])
  const nextId = useRef(1)

  const dismiss = useCallback((id: number) => setToasts((ts) => ts.filter((t) => t.id !== id)), [])

  const toast = useCallback(
    (message: string, variant: ToastVariant = 'info') => {
      const id = nextId.current++
      setToasts((ts) => [...ts.slice(-3), { id, message, variant }])
      window.setTimeout(() => dismiss(id), variant === 'error' ? 6000 : 3500)
    },
    [dismiss],
  )

  const value = useMemo(
    () => ({ toast, success: (m: string) => toast(m, 'success'), error: (m: string) => toast(m, 'error') }),
    [toast],
  )

  return (
    <ToastContext.Provider value={value}>
      {children}
      <div
        aria-live="polite"
        className="pointer-events-none fixed inset-x-0 bottom-0 z-[60] flex flex-col items-center gap-2 p-4 sm:items-end"
      >
        {toasts.map((t) => (
          <div
            key={t.id}
            role={t.variant === 'error' ? 'alert' : 'status'}
            className={`toast-in pointer-events-auto flex w-full max-w-sm items-start gap-3 rounded-xl border px-4 py-3 text-sm shadow-lg shadow-slate-900/5 ${styles[t.variant]}`}
          >
            <svg className="mt-0.5 h-4 w-4 shrink-0" fill="none" viewBox="0 0 24 24" stroke="currentColor" strokeWidth={2.2} aria-hidden>
              <path strokeLinecap="round" strokeLinejoin="round" d={icons[t.variant]} />
            </svg>
            <p className="flex-1">{t.message}</p>
            <button
              onClick={() => dismiss(t.id)}
              className="text-slate-400 hover:text-slate-600"
              aria-label="Dismiss notification"
            >
              ×
            </button>
          </div>
        ))}
      </div>
    </ToastContext.Provider>
  )
}
