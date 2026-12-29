import { useMemo, useState } from 'react'
import { Button, Checkbox, Dialog, Input } from '../../../components/ui/index.ts'
import { useI18n } from '../../../core/i18n/index.ts'
import { useCourseCompletionReportQuery } from '../../completion/hooks/useCompletionQueries.ts'
import { ErrorNotice } from '../../courses/components/Feedback.tsx'
import { toFormError } from '../../courses/utils/format.ts'
import type { IssueSummary } from '../api.ts'
import { useCourseStudentsQuery } from '../hooks/useCertificateQueries.ts'
import type { Certificate } from '../types.ts'
import {
  buildIssueCandidates,
  completedUserIds,
  filterCandidates,
} from '../utils/issueCandidates.ts'
import type { IssueCandidate } from '../utils/issueCandidates.ts'

export interface IssueCertificatesDialogProps {
  readonly courseId: string
  /** The certificates of the course, to tell who already has one. */
  readonly certificates: readonly Certificate[]
  /** Whether the viewer may read who completed the course. */
  readonly canViewCompletion: boolean
  readonly onIssue: (userIds: readonly string[]) => Promise<IssueSummary>
  readonly onIssued: (summary: IssueSummary) => void
  readonly onClose: () => void
}

/** Picks enrolled students and issues their certificates in one go. */
export function IssueCertificatesDialog({
  courseId,
  certificates,
  canViewCompletion,
  onIssue,
  onIssued,
  onClose,
}: IssueCertificatesDialogProps) {
  const { t, locale, formatNumber } = useI18n()
  const studentsQuery = useCourseStudentsQuery(courseId)
  const reportQuery = useCourseCompletionReportQuery(courseId, canViewCompletion)
  const [search, setSearch] = useState('')
  const [selected, setSelected] = useState<ReadonlySet<string>>(() => new Set<string>())
  const [pending, setPending] = useState(false)
  const [failure, setFailure] = useState<string | null>(null)

  const completed = useMemo(
    () => (reportQuery.data === undefined ? null : completedUserIds(reportQuery.data.students)),
    [reportQuery.data],
  )
  const candidates = useMemo(
    () => buildIssueCandidates(studentsQuery.data ?? [], certificates, completed),
    [certificates, completed, studentsQuery.data],
  )
  const shown = useMemo(() => filterCandidates(candidates, search), [candidates, search])
  const readyToIssue = candidates.filter(
    (candidate) => candidate.completed === true && candidate.certificate === 'none',
  )

  const toggle = (userId: string, checked: boolean): void => {
    setSelected((current) => {
      const next = new Set(current)
      if (checked) {
        next.add(userId)
      } else {
        next.delete(userId)
      }
      return next
    })
  }

  const hintOf = (candidate: IssueCandidate): string => {
    const parts = candidate.username === '' ? [] : [`@${candidate.username}`]
    if (candidate.certificate === 'valid') {
      parts.push(t('certificates.issue.hasCertificate'))
    } else {
      if (candidate.certificate === 'revoked') {
        parts.push(t('certificates.issue.wasRevoked'))
      }
      if (candidate.completed !== null) {
        parts.push(
          t(candidate.completed ? 'certificates.issue.completed' : 'certificates.issue.notCompleted'),
        )
      }
    }
    return parts.join(' · ')
  }

  const issue = async (): Promise<void> => {
    setPending(true)
    setFailure(null)
    try {
      onIssued(await onIssue([...selected]))
      onClose()
    } catch (cause: unknown) {
      setFailure(
        toFormError(
          cause,
          {},
          { certificates_disabled: t('certificates.error.disabled') },
          locale,
        ).message,
      )
      setPending(false)
    }
  }

  return (
    <Dialog
      open
      onClose={onClose}
      title={t('certificates.issue.title')}
      description={t('certificates.issue.description')}
      preventClose={pending}
      closeOnBackdrop={false}
      footer={
        <>
          <Button onClick={onClose} disabled={pending}>
            {t('common.cancel')}
          </Button>
          <Button
            variant="primary"
            disabled={selected.size === 0}
            loading={pending}
            onClick={() => void issue()}
          >
            {pending
              ? t('certificates.issue.pending')
              : t('certificates.issue.confirm', { count: formatNumber(selected.size) })}
          </Button>
        </>
      }
    >
      <div className="space-y-4">
        {failure !== null && <ErrorNotice message={failure} />}
        {studentsQuery.isPending ? (
          <p aria-live="polite" className="text-sm text-text-muted">
            {t('certificates.issue.loading')}
          </p>
        ) : studentsQuery.isError ? (
          <ErrorNotice
            message={toFormError(studentsQuery.error, {}, {}, locale).message}
            onRetry={() => void studentsQuery.refetch()}
          />
        ) : candidates.length === 0 ? (
          <p className="text-sm text-text-muted">{t('certificates.issue.empty')}</p>
        ) : (
          <>
            <Input
              type="search"
              label={t('certificates.issue.searchLabel')}
              value={search}
              onChange={(event) => setSearch(event.target.value)}
            />
            <div className="flex flex-wrap gap-2">
              {readyToIssue.length > 0 && (
                <Button
                  size="sm"
                  disabled={pending}
                  onClick={() =>
                    setSelected(new Set(readyToIssue.map((candidate) => candidate.userId)))
                  }
                >
                  {t('certificates.issue.selectCompleted', {
                    count: formatNumber(readyToIssue.length),
                  })}
                </Button>
              )}
              {selected.size > 0 && (
                <Button
                  variant="ghost"
                  size="sm"
                  disabled={pending}
                  onClick={() => setSelected(new Set<string>())}
                >
                  {t('certificates.issue.clear')}
                </Button>
              )}
            </div>
            <fieldset disabled={pending} className="min-w-0">
              <legend className="sr-only">{t('certificates.issue.studentsLegend')}</legend>
              {shown.length === 0 ? (
                <p className="text-sm text-text-muted">
                  {t('certificates.issue.noMatch', { query: search.trim() })}
                </p>
              ) : (
                <ul className="max-h-80 divide-y divide-border overflow-y-auto overscroll-contain border-y border-border">
                  {shown.map((candidate) => (
                    <li key={candidate.userId} className="px-1 py-2.5">
                      <Checkbox
                        label={
                          candidate.name === ''
                            ? t('certificates.issue.unavailableAccount')
                            : candidate.name
                        }
                        hint={hintOf(candidate)}
                        checked={selected.has(candidate.userId)}
                        disabled={candidate.certificate === 'valid'}
                        onChange={(event) => toggle(candidate.userId, event.target.checked)}
                      />
                    </li>
                  ))}
                </ul>
              )}
            </fieldset>
          </>
        )}
      </div>
    </Dialog>
  )
}
