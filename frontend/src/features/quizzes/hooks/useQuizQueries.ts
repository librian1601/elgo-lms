import { keepPreviousData, useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { activityKeys, useViewerId } from '../../activities/hooks/useActivityQueries.ts'
import { gradebookKeys } from '../../gradebook/hooks/useGradebookQueries.ts'
import { proctorKeys } from '../proctoring/useProctorQueries.ts'
import * as api from '../api.ts'
import type {
  ListAttemptsParams,
  ListQuestionsParams,
  QuestionImportUploadParams,
  QuizAnalysisReportParams,
} from '../api.ts'
import type {
  BulkDeleteQuestionsRequest,
  BulkDeleteQuizAttemptsRequest,
  CreateQuestionCategoryRequest,
  CreateQuestionRequest,
  CreateQuizSectionRequest,
  GradeResponseRequest,
  MoveQuestionsRequest,
  QuizDetail,
  SetQuizQuestionsRequest,
  UpdateQuestionCategoryRequest,
  UpdateQuestionRequest,
  UpdateQuizRequest,
  UpdateQuizSectionRequest,
} from '../types.ts'

export const quizKeys = {
  categories: (courseId: string) => ['quizzes', 'categories', courseId] as const,
  questions: (courseId: string) => ['quizzes', 'questions', courseId] as const,
  question: (questionId: string) => ['quizzes', 'question', questionId] as const,
  detail: (quizId: string) => ['quizzes', 'detail', quizId] as const,
  attempts: (quizId: string) => ['quizzes', 'attempts', quizId] as const,
  // Under attempts, so whatever refreshes the attempts refreshes their stats.
  attemptStats: (quizId: string) => ['quizzes', 'attempts', quizId, 'stats'] as const,
  analysis: (quizId: string) => ['quizzes', 'analysis', quizId] as const,
  attempt: (attemptId: string) => ['quizzes', 'attempt', attemptId] as const,
}

// Question categories

export function useQuestionCategoriesQuery(courseId: string, enabled = true) {
  const viewer = useViewerId()
  return useQuery({
    queryKey: [...quizKeys.categories(courseId), viewer],
    queryFn: ({ signal }) => api.listQuestionCategories(courseId, signal),
    enabled: enabled && viewer !== null,
    retry: false,
  })
}

export function useQuestionCategoryMutations(courseId: string) {
  const client = useQueryClient()
  const refresh = () =>
    Promise.all([
      client.invalidateQueries({ queryKey: quizKeys.categories(courseId) }),
      client.invalidateQueries({ queryKey: quizKeys.questions(courseId) }),
    ])
  return {
    create: useMutation({
      mutationFn: (body: CreateQuestionCategoryRequest) =>
        api.createQuestionCategory(courseId, body),
      onSuccess: refresh,
    }),
    update: useMutation({
      mutationFn: ({
        categoryId,
        body,
      }: {
        readonly categoryId: string
        readonly body: UpdateQuestionCategoryRequest
      }) => api.updateQuestionCategory(courseId, categoryId, body),
      onSuccess: refresh,
    }),
    remove: useMutation({
      mutationFn: ({
        categoryId,
        moveToCategoryId,
      }: {
        readonly categoryId: string
        readonly moveToCategoryId?: string
      }) => api.deleteQuestionCategory(courseId, categoryId, moveToCategoryId),
      onSuccess: refresh,
    }),
  }
}

// Question bank

export function useQuestionsQuery(courseId: string, params: ListQuestionsParams, enabled = true) {
  const viewer = useViewerId()
  return useQuery({
    queryKey: [...quizKeys.questions(courseId), viewer, params],
    queryFn: ({ signal }) => api.listQuestions(courseId, params, signal),
    enabled: enabled && viewer !== null,
    placeholderData: keepPreviousData,
    retry: false,
  })
}

export function useQuestionQuery(questionId: string, enabled = true) {
  const viewer = useViewerId()
  return useQuery({
    queryKey: [...quizKeys.question(questionId), viewer],
    queryFn: ({ signal }) => api.getQuestion(questionId, signal),
    enabled: enabled && viewer !== null,
    retry: false,
  })
}

export function useQuestionMutations(courseId: string) {
  const client = useQueryClient()
  const refresh = () =>
    Promise.all([
      client.invalidateQueries({ queryKey: quizKeys.questions(courseId) }),
      client.invalidateQueries({ queryKey: quizKeys.categories(courseId) }),
    ])
  // A quiz shows how many questions its random slots can draw from.
  const refreshPools = () =>
    Promise.all([refresh(), client.invalidateQueries({ queryKey: ['quizzes', 'detail'] })])
  return {
    create: useMutation({
      mutationFn: (body: CreateQuestionRequest) => api.createQuestion(courseId, body),
      onSuccess: refresh,
    }),
    update: useMutation({
      mutationFn: ({ id, body }: { id: string; body: UpdateQuestionRequest }) =>
        api.updateQuestion(id, body),
      // A quiz lists its questions with their current text.
      onSuccess: (_question, { id }) =>
        Promise.all([
          refresh(),
          client.invalidateQueries({ queryKey: quizKeys.question(id) }),
          client.invalidateQueries({ queryKey: ['quizzes', 'detail'] }),
        ]),
    }),
    remove: useMutation({ mutationFn: api.deleteQuestion, onSuccess: refreshPools }),
    bulkDelete: useMutation({
      mutationFn: (body: BulkDeleteQuestionsRequest) => api.bulkDeleteQuestions(courseId, body),
      onSuccess: refreshPools,
      // A refusal means the shown list is outdated.
      onError: refresh,
    }),
    move: useMutation({
      mutationFn: (body: MoveQuestionsRequest) => api.moveQuestions(courseId, body),
      onSuccess: refresh,
    }),
  }
}

export function usePreviewQuestionImportMutation(courseId: string) {
  return useMutation({
    mutationFn: (params: QuestionImportUploadParams) =>
      api.previewQuestionImport(courseId, params),
  })
}

export function useImportQuestionsMutation(courseId: string) {
  const client = useQueryClient()
  return useMutation({
    mutationFn: (params: QuestionImportUploadParams) => api.importQuestions(courseId, params),
    onSuccess: () =>
      Promise.all([
        client.invalidateQueries({ queryKey: quizKeys.questions(courseId) }),
        client.invalidateQueries({ queryKey: quizKeys.categories(courseId) }),
      ]),
  })
}

// Quizzes

export function useQuizQuery(quizId: string, enabled = true) {
  const viewer = useViewerId()
  return useQuery({
    queryKey: [...quizKeys.detail(quizId), viewer],
    queryFn: ({ signal }) => api.getQuiz(quizId, signal),
    enabled: enabled && viewer !== null,
    refetchOnWindowFocus: 'always',
    retry: false,
  })
}

export function useQuizMutations(quizId: string, courseId: string) {
  const client = useQueryClient()
  const viewer = useViewerId()
  const store = (quiz: QuizDetail) => {
    client.setQueryData([...quizKeys.detail(quizId), viewer], quiz)
    return Promise.all([
      client.invalidateQueries({ queryKey: quizKeys.detail(quizId) }),
      client.invalidateQueries({ queryKey: activityKeys.detail(quizId) }),
      client.invalidateQueries({ queryKey: activityKeys.list(courseId) }),
    ])
  }
  return {
    update: useMutation({
      mutationFn: (body: UpdateQuizRequest) => api.updateQuiz(quizId, body),
      onSuccess: store,
    }),
    setQuestions: useMutation({
      mutationFn: (body: SetQuizQuestionsRequest) => api.setQuizQuestions(quizId, body),
      onSuccess: store,
      // A refusal (the quiz has attempts) may mean the shown list is outdated.
      onError: () => client.invalidateQueries({ queryKey: quizKeys.detail(quizId) }),
    }),
    repaginate: useMutation({
      mutationFn: (questionsPerPage: number) => api.repaginateQuiz(quizId, questionsPerPage),
      onSuccess: store,
      onError: () => client.invalidateQueries({ queryKey: quizKeys.detail(quizId) }),
    }),
  }
}

/** Sub-tests set the quiz's maximum score and order its questions, so the quiz is read again. */
export function useQuizSectionMutations(quizId: string, courseId: string) {
  const client = useQueryClient()
  const onSettled = () =>
    Promise.all([
      client.invalidateQueries({ queryKey: quizKeys.detail(quizId) }),
      client.invalidateQueries({ queryKey: activityKeys.detail(quizId) }),
      client.invalidateQueries({ queryKey: activityKeys.list(courseId) }),
    ])
  return {
    create: useMutation({
      mutationFn: (body: CreateQuizSectionRequest) => api.createQuizSection(quizId, body),
      onSettled,
    }),
    update: useMutation({
      mutationFn: ({
        sectionId,
        body,
      }: {
        readonly sectionId: string
        readonly body: UpdateQuizSectionRequest
      }) => api.updateQuizSection(quizId, sectionId, body),
      onSettled,
    }),
    remove: useMutation({
      mutationFn: (sectionId: string) => api.deleteQuizSection(quizId, sectionId),
      onSettled,
    }),
    reorder: useMutation({
      mutationFn: (sectionIds: readonly string[]) => api.reorderQuizSections(quizId, sectionIds),
      onSettled,
    }),
  }
}

/** A teacher's preview: starting resumes an open one; discarding ends and removes it. */
export function useQuizPreviewMutations(quizId: string) {
  const client = useQueryClient()
  const refresh = () => client.invalidateQueries({ queryKey: quizKeys.detail(quizId) })
  return {
    start: useMutation({ mutationFn: () => api.startQuizPreview(quizId), onSettled: refresh }),
    discard: useMutation({ mutationFn: () => api.discardQuizPreview(quizId), onSettled: refresh }),
  }
}

export function useStartAttemptMutation(quizId: string) {
  const client = useQueryClient()
  return useMutation({
    mutationFn: () => api.startQuizAttempt(quizId),
    onSettled: () => client.invalidateQueries({ queryKey: quizKeys.detail(quizId) }),
  })
}

// Monitoring and grading

export function useQuizAttemptsQuery(quizId: string, params: ListAttemptsParams, enabled = true) {
  const viewer = useViewerId()
  return useQuery({
    queryKey: [...quizKeys.attempts(quizId), viewer, params],
    queryFn: ({ signal }) => api.listQuizAttempts(quizId, params, signal),
    enabled: enabled && viewer !== null,
    placeholderData: keepPreviousData,
    // A live view of who is still writing.
    refetchInterval: 10_000,
    refetchOnWindowFocus: 'always',
    retry: false,
  })
}

export function useQuizAttemptStatsQuery(quizId: string, groupId: string | undefined, enabled = true) {
  const viewer = useViewerId()
  return useQuery({
    queryKey: [...quizKeys.attemptStats(quizId), viewer, groupId ?? null],
    queryFn: ({ signal }) => api.getQuizAttemptStats(quizId, groupId, signal),
    enabled: enabled && viewer !== null,
    placeholderData: keepPreviousData,
    refetchInterval: 30_000,
    refetchOnWindowFocus: 'always',
    retry: false,
  })
}

export function useQuizAnalysisReportQuery(
  quizId: string,
  params: QuizAnalysisReportParams,
  enabled = true,
) {
  const viewer = useViewerId()
  return useQuery({
    queryKey: [...quizKeys.analysis(quizId), viewer, params],
    queryFn: ({ signal }) => api.getQuizAnalysisReport(quizId, params, signal),
    enabled: enabled && viewer !== null,
    placeholderData: keepPreviousData,
    retry: false,
  })
}

export function useAttemptQuery(attemptId: string) {
  const viewer = useViewerId()
  return useQuery({
    queryKey: [...quizKeys.attempt(attemptId), viewer],
    queryFn: ({ signal }) => api.getQuizAttempt(attemptId, signal),
    enabled: viewer !== null,
    retry: false,
  })
}

export function useGradeResponseMutation(quizId: string, attemptId: string) {
  const client = useQueryClient()
  const viewer = useViewerId()
  return useMutation({
    mutationFn: ({ questionId, body }: { questionId: string; body: GradeResponseRequest }) =>
      api.gradeQuizResponse(attemptId, questionId, body),
    onSuccess: (attempt) => {
      client.setQueryData([...quizKeys.attempt(attemptId), viewer], attempt)
      return Promise.all([
        client.invalidateQueries({ queryKey: quizKeys.attempts(quizId) }),
        client.invalidateQueries({ queryKey: quizKeys.analysis(quizId) }),
      ])
    },
  })
}

export function useForceSubmitMutation(quizId: string) {
  const client = useQueryClient()
  return useMutation({
    mutationFn: (attemptIds?: readonly string[]) =>
      api.forceSubmitQuiz(quizId, attemptIds === undefined ? {} : { attempt_ids: [...attemptIds] }),
    onSettled: () =>
      Promise.all([
        client.invalidateQueries({ queryKey: quizKeys.attempts(quizId) }),
        client.invalidateQueries({ queryKey: quizKeys.analysis(quizId) }),
        client.invalidateQueries({ queryKey: quizKeys.detail(quizId) }),
      ]),
  })
}

export function useDeleteQuizAttemptsMutations(quizId: string, courseId: string) {
  const client = useQueryClient()
  const invalidate = () =>
    Promise.all([
      client.invalidateQueries({ queryKey: quizKeys.attempts(quizId) }),
      client.invalidateQueries({ queryKey: quizKeys.analysis(quizId) }),
      client.invalidateQueries({ queryKey: quizKeys.detail(quizId) }),
      client.invalidateQueries({ queryKey: proctorKeys.snapshot(quizId) }),
      client.invalidateQueries({ queryKey: gradebookKeys.course(courseId) }),
    ])
  return {
    removeOne: useMutation({
      mutationFn: ({
        attemptId,
        forceActive = false,
      }: {
        readonly attemptId: string
        readonly forceActive?: boolean
      }) => api.deleteQuizAttempt(quizId, attemptId, forceActive),
      onSuccess: invalidate,
    }),
    bulkRemove: useMutation({
      mutationFn: (body: BulkDeleteQuizAttemptsRequest) =>
        api.bulkDeleteQuizAttempts(quizId, body),
      onSuccess: invalidate,
    }),
  }
}
