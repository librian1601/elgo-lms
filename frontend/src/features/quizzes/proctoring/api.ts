import { apiRequest } from '../../../api/client.ts'
import { isRealtimeTicket } from '../guards.ts'
import { isProctorActionResponse, isQuizProctorSnapshot } from './guards.ts'
import type {
  ProctorActionResponse,
  ProctorExtendTimeRequest,
  ProctorForceSubmitRequest,
  ProctorRealtimeTicket,
  QuizProctorSnapshot,
} from './types.ts'

const id = encodeURIComponent

function proctorBase(quizId: string): string {
  return `/api/v1/quizzes/${id(quizId)}/proctor`
}

export function getQuizProctorSnapshot(
  quizId: string,
  signal?: AbortSignal,
): Promise<QuizProctorSnapshot> {
  return apiRequest<QuizProctorSnapshot>(proctorBase(quizId), {
    auth: true,
    signal,
    validate: isQuizProctorSnapshot,
  })
}

export function issueQuizProctorTicket(quizId: string): Promise<ProctorRealtimeTicket> {
  return apiRequest<ProctorRealtimeTicket>(`${proctorBase(quizId)}/ws-ticket`, {
    method: 'POST',
    auth: true,
    validate: isRealtimeTicket,
  })
}

export function proctorForceSubmitAttempt(
  quizId: string,
  attemptId: string,
  body: ProctorForceSubmitRequest,
): Promise<ProctorActionResponse> {
  return apiRequest<ProctorActionResponse>(
    `${proctorBase(quizId)}/attempts/${id(attemptId)}/force-submit`,
    {
      method: 'POST',
      auth: true,
      jsonBody: body,
      validate: isProctorActionResponse,
    },
  )
}

export function proctorExtendAttemptTime(
  quizId: string,
  attemptId: string,
  body: ProctorExtendTimeRequest,
): Promise<ProctorActionResponse> {
  return apiRequest<ProctorActionResponse>(
    `${proctorBase(quizId)}/attempts/${id(attemptId)}/extend-time`,
    {
      method: 'POST',
      auth: true,
      jsonBody: body,
      validate: isProctorActionResponse,
    },
  )
}
