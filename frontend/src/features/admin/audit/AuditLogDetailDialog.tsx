import type { ReactNode } from 'react'
import { Button, Dialog, StatusIndicator } from '../../../components/ui/index.ts'
import { useI18n } from '../../../core/i18n/index.ts'
import {
  auditActionLabel,
  auditActionTone,
  auditContextLabel,
  auditResourceLabel,
  formatAuditDetails,
} from './auditLogs.ts'
import type { AuditLogEntry } from './types.ts'

function Fact({ label, children }: { readonly label: string; readonly children: ReactNode }) {
  return (
    <div className="grid gap-1 py-2.5 sm:grid-cols-[11rem_1fr] sm:gap-4">
      <dt className="text-xs font-medium text-text-muted sm:pt-0.5">{label}</dt>
      <dd className="min-w-0 space-y-0.5 text-sm text-foreground">{children}</dd>
    </div>
  )
}

function Code({ children }: { readonly children: string }) {
  return <p className="break-all font-mono text-xs text-text-muted">{children}</p>
}

export interface AuditLogDetailDialogProps {
  readonly entry: AuditLogEntry | null
  readonly onClose: () => void
}

/** Everything recorded about one action. */
export function AuditLogDetailDialog({ entry, onClose }: AuditLogDetailDialogProps) {
  const { t, formatDate } = useI18n()
  if (entry === null) {
    return null
  }
  const details = formatAuditDetails(entry.details)
  const unknown = t('admin.audit.unknown')

  return (
    <Dialog
      open
      onClose={onClose}
      size="lg"
      title={t('admin.audit.detailTitle')}
      description={entry.summary}
      footer={
        <Button variant="secondary" onClick={onClose}>
          {t('common.close')}
        </Button>
      }
    >
      <dl className="divide-y divide-border">
        <Fact label={t('admin.audit.colTime')}>
          <time dateTime={entry.created_at}>
            {formatDate(entry.created_at, { dateStyle: 'full', timeStyle: 'long' })}
          </time>
        </Fact>
        <Fact label={t('admin.audit.colActor')}>
          <p>{entry.actor_name || unknown}</p>
          {entry.actor_email !== '' && <p className="break-all text-text-muted">{entry.actor_email}</p>}
          {entry.actor_id !== undefined && <Code>{entry.actor_id}</Code>}
        </Fact>
        <Fact label={t('admin.audit.colAction')}>
          <StatusIndicator
            variant="badge"
            tone={auditActionTone(entry.action)}
            label={auditActionLabel(entry.action, t)}
          />
          <Code>{entry.action}</Code>
        </Fact>
        <Fact label={t('admin.audit.colResource')}>
          <p>{auditResourceLabel(entry.resource_type, t)}</p>
          {entry.resource_id !== '' && <Code>{entry.resource_id}</Code>}
        </Fact>
        <Fact label={t('admin.audit.detailContext')}>
          <p>{auditContextLabel(entry.context_type, t)}</p>
          {entry.context_id !== undefined && <Code>{entry.context_id}</Code>}
        </Fact>
        <Fact label={t('admin.audit.colIp')}>
          <p className="font-mono text-xs tabular-nums">{entry.ip_address || unknown}</p>
        </Fact>
        <Fact label={t('admin.audit.detailUserAgent')}>
          <p className="break-words">{entry.user_agent || unknown}</p>
        </Fact>
        <Fact label={t('admin.audit.detailRequestId')}>
          {entry.request_id === '' ? unknown : <Code>{entry.request_id}</Code>}
        </Fact>
      </dl>
      <h3 className="mt-5 text-xs font-medium text-text-muted">{t('admin.audit.detailData')}</h3>
      {details === '' ? (
        <p className="mt-2 text-sm text-text-muted">{t('admin.audit.detailNoData')}</p>
      ) : (
        <pre
          tabIndex={0}
          aria-label={t('admin.audit.detailData')}
          className="mt-2 max-h-80 overflow-auto rounded-sm bg-surface-muted p-3 text-start font-mono text-xs leading-relaxed text-foreground focus-visible:outline-2 focus-visible:outline-primary"
        >
          {details}
        </pre>
      )}
    </Dialog>
  )
}
