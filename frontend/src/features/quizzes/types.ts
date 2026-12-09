import type { components } from '../../api/generated/schema.d.ts'

type Schemas = components['schemas']

// Question bank
export type QuestionKind = Schemas['QuestionKind']
export type MultiSelectScoring = Schemas['MultiSelectScoring']
export type QuestionOption = Schemas['QuestionOption']
export type QuestionPayload = Schemas['QuestionPayload']
export type Question = Schemas['Question']
export type QuestionList = Schemas['QuestionList']
export type CreateQuestionRequest = Schemas['CreateQuestionRequest']
export type UpdateQuestionRequest = Schemas['UpdateQuestionRequest']

// Quizzes
export type ShowResultsMode = Schemas['ShowResultsMode']
export type Quiz = Schemas['Quiz']
export type QuizQuestion = Schemas['QuizQuestion']
export type QuizDetail = Schemas['QuizDetail']
export type CreateQuizRequest = Schemas['CreateQuizRequest']
export type UpdateQuizRequest = Schemas['UpdateQuizRequest']
export type SetQuizQuestionsRequest = Schemas['SetQuizQuestionsRequest']

// Attempts
export type AttemptStatus = Schemas['AttemptStatus']
export type SubmitReason = Schemas['SubmitReason']
export type AttemptSummary = Schemas['AttemptSummary']
export type AttemptQuestion = Schemas['AttemptQuestion']
export type AnswerPayload = Schemas['AnswerPayload']
export type AttemptResponse = Schemas['AttemptResponse']
export type Attempt = Schemas['Attempt']
export type AttemptList = Schemas['AttemptList']
export type AnswerInput = Schemas['AnswerInput']
export type SaveResponsesRequest = Schemas['SaveResponsesRequest']
export type SavedResponse = Schemas['SavedResponse']
export type SaveResponsesResult = Schemas['SaveResponsesResult']
export type GradeResponseRequest = Schemas['GradeResponseRequest']
export type ForceSubmitRequest = Schemas['ForceSubmitRequest']
export type ForceSubmitResult = Schemas['ForceSubmitResult']
export type RealtimeTicket = Schemas['RealtimeTicket']
