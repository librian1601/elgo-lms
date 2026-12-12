/** Route builders for Cohort Administration screens under Site Administration. */

export const COHORTS_ROUTE = '/admin/cohorts'
export const NEW_COHORT_ROUTE = `${COHORTS_ROUTE}/new`

export function editCohortRoute(cohortId: string): string {
  return `${COHORTS_ROUTE}/${encodeURIComponent(cohortId)}/edit`
}

export function cohortMembersRoute(cohortId: string): string {
  return `${COHORTS_ROUTE}/${encodeURIComponent(cohortId)}/members`
}
