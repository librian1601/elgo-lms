import assert from 'node:assert/strict'
import { describe, it } from 'node:test'
import {
  isForum,
  isForumPost,
  isForumPostList,
  isForumThread,
  isForumThreadList,
  isForumTicket,
} from './guards.ts'
import { parseForumServerFrame, toForumSocketUrl } from './protocol.ts'
import { groupForumPosts, isRichHtmlBlank } from './threadTree.ts'
import type { ForumPost } from './types.ts'

function makePost(overrides: Partial<ForumPost> & { readonly id: string }): ForumPost {
  return {
    thread_id: 't-1',
    body_html: '<p>Hello</p>',
    deleted: false,
    created_at: '2026-12-01T10:00:00Z',
    updated_at: '2026-12-01T10:00:00Z',
    can_edit: true,
    can_delete: true,
    ...overrides,
  }
}

describe('forum runtime type guards', () => {
  it('validates Forum, ForumThread, ForumPost, and ticket responses', () => {
    const forum = {
      activity: {
        id: 'f-1',
        course_id: 'c-1',
        section_id: 's-1',
        kind: 'forum',
        title: 'Diskusi Pekan 1',
        summary: '<p>Aturan diskusi</p>',
        position: 0,
        is_visible: true,
        created_at: '2026-12-01T00:00:00Z',
        updated_at: '2026-12-01T00:00:00Z',
      },
      forum_type: 'general',
      allow_student_threads: true,
      can_manage: false,
      can_create_thread: true,
    }
    assert.equal(isForum(forum), true)
    assert.equal(isForum({ ...forum, forum_type: 'qa' }), false)

    const thread = {
      id: 't-1',
      forum_id: 'f-1',
      title: 'Pertanyaan tugas 1',
      body_html: '<p>Bagaimana format laporannya?</p>',
      pinned: true,
      locked: false,
      reply_count: 2,
      last_activity_at: '2026-12-01T12:00:00Z',
      created_at: '2026-12-01T10:00:00Z',
      updated_at: '2026-12-01T10:00:00Z',
      author: { id: 'u-1', full_name: 'Siti Aminah' },
      can_edit: true,
      can_delete: true,
      can_reply: true,
    }
    assert.equal(isForumThread(thread), true)
    assert.equal(isForumThread({ ...thread, author: { id: 'u-1' } }), false)
    assert.equal(
      isForumThreadList({ items: [thread], total: 1, limit: 20, offset: 0 }),
      true,
    )

    const post = makePost({ id: 'p-1', author: { id: 'u-2', full_name: 'Budi' } })
    assert.equal(isForumPost(post), true)
    assert.equal(
      isForumPostList({ items: [post], total: 1, limit: 50, offset: 0 }),
      true,
    )

    assert.equal(
      isForumTicket({
        ticket: 'abc',
        expires_at: '2026-12-01T10:00:30Z',
        path: '/api/v1/ws/forums/f-1',
        subprotocols: ['elgo.v1', 'elgo.ticket.abc'],
      }),
      true,
    )
    assert.equal(isForumTicket({ ticket: 'abc', subprotocols: [123] }), false)
  })
})

describe('parseForumServerFrame & toForumSocketUrl', () => {
  it('parses control and forum domain event frames strictly', () => {
    assert.deepEqual(parseForumServerFrame({ type: 'connected' }), { type: 'connected' })
    assert.deepEqual(parseForumServerFrame({ type: 'pong' }), { type: 'pong' })
    assert.deepEqual(
      parseForumServerFrame({
        type: 'forum.post_created',
        payload: { forum_id: 'f-1', thread_id: 't-1', post_id: 'p-9' },
      }),
      {
        type: 'forum.post_created',
        forumId: 'f-1',
        threadId: 't-1',
        postId: 'p-9',
      },
    )
    assert.deepEqual(
      parseForumServerFrame({
        type: 'forum.thread_deleted',
        payload: { forum_id: 'f-1', thread_id: 't-2' },
      }),
      {
        type: 'forum.thread_deleted',
        forumId: 'f-1',
        threadId: 't-2',
      },
    )
    // Rejects unknown event or malformed payload
    assert.equal(parseForumServerFrame({ type: 'timer.sync', payload: {} }), null)
    assert.equal(
      parseForumServerFrame({ type: 'forum.thread_created', payload: { forum_id: 'f-1' } }),
      null,
    )
    assert.equal(
      parseForumServerFrame({
        type: 'forum.post_created',
        payload: { forum_id: 'f-1', thread_id: 't-1', post_id: 42 },
      }),
      null,
    )
  })

  it('builds ws:// and wss:// socket URLs cleanly', () => {
    assert.equal(
      toForumSocketUrl('', '/api/v1/ws/forums/f-1', 'https://lms.kampus.ac.id/courses/1'),
      'wss://lms.kampus.ac.id/api/v1/ws/forums/f-1',
    )
    assert.equal(
      toForumSocketUrl('http://localhost:8080', '/api/v1/ws/forums/f-1', 'http://localhost:5173/'),
      'ws://localhost:8080/api/v1/ws/forums/f-1',
    )
  })
})

describe('groupForumPosts & isRichHtmlBlank', () => {
  it('nests one-level child replies beneath their parent in order and preserves orphans', () => {
    const p1 = makePost({ id: 'p-1' })
    const p2 = makePost({ id: 'p-2', parent_post_id: 'p-1' })
    const p3 = makePost({ id: 'p-3' })
    const p4 = makePost({ id: 'p-4', parent_post_id: 'p-1' })
    const orphan = makePost({ id: 'p-5', parent_post_id: 'p-earlier-page' })

    const grouped = groupForumPosts([p1, p2, p3, p4, orphan])
    assert.equal(grouped.length, 3)
    assert.equal(grouped[0]?.post.id, 'p-1')
    assert.deepEqual(
      grouped[0]?.replies.map((r) => r.id),
      ['p-2', 'p-4'],
    )
    assert.equal(grouped[1]?.post.id, 'p-3')
    assert.equal(grouped[1]?.replies.length, 0)
    assert.equal(grouped[2]?.post.id, 'p-5')
    assert.equal(grouped[2]?.isOrphanReply, true)
  })

  it('treats empty paragraphs as blank and inline images as non-blank', () => {
    assert.equal(isRichHtmlBlank(''), true)
    assert.equal(isRichHtmlBlank('<p>   &nbsp; </p>'), true)
    assert.equal(isRichHtmlBlank('<p>Halo</p>'), false)
    assert.equal(
      isRichHtmlBlank('<p><img src="/api/v1/course-media/123.png" alt="Diagram"></p>'),
      false,
    )
  })
})
