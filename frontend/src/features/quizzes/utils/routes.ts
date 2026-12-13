import { courseRoute } from '../../courses/utils/routes.ts'

/** Paths of the quiz screens, with every id encoded. */

/** The course tab that holds the question bank. */
export const QUESTIONS_TAB = 'questions'

export function editQuizRoute(courseId: string, quizId: string): string {
  return `${courseRoute(courseId)}/quizzes/${encodeURIComponent(quizId)}/edit`
}

export function newQuestionRoute(courseId: string, categoryId?: string): string {
  const base = `${courseRoute(courseId)}/questions/new`
  if (categoryId !== undefined && categoryId !== '') {
    return `${base}?category_id=${encodeURIComponent(categoryId)}`
  }
  return base
}

export function editQuestionRoute(courseId: string, questionId: string): string {
  return `${courseRoute(courseId)}/questions/${encodeURIComponent(questionId)}/edit`
}

export function newQuestionCategoryRoute(courseId: string, parentId?: string): string {
  const base = `${courseRoute(courseId)}/question-categories/new`
  if (parentId !== undefined && parentId !== '') {
    return `${base}?parent_id=${encodeURIComponent(parentId)}`
  }
  return base
}

export function editQuestionCategoryRoute(courseId: string, categoryId: string): string {
  return `${courseRoute(courseId)}/question-categories/${encodeURIComponent(categoryId)}/edit`
}

export function importQuestionsRoute(courseId: string, categoryId?: string): string {
  const base = `${courseRoute(courseId)}/questions/import`
  if (categoryId !== undefined && categoryId !== '') {
    return `${base}?category_id=${encodeURIComponent(categoryId)}`
  }
  return base
}

export function exportQuestionsRoute(courseId: string, categoryId?: string): string {
  const base = `${courseRoute(courseId)}/questions/export`
  if (categoryId !== undefined && categoryId !== '') {
    return `${base}?category_id=${encodeURIComponent(categoryId)}`
  }
  return base
}

/** A grader's reading of one attempt; the exam runner sits one level up. */
export function attemptReviewRoute(courseId: string, quizId: string, attemptId: string): string {
  return `${courseRoute(courseId)}/quizzes/${encodeURIComponent(quizId)}/attempts/${encodeURIComponent(attemptId)}/review`
}

/** Live exam proctoring dashboard for one quiz. */
export function proctorQuizRoute(courseId: string, quizId: string): string {
  return `${courseRoute(courseId)}/quizzes/${encodeURIComponent(quizId)}/proctor`
}
