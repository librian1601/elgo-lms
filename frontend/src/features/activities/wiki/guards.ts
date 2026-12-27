import { isRichHtmlBlank } from '../forum/threadTree.ts'
import type {
  CreateWikiPageRequest,
  UpdateWikiPageRequest,
  Wiki,
  WikiPage,
  WikiPageDraft,
  WikiPageSummary,
  WikiPageVersionDetail,
  WikiPageVersionList,
  WikiPageVersionSummary,
} from './types.ts'

export const MAX_PAGE_TITLE = 200
export const MAX_PAGE_SLUG = 120
export const MAX_EDIT_SUMMARY = 300

function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === 'object' && value !== null && !Array.isArray(value)
}

const isString = (value: unknown): value is string => typeof value === 'string'

function isOptionalAuthor(value: unknown): boolean {
  return (
    value === undefined ||
    (isRecord(value) && isString(value['id']) && isString(value['full_name']))
  )
}

export function isWikiPageSummary(value: unknown): value is WikiPageSummary {
  return (
    isRecord(value) &&
    isString(value['id']) &&
    isString(value['activity_id']) &&
    isString(value['slug']) &&
    isString(value['title']) &&
    typeof value['is_home'] === 'boolean' &&
    typeof value['current_version_number'] === 'number' &&
    typeof value['locked'] === 'boolean' &&
    isString(value['created_at']) &&
    isString(value['updated_at'])
  )
}

export function isWiki(value: unknown): value is Wiki {
  return (
    isRecord(value) &&
    isRecord(value['activity']) &&
    isString(value['activity']['id']) &&
    isString(value['first_page_title']) &&
    typeof value['locked'] === 'boolean' &&
    typeof value['page_count'] === 'number' &&
    isString(value['home_page_id']) &&
    typeof value['can_create_page'] === 'boolean' &&
    typeof value['can_manage'] === 'boolean' &&
    Array.isArray(value['pages']) &&
    value['pages'].every(isWikiPageSummary)
  )
}

export function isWikiPage(value: unknown): value is WikiPage {
  if (!isRecord(value) || !isWikiPageSummary(value)) {
    return false
  }
  const record: Record<string, unknown> = value
  return (
    isString(record['content_html']) &&
    isString(record['edit_summary']) &&
    isOptionalAuthor(record['author']) &&
    typeof record['can_edit'] === 'boolean' &&
    typeof record['can_lock'] === 'boolean' &&
    typeof record['can_delete'] === 'boolean'
  )
}

export function isWikiPageVersionSummary(value: unknown): value is WikiPageVersionSummary {
  return (
    isRecord(value) &&
    isString(value['id']) &&
    isString(value['page_id']) &&
    typeof value['version_number'] === 'number' &&
    isString(value['edit_summary']) &&
    typeof value['content_length'] === 'number' &&
    isOptionalAuthor(value['author']) &&
    isString(value['created_at'])
  )
}

export function isWikiPageVersionList(value: unknown): value is WikiPageVersionList {
  return (
    isRecord(value) &&
    Array.isArray(value['items']) &&
    value['items'].every(isWikiPageVersionSummary)
  )
}

export function isWikiPageVersionDetail(value: unknown): value is WikiPageVersionDetail {
  return (
    isRecord(value) &&
    isString(value['id']) &&
    isString(value['page_id']) &&
    typeof value['version_number'] === 'number' &&
    isString(value['content_html']) &&
    isString(value['edit_summary']) &&
    isOptionalAuthor(value['author']) &&
    isString(value['created_at'])
  )
}

export const EMPTY_WIKI_PAGE_DRAFT: WikiPageDraft = Object.freeze({
  title: '',
  slug: '',
  contentHtml: '',
  editSummary: '',
})

export function draftFromWikiPage(page: WikiPage): WikiPageDraft {
  return {
    title: page.title,
    slug: page.slug,
    contentHtml: page.content_html,
    editSummary: '',
  }
}

export function deriveWikiSlug(title: string): string {
  const normalized = title
    .toLowerCase()
    .replace(/[^a-z0-9]+/g, '-')
    .replace(/^-+|-+$/g, '')
    .slice(0, MAX_PAGE_SLUG)
    .replace(/-+$/, '')
  return normalized
}

export function isValidWikiSlug(slug: string): boolean {
  return slug.length > 0 && slug.length <= MAX_PAGE_SLUG && /^[a-z0-9]+(?:-[a-z0-9]+)*$/.test(slug)
}

export type WikiPageDraftProblem =
  | { readonly kind: 'title_required'; readonly field: 'title' }
  | { readonly kind: 'title_too_long'; readonly field: 'title' }
  | { readonly kind: 'slug_invalid'; readonly field: 'slug' }
  | { readonly kind: 'content_required'; readonly field: 'content_html' }
  | { readonly kind: 'summary_too_long'; readonly field: 'edit_summary' }

function validateCommonDraft(draft: WikiPageDraft): WikiPageDraftProblem | null {
  const title = draft.title.trim()
  if (title === '') {
    return { kind: 'title_required', field: 'title' }
  }
  if ([...title].length > MAX_PAGE_TITLE) {
    return { kind: 'title_too_long', field: 'title' }
  }
  if (isRichHtmlBlank(draft.contentHtml)) {
    return { kind: 'content_required', field: 'content_html' }
  }
  if ([...draft.editSummary.trim()].length > MAX_EDIT_SUMMARY) {
    return { kind: 'summary_too_long', field: 'edit_summary' }
  }
  return null
}

export function parseCreateWikiPageDraft(
  draft: WikiPageDraft,
):
  | { readonly ok: true; readonly input: CreateWikiPageRequest }
  | { readonly ok: false; readonly problem: WikiPageDraftProblem } {
  const problem = validateCommonDraft(draft)
  if (problem !== null) {
    return { ok: false, problem }
  }
  const slug = draft.slug.trim()
  if (slug !== '' && !isValidWikiSlug(slug)) {
    return { ok: false, problem: { kind: 'slug_invalid', field: 'slug' } }
  }
  const editSummary = draft.editSummary.trim()
  return {
    ok: true,
    input: {
      title: draft.title.trim(),
      content_html: draft.contentHtml,
      ...(slug !== '' ? { slug } : {}),
      ...(editSummary !== '' ? { edit_summary: editSummary } : {}),
    },
  }
}

export function parseUpdateWikiPageDraft(
  draft: WikiPageDraft,
  expectedVersion: number,
):
  | { readonly ok: true; readonly input: UpdateWikiPageRequest }
  | { readonly ok: false; readonly problem: WikiPageDraftProblem } {
  const problem = validateCommonDraft(draft)
  if (problem !== null) {
    return { ok: false, problem }
  }
  const editSummary = draft.editSummary.trim()
  return {
    ok: true,
    input: {
      title: draft.title.trim(),
      content_html: draft.contentHtml,
      expected_version: expectedVersion,
      ...(editSummary !== '' ? { edit_summary: editSummary } : {}),
    },
  }
}

/** Picks the requested page if present in wiki.pages, otherwise falls back to home_page_id. */
export function resolveActiveWikiPageId(
  wiki: Pick<Wiki, 'home_page_id' | 'pages'>,
  requestedPageId: string | null,
): string {
  if (requestedPageId !== null && wiki.pages.some((p) => p.id === requestedPageId)) {
    return requestedPageId
  }
  return wiki.home_page_id
}

export interface DiffLine {
  readonly kind: 'same' | 'added' | 'removed'
  readonly text: string
}

/** Strips HTML tags into clean block-separated plain text lines for concise version comparison. */
export function htmlToComparisonLines(html: string): readonly string[] {
  const withBreaks = html
    .replace(/<(?:\/p|\/div|\/li|\/h[1-6]|\/blockquote|\/tr|br\s*\/?)>/gi, '\n')
    .replace(/<[^>]+>/g, ' ')
    .replace(/&nbsp;/gi, ' ')
    .replace(/&amp;/gi, '&')
    .replace(/&lt;/gi, '<')
    .replace(/&gt;/gi, '>')
    .replace(/&quot;/gi, '"')
    .replace(/&#39;/gi, "'")
  return withBreaks
    .split('\n')
    .map((line) => line.replace(/\s+/g, ' ').trim())
    .filter((line) => line.length > 0)
}

/**
 * Computes a concise LCS line diff between an older version (`olderHtml`) and
 * the current version (`currentHtml`) for the Wiki Version History panel.
 */
export function computeWikiLineDiff(olderHtml: string, currentHtml: string): readonly DiffLine[] {
  const oldLines = htmlToComparisonLines(olderHtml)
  const newLines = htmlToComparisonLines(currentHtml)
  const m = oldLines.length
  const n = newLines.length

  // Guard worst-case O(m*n) memory on very long pages by capping LCS matrix.
  if (m * n > 25_000) {
    return [
      ...oldLines.map((text): DiffLine => ({ kind: 'removed', text })),
      ...newLines.map((text): DiffLine => ({ kind: 'added', text })),
    ]
  }

  const dp: number[][] = Array.from({ length: m + 1 }, () => new Array<number>(n + 1).fill(0))
  for (let i = m - 1; i >= 0; i--) {
    const row = dp[i]
    const nextRow = dp[i + 1]
    if (row === undefined || nextRow === undefined) {
      continue
    }
    for (let j = n - 1; j >= 0; j--) {
      if (oldLines[i] === newLines[j]) {
        row[j] = (nextRow[j + 1] ?? 0) + 1
      } else {
        row[j] = Math.max(nextRow[j] ?? 0, row[j + 1] ?? 0)
      }
    }
  }

  const out: DiffLine[] = []
  let i = 0
  let j = 0
  while (i < m && j < n) {
    const oldText = oldLines[i]
    const newText = newLines[j]
    if (oldText !== undefined && oldText === newText) {
      out.push({ kind: 'same', text: oldText })
      i++
      j++
    } else if ((dp[i + 1]?.[j] ?? 0) >= (dp[i]?.[j + 1] ?? 0)) {
      if (oldText !== undefined) {
        out.push({ kind: 'removed', text: oldText })
      }
      i++
    } else {
      if (newText !== undefined) {
        out.push({ kind: 'added', text: newText })
      }
      j++
    }
  }
  while (i < m) {
    const oldText = oldLines[i]
    if (oldText !== undefined) {
      out.push({ kind: 'removed', text: oldText })
    }
    i++
  }
  while (j < n) {
    const newText = newLines[j]
    if (newText !== undefined) {
      out.push({ kind: 'added', text: newText })
    }
    j++
  }
  return out
}
