import type { Category } from '../types.ts'

export interface CategoryNode {
  readonly category: Category
  readonly depth: number
  /** Names from the top level down, for example "Teknik / Informatika". */
  readonly path: string
  /** This category and every ancestor, nearest first. */
  readonly lineage: readonly string[]
  /** Hidden itself, or inside a hidden category. */
  readonly hidden: boolean
}

/**
 * Orders a flat category list as a tree, keeping the server's sibling order. A
 * category whose parent is not in the list is shown at the top level.
 */
export function buildCategoryTree(categories: readonly Category[]): readonly CategoryNode[] {
  const known = new Set(categories.map((category) => category.id))
  const children = new Map<string, Category[]>()
  for (const category of categories) {
    const parent = category.parent_id !== undefined && known.has(category.parent_id)
      ? category.parent_id
      : ''
    const siblings = children.get(parent)
    if (siblings === undefined) {
      children.set(parent, [category])
    } else {
      siblings.push(category)
    }
  }

  const nodes: CategoryNode[] = []
  const walk = (parentId: string, parent: CategoryNode | null): void => {
    for (const category of children.get(parentId) ?? []) {
      const node: CategoryNode = {
        category,
        depth: parent === null ? 0 : parent.depth + 1,
        path: parent === null ? category.name : `${parent.path} / ${category.name}`,
        lineage: [category.id, ...(parent?.lineage ?? [])],
        hidden: !category.is_visible || (parent?.hidden ?? false),
      }
      nodes.push(node)
      walk(category.id, node)
    }
  }
  walk('', null)
  return nodes
}
