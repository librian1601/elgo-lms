import { ArrowUpRight, Award, Download } from 'lucide-react'
import { useMemo, useState } from 'react'
import { Link } from 'react-router'
import {
  Button,
  Input,
  StatusIndicator,
  Table,
  TableBody,
  TableCell,
  TableEmpty,
  TableHead,
  TableHeaderCell,
  TableRow,
  buttonClassName,
} from '../../../components/ui/index.ts'
import { useI18n } from '../../../core/i18n/index.ts'
import { ConfirmDialog } from '../../courses/components/ConfirmDialog.tsx'
import { ErrorNotice } from '../../courses/components/Feedback.tsx'
import { toFormError } from '../../courses/utils/format.ts'
import { useCertificateDownload } from '../hooks/useCertificateDownload.ts'
import {
  useCourseCertificateMutations,
  useCourseCertificatesQuery,
} from '../hooks/useCertificateQueries.ts'
import { verifyCertificateRoute } from '../routes.ts'
import type { Certificate } from '../types.ts'
import { DAY_FORMAT, TIMESTAMP_FORMAT } from '../utils/dates.ts'
import { IssueCertificatesDialog } from './IssueCertificatesDialog.tsx'
import { RevokeCertificateDialog } from './RevokeCertificateDialog.tsx'

const COLUMN_COUNT = 6

export interface IssuedCertificatesPanelProps {
  readonly courseId: string
  /** Undefined while it is unknown whether the course issues certificates. */
  readonly enabled: boolean | undefined
  /** Whether the viewer may open the template and download other people's PDFs. */
  readonly canEditTemplate: boolean
  readonly canViewCompletion: boolean
  readonly templateLink: string
}

type OpenDialog =
  | { readonly kind: 'issue' }
  | { readonly kind: 'revoke' | 'reinstate'; readonly certificate: Certificate }

function matches(certificate: Certificate, needle: string): boolean {
  return (
    certificate.recipient_name.toLocaleLowerCase().includes(needle) ||
    certificate.code.toLocaleLowerCase().includes(needle)
  )
}

/** The certificates of a course, with issuing, revoking and reinstating. */
export function IssuedCertificatesPanel({
  courseId,
  enabled,
  canEditTemplate,
  canViewCompletion,
  templateLink,
}: IssuedCertificatesPanelProps) {
  const { t, locale, formatDate, formatNumber } = useI18n()
  const query = useCourseCertificatesQuery(courseId)
  const { issue, revoke, reinstate } = useCourseCertificateMutations(courseId)
  const download = useCertificateDownload()
  const [search, setSearch] = useState('')
  const [dialog, setDialog] = useState<OpenDialog | null>(null)
  const [notice, setNotice] = useState<string | null>(null)

  const certificates = useMemo(() => query.data?.items ?? [], [query.data])
  const needle = search.trim().toLocaleLowerCase()
  const shown = needle === '' ? certificates : certificates.filter((item) => matches(item, needle))
  const closeDialog = (): void => setDialog(null)
  const openDialog = (next: OpenDialog): void => {
    setNotice(null)
    setDialog(next)
  }

  return (
    <section className="space-y-4">
      <h2 className="sr-only">{t('certificates.views.issued')}</h2>
      <div className="flex flex-wrap items-start justify-between gap-3">
        <p className="max-w-prose text-sm text-text-muted">{t('certificates.issued.intro')}</p>
        <Button
          variant="primary"
          disabled={enabled === false || !query.isSuccess}
          onClick={() => openDialog({ kind: 'issue' })}
        >
          <Award className="h-4 w-4" aria-hidden="true" />
          <span>{t('certificates.issued.issue')}</span>
        </Button>
      </div>

      {enabled === false && (
        <div className="flex flex-wrap items-center justify-between gap-3 rounded-sm border border-warning bg-warning-soft px-4 py-3 text-sm text-warning-foreground">
          <span>{t('certificates.issued.disabledNotice')}</span>
          {canEditTemplate && (
            <Link to={templateLink} replace className={buttonClassName('secondary', 'sm')}>
              {t('certificates.issued.disabledNoticeAction')}
            </Link>
          )}
        </div>
      )}

      <div role="status" className="empty:hidden">
        {notice !== null && (
          <p className="rounded-sm border border-success bg-success-soft px-4 py-3 text-sm break-words text-success-foreground">
            {notice}
          </p>
        )}
      </div>
      {download.error !== null && <ErrorNotice message={download.error} />}
      {query.isError && (
        <ErrorNotice
          message={toFormError(query.error, {}, {}, locale).message}
          onRetry={() => void query.refetch()}
        />
      )}

      {certificates.length > 0 && (
        <div className="flex flex-wrap items-end justify-between gap-3">
          <div className="w-full max-w-sm">
            <Input
              type="search"
              label={t('certificates.issued.searchLabel')}
              value={search}
              onChange={(event) => setSearch(event.target.value)}
            />
          </div>
          <p className="text-sm text-text-muted tabular-nums">
            {t('certificates.issued.count', { count: formatNumber(certificates.length) })}
          </p>
        </div>
      )}

      {!query.isError && (
        <Table>
          <TableHead>
            <TableRow>
              <TableHeaderCell>{t('certificates.issued.colRecipient')}</TableHeaderCell>
              <TableHeaderCell>{t('certificates.issued.colCode')}</TableHeaderCell>
              <TableHeaderCell>{t('certificates.issued.colCompleted')}</TableHeaderCell>
              <TableHeaderCell>{t('certificates.issued.colIssued')}</TableHeaderCell>
              <TableHeaderCell>{t('certificates.issued.colStatus')}</TableHeaderCell>
              <TableHeaderCell className="text-end">
                {t('certificates.issued.colActions')}
              </TableHeaderCell>
            </TableRow>
          </TableHead>
          <TableBody>
            {query.isPending ? (
              <TableEmpty colSpan={COLUMN_COUNT} message={t('certificates.loading')} />
            ) : shown.length === 0 ? (
              <TableEmpty
                colSpan={COLUMN_COUNT}
                message={
                  needle === ''
                    ? t('certificates.issued.empty')
                    : t('certificates.issued.noMatch', { query: search.trim() })
                }
              />
            ) : (
              shown.map((certificate) => {
                const name = certificate.recipient_name
                const revoked = certificate.status === 'revoked'
                return (
                  <TableRow key={certificate.id}>
                    <TableCell>
                      <span className="block max-w-64 min-w-40">
                        <span className="block font-medium break-words">{name}</span>
                        {certificate.final_grade !== '' && (
                          <span className="block text-xs text-text-muted tabular-nums">
                            {t('certificates.issued.gradeShort', {
                              grade: certificate.final_grade,
                            })}
                          </span>
                        )}
                      </span>
                    </TableCell>
                    <TableCell mono className="whitespace-nowrap">
                      <span translate="no">{certificate.code}</span>
                    </TableCell>
                    <TableCell className="text-xs whitespace-nowrap text-text-muted tabular-nums">
                      {formatDate(certificate.completion_date, { ...DAY_FORMAT, month: 'short' })}
                    </TableCell>
                    <TableCell className="text-xs whitespace-nowrap text-text-muted tabular-nums">
                      <span className="block">
                        {formatDate(certificate.issued_at, { ...TIMESTAMP_FORMAT, month: 'short' })}
                      </span>
                      <span className="block">
                        {t(
                          certificate.auto_issued
                            ? 'certificates.issued.auto'
                            : 'certificates.issued.manual',
                        )}
                      </span>
                    </TableCell>
                    <TableCell>
                      <StatusIndicator
                        label={t(
                          revoked ? 'certificates.status.revoked' : 'certificates.status.valid',
                        )}
                        tone={revoked ? 'danger' : 'success'}
                      />
                      {revoked && (
                        <span className="mt-0.5 block max-w-56 text-xs break-words text-text-muted">
                          {certificate.revoke_reason}
                        </span>
                      )}
                    </TableCell>
                    <TableCell className="whitespace-nowrap">
                      <div className="flex items-center justify-end">
                        {canEditTemplate && (
                          <Button
                            variant="ghost"
                            size="sm"
                            loading={download.pendingId === certificate.id}
                            aria-label={t('certificates.downloadAria', { name })}
                            title={t('certificates.download')}
                            className="px-2"
                            onClick={() => void download.start(certificate)}
                          >
                            <Download className="h-4 w-4" aria-hidden="true" />
                          </Button>
                        )}
                        <Link
                          to={verifyCertificateRoute(certificate.code)}
                          target="_blank"
                          rel="noopener"
                          aria-label={t('certificates.viewVerificationAria', { name })}
                          title={t('certificates.viewVerification')}
                          className={buttonClassName('ghost', 'sm', 'px-2')}
                        >
                          <ArrowUpRight className="h-4 w-4 rtl:-scale-x-100" aria-hidden="true" />
                        </Link>
                        {revoked ? (
                          <Button
                            variant="ghost"
                            size="sm"
                            aria-label={t('certificates.issued.reinstateAria', { name })}
                            onClick={() => openDialog({ kind: 'reinstate', certificate })}
                          >
                            {t('certificates.issued.reinstate')}
                          </Button>
                        ) : (
                          <Button
                            variant="ghost-danger"
                            size="sm"
                            aria-label={t('certificates.issued.revokeAria', { name })}
                            onClick={() => openDialog({ kind: 'revoke', certificate })}
                          >
                            {t('certificates.issued.revoke')}
                          </Button>
                        )}
                      </div>
                    </TableCell>
                  </TableRow>
                )
              })
            )}
          </TableBody>
        </Table>
      )}

      {dialog?.kind === 'issue' && (
        <IssueCertificatesDialog
          courseId={courseId}
          certificates={certificates}
          canViewCompletion={canViewCompletion}
          onIssue={(userIds) => issue.mutateAsync(userIds)}
          onIssued={(summary) =>
            setNotice(
              t('certificates.issue.result', {
                issued: formatNumber(summary.issued),
                reinstated: formatNumber(summary.reinstated),
                existing: formatNumber(summary.existing),
              }),
            )
          }
          onClose={closeDialog}
        />
      )}
      {dialog?.kind === 'revoke' && (
        <RevokeCertificateDialog
          certificate={dialog.certificate}
          onRevoke={async (reason) => {
            await revoke.mutateAsync({ id: dialog.certificate.id, reason })
            setNotice(
              t('certificates.issued.revokedDone', { name: dialog.certificate.recipient_name }),
            )
          }}
          onClose={closeDialog}
        />
      )}
      {dialog?.kind === 'reinstate' && (
        <ConfirmDialog
          title={t('certificates.reinstate.title')}
          confirmLabel={t('certificates.reinstate.confirm')}
          pendingLabel={t('certificates.reinstate.pending')}
          tone="primary"
          errorByCode={{ certificate_not_revoked: t('certificates.error.notRevoked') }}
          onConfirm={async () => {
            await reinstate.mutateAsync(dialog.certificate.id)
            setNotice(
              t('certificates.issued.reinstatedDone', { name: dialog.certificate.recipient_name }),
            )
          }}
          onClose={closeDialog}
        >
          <p className="break-words">
            {t('certificates.reinstate.body', {
              name: dialog.certificate.recipient_name,
              code: dialog.certificate.code,
            })}
          </p>
        </ConfirmDialog>
      )}
    </section>
  )
}
