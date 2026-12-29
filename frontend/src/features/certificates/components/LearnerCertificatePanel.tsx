import { useI18n } from '../../../core/i18n/index.ts'
import { ErrorNotice } from '../../courses/components/Feedback.tsx'
import { toFormError } from '../../courses/utils/format.ts'
import { useCertificateDownload } from '../hooks/useCertificateDownload.ts'
import { useMyCourseCertificateQuery } from '../hooks/useCertificateQueries.ts'
import { CertificateCard } from './CertificateCard.tsx'

/** A student's own certificate in one course. */
export function LearnerCertificatePanel({ courseId }: { readonly courseId: string }) {
  const { t, locale } = useI18n()
  const query = useMyCourseCertificateQuery(courseId, true)
  const download = useCertificateDownload()

  if (query.isPending) {
    return (
      <p aria-live="polite" className="text-sm text-text-muted">
        {t('certificates.loading')}
      </p>
    )
  }
  if (query.isError) {
    return (
      <ErrorNotice
        message={toFormError(query.error, {}, {}, locale).message}
        onRetry={() => void query.refetch()}
      />
    )
  }
  const { certificate, enabled } = query.data
  if (certificate === undefined) {
    return (
      <p className="text-sm text-text-muted">
        {t(enabled ? 'certificates.learner.notIssued' : 'certificates.learner.notEnabled')}
      </p>
    )
  }
  return (
    <section className="max-w-2xl space-y-4">
      <div className="space-y-1">
        <h2 className="font-display text-lg font-medium text-foreground">
          {t('certificates.learner.title')}
        </h2>
        {certificate.status === 'valid' && (
          <p className="text-sm text-text-muted">{t('certificates.learner.intro')}</p>
        )}
      </div>
      {download.error !== null && <ErrorNotice message={download.error} />}
      <CertificateCard certificate={certificate} download={download} />
    </section>
  )
}
