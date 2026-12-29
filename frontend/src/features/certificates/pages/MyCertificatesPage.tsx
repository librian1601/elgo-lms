import { Link } from 'react-router'
import { buttonClassName } from '../../../components/ui/index.ts'
import { useI18n } from '../../../core/i18n/index.ts'
import { ErrorNotice } from '../../courses/components/Feedback.tsx'
import { toFormError } from '../../courses/utils/format.ts'
import { CertificateCard } from '../components/CertificateCard.tsx'
import { useCertificateDownload } from '../hooks/useCertificateDownload.ts'
import { useMyCertificatesQuery } from '../hooks/useCertificateQueries.ts'

export function MyCertificatesPage() {
  const { t, locale } = useI18n()
  const query = useMyCertificatesQuery()
  const download = useCertificateDownload()

  return (
    <div className="space-y-6">
      <header className="space-y-2">
        <h1 className="font-display text-2xl font-medium tracking-tight text-foreground sm:text-3xl">
          {t('certificates.mine.title')}
        </h1>
        <p className="max-w-prose text-sm text-text-muted">{t('certificates.mine.intro')}</p>
      </header>

      {download.error !== null && <ErrorNotice message={download.error} />}

      {query.isPending ? (
        <div role="status" className="grid gap-5 md:grid-cols-2">
          <span className="sr-only">{t('certificates.loading')}</span>
          {[0, 1].map((index) => (
            <div
              key={index}
              className="h-64 animate-pulse rounded-md border border-border bg-surface motion-reduce:animate-none"
            />
          ))}
        </div>
      ) : query.isError ? (
        <ErrorNotice
          message={toFormError(query.error, {}, {}, locale).message}
          onRetry={() => void query.refetch()}
        />
      ) : query.data.items.length === 0 ? (
        <section className="space-y-3 border-y border-border py-10">
          <h2 className="font-display text-lg font-medium text-foreground">
            {t('certificates.mine.emptyTitle')}
          </h2>
          <p className="max-w-prose text-sm text-text-muted">{t('certificates.mine.empty')}</p>
          <Link to="/my-courses" className={buttonClassName('secondary')}>
            {t('certificates.mine.openCourses')}
          </Link>
        </section>
      ) : (
        <ul className="grid gap-5 md:grid-cols-2">
          {query.data.items.map((certificate) => (
            <li key={certificate.id}>
              <CertificateCard certificate={certificate} download={download} linkCourse />
            </li>
          ))}
        </ul>
      )}
    </div>
  )
}
