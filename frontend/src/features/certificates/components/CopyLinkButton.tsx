import { Check, Link2 } from 'lucide-react'
import { useEffect, useState } from 'react'
import { Button } from '../../../components/ui/index.ts'
import { useI18n } from '../../../core/i18n/index.ts'

type CopyState = 'idle' | 'copied' | 'failed'

/** Copies the public address that the QR code on the certificate points to. */
export function CopyLinkButton({ url }: { readonly url: string }) {
  const { t } = useI18n()
  const [state, setState] = useState<CopyState>('idle')

  useEffect(() => {
    if (state !== 'copied') {
      return
    }
    const timer = window.setTimeout(() => setState('idle'), 2_500)
    return () => window.clearTimeout(timer)
  }, [state])

  const copy = async (): Promise<void> => {
    try {
      await navigator.clipboard.writeText(url)
      setState('copied')
    } catch {
      // No permission, or a page served without HTTPS.
      setState('failed')
    }
  }

  return (
    <>
      <Button size="sm" onClick={() => void copy()}>
        {state === 'copied' ? (
          <Check className="h-3.5 w-3.5" aria-hidden="true" />
        ) : (
          <Link2 className="h-3.5 w-3.5" aria-hidden="true" />
        )}
        <span aria-live="polite">
          {state === 'copied' ? t('certificates.linkCopied') : t('certificates.copyLink')}
        </span>
      </Button>
      {state === 'failed' && (
        <p role="alert" className="basis-full text-xs text-danger">
          {t('certificates.copyFailed')}
        </p>
      )}
    </>
  )
}
