import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useAuthStore } from '../../../core/auth/index.ts'
import * as api from './api.ts'
import type { ForumPageParams } from './api.ts'
import type {
  CreateForumPostRequest,
  CreateForumThreadRequest,
  UpdateForumPostRequest,
  UpdateForumThreadRequest,
} from './types.ts'

export const FORUM_THREADS_PAGE_SIZE = 20
export const FORUM_POSTS_PAGE_SIZE = 50
export const FORUM_FALLBACK_POLL_MS = 30_000

export const forumKeys = {
  all: ['forums'] as const,
  forum: (forumId: string) => ['forums', forumId] as const,
  detail: (forumId: string) => ['forums', forumId, 'detail'] as const,
  threadsRoot: (forumId: string) => ['forums', forumId, 'threads'] as const,
  threads: (forumId: string, params: ForumPageParams) =>
    ['forums', forumId, 'threads', params.limit, params.offset] as const,
  thread: (threadId: string) => ['forum-threads', threadId, 'detail'] as const,
  postsRoot: (threadId: string) => ['forum-threads', threadId, 'posts'] as const,
  posts: (threadId: string, params: ForumPageParams) =>
    ['forum-threads', threadId, 'posts', params.limit, params.offset] as const,
}

function useViewerId(): string | null {
  return useAuthStore((state) => state.user?.id ?? null)
}

export function useForumQuery(forumId: string, enabled = true) {
  const viewer = useViewerId()
  return useQuery({
    queryKey: [...forumKeys.detail(forumId), viewer],
    queryFn: ({ signal }) => api.getForum(forumId, signal),
    enabled: enabled && viewer !== null && forumId !== '',
    refetchOnWindowFocus: 'always',
    retry: false,
  })
}

export function useForumThreadsQuery(
  forumId: string,
  params: ForumPageParams,
  options?: { readonly enabled?: boolean; readonly fallbackPolling?: boolean },
) {
  const viewer = useViewerId()
  const enabled = options?.enabled ?? true
  const fallbackPolling = options?.fallbackPolling ?? false
  return useQuery({
    queryKey: [...forumKeys.threads(forumId, params), viewer],
    queryFn: ({ signal }) => api.listForumThreads(forumId, params, signal),
    enabled: enabled && viewer !== null && forumId !== '',
    refetchInterval: fallbackPolling ? FORUM_FALLBACK_POLL_MS : false,
    refetchOnWindowFocus: 'always',
    retry: false,
  })
}

export function useForumThreadQuery(
  threadId: string,
  options?: { readonly enabled?: boolean; readonly fallbackPolling?: boolean },
) {
  const viewer = useViewerId()
  const enabled = options?.enabled ?? true
  const fallbackPolling = options?.fallbackPolling ?? false
  return useQuery({
    queryKey: [...forumKeys.thread(threadId), viewer],
    queryFn: ({ signal }) => api.getForumThread(threadId, signal),
    enabled: enabled && viewer !== null && threadId !== '',
    refetchInterval: fallbackPolling ? FORUM_FALLBACK_POLL_MS : false,
    refetchOnWindowFocus: 'always',
    retry: false,
  })
}

export function useForumPostsQuery(
  threadId: string,
  params: ForumPageParams,
  options?: { readonly enabled?: boolean; readonly fallbackPolling?: boolean },
) {
  const viewer = useViewerId()
  const enabled = options?.enabled ?? true
  const fallbackPolling = options?.fallbackPolling ?? false
  return useQuery({
    queryKey: [...forumKeys.posts(threadId, params), viewer],
    queryFn: ({ signal }) => api.listForumPosts(threadId, params, signal),
    enabled: enabled && viewer !== null && threadId !== '',
    refetchInterval: fallbackPolling ? FORUM_FALLBACK_POLL_MS : false,
    refetchOnWindowFocus: 'always',
    retry: false,
  })
}

export function useForumThreadMutations(forumId: string) {
  const client = useQueryClient()
  const refreshThreads = () => client.invalidateQueries({ queryKey: forumKeys.threadsRoot(forumId) })

  return {
    create: useMutation({
      mutationFn: (body: CreateForumThreadRequest) => api.createForumThread(forumId, body),
      onSuccess: refreshThreads,
    }),
    update: useMutation({
      mutationFn: ({
        threadId,
        body,
      }: {
        readonly threadId: string
        readonly body: UpdateForumThreadRequest
      }) => api.updateForumThread(threadId, body),
      onSuccess: (updated) =>
        Promise.all([
          refreshThreads(),
          client.invalidateQueries({ queryKey: forumKeys.thread(updated.id) }),
        ]),
    }),
    remove: useMutation({
      mutationFn: (threadId: string) => api.deleteForumThread(threadId),
      onSuccess: () => refreshThreads(),
    }),
  }
}

export function useForumPostMutations(forumId: string, threadId: string) {
  const client = useQueryClient()
  const refresh = () =>
    Promise.all([
      client.invalidateQueries({ queryKey: forumKeys.postsRoot(threadId) }),
      client.invalidateQueries({ queryKey: forumKeys.thread(threadId) }),
      client.invalidateQueries({ queryKey: forumKeys.threadsRoot(forumId) }),
    ])

  return {
    create: useMutation({
      mutationFn: (body: CreateForumPostRequest) => api.createForumPost(threadId, body),
      onSuccess: refresh,
    }),
    update: useMutation({
      mutationFn: ({
        postId,
        body,
      }: {
        readonly postId: string
        readonly body: UpdateForumPostRequest
      }) => api.updateForumPost(postId, body),
      onSuccess: refresh,
    }),
    remove: useMutation({
      mutationFn: (postId: string) => api.deleteForumPost(postId),
      onSuccess: refresh,
    }),
  }
}
