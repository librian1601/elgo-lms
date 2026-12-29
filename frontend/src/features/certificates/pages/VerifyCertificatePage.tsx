import { BadgeCheck, Ban, SearchX } from 'lucide-react'
import type { LucideIcon } from 'lucide-react'
import { useId, useState } from 'react'
import type { FormEvent, ReactNode } from 'react'
import { Link, useNavigate, useParams } from 'react-router'
import { ApiError } from '../../../api/types.ts'
import { Button, Input, buttonClassName, cn } from '../../../components/ui/index.ts'
import { useI18n } from '../../../core/i18n/index.ts'
import { ErrorNotice } from '../../courses/components/Feedback.tsx'
import { toFormError } from '../../courses/utils/format.ts'
import { useCertificateVerificationQuery } from '../hooks/useCertificateQueries.ts'
import { VERIFY_CERTIFICATE_ROUTE, verifyCertificateRoute } from '../routes.ts'
import type { CertificateVerification } from '../types.ts'
import { formatCertificateCode, isCertificateCode } from '../utils/certificateTemplate.ts'
import { DAY_FORMAT, TIMESTAMP_FORMAT } from '../utils/dates.ts'

type VerdictTone = 'valid' | 'revoked' | 'missing'

const VERDICT_STYLES: Readonly<
  Record<VerdictTone, { readonly icon: LucideIcon; readonly className: string }>
> = {
  valid: { icon: BadgeCheck, className: 'border-success bg-success-soft text-success-foreground' },
  revoked: { icon: Ban, className: 'border-danger bg-danger-soft text-danger-foreground' },
  missing: { icon: SearchX, className: 'border-warning bg-warning-soft text-warning-foreground' },
}

/** The answer comes first and in words, not by color alone. */
function Verdict({
  tone,
  title,
  body,
}: {
  readonly tone: VerdictTone
  readonly title: string
  readonly body: string
}) {
  const { icon: Icon, className } = VERDICT_STYLES[tone]
  return (
    <div role="status" className={cn('flex items-start gap-4 border-b p-6 sm:p-8', className)}>
      <Icon className="mt-0.5 h-9 w-9 shrink-0" strokeWidth={1.5} aria-hidden="true" />
      <div className="min-w-0 space-y-1">
        <h2 className="font-display text-2xl leading-tight font-medium tracking-tight">{title}</h2>
        <p className="text-sm break-words">{body}</p>
      </div>
    </div>
  )
}

function Fact({ label, children }: { readonly label: string; readonly children: ReactNode }) {
  return (
    <div className="grid gap-1 py-3.5 sm:grid-cols-[12rem_minmax(0,1fr)] sm:gap-4">
      <dt className="text-sm text-text-muted">{label}</dt>
      <dd className="text-sm font-medium break-words text-foreground">{children}</dd>
    </div>
  )
}

function CodeForm({ initialCode }: { readonly initialCode: string }) {
  const { t } = useI18n()
  const navigate = useNavigate()
  const inputId = useId()
  const [value, setValue] = useState(initialCode)
  const [invalid, setInvalid] = useState(false)

  const submit = (event: FormEvent): void => {
    event.preventDefault()
    const code = formatCertificateCode(value)
    if (!isCertificateCode(code)) {
      setInvalid(true)
      document.getElementById(inputId)?.focus()
      return
    }
    setValue(code)
    void navigate(verifyCertificateRoute(code))
  }

  return (
    <form onSubmit={submit} noValidate className="space-y-4">
      <Input
        id={inputId}
        label={t('certificates.verify.codeLabel')}
        hint={t('certificates.verify.codeHint')}
        error={invalid ? t('certificates.verify.codeInvalid') : undefined}
        mono
        value={value}
        autoComplete="off"
        autoCapitalize="characters"
        spellCheck={false}
        onChange={(event) => {
          setValue(event.target.value)
          setInvalid(false)
        }}
      />
      <Button type="submit" variant="primary">
        {t('certificates.verify.submit')}
      </Button>
    </form>
  )
}

function Result({ result }: { readonly result: CertificateVerification }) {
  const { t, formatDate } = useI18n()
  const revoked = result.status === 'revoked'
  return (
    <>
      <Verdict
        tone={revoked ? 'revoked' : 'valid'}
        title={t(revoked ? 'certificates.verify.revokedTitle' : 'certificates.verify.validTitle')}
        body={
          revoked
            ? t('certificates.verify.revokedBody')
            : result.institution_name === ''
              ? t('certificates.verify.validBodyPlain')
              : t('certificates.verify.validBody', { institution: result.institution_name })
        }
      />
      <div className="space-y-5 p-6 sm:p-8">
        {revoked && (
          <dl className="divide-y divide-border border-b border-border">
            {result.revoked_at !== undefined && (
              <Fact label={t('certificates.verify.revokedAt')}>
                {formatDate(result.revoked_at, TIMESTAMP_FORMAT)}
              </Fact>
            )}
            <Fact label={t('certificates.verify.revokeReason')}>{result.revoke_reason ?? ''}</Fact>
          </dl>
        )}
        <div className="space-y-1">
          <p className="text-sm text-text-muted">{t('certificates.verify.recipient')}</p>
          <p className="font-display text-3xl leading-tight font-medium tracking-tight break-words text-foreground">
            {result.recipient_name}
          </p>
        </div>
        <dl className="divide-y divide-border border-y border-border">
          <Fact label={t('certificates.verify.course')}>{result.course_title}</Fact>
          {result.institution_name !== '' && (
            <Fact label={t('certificates.verify.institution')}>{result.institution_name}</Fact>
          )}
          <Fact label={t('certificates.verify.completionDate')}>
            {formatDate(result.completion_date, DAY_FORMAT)}
          </Fact>
          <Fact label={t('certificates.verify.issuedAt')}>
            {formatDate(result.issued_at, TIMESTAMP_FORMAT)}
          </Fact>
          <Fact label={t('certificates.verify.codeLabel')}>
            <span translate="no" className="font-mono">
              {result.code}
            </span>
          </Fact>
        </dl>
        {!revoked && (
          <p className="text-sm text-text-muted">{t('certificates.verify.compare')}</p>
        )}
        <Link to={VERIFY_CERTIFICATE_ROUTE} className={buttonClassName('secondary')}>
          {t('certificates.verify.another')}
        </Link>
      </div>
    </>
  )
}

function Lookup({ code }: { readonly code: string }) {
  const { t, locale } = useI18n()
  const query = useCertificateVerificationQuery(code)

  if (query.isPending) {
    return (
      <p role="status" className="p-6 text-sm text-text-muted sm:p-8">
        {t('certificates.verify.checking')}
      </p>
    )
  }
  if (query.isError) {
    if (query.error instanceof ApiError && query.error.status === 404) {
      return (
        <>
          <Verdict
            tone="missing"
            title={t('certificates.verify.notFoundTitle')}
            body={t('certificates.verify.notFoundBody')}
          />
          <div className="p-6 sm:p-8">
            <CodeForm initialCode={code} />
          </div>
        </>
      )
    }
    return (
      <div className="space-y-6 p-6 sm:p-8">
        <ErrorNotice
          message={
            toFormError(
              query.error,
              { 429: t('certificates.verify.rateLimited') },
              {},
              locale,
            ).message
          }
          onRetry={() => void query.refetch()}
        />
        <CodeForm initialCode={code} />
      </div>
    )
  }
  return <Result result={query.data} />
}

/** Public. Opened by scanning a certificate, or empty to type a code. */
export function VerifyCertificatePage() {
  const { t } = useI18n()
  const params = useParams()
  const code = formatCertificateCode(params['code'] ?? '')

  return (
    <div className="mx-auto max-w-2xl space-y-6 sm:py-4">
      <header className="space-y-2">
        <h1 className="font-display text-2xl font-medium tracking-tight text-foreground sm:text-3xl">
          {t('certificates.verify.title')}
        </h1>
        {code === '' && (
          <p className="max-w-prose text-sm text-text-muted">{t('certificates.verify.intro')}</p>
        )}
      </header>
      <div className="overflow-hidden rounded-md border border-border bg-surface shadow-card">
        {code === '' ? (
          <div className="p-6 sm:p-8">
            <CodeForm initialCode="" />
          </div>
        ) : (
          <Lookup key={code} code={code} />
        )}
      </div>
    </div>
  )
}
