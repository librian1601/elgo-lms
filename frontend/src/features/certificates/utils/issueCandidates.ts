import type { CompletionReportStudentRow } from '../../completion/types.ts'
import type { Enrollment } from '../../courses/types.ts'
import type { Certificate } from '../types.ts'

export interface IssueCandidate {
  readonly userId: string
  /** Empty when the account is no longer available. */
  readonly name: string
  readonly username: string
  readonly certificate: 'none' | 'valid' | 'revoked'
  /** Null while it is unknown, or when the viewer may not read it. */
  readonly completed: boolean | null
}

/** The students who completed every tracked activity. */
export function completedUserIds(
  rows: readonly Pick<CompletionReportStudentRow, 'user' | 'tracked_count' | 'completed_count'>[],
): ReadonlySet<string> {
  return new Set(
    rows
      .filter((row) => row.tracked_count > 0 && row.completed_count >= row.tracked_count)
      .map((row) => row.user.id),
  )
}

/** The students of a course by name, with what matters for issuing. */
export function buildIssueCandidates(
  students: readonly Pick<Enrollment, 'user_id' | 'user'>[],
  certificates: readonly Pick<Certificate, 'user_id' | 'status'>[],
  completed: ReadonlySet<string> | null,
): IssueCandidate[] {
  const statuses = new Map(certificates.map((item) => [item.user_id, item.status]))
  return students
    .map((student) => ({
      userId: student.user_id,
      name: student.user?.full_name ?? '',
      username: student.user?.username ?? '',
      certificate: statuses.get(student.user_id) ?? ('none' as const),
      completed: completed === null ? null : completed.has(student.user_id),
    }))
    .sort((a, b) => a.name.localeCompare(b.name))
}

export function filterCandidates(
  candidates: readonly IssueCandidate[],
  search: string,
): readonly IssueCandidate[] {
  const needle = search.trim().toLocaleLowerCase()
  if (needle === '') {
    return candidates
  }
  return candidates.filter(
    (candidate) =>
      candidate.name.toLocaleLowerCase().includes(needle) ||
      candidate.username.toLocaleLowerCase().includes(needle),
  )
}
