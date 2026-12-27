import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useAuthStore } from '../../../core/auth/index.ts'
import { courseKeys } from '../../courses/hooks/useCourseQueries.ts'
import { gradebookKeys } from '../../gradebook/hooks/useGradebookQueries.ts'
import { createQuiz } from '../../quizzes/api.ts'
import type { CreateQuizRequest } from '../../quizzes/types.ts'
import * as api from '../api.ts'
import { createAttendance, updateAttendance } from '../attendance/api.ts'
import type { CreateAttendanceRequest, UpdateAttendanceRequest } from '../attendance/types.ts'
import { attendanceKeys } from '../attendance/useAttendanceQueries.ts'
import { createChoice, updateChoice } from '../choice/api.ts'
import type { CreateChoiceRequest, UpdateChoiceRequest } from '../choice/types.ts'
import { choiceKeys } from '../choice/useChoiceQueries.ts'
import { applyOptimisticModuleStar } from '../chooser/chooserLogic.ts'
import { createFeedback, updateFeedback } from '../feedback/api.ts'
import type { CreateFeedbackRequest, UpdateFeedbackRequest } from '../feedback/types.ts'
import { feedbackKeys } from '../feedback/useFeedbackQueries.ts'
import { createForum, updateForum } from '../forum/api.ts'
import type { CreateForumRequest, UpdateForumRequest } from '../forum/types.ts'
import { forumKeys } from '../forum/useForumQueries.ts'
import { createGlossary, updateGlossary } from '../glossary/api.ts'
import type { CreateGlossaryRequest, UpdateGlossaryRequest } from '../glossary/types.ts'
import { glossaryKeys } from '../glossary/useGlossaryQueries.ts'
import { createH5p, updateH5p } from '../h5p/api.ts'
import type { H5pChange, NewH5p } from '../h5p/types.ts'
import { h5pKeys } from '../h5p/useH5pQueries.ts'
import { createLesson, updateLesson } from '../lesson/api.ts'
import type { CreateLessonRequest, UpdateLessonRequest } from '../lesson/types.ts'
import { lessonKeys } from '../lesson/useLessonQueries.ts'
import { createStickyNotes, updateStickyNotes } from '../stickynotes/api.ts'
import type { CreateStickyNotesRequest, UpdateStickyNotesRequest } from '../stickynotes/types.ts'
import { stickyNotesKeys } from '../stickynotes/useStickyNotesQueries.ts'
import { createWiki, updateWiki } from '../wiki/api.ts'
import type { CreateWikiRequest, UpdateWikiRequest } from '../wiki/types.ts'
import { wikiKeys } from '../wiki/useWikiQueries.ts'
import { createWorkshop, updateWorkshop } from '../workshop/api.ts'
import type { CreateWorkshopRequest, UpdateWorkshopRequest } from '../workshop/types.ts'
import { workshopKeys } from '../workshop/useWorkshopQueries.ts'
import { createDatabase, updateDatabase } from '../database/api.ts'
import type { CreateDatabaseRequest, UpdateDatabaseRequest } from '../database/types.ts'
import { databaseKeys } from '../database/useDatabaseQueries.ts'
import { createImscp, updateImscp } from '../imscp/api.ts'
import type { ImscpChange, NewImscp } from '../imscp/types.ts'
import { imscpKeys } from '../imscp/useImscpQueries.ts'
import { createScorm, updateScorm } from '../scorm/api.ts'
import type { NewScorm, ScormChange } from '../scorm/types.ts'
import { scormKeys } from '../scorm/useScormQueries.ts'
import type {
  Activity,
  ActivityList,
  ActivityModuleList,
  BookChapter,
  BookChapterList,
  CreateActivityRequest,
  CreateAssignmentRequest,
  CreateBookChapterRequest,
  FolderFile,
  FolderFileList,
  NewFileActivity,
  UpdateActivityRequest,
  UpdateAssignmentRequest,
  UpdateBookChapterRequest,
} from '../types.ts'

/** Download URLs live five minutes; screens that show one refresh it before. */
export const DOWNLOAD_REFRESH_MS = 4 * 60_000

export const activityKeys = {
  // Below the courses key, so that an enrolment change also refreshes access.
  list: (courseId: string) => [...courseKeys.courses, 'activities', courseId] as const,
  detail: (activityId: string) => ['activities', 'detail', activityId] as const,
  assignment: (assignmentId: string) => ['assignments', 'detail', assignmentId] as const,
  folderFiles: (activityId: string) => ['activities', 'folder-files', activityId] as const,
  bookChapters: (activityId: string) => ['activities', 'book-chapters', activityId] as const,
  modules: (viewer: string | null) => ['activities', 'modules', viewer] as const,
}

export function useViewerId(): string | null {
  return useAuthStore((state) => state.user?.id ?? null)
}

export function useActivityModulesQuery(enabled = true) {
  const viewer = useViewerId()
  return useQuery({
    queryKey: activityKeys.modules(viewer),
    queryFn: ({ signal }) => api.listActivityModules(signal),
    enabled: enabled && viewer !== null,
    staleTime: 60_000,
    retry: false,
  })
}

export interface ToggleModuleStarInput {
  readonly moduleType: string
  readonly starred: boolean
}

/**
 * Optimistically toggles a module's starred state for the current user and
 * rolls back automatically if the server request fails.
 */
export function useToggleActivityModuleStarMutation() {
  const client = useQueryClient()
  const viewer = useViewerId()
  const key = activityKeys.modules(viewer)

  return useMutation({
    mutationFn: ({ moduleType, starred }: ToggleModuleStarInput) =>
      starred ? api.starActivityModule(moduleType) : api.unstarActivityModule(moduleType),
    onMutate: async ({ moduleType, starred }) => {
      await client.cancelQueries({ queryKey: key })
      const previous = client.getQueryData<ActivityModuleList>(key)
      if (previous !== undefined) {
        client.setQueryData<ActivityModuleList>(
          key,
          applyOptimisticModuleStar(previous, moduleType, starred),
        )
      }
      return { previous }
    },
    onError: (_error, _variables, context) => {
      if (context?.previous !== undefined) {
        client.setQueryData<ActivityModuleList>(key, context.previous)
      }
    },
    onSettled: () => client.invalidateQueries({ queryKey: key }),
  })
}

export function useCourseActivitiesQuery(courseId: string) {
  const viewer = useViewerId()
  return useQuery({
    queryKey: [...activityKeys.list(courseId), viewer],
    queryFn: ({ signal }) => api.listCourseActivities(courseId, signal),
    enabled: viewer !== null,
    retry: false,
  })
}

export function useActivityQuery(activityId: string) {
  const viewer = useViewerId()
  return useQuery({
    queryKey: [...activityKeys.detail(activityId), viewer],
    queryFn: ({ signal }) => api.getActivity(activityId, signal),
    enabled: viewer !== null,
    refetchInterval: (query) =>
      query.state.data?.download_url === undefined ? false : DOWNLOAD_REFRESH_MS,
    refetchOnWindowFocus: 'always',
    retry: false,
  })
}

export function useAssignmentQuery(assignmentId: string, enabled = true) {
  const viewer = useViewerId()
  return useQuery({
    queryKey: [...activityKeys.assignment(assignmentId), viewer],
    queryFn: ({ signal }) => api.getAssignment(assignmentId, signal),
    enabled: enabled && viewer !== null,
    refetchOnWindowFocus: 'always',
    retry: false,
  })
}

export type NewActivityInput =
  | { readonly type: 'json'; readonly body: CreateActivityRequest }
  | { readonly type: 'file'; readonly body: NewFileActivity }
  | { readonly type: 'assignment'; readonly body: CreateAssignmentRequest }
  | { readonly type: 'quiz'; readonly body: CreateQuizRequest }
  | { readonly type: 'forum'; readonly body: CreateForumRequest }
  | { readonly type: 'choice'; readonly body: CreateChoiceRequest }
  | { readonly type: 'attendance'; readonly body: CreateAttendanceRequest }
  | { readonly type: 'feedback'; readonly body: CreateFeedbackRequest }
  | { readonly type: 'glossary'; readonly body: CreateGlossaryRequest }
  | { readonly type: 'sticky_notes'; readonly body: CreateStickyNotesRequest }
  | { readonly type: 'wiki'; readonly body: CreateWikiRequest }
  | { readonly type: 'lesson'; readonly body: CreateLessonRequest }
  | { readonly type: 'workshop'; readonly body: CreateWorkshopRequest }
  | { readonly type: 'database'; readonly body: CreateDatabaseRequest }
  | { readonly type: 'imscp'; readonly body: NewImscp }
  | { readonly type: 'scorm'; readonly body: NewScorm }
  | { readonly type: 'h5p'; readonly body: NewH5p }

export type ActivityChange =
  | { readonly type: 'activity'; readonly id: string; readonly body: UpdateActivityRequest }
  | { readonly type: 'assignment'; readonly id: string; readonly body: UpdateAssignmentRequest }
  | { readonly type: 'forum'; readonly id: string; readonly body: UpdateForumRequest }
  | { readonly type: 'choice'; readonly id: string; readonly body: UpdateChoiceRequest }
  | { readonly type: 'attendance'; readonly id: string; readonly body: UpdateAttendanceRequest }
  | { readonly type: 'feedback'; readonly id: string; readonly body: UpdateFeedbackRequest }
  | { readonly type: 'glossary'; readonly id: string; readonly body: UpdateGlossaryRequest }
  | { readonly type: 'sticky_notes'; readonly id: string; readonly body: UpdateStickyNotesRequest }
  | { readonly type: 'wiki'; readonly id: string; readonly body: UpdateWikiRequest }
  | { readonly type: 'lesson'; readonly id: string; readonly body: UpdateLessonRequest }
  | { readonly type: 'workshop'; readonly id: string; readonly body: UpdateWorkshopRequest }
  | { readonly type: 'database'; readonly id: string; readonly body: UpdateDatabaseRequest }
  | { readonly type: 'imscp'; readonly id: string; readonly body: ImscpChange }
  | { readonly type: 'scorm'; readonly id: string; readonly body: ScormChange }
  | { readonly type: 'h5p'; readonly id: string; readonly body: H5pChange }

export function useActivityMutations(courseId: string) {
  const client = useQueryClient()
  const listKey = activityKeys.list(courseId)
  const refreshList = () => client.invalidateQueries({ queryKey: listKey })

  return {
    create: useMutation({
      mutationFn: async ({
        sectionId,
        input,
      }: {
        sectionId: string
        input: NewActivityInput
      }): Promise<string> => {
        switch (input.type) {
          case 'file':
            return (await api.uploadFileActivity(courseId, sectionId, input.body)).id
          case 'assignment':
            return (await api.createAssignment(courseId, sectionId, input.body)).id
          case 'quiz':
            return (await createQuiz(courseId, sectionId, input.body)).id
          case 'forum':
            return (await createForum(courseId, sectionId, input.body)).activity.id
          case 'choice':
            return (await createChoice(courseId, sectionId, input.body)).activity.id
          case 'attendance':
            return (await createAttendance(courseId, sectionId, input.body)).activity.id
          case 'feedback':
            return (await createFeedback(courseId, sectionId, input.body)).activity.id
          case 'glossary':
            return (await createGlossary(courseId, sectionId, input.body)).activity.id
          case 'sticky_notes':
            return (await createStickyNotes(courseId, sectionId, input.body)).activity.id
          case 'wiki':
            return (await createWiki(courseId, sectionId, input.body)).activity.id
          case 'lesson':
            return (await createLesson(courseId, sectionId, input.body)).activity.id
          case 'workshop':
            return (await createWorkshop(courseId, sectionId, input.body)).activity.id
          case 'database':
            return (await createDatabase(courseId, sectionId, input.body)).activity.id
          case 'imscp':
            return (await createImscp(courseId, sectionId, input.body)).activity.id
          case 'scorm':
            return (await createScorm(courseId, sectionId, input.body)).activity.id
          case 'h5p':
            return (await createH5p(courseId, sectionId, input.body)).activity.id
          case 'json':
            return (await api.createActivity(courseId, sectionId, input.body)).id
        }
      },
      onSuccess: () =>
        Promise.all([
          refreshList(),
          client.invalidateQueries({ queryKey: gradebookKeys.course(courseId) }),
        ]),
    }),
    update: useMutation({
      mutationFn: async (change: ActivityChange): Promise<void> => {
        if (change.type === 'assignment') {
          await api.updateAssignment(change.id, change.body)
        } else if (change.type === 'forum') {
          await updateForum(change.id, change.body)
        } else if (change.type === 'choice') {
          await updateChoice(change.id, change.body)
        } else if (change.type === 'attendance') {
          await updateAttendance(change.id, change.body)
        } else if (change.type === 'feedback') {
          await updateFeedback(change.id, change.body)
        } else if (change.type === 'glossary') {
          await updateGlossary(change.id, change.body)
        } else if (change.type === 'sticky_notes') {
          await updateStickyNotes(change.id, change.body)
        } else if (change.type === 'wiki') {
          await updateWiki(change.id, change.body)
        } else if (change.type === 'lesson') {
          await updateLesson(change.id, change.body)
        } else if (change.type === 'workshop') {
          await updateWorkshop(change.id, change.body)
        } else if (change.type === 'database') {
          await updateDatabase(change.id, change.body)
        } else if (change.type === 'imscp') {
          await updateImscp(change.id, change.body)
        } else if (change.type === 'scorm') {
          await updateScorm(change.id, change.body)
        } else if (change.type === 'h5p') {
          await updateH5p(change.id, change.body)
        } else {
          await api.updateActivity(change.id, change.body)
        }
      },
      onSuccess: (_, change) =>
        Promise.all([
          refreshList(),
          client.invalidateQueries({ queryKey: gradebookKeys.course(courseId) }),
          client.invalidateQueries({ queryKey: activityKeys.detail(change.id) }),
          client.invalidateQueries({ queryKey: activityKeys.assignment(change.id) }),
          client.invalidateQueries({ queryKey: forumKeys.detail(change.id) }),
          client.invalidateQueries({ queryKey: choiceKeys.detail(change.id) }),
          client.invalidateQueries({ queryKey: attendanceKeys.detail(change.id) }),
          client.invalidateQueries({ queryKey: attendanceKeys.sessions(change.id) }),
          client.invalidateQueries({ queryKey: feedbackKeys.activity(change.id) }),
          client.invalidateQueries({ queryKey: glossaryKeys.activity(change.id) }),
          client.invalidateQueries({ queryKey: stickyNotesKeys.activity(change.id) }),
          client.invalidateQueries({ queryKey: wikiKeys.activity(change.id) }),
          client.invalidateQueries({ queryKey: lessonKeys.activity(change.id) }),
          client.invalidateQueries({ queryKey: workshopKeys.activity(change.id) }),
          client.invalidateQueries({ queryKey: databaseKeys.activity(change.id) }),
          client.invalidateQueries({ queryKey: imscpKeys.activity(change.id) }),
          client.invalidateQueries({ queryKey: scormKeys.activity(change.id) }),
          client.invalidateQueries({ queryKey: h5pKeys.activity(change.id) }),
        ]),
    }),
    // The deleted activity's own queries are left alone: they would answer 404.
    remove: useMutation({
      mutationFn: api.deleteActivity,
      onSuccess: () =>
        Promise.all([
          refreshList(),
          client.invalidateQueries({ queryKey: gradebookKeys.course(courseId) }),
        ]),
    }),
    reorder: useMutation({
      mutationFn: ({ sectionId, ordered }: { sectionId: string; ordered: readonly Activity[] }) =>
        api.reorderActivities(courseId, sectionId, {
          activity_ids: ordered.map((activity) => activity.id),
        }),
      // Show the new order at once; the refetch below restores it on failure.
      onMutate: async ({ ordered }) => {
        await client.cancelQueries({ queryKey: listKey })
        const positions = new Map(ordered.map((activity, position) => [activity.id, position]))
        client.setQueriesData<ActivityList>({ queryKey: listKey }, (list) =>
          list === undefined
            ? list
            : {
                items: list.items.map((activity) => ({
                  ...activity,
                  position: positions.get(activity.id) ?? activity.position,
                })),
              },
        )
      },
      onSettled: refreshList,
    }),
  }
}

export function useFolderFilesQuery(
  activityId: string,
  initialFiles?: readonly FolderFile[],
  enabled = true,
) {
  const viewer = useViewerId()
  return useQuery({
    queryKey: [...activityKeys.folderFiles(activityId), viewer],
    queryFn: ({ signal }) => api.listFolderFiles(activityId, signal),
    enabled: enabled && viewer !== null,
    initialData:
      initialFiles !== undefined ? { items: [...initialFiles] } : undefined,
    // Refresh short-lived signed download URLs before they expire.
    refetchInterval: (query) =>
      (query.state.data?.items.length ?? 0) > 0 ? DOWNLOAD_REFRESH_MS : false,
    refetchOnWindowFocus: 'always',
    retry: false,
  })
}

export function useFolderFileMutations(activityId: string) {
  const client = useQueryClient()
  const filesKey = activityKeys.folderFiles(activityId)
  const refresh = () =>
    Promise.all([
      client.invalidateQueries({ queryKey: filesKey }),
      client.invalidateQueries({ queryKey: activityKeys.detail(activityId) }),
    ])

  return {
    upload: useMutation({
      mutationFn: (files: readonly File[]) => api.uploadFolderFiles(activityId, files),
      onSuccess: refresh,
    }),
    remove: useMutation({
      mutationFn: (fileId: string) => api.deleteFolderFile(activityId, fileId),
      onSuccess: refresh,
    }),
    reorder: useMutation({
      mutationFn: (ordered: readonly FolderFile[]) =>
        api.reorderFolderFiles(activityId, { file_ids: ordered.map((file) => file.id) }),
      onMutate: async (ordered) => {
        await client.cancelQueries({ queryKey: filesKey })
        const nextItems = ordered.map((file, position) => ({ ...file, position }))
        client.setQueriesData<FolderFileList>({ queryKey: filesKey }, () => ({
          items: nextItems,
        }))
      },
      onSettled: refresh,
    }),
  }
}

export function useBookChaptersQuery(
  activityId: string,
  initialChapters?: readonly BookChapter[],
  enabled = true,
) {
  const viewer = useViewerId()
  return useQuery({
    queryKey: [...activityKeys.bookChapters(activityId), viewer],
    queryFn: ({ signal }) => api.listBookChapters(activityId, signal),
    enabled: enabled && viewer !== null,
    initialData:
      initialChapters !== undefined ? { items: [...initialChapters] } : undefined,
    refetchOnWindowFocus: 'always',
    retry: false,
  })
}

export function useBookChapterMutations(activityId: string) {
  const client = useQueryClient()
  const chaptersKey = activityKeys.bookChapters(activityId)
  const refresh = () =>
    Promise.all([
      client.invalidateQueries({ queryKey: chaptersKey }),
      client.invalidateQueries({ queryKey: activityKeys.detail(activityId) }),
    ])

  return {
    create: useMutation({
      mutationFn: (body: CreateBookChapterRequest) => api.createBookChapter(activityId, body),
      onSuccess: refresh,
    }),
    update: useMutation({
      mutationFn: ({
        chapterId,
        body,
      }: {
        readonly chapterId: string
        readonly body: UpdateBookChapterRequest
      }) => api.updateBookChapter(activityId, chapterId, body),
      onSuccess: refresh,
    }),
    remove: useMutation({
      mutationFn: (chapterId: string) => api.deleteBookChapter(activityId, chapterId),
      onSuccess: refresh,
    }),
    reorder: useMutation({
      mutationFn: (ordered: readonly BookChapter[]) =>
        api.reorderBookChapters(activityId, {
          chapter_ids: ordered.map((chapter) => chapter.id),
        }),
      onMutate: async (ordered) => {
        await client.cancelQueries({ queryKey: chaptersKey })
        const nextItems = ordered.map((chapter, position) => ({ ...chapter, position }))
        client.setQueriesData<BookChapterList>({ queryKey: chaptersKey }, () => ({
          items: nextItems,
        }))
      },
      onSettled: refresh,
    }),
  }
}
