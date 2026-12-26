import { keepPreviousData, useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useAuthStore } from '../../../core/auth/index.ts'
import * as api from './api.ts'
import type {
  Feedback,
  FeedbackQuestion,
  FeedbackQuestionInput,
  SubmitFeedbackRequest,
} from './types.ts'

export const feedbackKeys = {
  /** Everything read from one feedback activity. */
  activity: (activityId: string) => ['feedback', activityId] as const,
  detail: (activityId: string) => ['feedback', activityId, 'detail'] as const,
  summary: (activityId: string) => ['feedback', activityId, 'summary'] as const,
  submissions: (activityId: string) => ['feedback', activityId, 'submissions'] as const,
}

function useViewerId(): string | null {
  return useAuthStore((state) => state.user?.id ?? null)
}

export function useFeedbackQuery(activityId: string, enabled = true) {
  const viewer = useViewerId()
  return useQuery({
    queryKey: [...feedbackKeys.detail(activityId), viewer],
    queryFn: ({ signal }) => api.getFeedback(activityId, signal),
    enabled: enabled && viewer !== null && activityId !== '',
    refetchOnWindowFocus: 'always',
    retry: false,
  })
}

export function useFeedbackSummaryQuery(activityId: string) {
  const viewer = useViewerId()
  return useQuery({
    queryKey: [...feedbackKeys.summary(activityId), viewer],
    queryFn: ({ signal }) => api.getFeedbackSummary(activityId, signal),
    enabled: viewer !== null,
    refetchOnMount: 'always',
    refetchOnWindowFocus: 'always',
    retry: false,
  })
}

export function useFeedbackSubmissionsQuery(
  activityId: string,
  page: { readonly limit: number; readonly offset: number },
) {
  const viewer = useViewerId()
  return useQuery({
    queryKey: [...feedbackKeys.submissions(activityId), viewer, page.limit, page.offset],
    queryFn: ({ signal }) => api.listFeedbackSubmissions(activityId, page, signal),
    enabled: viewer !== null,
    placeholderData: keepPreviousData,
    refetchOnMount: 'always',
    retry: false,
  })
}

export function useSubmitFeedbackMutation(activityId: string) {
  const client = useQueryClient()
  const viewer = useViewerId()
  return useMutation({
    mutationFn: (body: SubmitFeedbackRequest) => api.submitFeedback(activityId, body),
    onSuccess: (updated) => {
      client.setQueryData<Feedback>([...feedbackKeys.detail(activityId), viewer], updated)
      return client.invalidateQueries({ queryKey: feedbackKeys.summary(activityId) })
    },
  })
}

export function useFeedbackQuestionMutations(activityId: string) {
  const client = useQueryClient()
  const refresh = () => client.invalidateQueries({ queryKey: feedbackKeys.activity(activityId) })

  return {
    create: useMutation({
      mutationFn: (body: FeedbackQuestionInput) => api.createFeedbackQuestion(activityId, body),
      onSuccess: refresh,
    }),
    update: useMutation({
      mutationFn: ({
        questionId,
        body,
      }: {
        readonly questionId: string
        readonly body: FeedbackQuestionInput
      }) => api.updateFeedbackQuestion(activityId, questionId, body),
      onSuccess: refresh,
    }),
    remove: useMutation({
      mutationFn: (questionId: string) => api.deleteFeedbackQuestion(activityId, questionId),
      onSuccess: refresh,
    }),
    reorder: useMutation({
      mutationFn: (ordered: readonly FeedbackQuestion[]) =>
        api.reorderFeedbackQuestions(
          activityId,
          ordered.map((question) => question.id),
        ),
      // Show the new order at once; the refetch below restores it on failure.
      onMutate: async (ordered) => {
        const detailKey = feedbackKeys.detail(activityId)
        await client.cancelQueries({ queryKey: detailKey })
        client.setQueriesData<Feedback>({ queryKey: detailKey }, (feedback) =>
          feedback === undefined
            ? feedback
            : {
                ...feedback,
                questions: ordered.map((question, position) => ({ ...question, position })),
              },
        )
      },
      onSettled: refresh,
    }),
  }
}
