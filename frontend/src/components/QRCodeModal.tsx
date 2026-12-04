import { useState } from 'react'
import { Modal } from './ui/Modal'
import { Icon } from './ui/Icon'
import { Spinner } from './ui/Spinner'
import { CopyButton } from './CopyButton'
import { urlService } from '../services/urlService'
import { prettyUrl } from '../utils/format'
import type { ShortURL } from '../types'

export function QRCodeModal({ url, onClose }: { url: ShortURL | null; onClose: () => void }) {
  const [loaded, setLoaded] = useState(false)
  if (!url) return null
  return (
    <Modal open onClose={onClose} title="QR code" description={prettyUrl(url.short_url)} size="sm">
      <div className="flex flex-col items-center">
        <div className="relative flex h-64 w-64 items-center justify-center rounded-2xl border border-slate-200 bg-white p-3">
          {!loaded && <Spinner className="h-6 w-6 text-brand-600" />}
          <img
            src={urlService.qrCodeUrl(url.short_code, 512)}
            alt={`QR code for ${url.short_url}`}
            onLoad={() => setLoaded(true)}
            className={`h-full w-full ${loaded ? '' : 'hidden'}`}
          />
        </div>
        <p className="mt-3 text-center text-sm text-slate-500">Scanning opens your short link, so every scan is counted in analytics.</p>
        <div className="mt-5 flex w-full gap-2">
          <a
            href={urlService.qrCodeUrl(url.short_code, 1024, true)}
            className="inline-flex h-10 flex-1 items-center justify-center gap-2 rounded-lg bg-brand-600 text-sm font-medium text-white hover:bg-brand-700"
          >
            <Icon name="download" className="h-4 w-4" /> Download PNG
          </a>
          <CopyButton text={url.short_url} label="Copy link" />
        </div>
      </div>
    </Modal>
  )
}
