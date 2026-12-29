import { apiDownload, apiRequest } from '../../api/client.ts'
import type { ApiRequestOptions, DownloadedFile } from '../../api/client.ts'
import { isEmptyPayload } from '../../api/types.ts'
import {
  isAttempt,
  isAttemptList,
  isDeleteQuizAttemptsResponse,
  isForceSubmitResult,
  isBulkDeleteQuestionsResponse,
  isMoveQuestionsResponse,
  isQuestion,
  isQuestionCategory,
  isQuestionCategoryList,
  isQuestionImportExecuteResponse,
  isQuestionImportPreviewResponse,
  isQuestionList,
  isQuizAnalysisReport,
  isQuizAttemptStats,
  isQuizDetail,
  isQuizSection,
  isQuizSectionList,
  isRealtimeTicket,
  isSaveResponsesResult,
} from './guards.ts'
import type {
  Attempt,
  AttemptList,
  AttemptStatus,
  BulkDeleteQuestionsRequest,
  BulkDeleteQuestionsResponse,
  BulkDeleteQuizAttemptsRequest,
  CreateQuestionCategoryRequest,
  CreateQuestionRequest,
  CreateQuizRequest,
  CreateQuizSectionRequest,
  DeleteQuizAttemptsResponse,
  ForceSubmitRequest,
  ForceSubmitResult,
  GradeResponseRequest,
  MoveQuestionsRequest,
  MoveQuestionsResponse,
  Question,
  QuestionCategory,
  QuestionCategoryList,
  QuestionExportFormat,
  QuestionImportExecuteResponse,
  QuestionImportFormat,
  QuestionImportMcqMapping,
  QuestionImportPreviewResponse,
  QuestionKind,
  QuestionList,
  QuizAnalysisReport,
  QuizAttemptStats,
  QuizDetail,
  QuizReportAttemptScope,
  QuizReportExportFormat,
  QuizSection,
  QuizSectionList,
  RealtimeTicket,
  SaveResponsesRequest,
  SaveResponsesResult,
  SetQuizQuestionsRequest,
  UpdateQuestionCategoryRequest,
  UpdateQuestionRequest,
  UpdateQuizRequest,
  UpdateQuizSectionRequest,
} from './types.ts'

const id = encodeURIComponent

const questionPath = (questionId: string): string => `/api/v1/questions/${id(questionId)}`
const quizPath = (quizId: string): string => `/api/v1/quizzes/${id(quizId)}`
const attemptPath = (attemptId: string): string => `/api/v1/quiz-attempts/${id(attemptId)}`

function read<T>(
  path: string,
  validate: ApiRequestOptions<T>['validate'],
  signal?: AbortSignal,
): Promise<T> {
  return apiRequest<T>(path, { auth: true, signal, validate })
}

function send<T>(
  method: 'POST' | 'PUT' | 'PATCH',
  path: string,
  validate: ApiRequestOptions<T>['validate'],
  json?: unknown,
  acceptedStatuses?: readonly number[],
): Promise<T> {
  return apiRequest<T>(path, {
    method,
    auth: true,
    validate,
    ...(json !== undefined ? { jsonBody: json } : {}),
    ...(acceptedStatuses !== undefined ? { acceptedStatuses } : {}),
  })
}

function pageQuery(params: Readonly<Record<string, string | number | boolean | undefined>>): string {
  const query = new URLSearchParams()
  for (const [key, value] of Object.entries(params)) {
    if (value !== undefined && value !== '' && value !== false) {
      query.set(key, String(value))
    }
  }
  return query.toString()
}

// Question categories

export function listQuestionCategories(
  courseId: string,
  signal?: AbortSignal,
): Promise<QuestionCategoryList> {
  return read(
    `/api/v1/courses/${id(courseId)}/question-categories`,
    isQuestionCategoryList,
    signal,
  )
}

export function createQuestionCategory(
  courseId: string,
  body: CreateQuestionCategoryRequest,
): Promise<QuestionCategory> {
  return send(
    'POST',
    `/api/v1/courses/${id(courseId)}/question-categories`,
    isQuestionCategory,
    body,
  )
}

export function updateQuestionCategory(
  courseId: string,
  categoryId: string,
  body: UpdateQuestionCategoryRequest,
): Promise<QuestionCategory> {
  return send(
    'PATCH',
    `/api/v1/courses/${id(courseId)}/question-categories/${id(categoryId)}`,
    isQuestionCategory,
    body,
  )
}

export async function deleteQuestionCategory(
  courseId: string,
  categoryId: string,
  moveToCategoryId?: string,
): Promise<void> {
  const qs =
    moveToCategoryId !== undefined && moveToCategoryId !== ''
      ? `?${pageQuery({ move_to_category_id: moveToCategoryId })}`
      : ''
  await apiRequest<undefined>(
    `/api/v1/courses/${id(courseId)}/question-categories/${id(categoryId)}${qs}`,
    {
      method: 'DELETE',
      auth: true,
      acceptedStatuses: [204],
      validate: isEmptyPayload,
    },
  )
}

export function moveQuestions(
  courseId: string,
  body: MoveQuestionsRequest,
): Promise<MoveQuestionsResponse> {
  return send(
    'POST',
    `/api/v1/courses/${id(courseId)}/questions/move`,
    isMoveQuestionsResponse,
    body,
  )
}

export function bulkDeleteQuestions(
  courseId: string,
  body: BulkDeleteQuestionsRequest,
): Promise<BulkDeleteQuestionsResponse> {
  return send(
    'POST',
    `/api/v1/courses/${id(courseId)}/questions/bulk-delete`,
    isBulkDeleteQuestionsResponse,
    body,
  )
}

export interface QuestionImportUploadParams {
  readonly file: File
  readonly format: QuestionImportFormat
  readonly categoryId?: string
  readonly useFileCategories?: boolean
  readonly mcqMapping?: QuestionImportMcqMapping
}

function buildQuestionImportForm(params: QuestionImportUploadParams): FormData {
  const form = new FormData()
  form.append('file', params.file)
  form.append('format', params.format)
  if (params.categoryId !== undefined && params.categoryId !== '') {
    form.append('category_id', params.categoryId)
  }
  if (params.useFileCategories === true) {
    form.append('use_file_categories', 'true')
  }
  if (params.mcqMapping !== undefined) {
    form.append('mcq_mapping', params.mcqMapping)
  }
  return form
}

export function previewQuestionImport(
  courseId: string,
  params: QuestionImportUploadParams,
  signal?: AbortSignal,
): Promise<QuestionImportPreviewResponse> {
  return apiRequest<QuestionImportPreviewResponse>(
    `/api/v1/courses/${id(courseId)}/questions/import/preview`,
    {
      method: 'POST',
      auth: true,
      body: buildQuestionImportForm(params),
      signal,
      acceptedStatuses: [200],
      validate: isQuestionImportPreviewResponse,
    },
  )
}

export function importQuestions(
  courseId: string,
  params: QuestionImportUploadParams,
  signal?: AbortSignal,
): Promise<QuestionImportExecuteResponse> {
  return apiRequest<QuestionImportExecuteResponse>(
    `/api/v1/courses/${id(courseId)}/questions/import`,
    {
      method: 'POST',
      auth: true,
      body: buildQuestionImportForm(params),
      signal,
      acceptedStatuses: [200],
      validate: isQuestionImportExecuteResponse,
    },
  )
}

export interface ExportQuestionsParams {
  readonly format: QuestionExportFormat
  readonly category_id?: string
  readonly include_subcategories?: boolean
  readonly include_answers?: boolean
}

const EXPORT_ACCEPT: Readonly<Record<QuestionExportFormat, string>> = {
  aiken: 'text/plain',
  gift: 'text/plain',
  elgo_xml: 'application/xml',
  xhtml: 'application/xhtml+xml',
}

export function exportQuestions(
  courseId: string,
  params: ExportQuestionsParams,
  signal?: AbortSignal,
): Promise<DownloadedFile> {
  const qs = pageQuery({ ...params })
  return apiDownload(`/api/v1/courses/${id(courseId)}/questions/export?${qs}`, {
    accept: EXPORT_ACCEPT[params.format],
    signal,
  })
}

// Question bank

export interface ListQuestionsParams {
  readonly limit: number
  readonly offset: number
  readonly kind?: QuestionKind
  readonly tag?: string
  readonly search?: string
  readonly category_id?: string
  readonly include_subcategories?: boolean
}

export function listQuestions(
  courseId: string,
  params: ListQuestionsParams,
  signal?: AbortSignal,
): Promise<QuestionList> {
  return read(
    `/api/v1/courses/${id(courseId)}/questions?${pageQuery({ ...params })}`,
    isQuestionList,
    signal,
  )
}

export function createQuestion(courseId: string, body: CreateQuestionRequest): Promise<Question> {
  return send('POST', `/api/v1/courses/${id(courseId)}/questions`, isQuestion, body)
}

export function getQuestion(questionId: string, signal?: AbortSignal): Promise<Question> {
  return read(questionPath(questionId), isQuestion, signal)
}

export function updateQuestion(questionId: string, body: UpdateQuestionRequest): Promise<Question> {
  return send('PATCH', questionPath(questionId), isQuestion, body)
}

export async function deleteQuestion(questionId: string): Promise<void> {
  await apiRequest<undefined>(questionPath(questionId), {
    method: 'DELETE',
    auth: true,
    acceptedStatuses: [204],
    validate: isEmptyPayload,
  })
}

// Quizzes

export function createQuiz(
  courseId: string,
  sectionId: string,
  body: CreateQuizRequest,
): Promise<QuizDetail> {
  return send(
    'POST',
    `/api/v1/courses/${id(courseId)}/sections/${id(sectionId)}/quizzes`,
    isQuizDetail,
    body,
  )
}

export function getQuiz(quizId: string, signal?: AbortSignal): Promise<QuizDetail> {
  return read(quizPath(quizId), isQuizDetail, signal)
}

export function updateQuiz(quizId: string, body: UpdateQuizRequest): Promise<QuizDetail> {
  return send('PATCH', quizPath(quizId), isQuizDetail, body)
}

export function setQuizQuestions(
  quizId: string,
  body: SetQuizQuestionsRequest,
): Promise<QuizDetail> {
  return send('PUT', `${quizPath(quizId)}/questions`, isQuizDetail, body)
}

/** Spreads the quiz's slots over pages of `questionsPerPage`; 0 puts them all on page 1. */
export function repaginateQuiz(quizId: string, questionsPerPage: number): Promise<QuizDetail> {
  return send('POST', `${quizPath(quizId)}/repaginate`, isQuizDetail, {
    questions_per_page: questionsPerPage,
  })
}

// Sub-tests

export function createQuizSection(
  quizId: string,
  body: CreateQuizSectionRequest,
): Promise<QuizSection> {
  return send('POST', `${quizPath(quizId)}/sections`, isQuizSection, body)
}

export function updateQuizSection(
  quizId: string,
  sectionId: string,
  body: UpdateQuizSectionRequest,
): Promise<QuizSection> {
  return send('PATCH', `${quizPath(quizId)}/sections/${id(sectionId)}`, isQuizSection, body)
}

/** Its questions stay in the quiz, outside any sub-test. */
export async function deleteQuizSection(quizId: string, sectionId: string): Promise<void> {
  await apiRequest<undefined>(`${quizPath(quizId)}/sections/${id(sectionId)}`, {
    method: 'DELETE',
    auth: true,
    acceptedStatuses: [204],
    validate: isEmptyPayload,
  })
}

/** `sectionIds` lists every sub-test of the quiz once, in the new order. */
export function reorderQuizSections(
  quizId: string,
  sectionIds: readonly string[],
): Promise<QuizSectionList> {
  return send('PUT', `${quizPath(quizId)}/sections/reorder`, isQuizSectionList, {
    section_ids: [...sectionIds],
  })
}

// Teacher previews

/** Resumes the caller's open preview (200) or starts a new one (201). */
export function startQuizPreview(quizId: string): Promise<Attempt> {
  return send('POST', `${quizPath(quizId)}/preview`, isAttempt, undefined, [200, 201])
}

export async function discardQuizPreview(quizId: string): Promise<void> {
  await apiRequest<undefined>(`${quizPath(quizId)}/preview`, {
    method: 'DELETE',
    auth: true,
    acceptedStatuses: [204],
    validate: isEmptyPayload,
  })
}

// Attempts, autosave and grading

/** Resumes the caller's open attempt (200) or starts a new one (201). */
export function startQuizAttempt(quizId: string): Promise<Attempt> {
  return send('POST', `${quizPath(quizId)}/attempts`, isAttempt, undefined, [200, 201])
}

export function getQuizAttempt(attemptId: string, signal?: AbortSignal): Promise<Attempt> {
  return read(attemptPath(attemptId), isAttempt, signal)
}

/** The HTTP fallback of the WebSocket autosave: at most 100 answers per call. */
export function saveQuizResponses(
  attemptId: string,
  body: SaveResponsesRequest,
): Promise<SaveResponsesResult> {
  return send('PUT', `${attemptPath(attemptId)}/responses`, isSaveResponsesResult, body)
}

export function submitQuizAttempt(attemptId: string): Promise<Attempt> {
  return send('POST', `${attemptPath(attemptId)}/submit`, isAttempt)
}

export interface ListAttemptsParams {
  readonly limit: number
  readonly offset: number
  readonly status?: AttemptStatus
  readonly group_id?: string
}

export function listQuizAttempts(
  quizId: string,
  params: ListAttemptsParams,
  signal?: AbortSignal,
): Promise<AttemptList> {
  return read(`${quizPath(quizId)}/attempts?${pageQuery({ ...params })}`, isAttemptList, signal)
}

/** The attempts as CSV, with the filters of the list. */
export function exportQuizAttempts(
  quizId: string,
  params: Pick<ListAttemptsParams, 'status' | 'group_id'>,
): Promise<DownloadedFile> {
  const qs = pageQuery({ ...params })
  return apiDownload(`${quizPath(quizId)}/attempts/export${qs === '' ? '' : `?${qs}`}`, {
    accept: 'text/csv',
  })
}

export function getQuizAttemptStats(
  quizId: string,
  groupId: string | undefined,
  signal?: AbortSignal,
): Promise<QuizAttemptStats> {
  const qs = pageQuery({ group_id: groupId })
  return read(
    `${quizPath(quizId)}/attempt-stats${qs === '' ? '' : `?${qs}`}`,
    isQuizAttemptStats,
    signal,
  )
}

export function gradeQuizResponse(
  attemptId: string,
  questionId: string,
  body: GradeResponseRequest,
): Promise<Attempt> {
  return send(
    'PUT',
    `${attemptPath(attemptId)}/responses/${id(questionId)}/grade`,
    isAttempt,
    body,
  )
}

export function forceSubmitQuiz(quizId: string, body: ForceSubmitRequest): Promise<ForceSubmitResult> {
  return send('POST', `${quizPath(quizId)}/force-submit`, isForceSubmitResult, body)
}

export function deleteQuizAttempt(
  quizId: string,
  attemptId: string,
  forceActive = false,
): Promise<DeleteQuizAttemptsResponse> {
  const qs = forceActive ? '?force_active=true' : ''
  return apiRequest<DeleteQuizAttemptsResponse>(
    `${quizPath(quizId)}/attempts/${id(attemptId)}${qs}`,
    {
      method: 'DELETE',
      auth: true,
      acceptedStatuses: [200],
      validate: isDeleteQuizAttemptsResponse,
    },
  )
}

export function bulkDeleteQuizAttempts(
  quizId: string,
  body: BulkDeleteQuizAttemptsRequest,
): Promise<DeleteQuizAttemptsResponse> {
  return send(
    'POST',
    `${quizPath(quizId)}/attempts/bulk-delete`,
    isDeleteQuizAttemptsResponse,
    body,
    [200],
  )
}

/** A single-use credential for the exam WebSocket; fetch one per connection. */
export function issueQuizAttemptTicket(attemptId: string): Promise<RealtimeTicket> {
  return send('POST', `${attemptPath(attemptId)}/ws-ticket`, isRealtimeTicket)
}

// Psychometric item analysis & exam reports (M7-06)

export interface QuizAnalysisReportParams {
  readonly attempt_scope?: QuizReportAttemptScope
  readonly group_id?: string
}

export function getQuizAnalysisReport(
  quizId: string,
  params: QuizAnalysisReportParams = {},
  signal?: AbortSignal,
): Promise<QuizAnalysisReport> {
  const qs = pageQuery({ ...params })
  const suffix = qs === '' ? '' : `?${qs}`
  return read(`${quizPath(quizId)}/reports/analysis${suffix}`, isQuizAnalysisReport, signal)
}

const REPORT_EXPORT_ACCEPT: Readonly<Record<QuizReportExportFormat, string>> = {
  csv: 'text/csv',
  xlsx: 'application/vnd.openxmlformats-officedocument.spreadsheetml.sheet',
  pdf: 'application/pdf',
}

export interface ExportQuizReportParams extends QuizAnalysisReportParams {
  readonly format: QuizReportExportFormat
}

export function exportQuizReport(
  quizId: string,
  params: ExportQuizReportParams,
  signal?: AbortSignal,
): Promise<DownloadedFile> {
  const qs = pageQuery({ ...params })
  return apiDownload(`${quizPath(quizId)}/reports/export?${qs}`, {
    accept: REPORT_EXPORT_ACCEPT[params.format],
    signal,
  })
}
