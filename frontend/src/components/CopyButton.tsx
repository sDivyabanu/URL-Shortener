import { useCopyToClipboard } from '../hooks/useCopyToClipboard'
import { useToast } from '../hooks/useToast'
import { Icon } from './ui/Icon'

export function CopyButton({ text, label = 'Copy', compact = false }: { text: string; label?: string; compact?: boolean }) {
  const { copied, copy } = useCopyToClipboard()
  const toast = useToast()
  const onClick = async () => {
    if (!(await copy(text))) toast.error('Could not copy to clipboard')
  }
  if (compact) {
    return (
      <button
        type="button"
        onClick={onClick}
        className={`inline-flex h-8 w-8 items-center justify-center rounded-lg transition-colors ${copied ? 'bg-emerald-50 text-emerald-600' : 'text-slate-400 hover:bg-slate-100 hover:text-slate-700'}`}
        aria-label={copied ? 'Copied' : `Copy ${text}`}
        title={copied ? 'Copied!' : 'Copy link'}
      >
        <Icon name={copied ? 'check' : 'copy'} className="h-4 w-4" />
      </button>
    )
  }
  return (
    <button
      type="button"
      onClick={onClick}
      className={`inline-flex h-10 items-center gap-2 rounded-lg px-4 text-sm font-medium transition-colors ${copied ? 'bg-emerald-600 text-white' : 'bg-slate-900 text-white hover:bg-slate-800'}`}
    >
      <Icon name={copied ? 'check' : 'copy'} className="h-4 w-4" />
      <span aria-live="polite">{copied ? 'Copied!' : label}</span>
    </button>
  )
}
