import { useMemo } from 'react'
import type { Category } from '../types.ts'

export function useCategoryNames(
  categories: readonly Category[] | undefined,
): ReadonlyMap<string, string> {
  return useMemo(
    () => new Map(categories?.map((category) => [category.id, category.name])),
    [categories],
  )
}
