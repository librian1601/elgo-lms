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

/** Exam-style standalone preview of one bank question (opened in a new tab). */
export function previewQuestionRoute(courseId: string, questionId: string): string {
  return `${courseRoute(courseId)}/questions/${encodeURIComponent(questionId)}/preview`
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

/** The tabs of a quiz's page; `quiz` is the default and has no parameter. */
export type QuizTab = 'quiz' | 'settings' | 'questions' | 'results' | 'analysis'

export const QUIZ_TABS: readonly QuizTab[] = ['quiz', 'settings', 'questions', 'results', 'analysis']

export function isQuizTab(value: string | null): value is QuizTab {
  return QUIZ_TABS.some((tab) => tab === value)
}

/** A quiz's page, opened on one of its tabs. */
export function quizTabRoute(courseId: string, quizId: string, tab: QuizTab = 'quiz'): string {
  const path = `${courseRoute(courseId)}/activities/${encodeURIComponent(quizId)}`
  return tab === 'quiz' ? path : `${path}?tab=${tab}`
}

/** The query parameter that makes a new question join a quiz once it is saved. */
export const RETURN_TO_QUIZ_PARAM = 'returnToQuiz'

/** With `returnToQuiz`: the sub-test of the quiz the new question goes into. */
export const QUIZ_SECTION_PARAM = 'quizSection'

/** Writes a new bank question that is added to the quiz, or to one of its sub-tests, when saved. */
export function newQuestionForQuizRoute(
  courseId: string,
  quizId: string,
  sectionId?: string,
): string {
  const base = `${courseRoute(courseId)}/questions/new?${RETURN_TO_QUIZ_PARAM}=${encodeURIComponent(quizId)}`
  return sectionId === undefined
    ? base
    : `${base}&${QUIZ_SECTION_PARAM}=${encodeURIComponent(sectionId)}`
}
