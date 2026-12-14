import { useMemo } from 'react'
import { useAuthStore, useHasCapability } from '../../../core/auth/index.ts'
import { useCategoriesQuery } from '../../courses/hooks/useCourseQueries.ts'
import { buildCategoryTree } from '../../courses/utils/categoryTree.ts'

/*
 * As in useCoursePermissions: /me lists capabilities for the system context
 * only, so this mirrors which seeded roles carry activity:manage,
 * assignment:grade, quiz:manage, quiz:grade, gradebook:view_all and
 * gradebook:edit (00002_seed_iam_rbac.sql). It
 * only decides what to show; the server enforces every action.
 */
const TEACHING_ROLES: ReadonlySet<string> = new Set(['system_admin', 'teacher'])

/** The category and its ancestors, nearest last. */
function useCategoryLineage(categoryId: string | undefined): readonly string[] {
  const query = useCategoriesQuery(useHasCapability('category:manage'))
  return useMemo(() => {
    if (categoryId === undefined) {
      return []
    }
    const node = buildCategoryTree(query.data?.items ?? []).find(
      (candidate) => candidate.category.id === categoryId,
    )
    return node?.lineage ?? [categoryId]
  }, [query.data, categoryId])
}

export type TeachingCapability =
  | 'activity:manage'
  | 'assignment:grade'
  | 'quiz:manage'
  | 'quiz:grade'
  | 'quiz:proctor'
  | 'gradebook:view_all'
  | 'gradebook:edit'

/** Whether the user holds a teaching capability in this course, directly or by role. */
export function useTeachingCapability(
  capability: TeachingCapability,
  courseId: string,
  categoryId: string | undefined,
): boolean {
  const user = useAuthStore((state) => state.user)
  const lineage = useCategoryLineage(categoryId)
  if (user === null) {
    return false
  }
  return (
    user.capabilities.includes(capability) ||
    user.roles.some(
      (role) =>
        TEACHING_ROLES.has(role.role_slug) &&
        role.context_id !== undefined &&
        ((role.context_type === 'course' && role.context_id === courseId) ||
          (role.context_type === 'category' && lineage.includes(role.context_id))),
    )
  )
}

export function useCanManageActivities(courseId: string, categoryId: string | undefined): boolean {
  return useTeachingCapability('activity:manage', courseId, categoryId)
}

export function useCanGrade(courseId: string, categoryId: string | undefined): boolean {
  return useTeachingCapability('assignment:grade', courseId, categoryId)
}

export function useCanManageQuizzes(courseId: string, categoryId: string | undefined): boolean {
  return useTeachingCapability('quiz:manage', courseId, categoryId)
}

export function useCanGradeQuizzes(courseId: string, categoryId: string | undefined): boolean {
  return useTeachingCapability('quiz:grade', courseId, categoryId)
}

export function useCanProctorQuizzes(courseId: string, categoryId: string | undefined): boolean {
  return useTeachingCapability('quiz:proctor', courseId, categoryId)
}

export function useCanViewAllGrades(courseId: string, categoryId: string | undefined): boolean {
  return useTeachingCapability('gradebook:view_all', courseId, categoryId)
}

export function useCanEditGrades(courseId: string, categoryId: string | undefined): boolean {
  return useTeachingCapability('gradebook:edit', courseId, categoryId)
}

export function useIsStudentOf(courseId: string): boolean {
  return useAuthStore(
    (state) =>
      state.user?.roles.some(
        (role) =>
          role.role_slug === 'student' &&
          role.context_type === 'course' &&
          role.context_id === courseId,
      ) ?? false,
  )
}
