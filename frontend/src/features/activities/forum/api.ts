import { apiRequest } from '../../../api/client.ts'
import type { ApiRequestOptions } from '../../../api/client.ts'
import { isEmptyPayload } from '../../../api/types.ts'
import {
  isForum,
  isForumPost,
  isForumPostList,
  isForumThread,
  isForumThreadList,
  isForumTicket,
} from './guards.ts'
import type {
  CreateForumPostRequest,
  CreateForumRequest,
  CreateForumThreadRequest,
  Forum,
  ForumPost,
  ForumPostList,
  ForumThread,
  ForumThreadList,
  RealtimeTicket,
  UpdateForumPostRequest,
  UpdateForumRequest,
  UpdateForumThreadRequest,
} from './types.ts'

const id = encodeURIComponent

export interface ForumPageParams {
  readonly limit: number
  readonly offset: number
  /** Keeps the discussions of one group. */
  readonly groupId?: string
}

function read<T>(
  path: string,
  validate: ApiRequestOptions<T>['validate'],
  signal?: AbortSignal,
): Promise<T> {
  return apiRequest<T>(path, { auth: true, signal, validate })
}

function send<T>(
  method: 'POST' | 'PATCH',
  path: string,
  validate: ApiRequestOptions<T>['validate'],
  jsonBody?: unknown,
): Promise<T> {
  return apiRequest<T>(path, { method, auth: true, jsonBody, validate })
}

async function remove(path: string): Promise<void> {
  await apiRequest<undefined>(path, {
    method: 'DELETE',
    auth: true,
    acceptedStatuses: [204],
    validate: isEmptyPayload,
  })
}

function pageQuery(params: ForumPageParams): string {
  const query = new URLSearchParams({
    limit: String(params.limit),
    offset: String(params.offset),
  })
  if (params.groupId !== undefined && params.groupId !== '') {
    query.set('group_id', params.groupId)
  }
  return query.toString()
}

// Forum settings

export function createForum(
  courseId: string,
  sectionId: string,
  body: CreateForumRequest,
): Promise<Forum> {
  return send(
    'POST',
    `/api/v1/courses/${id(courseId)}/sections/${id(sectionId)}/forums`,
    isForum,
    body,
  )
}

export function getForum(forumId: string, signal?: AbortSignal): Promise<Forum> {
  return read(`/api/v1/forums/${id(forumId)}`, isForum, signal)
}

export function updateForum(forumId: string, body: UpdateForumRequest): Promise<Forum> {
  return send('PATCH', `/api/v1/forums/${id(forumId)}`, isForum, body)
}

// Discussions (threads)

export function listForumThreads(
  forumId: string,
  params: ForumPageParams,
  signal?: AbortSignal,
): Promise<ForumThreadList> {
  return read(`/api/v1/forums/${id(forumId)}/threads?${pageQuery(params)}`, isForumThreadList, signal)
}

export function createForumThread(
  forumId: string,
  body: CreateForumThreadRequest,
): Promise<ForumThread> {
  return send('POST', `/api/v1/forums/${id(forumId)}/threads`, isForumThread, body)
}

export function getForumThread(threadId: string, signal?: AbortSignal): Promise<ForumThread> {
  return read(`/api/v1/forum-threads/${id(threadId)}`, isForumThread, signal)
}

export function updateForumThread(
  threadId: string,
  body: UpdateForumThreadRequest,
): Promise<ForumThread> {
  return send('PATCH', `/api/v1/forum-threads/${id(threadId)}`, isForumThread, body)
}

export function deleteForumThread(threadId: string): Promise<void> {
  return remove(`/api/v1/forum-threads/${id(threadId)}`)
}

// Replies (posts)

export function listForumPosts(
  threadId: string,
  params: ForumPageParams,
  signal?: AbortSignal,
): Promise<ForumPostList> {
  return read(
    `/api/v1/forum-threads/${id(threadId)}/posts?${pageQuery(params)}`,
    isForumPostList,
    signal,
  )
}

export function createForumPost(
  threadId: string,
  body: CreateForumPostRequest,
): Promise<ForumPost> {
  return send('POST', `/api/v1/forum-threads/${id(threadId)}/posts`, isForumPost, body)
}

export function updateForumPost(postId: string, body: UpdateForumPostRequest): Promise<ForumPost> {
  return send('PATCH', `/api/v1/forum-posts/${id(postId)}`, isForumPost, body)
}

export function deleteForumPost(postId: string): Promise<void> {
  return remove(`/api/v1/forum-posts/${id(postId)}`)
}

// Realtime socket ticket

export function issueForumTicket(forumId: string): Promise<RealtimeTicket> {
  return send('POST', `/api/v1/forums/${id(forumId)}/ws-ticket`, isForumTicket)
}
