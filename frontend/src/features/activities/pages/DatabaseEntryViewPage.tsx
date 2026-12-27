import {
  ArrowLeft,
  CheckCircle2,
  ChevronLeft,
  ChevronRight,
  Clock,
  Download,
  ExternalLink,
  Pencil,
  Trash2,
} from 'lucide-react'
import { useState } from 'react'
import { Link, useNavigate, useParams } from 'react-router'
import { Breadcrumbs } from '../../../components/layout/Breadcrumbs.tsx'
import type { BreadcrumbItem } from '../../../components/layout/breadcrumbItem.ts'
import { useReturnToState } from '../../../components/layout/formPageNavigation.ts'
import { Button, buttonClassName } from '../../../components/ui/index.ts'
import { SafeContent } from '../../../components/ui/SafeContent.tsx'
import { useI18n } from '../../../core/i18n/index.ts'
import { ConfirmDialog } from '../../courses/components/ConfirmDialog.tsx'
import { ErrorNotice } from '../../courses/components/Feedback.tsx'
import { useCourseQuery } from '../../courses/hooks/useCourseQueries.ts'
import { toFormError } from '../../courses/utils/format.ts'
import { courseCrumb } from '../../courses/utils/routes.ts'
import { buildEntryValueMap, isSafeHttpUrl } from '../database/guards.ts'
import type { DatabaseEntryValue, DatabaseField } from '../database/types.ts'
import {
  useDatabaseEntryQuery,
  useDatabaseMutations,
  useDatabaseQuery,
} from '../database/useDatabaseQueries.ts'
import {
  activityRoute,
  databaseEntryRoute,
  editDatabaseEntryRoute,
  formatBytes,
  formatDateTime,
  formatScore,
} from '../utils/format.ts'

function EntryFieldDisplay({
  field,
  value,
}: {
  readonly field: DatabaseField
  readonly value: DatabaseEntryValue | undefined
}) {
  const { t, locale } = useI18n()

  if (value === undefined) {
    return <p className="text-sm text-text-muted">—</p>
  }

  switch (field.field_type) {
    case 'text':
      return <p className="text-sm text-text">{value.value_text ?? '—'}</p>
    case 'textarea':
      return value.value_text !== undefined && value.value_text.trim() !== '' ? (
        <SafeContent content={value.value_text} format="html" />
      ) : (
        <p className="text-sm text-text-muted">—</p>
      )
    case 'number':
      return (
        <p className="font-mono text-sm tabular-nums text-text">
          {value.value_number !== undefined ? formatScore(value.value_number, locale) : '—'}
        </p>
      )
    case 'date':
      return (
        <p className="font-mono text-sm tabular-nums text-text">
          {value.value_date ?? '—'}
        </p>
      )
    case 'url': {
      const raw = value.value_text ?? ''
      if (raw === '' || !isSafeHttpUrl(raw)) {
        return <p className="text-sm text-text-muted">—</p>
      }
      return (
        <a
          href={raw}
          target="_blank"
          rel="noopener noreferrer"
          className="inline-flex items-center gap-1.5 text-sm text-primary underline-offset-2 hover:underline break-all"
        >
          <span>{raw}</span>
          <ExternalLink className="h-3.5 w-3.5 shrink-0" aria-hidden="true" />
        </a>
      )
    }
    case 'select':
      return value.value_text !== undefined ? (
        <span className="inline-block rounded-sm bg-surface-muted px-2.5 py-1 text-xs font-medium text-text">
          {value.value_text}
        </span>
      ) : (
        <p className="text-sm text-text-muted">—</p>
      )
    case 'multiselect': {
      const opts = value.value_options ?? []
      if (opts.length === 0) {
        return <p className="text-sm text-text-muted">—</p>
      }
      return (
        <div className="flex flex-wrap gap-1.5">
          {opts.map((opt) => (
            <span
              key={opt}
              className="rounded-sm bg-surface-muted px-2.5 py-1 text-xs font-medium text-text"
            >
              {opt}
            </span>
          ))}
        </div>
      )
    }
    case 'checkbox':
      return (
        <p className="text-sm font-medium text-text">
          {value.value_bool === true
            ? t('activity.database.boolYes')
            : t('activity.database.boolNo')}
        </p>
      )
    case 'file':
      return value.file !== undefined ? (
        <a
          href={value.file.download_url}
          className={buttonClassName('secondary', 'sm')}
        >
          <Download className="h-4 w-4" aria-hidden="true" />
          <span>{value.file.file_name}</span>
          <span className="font-mono text-xs tabular-nums text-text-muted">
            ({formatBytes(value.file.file_size, locale)})
          </span>
        </a>
      ) : (
        <p className="text-sm text-text-muted">—</p>
      )
    case 'image':
      return value.file !== undefined ? (
        <div className="space-y-2">
          <img
            src={value.file.download_url}
            alt={value.file.file_name}
            className="max-h-96 max-w-full rounded-md border border-border object-contain bg-surface-muted/40"
          />
          <div>
            <a
              href={value.file.download_url}
              className="inline-flex items-center gap-1.5 text-xs text-primary underline-offset-2 hover:underline"
            >
              <Download className="h-3.5 w-3.5" aria-hidden="true" />
              <span>
                {value.file.file_name} ({formatBytes(value.file.file_size, locale)})
              </span>
            </a>
          </div>
        </div>
      ) : (
        <p className="text-sm text-text-muted">—</p>
      )
  }
}

export function DatabaseEntryViewPage() {
  const { t, locale } = useI18n()
  const navigate = useNavigate()
  const returnTo = useReturnToState()
  const { courseId = '', activityId = '', entryId = '' } = useParams()

  const courseQuery = useCourseQuery(courseId)
  const dbQuery = useDatabaseQuery(activityId)
  const entryQuery = useDatabaseEntryQuery(activityId, entryId)
  const { approveEntry, deleteEntry } = useDatabaseMutations(activityId)

  const [deleting, setDeleting] = useState(false)
  const [actionError, setActionError] = useState<string | null>(null)

  const backToDb = activityRoute({ course_id: courseId, id: activityId })
  const activityTitle = dbQuery.data?.activity.title ?? t('activity.module.database.name')

  const breadcrumbs: BreadcrumbItem[] = [
    ...(courseQuery.data !== undefined ? [courseCrumb(courseQuery.data)] : []),
    { label: activityTitle, to: backToDb },
    { label: t('activity.database.entryDetailTitle') },
  ]

  if (entryQuery.isPending) {
    return (
      <div className="mx-auto w-full max-w-4xl space-y-5">
        <Breadcrumbs items={breadcrumbs} />
        <p aria-live="polite" className="text-sm text-text-muted">
          {t('activity.database.loadingEntry')}
        </p>
      </div>
    )
  }

  if (entryQuery.isError) {
    return (
      <div className="mx-auto w-full max-w-4xl space-y-5">
        <Breadcrumbs items={breadcrumbs} />
        <ErrorNotice
          message={toFormError(entryQuery.error, {}, {}, locale).message}
          onRetry={() => void entryQuery.refetch()}
        />
        <Link to={backToDb} className={buttonClassName('ghost', 'sm')}>
          <ArrowLeft className="h-4 w-4" aria-hidden="true" />
          {t('activity.database.backToDatabase')}
        </Link>
      </div>
    )
  }

  const { entry, fields, previous_entry_id: prevId, next_entry_id: nextId } = entryQuery.data
  const valMap = buildEntryValueMap(entry)

  const handleApprove = async () => {
    setActionError(null)
    try {
      await approveEntry.mutateAsync(entry.id)
    } catch (err) {
      setActionError(toFormError(err, { 403: t('activity.database.forbidden') }, {}, locale).message)
    }
  }

  return (
    <div className="mx-auto w-full max-w-4xl space-y-6">
      <div className="space-y-3">
        <Breadcrumbs items={breadcrumbs} />
        <Link to={backToDb} className={buttonClassName('ghost', 'sm', '-ms-2.5')}>
          <ArrowLeft className="h-3.5 w-3.5" aria-hidden="true" />
          {t('activity.database.backToDatabase')}
        </Link>
      </div>

      <article className="space-y-6 rounded-md border border-border bg-surface p-6 shadow-card sm:p-8">
        <header className="flex flex-wrap items-start justify-between gap-4 border-b border-border pb-5">
          <div className="space-y-1">
            <div className="flex flex-wrap items-center gap-2">
              <h1 className="font-display text-2xl font-medium text-text">
                {t('activity.database.entryDetailTitle')}
              </h1>
              {entry.status === 'pending' && (
                <span className="inline-flex items-center gap-1 rounded-sm border border-warning/40 bg-warning-soft px-2 py-0.5 text-xs font-medium text-warning-foreground">
                  <Clock className="h-3.5 w-3.5" aria-hidden="true" />
                  {t('activity.database.statusPending')}
                </span>
              )}
            </div>
            <p className="text-sm text-text-muted">
              {t('activity.database.entryMeta', {
                author: entry.author.full_name,
                date: formatDateTime(entry.created_at, locale),
              })}
            </p>
            {entry.approved_by !== undefined && entry.approved_at !== undefined && (
              <p className="text-xs text-text-muted">
                {t('activity.database.approvedMeta', {
                  approver: entry.approved_by.full_name,
                  date: formatDateTime(entry.approved_at, locale),
                })}
              </p>
            )}
          </div>

          <div className="flex flex-wrap items-center gap-2">
            {entry.can_approve && (
              <Button
                size="sm"
                disabled={approveEntry.isPending}
                onClick={() => void handleApprove()}
              >
                <CheckCircle2 className="h-4 w-4" aria-hidden="true" />
                {t('activity.database.approveBtn')}
              </Button>
            )}
            {entry.can_edit && (
              <Link
                to={editDatabaseEntryRoute(courseId, activityId, entry.id)}
                state={returnTo}
                className={buttonClassName('secondary', 'sm')}
              >
                <Pencil className="h-4 w-4" aria-hidden="true" />
                {t('common.edit')}
              </Link>
            )}
            {entry.can_delete && (
              <Button variant="ghost-danger" size="sm" onClick={() => setDeleting(true)}>
                <Trash2 className="h-4 w-4" aria-hidden="true" />
                {t('common.delete')}
              </Button>
            )}
          </div>
        </header>

        {actionError !== null && <ErrorNotice message={actionError} />}

        <dl className="divide-y divide-border">
          {fields.map((field) => (
            <div key={field.id} className="space-y-1.5 py-4 first:pt-0 last:pb-0">
              <dt className="text-xs font-semibold tracking-wide text-text-muted uppercase">
                {field.name}
              </dt>
              {field.description !== '' && (
                <p className="text-xs text-text-muted">{field.description}</p>
              )}
              <dd className="pt-0.5">
                <EntryFieldDisplay field={field} value={valMap.get(field.id)} />
              </dd>
            </div>
          ))}
        </dl>

        {/* Previous / Next Entry Navigation */}
        {(prevId !== undefined || nextId !== undefined) && (
          <nav
            aria-label={t('activity.database.entryNavAria')}
            className="flex flex-wrap items-center justify-between gap-3 border-t border-border pt-5"
          >
            {prevId !== undefined ? (
              <Link
                to={databaseEntryRoute(courseId, activityId, prevId)}
                className={buttonClassName('secondary', 'sm')}
              >
                <ChevronLeft className="h-4 w-4" aria-hidden="true" />
                {t('activity.database.prevEntryBtn')}
              </Link>
            ) : (
              <span />
            )}
            {nextId !== undefined && (
              <Link
                to={databaseEntryRoute(courseId, activityId, nextId)}
                className={buttonClassName('secondary', 'sm')}
              >
                {t('activity.database.nextEntryBtn')}
                <ChevronRight className="h-4 w-4" aria-hidden="true" />
              </Link>
            )}
          </nav>
        )}
      </article>

      {deleting && (
        <ConfirmDialog
          title={t('activity.database.deleteEntryTitle')}
          confirmLabel={t('common.delete')}
          pendingLabel={t('common.deleting')}
          errorByStatus={{ 403: t('activity.database.forbidden') }}
          onConfirm={async () => {
            await deleteEntry.mutateAsync(entry.id)
            await navigate(backToDb, { replace: true })
          }}
          onClose={() => setDeleting(false)}
        >
          <p>{t('activity.database.deleteEntryConfirm', { author: entry.author.full_name })}</p>
        </ConfirmDialog>
      )}
    </div>
  )
}
