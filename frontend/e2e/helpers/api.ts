import type { APIRequestContext } from '@playwright/test'
import type { components } from '../../src/api/generated/schema.d.ts'

type SessionResponse = components['schemas']['SessionResponse']
type Activity = components['schemas']['Activity']
type ActivityCompletionRule = components['schemas']['ActivityCompletionRule']
type Category = components['schemas']['Category']
type CourseDetail = components['schemas']['CourseDetail']
type CreateActivityRequest = components['schemas']['CreateActivityRequest']
type CreateCategoryRequest = components['schemas']['CreateCategoryRequest']
type CreateCourseRequest = components['schemas']['CreateCourseRequest']
type CreateEnrollmentRequest = components['schemas']['CreateEnrollmentRequest']
type CreateQuestionRequest = components['schemas']['CreateQuestionRequest']
type CreateQuizRequest = components['schemas']['CreateQuizRequest']
type CreateSectionRequest = components['schemas']['CreateSectionRequest']
type CreateUserRequest = components['schemas']['CreateUserRequest']
type Enrollment = components['schemas']['Enrollment']
type Question = components['schemas']['Question']
type QuizDetail = components['schemas']['QuizDetail']
type Section = components['schemas']['Section']
type SetActivityCompletionRuleRequest = components['schemas']['SetActivityCompletionRuleRequest']
type SetQuizQuestionsRequest = components['schemas']['SetQuizQuestionsRequest']
type UpdateUserRequest = components['schemas']['UpdateUserRequest']
type UserDetail = components['schemas']['UserDetail']

/**
 * Typed REST fixture helper for E2E setup that is outside the specific UI flow
 * under test. Never mutates browser cookies; uses an isolated Bearer token.
 */
export class E2eApiClient {
  private readonly request: APIRequestContext
  private readonly token: string

  private constructor(request: APIRequestContext, token: string) {
    this.request = request
    this.token = token
  }

  static async login(
    request: APIRequestContext,
    login: string,
    password: string,
  ): Promise<E2eApiClient> {
    const response = await request.post('/api/v1/auth/login', {
      data: { login, password },
    })
    if (!response.ok()) {
      throw new Error(`API login failed (${response.status()}): ${await response.text()}`)
    }
    const payload = (await response.json()) as SessionResponse
    return new E2eApiClient(request, payload.access_token)
  }

  private async send<T>(method: 'POST' | 'PUT' | 'PATCH', path: string, data?: unknown): Promise<T> {
    const response = await this.request.fetch(path, {
      method,
      headers: {
        Authorization: `Bearer ${this.token}`,
        'Content-Type': 'application/json',
      },
      ...(data !== undefined ? { data } : {}),
    })
    if (!response.ok()) {
      throw new Error(`${method} ${path} failed (${response.status()}): ${await response.text()}`)
    }
    return (await response.json()) as T
  }

  createUser(body: CreateUserRequest): Promise<UserDetail> {
    return this.send<UserDetail>('POST', '/api/v1/users', body)
  }

  updateUser(userId: string, body: UpdateUserRequest): Promise<UserDetail> {
    return this.send<UserDetail>('PATCH', `/api/v1/users/${encodeURIComponent(userId)}`, body)
  }

  createCategory(body: CreateCategoryRequest): Promise<Category> {
    return this.send<Category>('POST', '/api/v1/categories', body)
  }

  createCourse(body: CreateCourseRequest): Promise<CourseDetail> {
    return this.send<CourseDetail>('POST', '/api/v1/courses', body)
  }

  publishCourse(courseId: string): Promise<CourseDetail> {
    return this.send<CourseDetail>('POST', `/api/v1/courses/${encodeURIComponent(courseId)}/publish`)
  }

  createSection(courseId: string, body: CreateSectionRequest): Promise<Section> {
    return this.send<Section>('POST', `/api/v1/courses/${encodeURIComponent(courseId)}/sections`, body)
  }

  createActivity(
    courseId: string,
    sectionId: string,
    body: CreateActivityRequest,
  ): Promise<Activity> {
    return this.send<Activity>(
      'POST',
      `/api/v1/courses/${encodeURIComponent(courseId)}/sections/${encodeURIComponent(sectionId)}/activities`,
      body,
    )
  }

  setCompletionRule(
    activityId: string,
    body: SetActivityCompletionRuleRequest,
  ): Promise<ActivityCompletionRule> {
    return this.send<ActivityCompletionRule>(
      'PUT',
      `/api/v1/activities/${encodeURIComponent(activityId)}/completion-rule`,
      body,
    )
  }

  enrolUser(courseId: string, body: CreateEnrollmentRequest): Promise<Enrollment> {
    return this.send<Enrollment>(
      'POST',
      `/api/v1/courses/${encodeURIComponent(courseId)}/enrollments`,
      body,
    )
  }

  createQuestion(courseId: string, body: CreateQuestionRequest): Promise<Question> {
    return this.send<Question>(
      'POST',
      `/api/v1/courses/${encodeURIComponent(courseId)}/questions`,
      body,
    )
  }

  createQuiz(courseId: string, sectionId: string, body: CreateQuizRequest): Promise<QuizDetail> {
    return this.send<QuizDetail>(
      'POST',
      `/api/v1/courses/${encodeURIComponent(courseId)}/sections/${encodeURIComponent(sectionId)}/quizzes`,
      body,
    )
  }

  setQuizQuestions(quizId: string, body: SetQuizQuestionsRequest): Promise<QuizDetail> {
    return this.send<QuizDetail>(
      'PUT',
      `/api/v1/quizzes/${encodeURIComponent(quizId)}/questions`,
      body,
    )
  }
}
