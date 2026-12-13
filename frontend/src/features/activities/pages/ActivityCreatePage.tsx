import { useQueryClient } from '@tanstack/react-query'
import { useMemo, useRef, useState } from 'react'
import { useParams, useSearchParams } from 'react-router'
import type { FormPageCrumb } from '../../../components/layout/FormPageLayout.tsx'
import { RadioGroup } from '../../../components/ui/index.ts'
import type { RadioOption } from '../../../components/ui/index.ts'
import { useI18n } from '../../../core/i18n/index.ts'
import { FormPage } from '../../courses/components/FormPage.tsx'
import { FormPageUnavailable } from '../../courses/components/FormPageUnavailable.tsx'
import type { Section } from '../../courses/types.ts'
import { hasChanges } from '../../courses/utils/changes.ts'
import { courseCrumb, courseRoute } from '../../courses/utils/routes.ts'
import { uploadFolderFiles } from '../api.ts'
import { FRONTEND_MODULE_REGISTRY, isActivityModuleKey } from '../chooser/chooserLogic.ts'
import type { ActivityModuleKey } from '../chooser/chooserLogic.ts'
import { ActivityFields } from '../components/ActivityFields.tsx'
import { useActivityManagedCourse } from '../hooks/useActivityFormAccess.ts'
import { activityKeys, useActivityMutations } from '../hooks/useActivityQueries.ts'
import { EMPTY_DRAFT, toNewActivity } from '../utils/draft.ts'
import type { ActivityDraft, DraftType } from '../utils/draft.ts'
import {
  effectiveFolderPerFileLimit,
  MAX_FOLDER_UPLOAD_BATCH,
  validateFolderUploadBatch,
} from '../utils/folderFiles.ts'
import { activityRoute, formatBytes, invalidField } from '../utils/format.ts'

interface ActivityCreateFormProps {
  readonly courseId: string
  readonly courseMaxUploadBytes: number
  readonly section: Section
  readonly initialType: ActivityModuleKey | null
  readonly title: string
  readonly breadcrumbs: readonly FormPageCrumb[]
}

function ActivityCreateForm({
  courseId,
  courseMaxUploadBytes,
  section,
  initialType,
  title,
  breadcrumbs,
}: ActivityCreateFormProps) {
  const { t, locale } = useI18n()
  const queryClient = useQueryClient()
  const { create } = useActivityMutations(courseId)
  const createdFolderIdRef = useRef<string | null>(null)
  const initialDraft = useMemo<ActivityDraft>(
    () => ({ ...EMPTY_DRAFT, type: initialType ?? EMPTY_DRAFT.type }),
    [initialType],
  )
  const [draft, setDraft] = useState<ActivityDraft>(initialDraft)
  const change = (changes: Partial<ActivityDraft>) =>
    setDraft((current) => ({ ...current, ...changes }))

  const typeOptions: readonly RadioOption<DraftType>[] = [
    {
      value: 'file',
      label: t('activity.create.optFileLabel'),
      hint: t('activity.create.optFileHint'),
    },
    {
      value: 'url',
      label: t('activity.create.optUrlLabel'),
      hint: t('activity.create.optUrlHint'),
    },
    {
      value: 'page',
      label: t('activity.create.optPageLabel'),
      hint: t('activity.create.optPageHint'),
    },
    {
      value: 'text_media',
      label: t('activity.create.optTextMediaLabel'),
      hint: t('activity.create.optTextMediaHint'),
    },
    {
      value: 'folder',
      label: t('activity.create.optFolderLabel'),
      hint: t('activity.create.optFolderHint'),
    },
    {
      value: 'book',
      label: t('activity.create.optBookLabel'),
      hint: t('activity.create.optBookHint'),
    },
    {
      value: 'assignment',
      label: t('activity.create.optAssignmentLabel'),
      hint: t('activity.create.optAssignmentHint'),
    },
    {
      value: 'quiz',
      label: t('activity.create.optQuizLabel'),
      hint: t('activity.create.optQuizHint'),
    },
    {
      value: 'forum',
      label: t('activity.create.optForumLabel'),
      hint: t('activity.create.optForumHint'),
    },
    {
      value: 'choice',
      label: t('activity.create.optChoiceLabel'),
      hint: t('activity.create.optChoiceHint'),
    },
    {
      value: 'attendance',
      label: t('activity.create.optAttendanceLabel'),
      hint: t('activity.create.optAttendanceHint'),
    },
  ]

  const submitLabels: Readonly<Record<DraftType, string>> = {
    file: t('activity.create.submitFile'),
    url: t('activity.create.submitUrl'),
    page: t('activity.create.submitPage'),
    text_media: t('activity.create.submitTextMedia'),
    folder: t('activity.create.submitFolder'),
    book: t('activity.create.submitBook'),
    assignment: t('activity.create.submitAssignment'),
    quiz: t('activity.create.submitQuiz'),
    forum: t('activity.create.submitForum'),
    choice: t('activity.create.submitChoice'),
    attendance: t('activity.create.submitAttendance'),
  }

  const submit = async (): Promise<string> => {
    if (draft.type === 'folder' && draft.folderFiles.length > 0) {
      const perFileLimit = effectiveFolderPerFileLimit(courseMaxUploadBytes)
      const problem = validateFolderUploadBatch(draft.folderFiles, {
        existingCount: 0,
        existingBytes: 0,
        perFileLimitBytes: perFileLimit,
      })
      if (problem !== null) {
        const message =
          problem.kind === 'batch_limit'
            ? t('activity.folder.errBatchLimit', { max: problem.max })
            : problem.kind === 'max_files'
              ? t('activity.folder.errMaxFiles', { max: problem.max })
              : problem.kind === 'empty_file'
                ? t('activity.folder.errEmptyFile', { name: problem.name })
                : problem.kind === 'too_large'
                  ? t('activity.folder.errTooLarge', {
                      name: problem.name,
                      limit: formatBytes(problem.limit, locale),
                    })
                  : t('activity.folder.errMaxTotal', {
                      limit: formatBytes(problem.limit, locale),
                    })
        throw invalidField('file', message)
      }
    }

    let id = draft.type === 'folder' ? createdFolderIdRef.current : null
    if (id === null) {
      id = await create.mutateAsync({
        sectionId: section.id,
        input: toNewActivity(draft, locale, courseMaxUploadBytes),
      })
      if (draft.type === 'folder') {
        createdFolderIdRef.current = id
      }
    }

    if (draft.type === 'folder' && draft.folderFiles.length > 0) {
      // Upload staged files in server-capped batches so large multi-file drops work seamlessly.
      for (let start = 0; start < draft.folderFiles.length; start += MAX_FOLDER_UPLOAD_BATCH) {
        await uploadFolderFiles(id, draft.folderFiles.slice(start, start + MAX_FOLDER_UPLOAD_BATCH))
      }
      await Promise.all([
        queryClient.invalidateQueries({ queryKey: activityKeys.folderFiles(id) }),
        queryClient.invalidateQueries({ queryKey: activityKeys.detail(id) }),
      ])
    }

    // Text and media areas live inline inside the course section; return straight
    // to the workspace so the author immediately sees it in place.
    if (draft.type === 'text_media') {
      return courseRoute(courseId)
    }
    return activityRoute({ course_id: courseId, id })
  }

  const isUploading =
    draft.type === 'file' || (draft.type === 'folder' && draft.folderFiles.length > 0)

  return (
    <FormPage
      title={title}
      description={t('activity.create.desc', { section: section.title })}
      breadcrumbs={breadcrumbs}
      fallbackPath={courseRoute(courseId)}
      width="wide"
      isDirty={hasChanges(draft, initialDraft)}
      submitLabel={submitLabels[draft.type]}
      pendingLabel={isUploading ? t('activity.create.uploading') : t('common.saving')}
      errorByStatus={{ 403: t('activity.create.forbidden') }}
      onSubmit={submit}
    >
      {(errors) => (
        <>
          {initialType === null && (
            <RadioGroup
              legend={t('activity.create.legend')}
              name="type"
              value={draft.type}
              options={typeOptions}
              // The picker is remounted per type, so chosen files are cleared too.
              onChange={(type) => change({ type, file: null, folderFiles: EMPTY_DRAFT.folderFiles })}
            />
          )}
          <div className={initialType === null ? 'space-y-5 border-t border-border pt-6' : 'space-y-5'}>
            <ActivityFields
              draft={draft}
              onChange={change}
              errors={errors}
              editing={false}
              courseId={courseId}
              courseMaxUploadBytes={courseMaxUploadBytes}
            />
          </div>
        </>
      )}
    </FormPage>
  )
}

export function ActivityCreatePage() {
  const { t } = useI18n()
  const { courseId = '', sectionId = '' } = useParams()
  const [searchParams] = useSearchParams()
  const rawType = searchParams.get('type')
  const initialType: ActivityModuleKey | null = isActivityModuleKey(rawType) ? rawType : null
  const access = useActivityManagedCourse(courseId)
  const title =
    initialType !== null
      ? t('activity.create.titleForModule', {
          module: t(FRONTEND_MODULE_REGISTRY[initialType].nameKey),
        })
      : t('activity.create.title')
  const fallbackPath = courseRoute(courseId)

  // Held once found: should a refetch no longer list it, the open draft stays.
  const listed = access.course?.sections.find((candidate) => candidate.id === sectionId)
  const [held, setHeld] = useState(listed)
  if (listed !== undefined && held?.id !== listed.id) {
    setHeld(listed)
  }
  const section = held?.id === sectionId ? held : undefined

  if (access.unavailable !== undefined) {
    return (
      <FormPageUnavailable
        title={title}
        breadcrumbs={[{ label: title }]}
        fallbackPath={fallbackPath}
        width="wide"
        {...access.unavailable}
      />
    )
  }

  const { course } = access
  const breadcrumbs: readonly FormPageCrumb[] = [courseCrumb(course), { label: title }]

  if (section === undefined) {
    return (
      <FormPageUnavailable
        title={title}
        breadcrumbs={breadcrumbs}
        fallbackPath={fallbackPath}
        width="wide"
        message={{
          title: t('course.sectionForm.notFoundTitle'),
          body: t('course.sectionForm.notFoundBody'),
        }}
      />
    )
  }

  // Keyed so that a draft never carries over between sections or chosen modules.
  return (
    <ActivityCreateForm
      key={`${course.id}:${section.id}:${initialType ?? 'any'}`}
      courseId={course.id}
      courseMaxUploadBytes={course.max_upload_bytes}
      section={section}
      initialType={initialType}
      title={title}
      breadcrumbs={breadcrumbs}
    />
  )
}
