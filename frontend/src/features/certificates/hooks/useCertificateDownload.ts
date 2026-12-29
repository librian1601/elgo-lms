import { useState } from 'react'
import { useI18n } from '../../../core/i18n/index.ts'
import { triggerBlobDownload } from '../../courses/utils/courseTransfer.ts'
import { toFormError } from '../../courses/utils/format.ts'
import { downloadCertificate } from '../api.ts'
import type { Certificate } from '../types.ts'

export interface CertificateDownload {
  /** The certificate that is being fetched, or null. */
  readonly pendingId: string | null
  readonly error: string | null
  readonly start: (certificate: Certificate) => Promise<void>
}

/** Fetches a certificate PDF with the session's token and hands it to the browser. */
export function useCertificateDownload(): CertificateDownload {
  const { t, locale } = useI18n()
  const [pendingId, setPendingId] = useState<string | null>(null)
  const [error, setError] = useState<string | null>(null)

  const start = async (certificate: Certificate): Promise<void> => {
    setPendingId(certificate.id)
    setError(null)
    try {
      const file = await downloadCertificate(certificate.id)
      triggerBlobDownload(file.blob, file.filename ?? `${certificate.code.toLowerCase()}.pdf`)
    } catch (cause: unknown) {
      setError(
        toFormError(
          cause,
          {},
          { certificate_revoked: t('certificates.error.revoked') },
          locale,
        ).message,
      )
    } finally {
      setPendingId(null)
    }
  }

  return { pendingId, error, start }
}
