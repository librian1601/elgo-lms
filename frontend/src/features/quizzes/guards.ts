import { isRecord } from '../../api/types.ts'
import type {
  AnswerPayload,
  Attempt,
  AttemptList,
  AttemptQuestion,
  AttemptResponse,
  AttemptStatus,
  AttemptSummary,
  ForceSubmitResult,
  MoveQuestionsResponse,
  Question,
  QuestionCategory,
  QuestionCategoryList,
  QuestionKind,
  QuestionList,
  QuestionOption,
  QuizDetail,
  QuizQuestion,
  RealtimeTicket,
  SavedResponse,
  SaveResponsesResult,
  ShowResultsMode,
} from './types.ts'

const QUESTION_KINDS: ReadonlySet<string> = new Set<QuestionKind>([
  'mcq',
  'multi_select',
  'true_false',
  'short_answer',
  'essay',
])

const ATTEMPT_STATUSES: ReadonlySet<string> = new Set<AttemptStatus>([
  'in_progress',
  'submitted',
  'auto_submitted',
  'grading',
  'graded',
])

const RESULTS_MODES: ReadonlySet<string> = new Set<ShowResultsMode>([
  'immediately',
  'after_close',
  'never',
])

export function isQuestionKind(value: unknown): value is QuestionKind {
  return typeof value === 'string' && QUESTION_KINDS.has(value)
}

export function isAttemptStatus(value: unknown): value is AttemptStatus {
  return typeof value === 'string' && ATTEMPT_STATUSES.has(value)
}

export function isShowResultsMode(value: unknown): value is ShowResultsMode {
  return typeof value === 'string' && RESULTS_MODES.has(value)
}

function isStringArray(value: unknown): value is string[] {
  return Array.isArray(value) && value.every((item) => typeof item === 'string')
}

function optional(value: unknown, check: (item: unknown) => boolean): boolean {
  return value === undefined || check(value)
}

const isString = (value: unknown): boolean => typeof value === 'string'
const isNumber = (value: unknown): boolean => typeof value === 'number'
const isBoolean = (value: unknown): boolean => typeof value === 'boolean'

function isOption(value: unknown): value is QuestionOption {
  return isRecord(value) && typeof value['id'] === 'string' && typeof value['text'] === 'string'
}

function isOptionList(value: unknown): boolean {
  return Array.isArray(value) && value.every(isOption)
}

export function isAnswerPayload(value: unknown): value is AnswerPayload {
  return (
    isRecord(value) &&
    optional(value['option_id'], isString) &&
    optional(value['option_ids'], isStringArray) &&
    optional(value['value'], isBoolean) &&
    optional(value['text'], isString)
  )
}

function isQuestionPayload(value: unknown): boolean {
  return (
    isRecord(value) &&
    optional(value['options'], isOptionList) &&
    optional(value['correct_option_id'], isString) &&
    optional(value['correct_option_ids'], isStringArray) &&
    optional(value['correct_answer'], isBoolean) &&
    optional(value['accepted_answers'], isStringArray) &&
    optional(value['case_sensitive'], isBoolean) &&
    optional(value['guidance'], isString) &&
    optional(value['rubric'], isString) &&
    optional(value['explanation'], isString)
  )
}

export function isQuestionCategory(value: unknown): value is QuestionCategory {
  return (
    isRecord(value) &&
    typeof value['id'] === 'string' &&
    typeof value['course_id'] === 'string' &&
    optional(value['parent_id'], isString) &&
    typeof value['name'] === 'string' &&
    typeof value['description'] === 'string' &&
    typeof value['position'] === 'number' &&
    typeof value['is_default'] === 'boolean' &&
    typeof value['question_count'] === 'number' &&
    typeof value['created_at'] === 'string' &&
    typeof value['updated_at'] === 'string'
  )
}

export function isQuestionCategoryList(value: unknown): value is QuestionCategoryList {
  return (
    isRecord(value) &&
    Array.isArray(value['items']) &&
    value['items'].every(isQuestionCategory)
  )
}

export function isMoveQuestionsResponse(value: unknown): value is MoveQuestionsResponse {
  return (
    isRecord(value) &&
    typeof value['moved_count'] === 'number' &&
    typeof value['target_category_id'] === 'string'
  )
}

export function isQuestion(value: unknown): value is Question {
  return (
    isRecord(value) &&
    typeof value['id'] === 'string' &&
    typeof value['course_id'] === 'string' &&
    optional(value['category_id'], isString) &&
    isQuestionKind(value['kind']) &&
    typeof value['prompt'] === 'string' &&
    isQuestionPayload(value['payload']) &&
    typeof value['default_points'] === 'number' &&
    isStringArray(value['tags']) &&
    typeof value['updated_at'] === 'string'
  )
}

export function isQuestionList(value: unknown): value is QuestionList {
  return (
    isRecord(value) &&
    Array.isArray(value['items']) &&
    value['items'].every(isQuestion) &&
    typeof value['total'] === 'number'
  )
}

export function isAttemptSummary(value: unknown): value is AttemptSummary {
  return (
    isRecord(value) &&
    typeof value['id'] === 'string' &&
    typeof value['quiz_id'] === 'string' &&
    typeof value['user_id'] === 'string' &&
    typeof value['attempt_number'] === 'number' &&
    isAttemptStatus(value['status']) &&
    typeof value['started_at'] === 'string' &&
    typeof value['max_score'] === 'number' &&
    optional(value['deadline_at'], isString) &&
    optional(value['submitted_at'], isString) &&
    optional(value['score'], isNumber)
  )
}

function isQuizQuestion(value: unknown): value is QuizQuestion {
  return (
    isRecord(value) &&
    typeof value['question_id'] === 'string' &&
    typeof value['position'] === 'number' &&
    typeof value['points'] === 'number' &&
    isQuestion(value['question'])
  )
}

export function isQuizDetail(value: unknown): value is QuizDetail {
  return (
    isRecord(value) &&
    typeof value['id'] === 'string' &&
    typeof value['course_id'] === 'string' &&
    typeof value['section_id'] === 'string' &&
    typeof value['title'] === 'string' &&
    typeof value['summary'] === 'string' &&
    typeof value['is_visible'] === 'boolean' &&
    typeof value['instructions'] === 'string' &&
    optional(value['time_limit_seconds'], isNumber) &&
    optional(value['open_at'], isString) &&
    optional(value['close_at'], isString) &&
    typeof value['max_attempts'] === 'number' &&
    typeof value['shuffle_questions'] === 'boolean' &&
    typeof value['shuffle_options'] === 'boolean' &&
    isShowResultsMode(value['show_results_mode']) &&
    typeof value['max_score'] === 'number' &&
    typeof value['question_count'] === 'number' &&
    typeof value['total_points'] === 'number' &&
    Array.isArray(value['my_attempts']) &&
    value['my_attempts'].every(isAttemptSummary) &&
    optional(value['questions'], (items) => Array.isArray(items) && items.every(isQuizQuestion))
  )
}

function isAttemptQuestion(value: unknown): value is AttemptQuestion {
  return (
    isRecord(value) &&
    typeof value['question_id'] === 'string' &&
    isQuestionKind(value['kind']) &&
    typeof value['prompt'] === 'string' &&
    typeof value['points'] === 'number' &&
    optional(value['options'], isOptionList) &&
    optional(value['guidance'], isString) &&
    optional(value['answer_key'], isQuestionPayload)
  )
}

function isAttemptResponse(value: unknown): value is AttemptResponse {
  return (
    isRecord(value) &&
    typeof value['question_id'] === 'string' &&
    typeof value['seq'] === 'number' &&
    isAnswerPayload(value['answer_payload']) &&
    optional(value['is_correct'], isBoolean) &&
    optional(value['points_awarded'], isNumber) &&
    optional(value['feedback'], isString)
  )
}

export function isAttempt(value: unknown): value is Attempt {
  if (!isAttemptSummary(value)) {
    return false
  }
  const record = value as Record<string, unknown>
  const questions = record['questions']
  const responses = record['responses']
  return (
    typeof record['server_time'] === 'string' &&
    optional(record['remaining_ms'], isNumber) &&
    typeof record['results_visible'] === 'boolean' &&
    Array.isArray(questions) &&
    questions.every(isAttemptQuestion) &&
    Array.isArray(responses) &&
    responses.every(isAttemptResponse)
  )
}

export function isAttemptList(value: unknown): value is AttemptList {
  return (
    isRecord(value) &&
    Array.isArray(value['items']) &&
    value['items'].every(isAttemptSummary) &&
    typeof value['total'] === 'number'
  )
}

function isSavedResponse(value: unknown): value is SavedResponse {
  return (
    isRecord(value) &&
    typeof value['question_id'] === 'string' &&
    typeof value['seq'] === 'number' &&
    typeof value['saved_at'] === 'string' &&
    typeof value['applied'] === 'boolean'
  )
}

export function isSaveResponsesResult(value: unknown): value is SaveResponsesResult {
  return (
    isRecord(value) &&
    Array.isArray(value['saved']) &&
    value['saved'].every(isSavedResponse) &&
    typeof value['server_time'] === 'string'
  )
}

export function isForceSubmitResult(value: unknown): value is ForceSubmitResult {
  return isRecord(value) && isStringArray(value['attempt_ids'])
}

export function isRealtimeTicket(value: unknown): value is RealtimeTicket {
  return (
    isRecord(value) &&
    typeof value['ticket'] === 'string' &&
    typeof value['path'] === 'string' &&
    value['path'].startsWith('/') &&
    isStringArray(value['subprotocols'])
  )
}
