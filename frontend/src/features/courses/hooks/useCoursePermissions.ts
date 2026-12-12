import type { MeResponse } from '../../../api/types.ts'
import { useAuthStore } from '../../../core/auth/index.ts'
import type { CategoryNode } from '../utils/categoryTree.ts'

/*
 * /me lists capabilities for the system context only. For category and course
 * contexts it lists role assignments, so this mirrors which seeded roles carry
 * the capabilities the interface needs (00002_seed_iam_rbac.sql). It only
 * decides what to show; the server enforces every action.
 */
const ROLES_WITH_CREATE_AND_DELETE: ReadonlySet<string> = new Set([
  'system_admin',
  'course_creator',
])

const ROLES_WITH_COURSE_EDIT: ReadonlySet<string> = new Set([
  'system_admin',
  'course_creator',
  'teacher',
])

function scopedContextIds(
  user: MeResponse | null,
  type: 'category' | 'course',
  roles: ReadonlySet<string> = ROLES_WITH_CREATE_AND_DELETE,
): Set<string> {
  const ids = new Set<string>()
  for (const role of user?.roles ?? []) {
    if (
      role.context_type === type &&
      role.context_id !== undefined &&
      roles.has(role.role_slug)
    ) {
      ids.add(role.context_id)
    }
  }
  return ids
}

export function useCanEditCourse(courseId: string, categoryLineage: readonly string[]): boolean {
  const user = useAuthStore((state) => state.user)
  if (user === null) {
    return false
  }
  const categories = scopedContextIds(user, 'category', ROLES_WITH_COURSE_EDIT)
  return (
    user.capabilities.includes('course:edit') ||
    scopedContextIds(user, 'course', ROLES_WITH_COURSE_EDIT).has(courseId) ||
    categoryLineage.some((id) => categories.has(id))
  )
}

export function useCanCreateCourse(): boolean {
  const user = useAuthStore((state) => state.user)
  return (
    user !== null &&
    (user.capabilities.includes('course:create') || scopedContextIds(user, 'category').size > 0)
  )
}

/** The categories in which the current user may create or place a course. */
export function useCreatableCategories(
  nodes: readonly CategoryNode[],
): readonly CategoryNode[] {
  const user = useAuthStore((state) => state.user)
  if (user?.capabilities.includes('course:create')) {
    return nodes
  }
  const granted = scopedContextIds(user, 'category')
  return nodes.filter((node) => node.lineage.some((id) => granted.has(id)))
}

export function useCanDeleteCourse(courseId: string, categoryLineage: readonly string[]): boolean {
  const user = useAuthStore((state) => state.user)
  if (user === null) {
    return false
  }
  const categories = scopedContextIds(user, 'category')
  return (
    user.capabilities.includes('course:delete') ||
    scopedContextIds(user, 'course').has(courseId) ||
    categoryLineage.some((id) => categories.has(id))
  )
}

export function useIsEnrolled(courseId: string): boolean {
  return useAuthStore(
    (state) =>
      state.user?.roles.some(
        (role) => role.context_type === 'course' && role.context_id === courseId,
      ) ?? false,
  )
}
