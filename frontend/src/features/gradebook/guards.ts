import { isRecord } from '../../api/types.ts'
import type {
  CategoryScore,
  GradebookItem,
  GradebookMatrix,
  GradebookStudent,
  GradeCategory,
  GradeEntry,
  GradeItem,
  GradeLetter,
  GradeSourceType,
  Participant,
  StudentGradebook,
  StudentGradeCategory,
  StudentGradeItem,
} from './types.ts'

const SOURCE_TYPES: ReadonlySet<string> = new Set<GradeSourceType>([
  'assignment',
  'quiz',
  'lesson',
  'workshop_submission',
  'workshop_assessment',
  'scorm',
  'manual',
])
const LETTERS: ReadonlySet<string> = new Set<GradeLetter>(['A', 'B', 'C', 'D', 'E'])

const isString = (value: unknown): boolean => typeof value === 'string'
const isNumber = (value: unknown): boolean => typeof value === 'number' && Number.isFinite(value)
const isBoolean = (value: unknown): boolean => typeof value === 'boolean'

function optional(value: unknown, check: (item: unknown) => boolean): boolean {
  return value === undefined || check(value)
}

function listOf<T>(value: unknown, check: (item: unknown) => item is T): value is T[] {
  return Array.isArray(value) && value.every(check)
}

function isSourceType(value: unknown): value is GradeSourceType {
  return typeof value === 'string' && SOURCE_TYPES.has(value)
}

function isLetter(value: unknown): value is GradeLetter {
  return typeof value === 'string' && LETTERS.has(value)
}

export function isGradeCategory(value: unknown): value is GradeCategory {
  return (
    isRecord(value) &&
    isString(value['id']) &&
    isString(value['course_id']) &&
    isString(value['name']) &&
    isNumber(value['weight']) &&
    isNumber(value['sort_order']) &&
    isString(value['created_at']) &&
    isString(value['updated_at'])
  )
}

export function isGradeItem(value: unknown): value is GradeItem {
  return (
    isRecord(value) &&
    isString(value['id']) &&
    isString(value['course_id']) &&
    optional(value['category_id'], isString) &&
    isSourceType(value['source_type']) &&
    optional(value['source_id'], isString) &&
    isString(value['title']) &&
    isNumber(value['max_score']) &&
    isNumber(value['weight']) &&
    isBoolean(value['is_hidden']) &&
    isNumber(value['position']) &&
    isString(value['created_at']) &&
    isString(value['updated_at'])
  )
}

export function isGradeEntry(value: unknown): value is GradeEntry {
  return (
    isRecord(value) &&
    isString(value['item_id']) &&
    isString(value['user_id']) &&
    optional(value['score'], isNumber) &&
    optional(value['percent'], isNumber) &&
    optional(value['raw_score'], isNumber) &&
    optional(value['override_score'], isNumber) &&
    isBoolean(value['is_overridden']) &&
    isString(value['feedback']) &&
    optional(value['graded_at'], isString) &&
    optional(value['overridden_by'], isString) &&
    optional(value['overridden_at'], isString) &&
    isString(value['updated_at'])
  )
}

function isGradebookItem(value: unknown): value is GradebookItem {
  return (
    isRecord(value) &&
    isBoolean(value['counts']) &&
    isNumber(value['nominal_weight']) &&
    isGradeItem(value)
  )
}

function isCategoryScore(value: unknown): value is CategoryScore {
  return isRecord(value) && isString(value['category_id']) && optional(value['percent'], isNumber)
}

function isParticipant(value: unknown): value is Participant {
  return (
    isRecord(value) &&
    isString(value['id']) &&
    isString(value['username']) &&
    isString(value['full_name']) &&
    isString(value['email'])
  )
}

function isGradebookStudent(value: unknown): value is GradebookStudent {
  return (
    isRecord(value) &&
    isParticipant(value['user']) &&
    optional(value['final_percentage'], isNumber) &&
    optional(value['letter'], isLetter) &&
    listOf(value['categories'], isCategoryScore) &&
    listOf(value['cells'], isGradeEntry)
  )
}

export function isGradebookMatrix(value: unknown): value is GradebookMatrix {
  return (
    isRecord(value) &&
    isString(value['course_id']) &&
    isBoolean(value['weighted']) &&
    listOf(value['categories'], isGradeCategory) &&
    listOf(value['items'], isGradebookItem) &&
    listOf(value['students'], isGradebookStudent)
  )
}

function isStudentGradeCategory(value: unknown): value is StudentGradeCategory {
  return (
    isRecord(value) &&
    optional(value['percent'], isNumber) &&
    isNumber(value['effective_weight']) &&
    isNumber(value['contribution']) &&
    isGradeCategory(value)
  )
}

function isStudentGradeItem(value: unknown): value is StudentGradeItem {
  return (
    isRecord(value) &&
    isString(value['id']) &&
    optional(value['category_id'], isString) &&
    isSourceType(value['source_type']) &&
    optional(value['source_id'], isString) &&
    isString(value['title']) &&
    isNumber(value['max_score']) &&
    isNumber(value['weight']) &&
    isNumber(value['position']) &&
    optional(value['score'], isNumber) &&
    optional(value['percent'], isNumber) &&
    isBoolean(value['is_overridden']) &&
    isString(value['feedback']) &&
    optional(value['graded_at'], isString) &&
    isBoolean(value['counted']) &&
    isNumber(value['effective_weight']) &&
    isNumber(value['contribution'])
  )
}

export function isStudentGradebook(value: unknown): value is StudentGradebook {
  return (
    isRecord(value) &&
    isString(value['course_id']) &&
    isBoolean(value['weighted']) &&
    optional(value['final_percentage'], isNumber) &&
    optional(value['letter'], isLetter) &&
    listOf(value['categories'], isStudentGradeCategory) &&
    listOf(value['items'], isStudentGradeItem)
  )
}
