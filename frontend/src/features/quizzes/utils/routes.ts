import { courseRoute } from '../../courses/utils/routes.ts'

/** Paths of the quiz screens, with every id encoded. */

/** The course tab that holds the question bank. */
export const QUESTIONS_TAB = 'questions'

export function editQuizRoute(courseId: string, quizId: string): string {
  return `${courseRoute(courseId)}/quizzes/${encodeURIComponent(quizId)}/edit`
}

export function newQuestionRoute(courseId: string): string {
  return `${courseRoute(courseId)}/questions/new`
}

export function editQuestionRoute(courseId: string, questionId: string): string {
  return `${courseRoute(courseId)}/questions/${encodeURIComponent(questionId)}/edit`
}

/** A grader's reading of one attempt; the exam runner sits one level up. */
export function attemptReviewRoute(courseId: string, quizId: string, attemptId: string): string {
  return `${courseRoute(courseId)}/quizzes/${encodeURIComponent(quizId)}/attempts/${encodeURIComponent(attemptId)}/review`
}
