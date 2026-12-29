import { ArrowUpRight, Download } from 'lucide-react'
import { Link } from 'react-router'
import { Button, StatusIndicator, buttonClassName } from '../../../components/ui/index.ts'
import { useI18n } from '../../../core/i18n/index.ts'
import type { CertificateDownload } from '../hooks/useCertificateDownload.ts'
import { verifyCertificateRoute } from '../routes.ts'
import type { Certificate } from '../types.ts'
import { DAY_FORMAT, TIMESTAMP_FORMAT } from '../utils/dates.ts'
import { CopyLinkButton } from './CopyLinkButton.tsx'

export interface CertificateCardProps {
  readonly certificate: Certificate
  readonly download: CertificateDownload
  /** Links the course title; left out inside the course itself. */
  readonly linkCourse?: boolean
}

/** One certificate as its holder sees it. */
export function CertificateCard({ certificate, download, linkCourse = false }: CertificateCardProps) {
  const { t, formatDate } = useI18n()
  const revoked = certificate.status === 'revoked'
  const pending = download.pendingId === certificate.id

  return (
    <article className="flex h-full flex-col rounded-md border border-border bg-surface shadow-card">
      <div className="flex-1 space-y-4 p-5 sm:p-6">
        <div className="space-y-1.5">
          <StatusIndicator
            label={t(revoked ? 'certificates.status.revoked' : 'certificates.status.valid')}
            tone={revoked ? 'danger' : 'success'}
          />
          <h3 className="font-display text-xl leading-snug font-medium tracking-tight break-words text-foreground">
            {linkCourse ? (
              <Link
                to={`/courses/${certificate.course_id}`}
                className="rounded-sm underline-offset-4 hover:underline focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-primary"
              >
                {certificate.course_title}
              </Link>
            ) : (
              certificate.course_title
            )}
          </h3>
          {certificate.institution_name !== '' && (
            <p className="text-sm break-words text-text-muted">{certificate.institution_name}</p>
          )}
        </div>
        <div className="space-y-1 text-sm text-text-muted">
          <p className="font-medium break-words text-foreground">{certificate.recipient_name}</p>
          <p>
            {t('certificates.completedOn', {
              date: formatDate(certificate.completion_date, DAY_FORMAT),
            })}
          </p>
          {certificate.final_grade !== '' && (
            <p className="tabular-nums">
              {t('certificates.finalGrade', { grade: certificate.final_grade })}
            </p>
          )}
          <p translate="no" className="pt-1 font-mono text-xs text-foreground">
            <span className="sr-only">{t('certificates.codeLabel')}: </span>
            <span>{certificate.code}</span>
          </p>
        </div>
        {revoked && (
          <p className="border-s-2 border-danger ps-3 text-sm break-words text-foreground">
            {t('certificates.revokedNotice', {
              date: formatDate(certificate.revoked_at ?? '', TIMESTAMP_FORMAT),
              reason: certificate.revoke_reason ?? '',
            })}
          </p>
        )}
      </div>
      <div className="flex flex-wrap items-center gap-2 border-t border-border px-5 py-3.5 sm:px-6">
        {!revoked && (
          <Button
            variant="primary"
            size="sm"
            loading={pending}
            aria-label={t('certificates.downloadAria', { name: certificate.course_title })}
            onClick={() => void download.start(certificate)}
          >
            <Download className="h-3.5 w-3.5" aria-hidden="true" />
            <span>{pending ? t('certificates.downloading') : t('certificates.download')}</span>
          </Button>
        )}
        <Link
          to={verifyCertificateRoute(certificate.code)}
          aria-label={t('certificates.viewVerificationAria', { name: certificate.course_title })}
          className={buttonClassName('secondary', 'sm')}
        >
          <span>{t('certificates.viewVerification')}</span>
          <ArrowUpRight className="h-3.5 w-3.5 rtl:-scale-x-100" aria-hidden="true" />
        </Link>
        <CopyLinkButton url={certificate.verification_url} />
      </div>
    </article>
  )
}
