import type { components } from '../../../api/generated/schema.d.ts'

type Schemas = components['schemas']

export type ProctorPresenceStatus = Schemas['ProctorPresenceStatus']
export type ProctorTabState = Schemas['ProctorTabState']
export type ProctorActionKind = Schemas['ProctorActionKind']
export type ProctorForceSubmitRequest = Schemas['ProctorForceSubmitRequest']
export type ProctorExtendTimeRequest = Schemas['ProctorExtendTimeRequest']
export type ProctorActionRecord = Schemas['ProctorActionRecord']
export type ProctorActionResponse = Schemas['ProctorActionResponse']
export type ProctorAttemptRow = Schemas['ProctorAttemptRow']
export type ProctorSummaryCounts = Schemas['ProctorSummaryCounts']
export type QuizProctorSnapshot = Schemas['QuizProctorSnapshot']
export type ProctorParticipant = Schemas['Participant']
export type ProctorAttemptStatus = Schemas['AttemptStatus']
export type ProctorRealtimeTicket = Schemas['RealtimeTicket']
