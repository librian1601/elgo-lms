import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { quizKeys } from '../hooks/useQuizQueries.ts'
import * as api from './api.ts'
import { applyProctorActionResponse } from './proctorLogic.ts'
import type {
  ProctorActionResponse,
  ProctorExtendTimeRequest,
  ProctorForceSubmitRequest,
  QuizProctorSnapshot,
} from './types.ts'

export const proctorKeys = {
  all: ['quiz-proctor'] as const,
  snapshot: (quizId: string) => ['quiz-proctor', 'snapshot', quizId] as const,
}

export function useProctorSnapshotQuery(quizId: string, enabled = true) {
  return useQuery({
    queryKey: proctorKeys.snapshot(quizId),
    queryFn: ({ signal }) => api.getQuizProctorSnapshot(quizId, signal),
    enabled: enabled && quizId !== '',
    staleTime: 10_000,
    refetchOnWindowFocus: true,
  })
}

export function useProctorForceSubmitMutation(quizId: string) {
  const client = useQueryClient()
  return useMutation({
    mutationFn: ({
      attemptId,
      body,
    }: {
      readonly attemptId: string
      readonly body: ProctorForceSubmitRequest
    }) => api.proctorForceSubmitAttempt(quizId, attemptId, body),
    onSuccess: (response: ProctorActionResponse) => {
      client.setQueryData<QuizProctorSnapshot>(proctorKeys.snapshot(quizId), (current) =>
        current !== undefined ? applyProctorActionResponse(current, response) : current,
      )
      void client.invalidateQueries({ queryKey: quizKeys.attempts(quizId) })
    },
  })
}

export function useProctorExtendTimeMutation(quizId: string) {
  const client = useQueryClient()
  return useMutation({
    mutationFn: ({
      attemptId,
      body,
    }: {
      readonly attemptId: string
      readonly body: ProctorExtendTimeRequest
    }) => api.proctorExtendAttemptTime(quizId, attemptId, body),
    onSuccess: (response: ProctorActionResponse) => {
      client.setQueryData<QuizProctorSnapshot>(proctorKeys.snapshot(quizId), (current) =>
        current !== undefined ? applyProctorActionResponse(current, response) : current,
      )
      void client.invalidateQueries({ queryKey: quizKeys.attempts(quizId) })
    },
  })
}
