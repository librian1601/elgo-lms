import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { completionKeys } from '../../completion/hooks/useCompletionQueries.ts'
import { gradebookKeys } from '../../gradebook/hooks/useGradebookQueries.ts'
import {
  autoAllocateWorkshop,
  calculateWorkshopGrades,
  createWorkshopAllocation,
  createWorkshopCriterion,
  deleteWorkshopAllocation,
  deleteWorkshopCriterion,
  getWorkshop,
  getWorkshopAssessment,
  getWorkshopSubmission,
  listWorkshopAllocations,
  listWorkshopGrades,
  listWorkshopSubmissions,
  overrideWorkshopAssessmentGrade,
  overrideWorkshopSubmissionGrade,
  reorderWorkshopCriteria,
  setWorkshopPhase,
  submitWorkshopAssessment,
  updateWorkshopCriterion,
  upsertWorkshopSubmission,
} from './api.ts'
import type { UpsertWorkshopSubmissionInput } from './api.ts'
import type {
  CreateWorkshopAllocationRequest,
  OverrideWorkshopAssessmentGradeRequest,
  OverrideWorkshopSubmissionGradeRequest,
  SubmitWorkshopAssessmentRequest,
  WorkshopCriterionInput,
  WorkshopPhase,
} from './types.ts'

export const workshopKeys = {
  activity: (activityId: string) => ['workshop', activityId] as const,
  submissions: (activityId: string) => ['workshop', activityId, 'submissions'] as const,
  submission: (activityId: string, submissionId: string) =>
    ['workshop', activityId, 'submission', submissionId] as const,
  allocations: (activityId: string) => ['workshop', activityId, 'allocations'] as const,
  assessment: (activityId: string, assessmentId: string) =>
    ['workshop', activityId, 'assessment', assessmentId] as const,
  grades: (activityId: string) => ['workshop', activityId, 'grades'] as const,
}

export function useWorkshopQuery(activityId: string, enabled = true) {
  return useQuery({
    queryKey: workshopKeys.activity(activityId),
    queryFn: ({ signal }) => getWorkshop(activityId, signal),
    enabled: enabled && activityId !== '',
  })
}

export function useWorkshopSubmissionsQuery(activityId: string, enabled = true) {
  return useQuery({
    queryKey: workshopKeys.submissions(activityId),
    queryFn: ({ signal }) => listWorkshopSubmissions(activityId, signal),
    enabled: enabled && activityId !== '',
  })
}

export function useWorkshopSubmissionQuery(
  activityId: string,
  submissionId: string,
  enabled = true,
) {
  return useQuery({
    queryKey: workshopKeys.submission(activityId, submissionId),
    queryFn: ({ signal }) => getWorkshopSubmission(activityId, submissionId, signal),
    enabled: enabled && activityId !== '' && submissionId !== '',
  })
}

export function useWorkshopAllocationsQuery(activityId: string, enabled = true) {
  return useQuery({
    queryKey: workshopKeys.allocations(activityId),
    queryFn: ({ signal }) => listWorkshopAllocations(activityId, signal),
    enabled: enabled && activityId !== '',
  })
}

export function useWorkshopAssessmentQuery(
  activityId: string,
  assessmentId: string,
  enabled = true,
) {
  return useQuery({
    queryKey: workshopKeys.assessment(activityId, assessmentId),
    queryFn: ({ signal }) => getWorkshopAssessment(activityId, assessmentId, signal),
    enabled: enabled && activityId !== '' && assessmentId !== '',
  })
}

export function useWorkshopGradesQuery(activityId: string, enabled = true) {
  return useQuery({
    queryKey: workshopKeys.grades(activityId),
    queryFn: ({ signal }) => listWorkshopGrades(activityId, signal),
    enabled: enabled && activityId !== '',
  })
}

export function useWorkshopMutations(courseId: string, activityId: string) {
  const client = useQueryClient()

  const invalidateWorkshop = () =>
    Promise.all([
      client.invalidateQueries({ queryKey: workshopKeys.activity(activityId) }),
      client.invalidateQueries({ queryKey: workshopKeys.submissions(activityId) }),
      client.invalidateQueries({ queryKey: workshopKeys.allocations(activityId) }),
      client.invalidateQueries({ queryKey: workshopKeys.grades(activityId) }),
    ])

  const invalidateGradesAndCompletion = () =>
    Promise.all([
      invalidateWorkshop(),
      client.invalidateQueries({ queryKey: gradebookKeys.course(courseId) }),
      client.invalidateQueries({ queryKey: completionKeys.all }),
    ])

  const setPhase = useMutation({
    mutationFn: (phase: WorkshopPhase) => setWorkshopPhase(activityId, phase),
    onSuccess: (detail) => {
      client.setQueryData(workshopKeys.activity(activityId), detail)
      return invalidateWorkshop()
    },
  })

  const createCriterion = useMutation({
    mutationFn: (input: WorkshopCriterionInput) => createWorkshopCriterion(activityId, input),
    onSuccess: () => invalidateWorkshop(),
  })

  const updateCriterion = useMutation({
    mutationFn: (args: { readonly criterionId: string; readonly input: WorkshopCriterionInput }) =>
      updateWorkshopCriterion(activityId, args.criterionId, args.input),
    onSuccess: () => invalidateWorkshop(),
  })

  const deleteCriterion = useMutation({
    mutationFn: (criterionId: string) => deleteWorkshopCriterion(activityId, criterionId),
    onSuccess: () => invalidateWorkshop(),
  })

  const reorderCriteria = useMutation({
    mutationFn: (criterionIds: readonly string[]) =>
      reorderWorkshopCriteria(activityId, criterionIds),
    onSuccess: () => invalidateWorkshop(),
  })

  const upsertSubmission = useMutation({
    mutationFn: (input: UpsertWorkshopSubmissionInput) =>
      upsertWorkshopSubmission(activityId, input),
    onSuccess: () =>
      Promise.all([
        invalidateWorkshop(),
        client.invalidateQueries({ queryKey: completionKeys.all }),
      ]),
  })

  const autoAllocate = useMutation({
    mutationFn: () => autoAllocateWorkshop(activityId),
    onSuccess: () => invalidateWorkshop(),
  })

  const createAllocation = useMutation({
    mutationFn: (input: CreateWorkshopAllocationRequest) =>
      createWorkshopAllocation(activityId, input),
    onSuccess: () => invalidateWorkshop(),
  })

  const deleteAllocation = useMutation({
    mutationFn: (allocationId: string) => deleteWorkshopAllocation(activityId, allocationId),
    onSuccess: () => invalidateWorkshop(),
  })

  const submitAssessment = useMutation({
    mutationFn: (args: {
      readonly assessmentId: string
      readonly input: SubmitWorkshopAssessmentRequest
    }) => submitWorkshopAssessment(activityId, args.assessmentId, args.input),
    onSuccess: (detail) => {
      client.setQueryData(workshopKeys.assessment(activityId, detail.id), detail)
      return Promise.all([
        invalidateWorkshop(),
        client.invalidateQueries({ queryKey: completionKeys.all }),
      ])
    },
  })

  const calculateGrades = useMutation({
    mutationFn: () => calculateWorkshopGrades(activityId),
    onSuccess: (report) => {
      client.setQueryData(workshopKeys.grades(activityId), report)
      return invalidateGradesAndCompletion()
    },
  })

  const overrideSubmissionGrade = useMutation({
    mutationFn: (args: {
      readonly submissionId: string
      readonly input: OverrideWorkshopSubmissionGradeRequest
    }) => overrideWorkshopSubmissionGrade(activityId, args.submissionId, args.input),
    onSuccess: () => invalidateGradesAndCompletion(),
  })

  const overrideAssessmentGrade = useMutation({
    mutationFn: (args: {
      readonly reviewerId: string
      readonly input: OverrideWorkshopAssessmentGradeRequest
    }) => overrideWorkshopAssessmentGrade(activityId, args.reviewerId, args.input),
    onSuccess: () => invalidateGradesAndCompletion(),
  })

  return {
    setPhase,
    createCriterion,
    updateCriterion,
    deleteCriterion,
    reorderCriteria,
    upsertSubmission,
    autoAllocate,
    createAllocation,
    deleteAllocation,
    submitAssessment,
    calculateGrades,
    overrideSubmissionGrade,
    overrideAssessmentGrade,
  }
}
