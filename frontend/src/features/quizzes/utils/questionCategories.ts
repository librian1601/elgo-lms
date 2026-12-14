import type { QuestionCategory } from '../types.ts'

export interface QuestionCategoryNode {
  readonly category: QuestionCategory
  readonly depth: number
  /** Direct questions in this category plus every descendant category. */
  readonly totalCount: number
  /** Number of active direct child categories. */
  readonly childCount: number
  /** Ancestor path labels joined with " / " for disambiguation in selects. */
  readonly pathLabel: string
}

export interface CategorySelectOption {
  readonly value: string
  readonly label: string
}

function compareCategories(a: QuestionCategory, b: QuestionCategory): number {
  if (a.is_default !== b.is_default) {
    return a.is_default ? -1 : 1
  }
  if (a.position !== b.position) {
    return a.position - b.position
  }
  const byName = a.name.localeCompare(b.name, undefined, { sensitivity: 'base' })
  if (byName !== 0) {
    return byName
  }
  return a.id.localeCompare(b.id)
}

/**
 * Turns a flat list of course question categories into a depth-first ordered
 * tree list, computing recursive subtree counts while staying resilient to
 * orphaned parents or malformed cycles.
 */
export function flattenQuestionCategories(
  categories: readonly QuestionCategory[],
): readonly QuestionCategoryNode[] {
  const byId = new Map<string, QuestionCategory>()
  for (const cat of categories) {
    byId.set(cat.id, cat)
  }

  const childrenOf = new Map<string | null, QuestionCategory[]>()
  for (const cat of categories) {
    const parentKey =
      cat.parent_id !== undefined && cat.parent_id !== '' && byId.has(cat.parent_id) && cat.parent_id !== cat.id
        ? cat.parent_id
        : null
    const bucket = childrenOf.get(parentKey)
    if (bucket === undefined) {
      childrenOf.set(parentKey, [cat])
    } else {
      bucket.push(cat)
    }
  }
  for (const bucket of childrenOf.values()) {
    bucket.sort(compareCategories)
  }

  const visited = new Set<string>()
  const totalCache = new Map<string, number>()

  const computeTotal = (id: string, stack: Set<string>): number => {
    const cached = totalCache.get(id)
    if (cached !== undefined) {
      return cached
    }
    const cat = byId.get(id)
    if (cat === undefined || stack.has(id)) {
      return 0
    }
    stack.add(id)
    let sum = cat.question_count
    for (const child of childrenOf.get(id) ?? []) {
      sum += computeTotal(child.id, stack)
    }
    stack.delete(id)
    totalCache.set(id, sum)
    return sum
  }

  const result: QuestionCategoryNode[] = []

  const visit = (cat: QuestionCategory, depth: number, prefix: string) => {
    if (visited.has(cat.id)) {
      return
    }
    visited.add(cat.id)
    const pathLabel = prefix === '' ? cat.name : `${prefix} / ${cat.name}`
    const kids = childrenOf.get(cat.id) ?? []
    result.push({
      category: cat,
      depth,
      totalCount: computeTotal(cat.id, new Set()),
      childCount: kids.length,
      pathLabel,
    })
    for (const child of kids) {
      visit(child, depth + 1, pathLabel)
    }
  }

  for (const root of childrenOf.get(null) ?? []) {
    visit(root, 0, '')
  }

  // Fallback for any disconnected cycle nodes so nothing silently disappears.
  const leftovers = categories.filter((cat) => !visited.has(cat.id)).sort(compareCategories)
  for (const cat of leftovers) {
    visit(cat, 0, '')
  }

  return result
}

/**
 * Returns the IDs of `rootId` and all of its descendant categories, used to
 * prevent selecting a cycle as a parent or delete-migration target.
 */
export function collectDescendantIds(
  categories: readonly QuestionCategory[],
  rootId: string,
): ReadonlySet<string> {
  const childrenOf = new Map<string, string[]>()
  for (const cat of categories) {
    if (cat.parent_id !== undefined && cat.parent_id !== '') {
      const bucket = childrenOf.get(cat.parent_id)
      if (bucket === undefined) {
        childrenOf.set(cat.parent_id, [cat.id])
      } else {
        bucket.push(cat.id)
      }
    }
  }
  const blocked = new Set<string>([rootId])
  const queue = [rootId]
  while (queue.length > 0) {
    const current = queue.shift()
    if (current === undefined) {
      break
    }
    for (const childId of childrenOf.get(current) ?? []) {
      if (!blocked.has(childId)) {
        blocked.add(childId)
        queue.push(childId)
      }
    }
  }
  return blocked
}

/** Builds indented `<Select>` options from flattened category nodes. */
export function questionCategorySelectOptions(
  nodes: readonly QuestionCategoryNode[],
  options?: {
    readonly excludeIds?: ReadonlySet<string>
    readonly showCounts?: boolean
  },
): readonly CategorySelectOption[] {
  const exclude = options?.excludeIds
  const showCounts = options?.showCounts ?? false
  const list: CategorySelectOption[] = []
  for (const node of nodes) {
    if (exclude !== undefined && exclude.has(node.category.id)) {
      continue
    }
    const indent = node.depth > 0 ? `${'\u00A0\u00A0'.repeat(node.depth)}↳ ` : ''
    const suffix = showCounts ? ` (${node.category.question_count})` : ''
    list.push({
      value: node.category.id,
      label: `${indent}${node.category.name}${suffix}`,
    })
  }
  return list
}

const ENTITY_MAP: Readonly<Record<string, string>> = {
  '&nbsp;': ' ',
  '&amp;': '&',
  '&lt;': '<',
  '&gt;': '>',
  '&quot;': '"',
  '&#39;': "'",
  '&#x27;': "'",
}

/** Strips HTML tags to a clean single-line text excerpt for tables and pickers. */
export function stripRichText(raw: string): string {
  return raw
    .replace(/<br\s*\/?>/gi, ' ')
    .replace(/<\/(p|div|li|h[1-6]|blockquote|tr|td|th)>/gi, ' ')
    .replace(/<[^>]+>/g, '')
    .replace(/&(nbsp|amp|lt|gt|quot|#39|#x27);/gi, (match) => ENTITY_MAP[match.toLowerCase()] ?? match)
    .replace(/\s+/g, ' ')
    .trim()
}

/** Reports whether HTML or plain text contains visible text or an inline image. */
export function hasRichTextContent(raw: string): boolean {
  if (stripRichText(raw) !== '') {
    return true
  }
  return /<img\s/i.test(raw)
}

/**
 * Produces a concise plain-text preview for a question prompt, falling back to
 * a localized image indicator when the prompt consists solely of an inline image.
 */
export function questionPromptPreview(raw: string, imageFallback: string): string {
  const text = stripRichText(raw)
  if (text !== '') {
    return text
  }
  if (/<img\s/i.test(raw)) {
    return imageFallback
  }
  return ''
}
