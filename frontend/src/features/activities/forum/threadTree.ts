import type { ForumPost } from './types.ts'

export interface GroupedForumPost {
  readonly post: ForumPost
  readonly replies: readonly ForumPost[]
  /** True when a child reply's parent is on another page or absent from the slice. */
  readonly isOrphanReply?: boolean
}

/**
 * Organizes a flat, oldest-first list of forum posts into top-level replies
 * paired with their one-level-deep child answers. Never drops an item even if
 * pagination splits a parent and its child across pages.
 */
export function groupForumPosts(posts: readonly ForumPost[]): readonly GroupedForumPost[] {
  const byId = new Map<string, ForumPost>()
  for (const post of posts) {
    byId.set(post.id, post)
  }

  const childrenByParent = new Map<string, ForumPost[]>()
  const topLevel: ForumPost[] = []
  const orphans: ForumPost[] = []

  for (const post of posts) {
    if (post.parent_post_id === undefined) {
      topLevel.push(post)
      continue
    }
    if (byId.has(post.parent_post_id)) {
      const bucket = childrenByParent.get(post.parent_post_id)
      if (bucket === undefined) {
        childrenByParent.set(post.parent_post_id, [post])
      } else {
        bucket.push(post)
      }
    } else {
      orphans.push(post)
    }
  }

  const groups: GroupedForumPost[] = topLevel.map((post) => ({
    post,
    replies: childrenByParent.get(post.id) ?? [],
  }))

  for (const orphan of orphans) {
    groups.push({
      post: orphan,
      replies: [],
      isOrphanReply: true,
    })
  }

  return groups
}

/**
 * Reports whether rich text HTML contains neither visible text nor an embedded
 * image (mirrors backend `sanitize.IsBlank` before sending).
 */
export function isRichHtmlBlank(html: string): boolean {
  if (/<img\b/i.test(html)) {
    return false
  }
  const stripped = html
    .replace(/<[^>]+>/g, ' ')
    .replace(/&nbsp;/gi, ' ')
    .replace(/&#160;/gi, ' ')
    .trim()
  return stripped === ''
}
