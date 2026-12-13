/*
 * Wire frames for the realtime forum WebSocket (/api/v1/ws/forums/{id}).
 * Notifications carry only IDs ({forum_id, thread_id, post_id?}) with no body
 * content; the UI refetches changed resources through the REST API.
 */
function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === 'object' && value !== null && !Array.isArray(value)
}

export type ForumEventType =
  | 'forum.thread_created'
  | 'forum.thread_updated'
  | 'forum.thread_deleted'
  | 'forum.post_created'
  | 'forum.post_updated'
  | 'forum.post_deleted'

const FORUM_EVENT_TYPES: ReadonlySet<string> = new Set<ForumEventType>([
  'forum.thread_created',
  'forum.thread_updated',
  'forum.thread_deleted',
  'forum.post_created',
  'forum.post_updated',
  'forum.post_deleted',
])

export interface ForumEventFrame {
  readonly type: ForumEventType
  readonly forumId: string
  readonly threadId: string
  readonly postId?: string
}

export type ForumServerFrame =
  | { readonly type: 'connected' }
  | { readonly type: 'pong' }
  | { readonly type: 'error'; readonly code: string; readonly message: string }
  | ForumEventFrame

function isForumEventType(value: string): value is ForumEventType {
  return FORUM_EVENT_TYPES.has(value)
}

/** Validates one decoded JSON frame from the forum WebSocket. */
export function parseForumServerFrame(raw: unknown): ForumServerFrame | null {
  if (!isRecord(raw) || typeof raw['type'] !== 'string') {
    return null
  }
  const typ = raw['type']
  if (typ === 'connected') {
    return { type: 'connected' }
  }
  if (typ === 'pong') {
    return { type: 'pong' }
  }
  const payload = isRecord(raw['payload']) ? raw['payload'] : {}
  if (typ === 'error') {
    return {
      type: 'error',
      code: typeof payload['code'] === 'string' ? payload['code'] : 'unknown',
      message: typeof payload['message'] === 'string' ? payload['message'] : '',
    }
  }
  if (!isForumEventType(typ)) {
    return null
  }
  const forumId = payload['forum_id']
  const threadId = payload['thread_id']
  const postId = payload['post_id']
  if (typeof forumId !== 'string' || typeof threadId !== 'string') {
    return null
  }
  if (postId !== undefined && typeof postId !== 'string') {
    return null
  }
  return {
    type: typ,
    forumId,
    threadId,
    ...(postId !== undefined ? { postId } : {}),
  }
}

/** Converts an API base URL and ticket socket path into a ws:// or wss:// URL. */
export function toForumSocketUrl(
  apiBaseUrl: string,
  path: string,
  baseHref: string = window.location.href,
): string {
  const url = new URL(`${apiBaseUrl}${path}`, baseHref)
  url.protocol = url.protocol === 'https:' ? 'wss:' : 'ws:'
  return url.toString()
}
