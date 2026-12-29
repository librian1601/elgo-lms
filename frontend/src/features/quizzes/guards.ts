import { isRecord } from '../../api/types.ts'
import type {
  AnswerPayload,
  Attempt,
  AttemptList,
  AttemptQuestion,
  AttemptResponse,
  AttemptSection,
  AttemptSectionScore,
  AttemptStatus,
  AttemptSummary,
  BulkDeleteQuestionsResponse,
  DeleteQuizAttemptsResponse,
  ExamMode,
  ForceSubmitResult,
  MoveQuestionsResponse,
  Question,
  QuestionCategory,
  QuestionCategoryList,
  QuestionExportFormat,
  QuestionImportExecuteItem,
  QuestionImportExecuteResponse,
  QuestionImportExecuteStatus,
  QuestionImportFormat,
  QuestionImportPreviewItem,
  QuestionImportPreviewResponse,
  QuestionImportPreviewStatus,
  QuestionKind,
  QuestionList,
  QuestionOption,
  QuizAnalysisReport,
  QuizAnalysisSummary,
  QuizAttemptStats,
  QuizCategoryAnalysis,
  QuizDetail,
  QuizEssayStats,
  QuizGradingMethod,
  QuizItemAnalysis,
  QuizOptionDistribution,
  QuizQuestion,
  QuizRandomCategory,
  QuizReportAttemptScope,
  QuizScoreBucket,
  QuizSection,
  QuizSectionAnalysis,
  QuizSectionList,
  QuizShortAnswerStats,
  QuizShortAnswerTopEntry,
  QuizSlotType,
  RealtimeTicket,
  SavedResponse,
  SaveResponsesResult,
  SkippedQuestion,
  ShowResultsMode,
} from './types.ts'

const QUESTION_KINDS: ReadonlySet<string> = new Set<QuestionKind>([
  'mcq',
  'multi_select',
  'true_false',
  'short_answer',
  'essay',
  'weighted_mcq',
])

const ATTEMPT_STATUSES: ReadonlySet<string> = new Set<AttemptStatus>([
  'in_progress',
  'submitted',
  'auto_submitted',
  'grading',
  'graded',
])

const SLOT_TYPES: ReadonlySet<string> = new Set<QuizSlotType>(['fixed', 'random'])

const RESULTS_MODES: ReadonlySet<string> = new Set<ShowResultsMode>([
  'immediately',
  'after_close',
  'never',
])

const GRADING_METHODS: ReadonlySet<string> = new Set<QuizGradingMethod>([
  'highest',
  'average',
  'first',
  'last',
])

const EXAM_MODES: ReadonlySet<string> = new Set<ExamMode>(['standard', 'strict'])

const IMPORT_FORMATS: ReadonlySet<string> = new Set<QuestionImportFormat>([
  'aiken',
  'blackboard',
  'gift',
  'elgo_xml',
  'missing_word',
])

const EXPORT_FORMATS: ReadonlySet<string> = new Set<QuestionExportFormat>([
  'aiken',
  'gift',
  'elgo_xml',
  'xhtml',
])

const IMPORT_PREVIEW_STATUSES: ReadonlySet<string> = new Set<QuestionImportPreviewStatus>([
  'valid',
  'warning',
  'error',
])

const IMPORT_EXECUTE_STATUSES: ReadonlySet<string> = new Set<QuestionImportExecuteStatus>([
  'created',
  'skipped',
  'failed',
])

export function isQuestionImportFormat(value: unknown): value is QuestionImportFormat {
  return typeof value === 'string' && IMPORT_FORMATS.has(value)
}

export function isQuestionExportFormat(value: unknown): value is QuestionExportFormat {
  return typeof value === 'string' && EXPORT_FORMATS.has(value)
}

export function isQuestionKind(value: unknown): value is QuestionKind {
  return typeof value === 'string' && QUESTION_KINDS.has(value)
}

export function isAttemptStatus(value: unknown): value is AttemptStatus {
  return typeof value === 'string' && ATTEMPT_STATUSES.has(value)
}

export function isShowResultsMode(value: unknown): value is ShowResultsMode {
  return typeof value === 'string' && RESULTS_MODES.has(value)
}

export function isQuizGradingMethod(value: unknown): value is QuizGradingMethod {
  return typeof value === 'string' && GRADING_METHODS.has(value)
}

export function isExamMode(value: unknown): value is ExamMode {
  return typeof value === 'string' && EXAM_MODES.has(value)
}

function isStringArray(value: unknown): value is string[] {
  return Array.isArray(value) && value.every((item) => typeof item === 'string')
}

function isNumberArray(value: unknown): value is number[] {
  return Array.isArray(value) && value.every((item) => typeof item === 'number')
}

function optional(value: unknown, check: (item: unknown) => boolean): boolean {
  return value === undefined || check(value)
}

/** For fields the server always sends, null when there is no value. */
function nullable(value: unknown, check: (item: unknown) => boolean): boolean {
  return value === null || check(value)
}

const isString = (value: unknown): boolean => typeof value === 'string'
const isNumber = (value: unknown): boolean => typeof value === 'number'
const isBoolean = (value: unknown): boolean => typeof value === 'boolean'

function isOption(value: unknown): value is QuestionOption {
  return (
    isRecord(value) &&
    typeof value['id'] === 'string' &&
    typeof value['text'] === 'string' &&
    optional(value['weight'], isNumber)
  )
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
    optional(value['explanation'], isString) &&
    optional(value['lock_option_order'], isBoolean)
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

function isSkippedQuestion(value: unknown): value is SkippedQuestion {
  return (
    isRecord(value) &&
    typeof value['question_id'] === 'string' &&
    (value['reason'] === 'question_in_use' || value['reason'] === 'random_pool_shortage')
  )
}

export function isBulkDeleteQuestionsResponse(
  value: unknown,
): value is BulkDeleteQuestionsResponse {
  return (
    isRecord(value) &&
    typeof value['deleted_count'] === 'number' &&
    Array.isArray(value['deleted_ids']) &&
    value['deleted_ids'].every((item) => typeof item === 'string') &&
    typeof value['skipped_count'] === 'number' &&
    Array.isArray(value['skipped']) &&
    value['skipped'].every(isSkippedQuestion)
  )
}

function isQuestionImportPreviewItem(value: unknown): value is QuestionImportPreviewItem {
  return (
    isRecord(value) &&
    typeof value['item_number'] === 'number' &&
    typeof value['kind'] === 'string' &&
    typeof value['prompt_preview'] === 'string' &&
    typeof value['target_category'] === 'string' &&
    typeof value['status'] === 'string' &&
    IMPORT_PREVIEW_STATUSES.has(value['status']) &&
    optional(value['error_code'], isString) &&
    isStringArray(value['messages']) &&
    optional(value['media_count'], isNumber) &&
    optional(value['options_preview'], isStringArray) &&
    optional(value['option_weights'], isNumberArray) &&
    optional(value['default_points'], isNumber) &&
    optional(value['explanation_preview'], isString)
  )
}

export function isQuestionImportPreviewResponse(
  value: unknown,
): value is QuestionImportPreviewResponse {
  return (
    isRecord(value) &&
    isQuestionImportFormat(value['format']) &&
    typeof value['total_items'] === 'number' &&
    typeof value['valid_items'] === 'number' &&
    typeof value['warning_items'] === 'number' &&
    typeof value['error_items'] === 'number' &&
    optional(value['bundled_media_count'], isNumber) &&
    isStringArray(value['categories_to_create']) &&
    Array.isArray(value['items']) &&
    value['items'].every(isQuestionImportPreviewItem)
  )
}

function isQuestionImportExecuteItem(value: unknown): value is QuestionImportExecuteItem {
  return (
    isRecord(value) &&
    typeof value['item_number'] === 'number' &&
    typeof value['kind'] === 'string' &&
    typeof value['prompt_preview'] === 'string' &&
    typeof value['target_category'] === 'string' &&
    typeof value['status'] === 'string' &&
    IMPORT_EXECUTE_STATUSES.has(value['status']) &&
    optional(value['question_id'], isString) &&
    optional(value['error_code'], isString) &&
    isStringArray(value['messages']) &&
    optional(value['media_count'], isNumber) &&
    optional(value['options_preview'], isStringArray) &&
    optional(value['option_weights'], isNumberArray) &&
    optional(value['default_points'], isNumber) &&
    optional(value['explanation_preview'], isString)
  )
}

export function isQuestionImportExecuteResponse(
  value: unknown,
): value is QuestionImportExecuteResponse {
  return (
    isRecord(value) &&
    isQuestionImportFormat(value['format']) &&
    typeof value['total_items'] === 'number' &&
    typeof value['created_count'] === 'number' &&
    typeof value['skipped_count'] === 'number' &&
    typeof value['failed_count'] === 'number' &&
    optional(value['imported_media_count'], isNumber) &&
    Array.isArray(value['created_categories']) &&
    value['created_categories'].every(isQuestionCategory) &&
    Array.isArray(value['items']) &&
    value['items'].every(isQuestionImportExecuteItem)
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

function isAttemptSection(value: unknown): value is AttemptSection {
  return (
    isRecord(value) &&
    typeof value['id'] === 'string' &&
    typeof value['title'] === 'string' &&
    typeof value['position'] === 'number' &&
    typeof value['max_score'] === 'number' &&
    nullable(value['passing_score'], isNumber)
  )
}

function isAttemptSectionScore(value: unknown): value is AttemptSectionScore {
  return (
    isRecord(value) &&
    nullable(value['section_id'], isString) &&
    typeof value['title'] === 'string' &&
    typeof value['raw_points'] === 'number' &&
    typeof value['raw_max_points'] === 'number' &&
    typeof value['score'] === 'number' &&
    typeof value['max_score'] === 'number' &&
    nullable(value['passing_score'], isNumber) &&
    nullable(value['passed'], isBoolean)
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
    optional(value['score'], isNumber) &&
    Array.isArray(value['sections']) &&
    value['sections'].every(isAttemptSection) &&
    Array.isArray(value['section_scores']) &&
    value['section_scores'].every(isAttemptSectionScore) &&
    nullable(value['passed'], isBoolean) &&
    optional(value['is_preview'], isBoolean)
  )
}

function isQuizRandomCategory(value: unknown): value is QuizRandomCategory {
  return (
    isRecord(value) &&
    typeof value['id'] === 'string' &&
    typeof value['name'] === 'string' &&
    optional(value['parent_id'], isString)
  )
}

function isQuizQuestion(value: unknown): value is QuizQuestion {
  if (
    !isRecord(value) ||
    typeof value['slot_type'] !== 'string' ||
    !SLOT_TYPES.has(value['slot_type']) ||
    typeof value['position'] !== 'number' ||
    typeof value['page_number'] !== 'number' ||
    typeof value['points'] !== 'number' ||
    typeof value['random_include_subcategories'] !== 'boolean' ||
    !optional(value['available_count'], isNumber) ||
    !optional(value['section_id'], (id) => nullable(id, isString))
  ) {
    return false
  }
  // A fixed slot names its question; a random slot names the category it
  // draws from.
  return value['slot_type'] === 'fixed'
    ? typeof value['question_id'] === 'string' && optional(value['question'], isQuestion)
    : typeof value['random_category_id'] === 'string' &&
        optional(value['random_category'], isQuizRandomCategory)
}

export function isQuizSection(value: unknown): value is QuizSection {
  return (
    isRecord(value) &&
    typeof value['id'] === 'string' &&
    typeof value['quiz_id'] === 'string' &&
    typeof value['title'] === 'string' &&
    typeof value['position'] === 'number' &&
    nullable(value['max_score'], isNumber) &&
    typeof value['effective_max_score'] === 'number' &&
    nullable(value['passing_score'], isNumber) &&
    typeof value['shuffle_questions'] === 'boolean' &&
    typeof value['question_count'] === 'number' &&
    typeof value['total_points'] === 'number'
  )
}

export function isQuizSectionList(value: unknown): value is QuizSectionList {
  return isRecord(value) && Array.isArray(value['items']) && value['items'].every(isQuizSection)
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
    isQuizGradingMethod(value['grading_method']) &&
    isExamMode(value['exam_mode']) &&
    typeof value['shuffle_questions'] === 'boolean' &&
    typeof value['shuffle_options'] === 'boolean' &&
    typeof value['mix_sections'] === 'boolean' &&
    isShowResultsMode(value['show_results_mode']) &&
    typeof value['max_score'] === 'number' &&
    typeof value['question_count'] === 'number' &&
    typeof value['total_points'] === 'number' &&
    Array.isArray(value['sections']) &&
    value['sections'].every(isQuizSection) &&
    Array.isArray(value['my_attempts']) &&
    value['my_attempts'].every(isAttemptSummary) &&
    optional(value['questions'], (items) => Array.isArray(items) && items.every(isQuizQuestion)) &&
    optional(value['questions_locked'], isBoolean) &&
    optional(value['preview_attempt'], isAttemptSummary)
  )
}

export function isQuizAttemptStats(value: unknown): value is QuizAttemptStats {
  return (
    isRecord(value) &&
    typeof value['finished_participants'] === 'number' &&
    typeof value['finished_attempts'] === 'number' &&
    typeof value['in_progress_attempts'] === 'number' &&
    typeof value['grading_attempts'] === 'number' &&
    typeof value['graded_attempts'] === 'number' &&
    typeof value['average_score'] === 'number' &&
    typeof value['highest_score'] === 'number' &&
    typeof value['lowest_score'] === 'number' &&
    typeof value['max_score'] === 'number'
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
    optional(value['answer_key'], isQuestionPayload) &&
    optional(value['page_number'], isNumber) &&
    optional(value['section_id'], (id) => nullable(id, isString)) &&
    optional(value['section_title'], isString)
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
    typeof record['mix_sections'] === 'boolean' &&
    optional(record['remaining_ms'], isNumber) &&
    typeof record['results_visible'] === 'boolean' &&
    isExamMode(record['exam_mode']) &&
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

export function isDeleteQuizAttemptsResponse(
  value: unknown,
): value is DeleteQuizAttemptsResponse {
  return (
    isRecord(value) &&
    typeof value['deleted_count'] === 'number' &&
    isStringArray(value['deleted_ids']) &&
    isStringArray(value['affected_user_ids']) &&
    typeof value['terminated_active_count'] === 'number'
  )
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

const REPORT_SCOPES: ReadonlySet<string> = new Set(['effective', 'all', 'first', 'last'])

function isReportAttemptScope(value: unknown): value is QuizReportAttemptScope {
  return typeof value === 'string' && REPORT_SCOPES.has(value)
}

function isQuizAnalysisSummary(value: unknown): value is QuizAnalysisSummary {
  return (
    isRecord(value) &&
    typeof value['unique_participants'] === 'number' &&
    typeof value['analyzed_attempts'] === 'number' &&
    typeof value['graded_attempts'] === 'number' &&
    typeof value['pending_grading_attempts'] === 'number' &&
    typeof value['max_score'] === 'number' &&
    nullable(value['passing_score'], isNumber) &&
    nullable(value['mean'], isNumber) &&
    nullable(value['median'], isNumber) &&
    nullable(value['std_dev'], isNumber) &&
    nullable(value['min_score'], isNumber) &&
    nullable(value['max_achieved_score'], isNumber) &&
    nullable(value['p25'], isNumber) &&
    nullable(value['p75'], isNumber) &&
    nullable(value['avg_duration_seconds'], isNumber) &&
    nullable(value['passed_count'], isNumber) &&
    nullable(value['pass_rate'], isNumber) &&
    nullable(value['all_sections_passed_count'], isNumber) &&
    nullable(value['all_sections_pass_rate'], isNumber)
  )
}

function isQuizScoreBucket(value: unknown): value is QuizScoreBucket {
  return (
    isRecord(value) &&
    typeof value['index'] === 'number' &&
    typeof value['min_pct'] === 'number' &&
    typeof value['max_pct'] === 'number' &&
    typeof value['min_score'] === 'number' &&
    typeof value['max_score'] === 'number' &&
    typeof value['count'] === 'number'
  )
}

function isQuizSectionAnalysis(value: unknown): value is QuizSectionAnalysis {
  return (
    isRecord(value) &&
    nullable(value['section_id'], isString) &&
    typeof value['title'] === 'string' &&
    typeof value['position'] === 'number' &&
    typeof value['question_count'] === 'number' &&
    typeof value['max_points'] === 'number' &&
    nullable(value['passing_score'], isNumber) &&
    typeof value['participant_count'] === 'number' &&
    nullable(value['mean_score'], isNumber) &&
    nullable(value['median_score'], isNumber) &&
    nullable(value['min_score'], isNumber) &&
    nullable(value['max_score'], isNumber) &&
    nullable(value['mean_pct'], isNumber) &&
    nullable(value['passed_count'], isNumber) &&
    nullable(value['pass_rate'], isNumber)
  )
}

function isQuizCategoryAnalysis(value: unknown): value is QuizCategoryAnalysis {
  return (
    isRecord(value) &&
    nullable(value['category_id'], isString) &&
    typeof value['name'] === 'string' &&
    typeof value['question_count'] === 'number' &&
    typeof value['response_count'] === 'number' &&
    nullable(value['mean_pct'], isNumber)
  )
}

function isQuizOptionDistribution(value: unknown): value is QuizOptionDistribution {
  return (
    isRecord(value) &&
    typeof value['option_id'] === 'string' &&
    typeof value['label'] === 'string' &&
    typeof value['text_preview'] === 'string' &&
    typeof value['is_correct'] === 'boolean' &&
    nullable(value['weight'], isNumber) &&
    typeof value['selected_count'] === 'number' &&
    typeof value['selected_pct'] === 'number' &&
    nullable(value['upper_pct'], isNumber) &&
    nullable(value['lower_pct'], isNumber) &&
    nullable(value['avg_total_score'], isNumber)
  )
}

function isQuizShortAnswerTopEntry(value: unknown): value is QuizShortAnswerTopEntry {
  return (
    isRecord(value) &&
    typeof value['text'] === 'string' &&
    typeof value['count'] === 'number' &&
    typeof value['is_correct'] === 'boolean'
  )
}

function isQuizShortAnswerStats(value: unknown): value is QuizShortAnswerStats {
  return (
    isRecord(value) &&
    typeof value['correct_count'] === 'number' &&
    typeof value['incorrect_count'] === 'number' &&
    typeof value['unanswered_count'] === 'number' &&
    Array.isArray(value['top_answers']) &&
    value['top_answers'].every(isQuizShortAnswerTopEntry)
  )
}

function isQuizEssayStats(value: unknown): value is QuizEssayStats {
  return (
    isRecord(value) &&
    typeof value['graded_count'] === 'number' &&
    typeof value['ungraded_count'] === 'number' &&
    nullable(value['mean_score'], isNumber) &&
    nullable(value['min_score'], isNumber) &&
    nullable(value['max_score'], isNumber)
  )
}

function isQuizItemAnalysis(value: unknown): value is QuizItemAnalysis {
  return (
    isRecord(value) &&
    typeof value['question_id'] === 'string' &&
    typeof value['position'] === 'number' &&
    nullable(value['section_id'], isString) &&
    nullable(value['section_title'], isString) &&
    nullable(value['category_id'], isString) &&
    typeof value['category_name'] === 'string' &&
    isQuestionKind(value['kind']) &&
    typeof value['prompt_preview'] === 'string' &&
    typeof value['max_points'] === 'number' &&
    typeof value['shown_count'] === 'number' &&
    typeof value['answered_count'] === 'number' &&
    typeof value['unanswered_count'] === 'number' &&
    typeof value['graded_count'] === 'number' &&
    typeof value['correct_count'] === 'number' &&
    nullable(value['facility_index'], isNumber) &&
    nullable(value['discrimination_r'], isNumber) &&
    nullable(value['discrimination_d27'], isNumber) &&
    Array.isArray(value['options']) &&
    value['options'].every(isQuizOptionDistribution) &&
    nullable(value['short_answer_stats'], isQuizShortAnswerStats) &&
    nullable(value['essay_stats'], isQuizEssayStats)
  )
}

export function isQuizAnalysisReport(value: unknown): value is QuizAnalysisReport {
  return (
    isRecord(value) &&
    typeof value['quiz_id'] === 'string' &&
    typeof value['course_id'] === 'string' &&
    typeof value['quiz_title'] === 'string' &&
    typeof value['course_title'] === 'string' &&
    typeof value['institution_name'] === 'string' &&
    isQuizGradingMethod(value['grading_method']) &&
    isReportAttemptScope(value['attempt_scope']) &&
    typeof value['effective_rule_note'] === 'string' &&
    typeof value['generated_at'] === 'string' &&
    isQuizAnalysisSummary(value['summary']) &&
    Array.isArray(value['histogram']) &&
    value['histogram'].every(isQuizScoreBucket) &&
    Array.isArray(value['sections']) &&
    value['sections'].every(isQuizSectionAnalysis) &&
    Array.isArray(value['categories']) &&
    value['categories'].every(isQuizCategoryAnalysis) &&
    Array.isArray(value['items']) &&
    value['items'].every(isQuizItemAnalysis)
  )
}
