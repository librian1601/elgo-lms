import { keepPreviousData, useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useAuthStore } from '../../../core/auth/index.ts'
import * as api from '../api.ts'
import type { PageParams } from '../api.ts'
import { courseKeys, useSyncCurrentUser } from './useCourseQueries.ts'

export const PARTICIPANTS_PAGE_SIZE = 20

/**
 * The participant list. Success also tells the workspace that the server lets
 * this user manage the course, so the first page doubles as that check.
 */
export function useEnrollmentsQuery(courseId: string, params: PageParams) {
  const viewer = useAuthStore((state) => state.user?.id ?? null)
  return useQuery({
    queryKey: [...courseKeys.enrollments(courseId), viewer, params],
    queryFn: ({ signal }) => api.listEnrollments(courseId, params, signal),
    enabled: viewer !== null,
    placeholderData: keepPreviousData,
    retry: false,
  })
}

/** One user's enrolment, read fresh so that an edit starts from the current values. */
export function useEnrollmentByUserQuery(courseId: string, userId: string) {
  const viewer = useAuthStore((state) => state.user?.id ?? null)
  return useQuery({
    queryKey: [...courseKeys.enrollments(courseId), viewer, 'user', userId],
    queryFn: ({ signal }) => api.findEnrollmentByUser(courseId, userId, signal),
    enabled: viewer !== null,
    retry: false,
  })
}

export function useEnrollmentMutations(courseId: string) {
  const client = useQueryClient()
  const syncCurrentUser = useSyncCurrentUser()
  // A change may concern the current user, which alters their roles and access.
  const refresh = async () => {
    await syncCurrentUser()
    await client.invalidateQueries({ queryKey: courseKeys.courses })
  }
  return {
    create: useMutation({
      mutationFn: (body: Parameters<typeof api.createEnrollment>[1]) =>
        api.createEnrollment(courseId, body),
      onSuccess: refresh,
    }),
    selfEnrol: useMutation({
      mutationFn: (body: Parameters<typeof api.selfEnrol>[1]) => api.selfEnrol(courseId, body),
      onSuccess: refresh,
    }),
    update: useMutation({
      mutationFn: ({
        enrollmentId,
        body,
      }: {
        enrollmentId: string
        body: Parameters<typeof api.updateEnrollment>[2]
      }) => api.updateEnrollment(courseId, enrollmentId, body),
      onSuccess: refresh,
    }),
    remove: useMutation({
      mutationFn: (enrollmentId: string) => api.deleteEnrollment(courseId, enrollmentId),
      onSuccess: refresh,
    }),
  }
}
