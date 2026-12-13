import { isActivity } from '../guards.ts'
import type {
  Forum,
  ForumAuthor,
  ForumPost,
  ForumPostList,
  ForumThread,
  ForumThreadList,
  ForumType,
  RealtimeTicket,
} from './types.ts'

function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === 'object' && value !== null && !Array.isArray(value)
}

function isOptionalString(value: unknown): boolean {
  return value === undefined || typeof value === 'string'
}

export function isForumType(value: unknown): value is ForumType {
  return value === 'general' || value === 'announcements'
}

export function isForumAuthor(value: unknown): value is ForumAuthor {
  return (
    isRecord(value) &&
    typeof value['id'] === 'string' &&
    typeof value['full_name'] === 'string' &&
    isOptionalString(value['email']) &&
    isOptionalString(value['avatar_url'])
  )
}

export function isForum(value: unknown): value is Forum {
  return (
    isRecord(value) &&
    isActivity(value['activity']) &&
    isForumType(value['forum_type']) &&
    typeof value['allow_student_threads'] === 'boolean' &&
    typeof value['can_manage'] === 'boolean' &&
    typeof value['can_create_thread'] === 'boolean'
  )
}

export function isForumThread(value: unknown): value is ForumThread {
  return (
    isRecord(value) &&
    typeof value['id'] === 'string' &&
    typeof value['forum_id'] === 'string' &&
    typeof value['title'] === 'string' &&
    typeof value['body_html'] === 'string' &&
    typeof value['pinned'] === 'boolean' &&
    typeof value['locked'] === 'boolean' &&
    typeof value['reply_count'] === 'number' &&
    typeof value['last_activity_at'] === 'string' &&
    typeof value['created_at'] === 'string' &&
    typeof value['updated_at'] === 'string' &&
    (value['author'] === undefined || isForumAuthor(value['author'])) &&
    typeof value['can_edit'] === 'boolean' &&
    typeof value['can_delete'] === 'boolean' &&
    typeof value['can_reply'] === 'boolean'
  )
}

export function isForumThreadList(value: unknown): value is ForumThreadList {
  return (
    isRecord(value) &&
    Array.isArray(value['items']) &&
    value['items'].every(isForumThread) &&
    typeof value['total'] === 'number' &&
    typeof value['limit'] === 'number' &&
    typeof value['offset'] === 'number'
  )
}

export function isForumPost(value: unknown): value is ForumPost {
  return (
    isRecord(value) &&
    typeof value['id'] === 'string' &&
    typeof value['thread_id'] === 'string' &&
    isOptionalString(value['parent_post_id']) &&
    typeof value['body_html'] === 'string' &&
    typeof value['deleted'] === 'boolean' &&
    (value['author'] === undefined || isForumAuthor(value['author'])) &&
    typeof value['created_at'] === 'string' &&
    typeof value['updated_at'] === 'string' &&
    typeof value['can_edit'] === 'boolean' &&
    typeof value['can_delete'] === 'boolean'
  )
}

export function isForumPostList(value: unknown): value is ForumPostList {
  return (
    isRecord(value) &&
    Array.isArray(value['items']) &&
    value['items'].every(isForumPost) &&
    typeof value['total'] === 'number' &&
    typeof value['limit'] === 'number' &&
    typeof value['offset'] === 'number'
  )
}

export function isForumTicket(value: unknown): value is RealtimeTicket {
  return (
    isRecord(value) &&
    typeof value['ticket'] === 'string' &&
    typeof value['expires_at'] === 'string' &&
    typeof value['path'] === 'string' &&
    Array.isArray(value['subprotocols']) &&
    value['subprotocols'].every((item) => typeof item === 'string')
  )
}
