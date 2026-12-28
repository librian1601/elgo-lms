import { keepPreviousData, useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useAuthStore } from '../../../core/auth/index.ts'
import { getMeApi } from '../../iam/api.ts'
import * as api from '../api.ts'
import type { ListCoursesParams, PageParams, RestoreCourseBackupInput } from '../api.ts'
import type { CloneCourseRequest, CourseDetail, Section } from '../types.ts'

/** Who is asking decides what the catalog returns, so it is part of every key. */
function useViewerKey(): string {
  return useAuthStore((state) => state.user?.id ?? 'anonymous')
}

export const courseKeys = {
  categories: ['categories'] as const,
  courses: ['courses'] as const,
  lists: ['courses', 'list'] as const,
  mine: ['courses', 'mine'] as const,
  detail: (courseId: string) => ['courses', 'detail', courseId] as const,
  enrollments: (courseId: string) => ['courses', 'enrollments', courseId] as const,
  tags: (q: string) => ['courses', 'tags', q] as const,
}

/**
 * `fresh` reads the list again on mount even when the cached copy is recent,
 * for a form that must not start from an old copy.
 */
export function useCategoriesQuery(includeHidden = false, fresh = false) {
  const viewer = useViewerKey()
  return useQuery({
    queryKey: [...courseKeys.categories, viewer, includeHidden],
    queryFn: ({ signal }) => api.listCategories(includeHidden, { signal }),
    staleTime: 60_000,
    refetchOnMount: fresh ? 'always' : true,
    retry: false,
  })
}

export function useCoursesQuery(params: ListCoursesParams, anonymous = false) {
  const viewer = useViewerKey()
  return useQuery({
    queryKey: [...courseKeys.lists, anonymous ? 'anonymous' : viewer, params],
    queryFn: ({ signal }) => api.listCourses(params, { signal, anonymous }),
    placeholderData: keepPreviousData,
    retry: false,
  })
}

export function useMyCoursesQuery(params: PageParams) {
  const viewer = useViewerKey()
  return useQuery({
    queryKey: [...courseKeys.mine, viewer, params],
    queryFn: ({ signal }) => api.listMyCourses(params, signal),
    enabled: viewer !== 'anonymous',
    placeholderData: keepPreviousData,
    retry: false,
  })
}

export function useCourseQuery(courseId: string, enabled = true) {
  const viewer = useViewerKey()
  const isBooting = useAuthStore((state) => state.status === 'booting')
  return useQuery({
    queryKey: [...courseKeys.detail(courseId), viewer],
    queryFn: ({ signal }) => api.getCourse(courseId, { signal }),
    enabled: enabled && courseId !== '' && !isBooting,
    retry: false,
  })
}

/** Re-reads /me after a change that may have granted or removed a course role. */
export function useSyncCurrentUser(): () => Promise<void> {
  return async () => {
    try {
      useAuthStore.getState().setUser(await getMeApi())
    } catch {
      // The change itself succeeded; roles resync on the next session refresh.
    }
  }
}

export function useCategoryMutations() {
  const client = useQueryClient()
  const refresh = () => client.invalidateQueries({ queryKey: courseKeys.categories })
  return {
    create: useMutation({ mutationFn: api.createCategory, onSuccess: refresh }),
    update: useMutation({
      mutationFn: ({ id, body }: { id: string; body: Parameters<typeof api.updateCategory>[1] }) =>
        api.updateCategory(id, body),
      onSuccess: refresh,
    }),
    remove: useMutation({ mutationFn: api.deleteCategory, onSuccess: refresh }),
  }
}

export function useCourseTagSuggestions(query: string) {
  const viewer = useViewerKey()
  const trimmed = query.trim()
  return useQuery({
    queryKey: [...courseKeys.tags(trimmed), viewer],
    queryFn: ({ signal }) => api.listCourseTags(trimmed, signal),
    enabled: viewer !== 'anonymous' && trimmed !== '',
    staleTime: 30_000,
    retry: false,
  })
}

export function useCreateCourseMutation() {
  const client = useQueryClient()
  const syncCurrentUser = useSyncCurrentUser()
  return useMutation({
    mutationFn: api.createCourse,
    onSuccess: async () => {
      // The creator is enrolled as teacher by the server.
      await syncCurrentUser()
      await client.invalidateQueries({ queryKey: courseKeys.courses })
    },
  })
}

export function useCloneCourseMutation(courseId: string) {
  const client = useQueryClient()
  const syncCurrentUser = useSyncCurrentUser()
  return useMutation({
    mutationFn: (body: CloneCourseRequest) => api.cloneCourse(courseId, body),
    onSuccess: async () => {
      // The cloner is enrolled as teacher in the cloned course by the server.
      await syncCurrentUser()
      await client.invalidateQueries({ queryKey: courseKeys.courses })
    },
  })
}

export function useRestoreCourseBackupMutation() {
  const client = useQueryClient()
  const syncCurrentUser = useSyncCurrentUser()
  return useMutation({
    mutationFn: (input: RestoreCourseBackupInput) => api.restoreCourseBackup(input),
    onSuccess: async () => {
      // The restorer is enrolled as teacher in the restored course by the server.
      await syncCurrentUser()
      await client.invalidateQueries({ queryKey: courseKeys.courses })
    },
  })
}

export function useUploadCourseImageMutation() {
  const client = useQueryClient()
  return useMutation({
    mutationFn: ({ courseId, file }: { readonly courseId: string; readonly file: File }) =>
      api.uploadCourseImage(courseId, file),
    onSuccess: () => client.invalidateQueries({ queryKey: courseKeys.courses }),
  })
}

export function useCourseMutations(courseId: string) {
  const client = useQueryClient()
  const refresh = () => client.invalidateQueries({ queryKey: courseKeys.courses })
  return {
    update: useMutation({
      mutationFn: (body: Parameters<typeof api.updateCourse>[1]) =>
        api.updateCourse(courseId, body),
      onSuccess: refresh,
    }),
    uploadImage: useMutation({
      mutationFn: (file: File) => api.uploadCourseImage(courseId, file),
      onSuccess: refresh,
    }),
    deleteImage: useMutation({
      mutationFn: () => api.deleteCourseImage(courseId),
      onSuccess: refresh,
    }),
    publish: useMutation({ mutationFn: () => api.publishCourse(courseId), onSuccess: refresh }),
    archive: useMutation({ mutationFn: () => api.archiveCourse(courseId), onSuccess: refresh }),
    // The caller leaves the workspace first, then drops the cached course.
    remove: useMutation({ mutationFn: () => api.deleteCourse(courseId) }),
  }
}

export function useSectionMutations(courseId: string) {
  const client = useQueryClient()
  const detailKey = courseKeys.detail(courseId)
  const refresh = () => client.invalidateQueries({ queryKey: detailKey })
  return {
    create: useMutation({
      mutationFn: (body: Parameters<typeof api.createSection>[1]) =>
        api.createSection(courseId, body),
      onSuccess: refresh,
    }),
    update: useMutation({
      mutationFn: ({
        sectionId,
        body,
      }: {
        sectionId: string
        body: Parameters<typeof api.updateSection>[2]
      }) => api.updateSection(courseId, sectionId, body),
      onSuccess: refresh,
    }),
    remove: useMutation({
      mutationFn: (sectionId: string) => api.deleteSection(courseId, sectionId),
      onSuccess: refresh,
    }),
    reorder: useMutation({
      mutationFn: (ordered: readonly Section[]) =>
        api.reorderSections(courseId, { section_ids: ordered.map((section) => section.id) }),
      // Show the new order at once; the refetch below restores it on failure.
      onMutate: async (ordered) => {
        await client.cancelQueries({ queryKey: detailKey })
        client.setQueriesData<CourseDetail>({ queryKey: detailKey }, (course) =>
          course === undefined
            ? course
            : {
                ...course,
                sections: ordered.map((section, position) => ({ ...section, position })),
              },
        )
      },
      onSettled: refresh,
    }),
  }
}
