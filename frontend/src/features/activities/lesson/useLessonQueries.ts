import { keepPreviousData, useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useAuthStore } from '../../../core/auth/index.ts'
import * as api from './api.ts'
import type {
  LessonPage,
  LessonPageInput,
  LessonPageList,
  LessonPlayState,
  LessonStepInput,
} from './types.ts'

export const lessonKeys = {
  /** Everything read from one lesson. */
  activity: (activityId: string) => ['lessons', activityId] as const,
  detail: (activityId: string) => ['lessons', activityId, 'detail'] as const,
  pages: (activityId: string) => ['lessons', activityId, 'pages'] as const,
  attempts: (activityId: string) => ['lessons', activityId, 'attempts'] as const,
  play: (activityId: string, attemptId: string) =>
    ['lessons', activityId, 'play', attemptId] as const,
  attempt: (activityId: string, attemptId: string) =>
    ['lessons', activityId, 'attempt', attemptId] as const,
}

function useViewerId(): string | null {
  return useAuthStore((state) => state.user?.id ?? null)
}

export function useLessonQuery(activityId: string, enabled = true) {
  const viewer = useViewerId()
  return useQuery({
    queryKey: [...lessonKeys.detail(activityId), viewer],
    queryFn: ({ signal }) => api.getLesson(activityId, signal),
    enabled: enabled && viewer !== null && activityId !== '',
    refetchOnMount: 'always',
    refetchOnWindowFocus: 'always',
    retry: false,
  })
}

export function useLessonPagesQuery(activityId: string) {
  const viewer = useViewerId()
  return useQuery({
    queryKey: [...lessonKeys.pages(activityId), viewer],
    queryFn: ({ signal }) => api.listLessonPages(activityId, signal),
    enabled: viewer !== null && activityId !== '',
    refetchOnMount: 'always',
    retry: false,
  })
}

export function useLessonAttemptsQuery(
  activityId: string,
  page: { readonly limit: number; readonly offset: number },
) {
  const viewer = useViewerId()
  return useQuery({
    queryKey: [...lessonKeys.attempts(activityId), viewer, page.limit, page.offset],
    queryFn: ({ signal }) => api.listLessonAttempts(activityId, page, signal),
    enabled: viewer !== null,
    placeholderData: keepPreviousData,
    refetchOnMount: 'always',
    retry: false,
  })
}

/** The steps of one attempt: for teachers, or for looking back at one's own. */
export function useLessonAttemptQuery(activityId: string, attemptId: string) {
  const viewer = useViewerId()
  return useQuery({
    queryKey: [...lessonKeys.attempt(activityId, attemptId), viewer],
    queryFn: ({ signal }) => api.getLessonAttempt(activityId, attemptId, signal),
    enabled: viewer !== null,
    refetchOnMount: 'always',
    retry: false,
  })
}

/**
 * Where the participant stands in their attempt. Not read again on focus: a page
 * must not change while its answer is being written, and the server refuses a
 * step from a page left in another tab.
 */
export function useLessonPlayQuery(activityId: string, attemptId: string) {
  const viewer = useViewerId()
  return useQuery({
    queryKey: [...lessonKeys.play(activityId, attemptId), viewer],
    queryFn: ({ signal }) => api.playLessonAttempt(activityId, attemptId, signal),
    enabled: viewer !== null && activityId !== '' && attemptId !== '',
    refetchOnMount: 'always',
    refetchOnWindowFocus: false,
    refetchOnReconnect: false,
    retry: false,
  })
}

export function useLessonPlayMutations(activityId: string) {
  const client = useQueryClient()
  const viewer = useViewerId()
  const store = (state: LessonPlayState) => {
    client.setQueryData<LessonPlayState>(
      [...lessonKeys.play(activityId, state.attempt.id), viewer],
      state,
    )
  }

  return {
    start: useMutation({
      mutationFn: () => api.startLessonAttempt(activityId),
      onSuccess: (state) => {
        store(state)
        void client.invalidateQueries({ queryKey: lessonKeys.detail(activityId) })
      },
    }),
    submit: useMutation({
      mutationFn: ({
        attemptId,
        body,
      }: {
        readonly attemptId: string
        readonly body: LessonStepInput
      }) => api.submitLessonStep(activityId, attemptId, body),
      onSuccess: (result) => {
        store(result.state)
        if (result.state.attempt.status === 'completed') {
          void client.invalidateQueries({ queryKey: lessonKeys.detail(activityId) })
        }
      },
    }),
  }
}

export function useLessonPageMutations(activityId: string) {
  const client = useQueryClient()
  const refresh = () => client.invalidateQueries({ queryKey: lessonKeys.activity(activityId) })

  return {
    create: useMutation({
      mutationFn: (body: LessonPageInput) => api.createLessonPage(activityId, body),
      onSuccess: refresh,
    }),
    update: useMutation({
      mutationFn: ({
        pageId,
        body,
      }: {
        readonly pageId: string
        readonly body: LessonPageInput
      }) => api.updateLessonPage(activityId, pageId, body),
      onSuccess: refresh,
    }),
    remove: useMutation({
      mutationFn: (pageId: string) => api.deleteLessonPage(activityId, pageId),
      onSuccess: refresh,
    }),
    reorder: useMutation({
      mutationFn: (ordered: readonly LessonPage[]) =>
        api.reorderLessonPages(
          activityId,
          ordered.map((page) => page.id),
        ),
      // Show the new order at once; the refetch below restores it on failure.
      onMutate: async (ordered) => {
        const queryKey = lessonKeys.pages(activityId)
        await client.cancelQueries({ queryKey })
        client.setQueriesData<LessonPageList>({ queryKey }, (list) =>
          list === undefined
            ? list
            : { ...list, items: ordered.map((page, position) => ({ ...page, position })) },
        )
      },
      onSettled: refresh,
    }),
  }
}
