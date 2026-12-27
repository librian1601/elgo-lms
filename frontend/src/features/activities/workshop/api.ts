import { apiDownload, apiRequest } from '../../../api/client.ts'
import type { DownloadedFile } from '../../../api/client.ts'
import { isEmptyPayload } from '../../../api/types.ts'
import {
  isWorkshopAllocation,
  isWorkshopAllocationList,
  isWorkshopAssessmentDetail,
  isWorkshopAutoAllocateResult,
  isWorkshopCriterion,
  isWorkshopCriterionList,
  isWorkshopDetail,
  isWorkshopGradeReport,
  isWorkshopGradeRow,
  isWorkshopSubmission,
  isWorkshopSubmissionDetail,
  isWorkshopSubmissionList,
} from './guards.ts'
import type {
  CreateWorkshopAllocationRequest,
  CreateWorkshopRequest,
  OverrideWorkshopAssessmentGradeRequest,
  OverrideWorkshopSubmissionGradeRequest,
  SubmitWorkshopAssessmentRequest,
  UpdateWorkshopRequest,
  WorkshopAllocation,
  WorkshopAllocationList,
  WorkshopAssessmentDetail,
  WorkshopAutoAllocateResult,
  WorkshopCriterion,
  WorkshopCriterionInput,
  WorkshopCriterionList,
  WorkshopDetail,
  WorkshopGradeReport,
  WorkshopGradeRow,
  WorkshopPhase,
  WorkshopSubmission,
  WorkshopSubmissionDetail,
  WorkshopSubmissionList,
} from './types.ts'

const workshopPath = (activityId: string) => `/api/v1/workshops/${encodeURIComponent(activityId)}`

export function createWorkshop(
  courseId: string,
  sectionId: string,
  jsonBody: CreateWorkshopRequest,
): Promise<WorkshopDetail> {
  return apiRequest(
    `/api/v1/courses/${encodeURIComponent(courseId)}/sections/${encodeURIComponent(sectionId)}/workshops`,
    { method: 'POST', auth: true, jsonBody, validate: isWorkshopDetail },
  )
}

export function getWorkshop(activityId: string, signal?: AbortSignal): Promise<WorkshopDetail> {
  return apiRequest(workshopPath(activityId), {
    auth: true,
    signal,
    validate: isWorkshopDetail,
  })
}

export function updateWorkshop(
  activityId: string,
  jsonBody: UpdateWorkshopRequest,
): Promise<WorkshopDetail> {
  return apiRequest(workshopPath(activityId), {
    method: 'PATCH',
    auth: true,
    jsonBody,
    validate: isWorkshopDetail,
  })
}

export function setWorkshopPhase(
  activityId: string,
  phase: WorkshopPhase,
): Promise<WorkshopDetail> {
  return apiRequest(`${workshopPath(activityId)}/phase`, {
    method: 'PUT',
    auth: true,
    jsonBody: { phase },
    validate: isWorkshopDetail,
  })
}

export function createWorkshopCriterion(
  activityId: string,
  jsonBody: WorkshopCriterionInput,
): Promise<WorkshopCriterion> {
  return apiRequest(`${workshopPath(activityId)}/criteria`, {
    method: 'POST',
    auth: true,
    jsonBody,
    validate: isWorkshopCriterion,
  })
}

export function updateWorkshopCriterion(
  activityId: string,
  criterionId: string,
  jsonBody: WorkshopCriterionInput,
): Promise<WorkshopCriterion> {
  return apiRequest(`${workshopPath(activityId)}/criteria/${encodeURIComponent(criterionId)}`, {
    method: 'PATCH',
    auth: true,
    jsonBody,
    validate: isWorkshopCriterion,
  })
}

export async function deleteWorkshopCriterion(
  activityId: string,
  criterionId: string,
): Promise<void> {
  await apiRequest<undefined>(
    `${workshopPath(activityId)}/criteria/${encodeURIComponent(criterionId)}`,
    {
      method: 'DELETE',
      auth: true,
      acceptedStatuses: [204],
      validate: isEmptyPayload,
    },
  )
}

export function reorderWorkshopCriteria(
  activityId: string,
  criterionIds: readonly string[],
): Promise<WorkshopCriterionList> {
  return apiRequest(`${workshopPath(activityId)}/criteria/order`, {
    method: 'PUT',
    auth: true,
    jsonBody: { criterion_ids: [...criterionIds] },
    validate: isWorkshopCriterionList,
  })
}

export interface UpsertWorkshopSubmissionInput {
  readonly title: string
  readonly contentHtml: string
  readonly file: File | null
  readonly removeAttachment: boolean
}

export function upsertWorkshopSubmission(
  activityId: string,
  input: UpsertWorkshopSubmissionInput,
): Promise<WorkshopSubmission> {
  const form = new FormData()
  form.append('title', input.title)
  form.append('content_html', input.contentHtml)
  if (input.removeAttachment) {
    form.append('remove_attachment', 'true')
  }
  if (input.file !== null) {
    form.append('file', input.file)
  }
  return apiRequest(`${workshopPath(activityId)}/submission`, {
    method: 'PUT',
    auth: true,
    body: form,
    validate: isWorkshopSubmission,
  })
}

export function listWorkshopSubmissions(
  activityId: string,
  signal?: AbortSignal,
): Promise<WorkshopSubmissionList> {
  return apiRequest(`${workshopPath(activityId)}/submissions`, {
    auth: true,
    signal,
    validate: isWorkshopSubmissionList,
  })
}

export function getWorkshopSubmission(
  activityId: string,
  submissionId: string,
  signal?: AbortSignal,
): Promise<WorkshopSubmissionDetail> {
  return apiRequest(`${workshopPath(activityId)}/submissions/${encodeURIComponent(submissionId)}`, {
    auth: true,
    signal,
    validate: isWorkshopSubmissionDetail,
  })
}

export function listWorkshopAllocations(
  activityId: string,
  signal?: AbortSignal,
): Promise<WorkshopAllocationList> {
  return apiRequest(`${workshopPath(activityId)}/allocations`, {
    auth: true,
    signal,
    validate: isWorkshopAllocationList,
  })
}

export function autoAllocateWorkshop(activityId: string): Promise<WorkshopAutoAllocateResult> {
  return apiRequest(`${workshopPath(activityId)}/allocations/auto`, {
    method: 'POST',
    auth: true,
    validate: isWorkshopAutoAllocateResult,
  })
}

export function createWorkshopAllocation(
  activityId: string,
  jsonBody: CreateWorkshopAllocationRequest,
): Promise<WorkshopAllocation> {
  return apiRequest(`${workshopPath(activityId)}/allocations`, {
    method: 'POST',
    auth: true,
    jsonBody,
    validate: isWorkshopAllocation,
  })
}

export async function deleteWorkshopAllocation(
  activityId: string,
  allocationId: string,
): Promise<void> {
  await apiRequest<undefined>(
    `${workshopPath(activityId)}/allocations/${encodeURIComponent(allocationId)}`,
    {
      method: 'DELETE',
      auth: true,
      acceptedStatuses: [204],
      validate: isEmptyPayload,
    },
  )
}

export function getWorkshopAssessment(
  activityId: string,
  assessmentId: string,
  signal?: AbortSignal,
): Promise<WorkshopAssessmentDetail> {
  return apiRequest(`${workshopPath(activityId)}/assessments/${encodeURIComponent(assessmentId)}`, {
    auth: true,
    signal,
    validate: isWorkshopAssessmentDetail,
  })
}

export function submitWorkshopAssessment(
  activityId: string,
  assessmentId: string,
  jsonBody: SubmitWorkshopAssessmentRequest,
): Promise<WorkshopAssessmentDetail> {
  return apiRequest(`${workshopPath(activityId)}/assessments/${encodeURIComponent(assessmentId)}`, {
    method: 'PUT',
    auth: true,
    jsonBody,
    validate: isWorkshopAssessmentDetail,
  })
}

export function listWorkshopGrades(
  activityId: string,
  signal?: AbortSignal,
): Promise<WorkshopGradeReport> {
  return apiRequest(`${workshopPath(activityId)}/grades`, {
    auth: true,
    signal,
    validate: isWorkshopGradeReport,
  })
}

export function calculateWorkshopGrades(activityId: string): Promise<WorkshopGradeReport> {
  return apiRequest(`${workshopPath(activityId)}/grades/calculate`, {
    method: 'POST',
    auth: true,
    validate: isWorkshopGradeReport,
  })
}

export function overrideWorkshopSubmissionGrade(
  activityId: string,
  submissionId: string,
  jsonBody: OverrideWorkshopSubmissionGradeRequest,
): Promise<WorkshopSubmission> {
  return apiRequest(
    `${workshopPath(activityId)}/submissions/${encodeURIComponent(submissionId)}/grade`,
    {
      method: 'PATCH',
      auth: true,
      jsonBody,
      validate: isWorkshopSubmission,
    },
  )
}

export function overrideWorkshopAssessmentGrade(
  activityId: string,
  reviewerId: string,
  jsonBody: OverrideWorkshopAssessmentGradeRequest,
): Promise<WorkshopGradeRow> {
  return apiRequest(
    `${workshopPath(activityId)}/reviewers/${encodeURIComponent(reviewerId)}/grade`,
    {
      method: 'PATCH',
      auth: true,
      jsonBody,
      validate: isWorkshopGradeRow,
    },
  )
}

export function exportWorkshopGradesCsv(activityId: string): Promise<DownloadedFile> {
  return apiDownload(`${workshopPath(activityId)}/grades/export`, { accept: 'text/csv' })
}
