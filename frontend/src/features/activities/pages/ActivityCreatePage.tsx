import { useQueryClient } from '@tanstack/react-query'
import { useMemo, useRef, useState } from 'react'
import { useParams, useSearchParams } from 'react-router'
import { ApiError } from '../../../api/types.ts'
import type { FormPageCrumb } from '../../../components/layout/FormPageLayout.tsx'
import { RadioGroup } from '../../../components/ui/index.ts'
import type { RadioOption } from '../../../components/ui/index.ts'
import { useI18n } from '../../../core/i18n/index.ts'
import { CompletionRuleFields } from '../../completion/components/CompletionRuleFields.tsx'
import { useCompletionMutations } from '../../completion/hooks/useCompletionQueries.ts'
import {
  EMPTY_COMPLETION_DRAFT,
  hasCompletionDraftChanges,
  toCompletionRuleRequest,
  validateCompletionDraft,
} from '../../completion/utils/completionLogic.ts'
import type { CompletionFormDraft } from '../../completion/utils/completionLogic.ts'
import { FormPage } from '../../courses/components/FormPage.tsx'
import { FormPageUnavailable } from '../../courses/components/FormPageUnavailable.tsx'
import type { Section } from '../../courses/types.ts'
import { hasChanges } from '../../courses/utils/changes.ts'
import { courseCrumb, courseRoute } from '../../courses/utils/routes.ts'
import { uploadFolderFiles } from '../api.ts'
import { FRONTEND_MODULE_REGISTRY, isActivityModuleKey } from '../chooser/chooserLogic.ts'
import type { ActivityModuleKey } from '../chooser/chooserLogic.ts'
import { ActivityFields } from '../components/ActivityFields.tsx'
import { explainPackageError } from '../imscp/packageError.ts'
import { useActivityManagedCourse } from '../hooks/useActivityFormAccess.ts'
import {
  activityKeys,
  useActivityMutations,
  useCourseActivitiesQuery,
} from '../hooks/useActivityQueries.ts'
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
  readonly completionEnabled: boolean
  readonly section: Section
  readonly initialType: ActivityModuleKey | null
  readonly title: string
  readonly breadcrumbs: readonly FormPageCrumb[]
}

function ActivityCreateForm({
  courseId,
  courseMaxUploadBytes,
  completionEnabled,
  section,
  initialType,
  title,
  breadcrumbs,
}: ActivityCreateFormProps) {
  const { t, locale } = useI18n()
  const queryClient = useQueryClient()
  const { create } = useActivityMutations(courseId)
  const { setRule, setPrerequisites } = useCompletionMutations(courseId)
  const courseActivities = useCourseActivitiesQuery(courseId).data?.items ?? []
  const createdActivityIdRef = useRef<string | null>(null)
  const initialDraft = useMemo<ActivityDraft>(
    () => ({ ...EMPTY_DRAFT, type: initialType ?? EMPTY_DRAFT.type }),
    [initialType],
  )
  const [draft, setDraft] = useState<ActivityDraft>(initialDraft)
  const [completionDraft, setCompletionDraft] =
    useState<CompletionFormDraft>(EMPTY_COMPLETION_DRAFT)
  const change = (changes: Partial<ActivityDraft>) =>
    setDraft((current) => ({ ...current, ...changes }))
  const changeCompletion = (changes: Partial<CompletionFormDraft>) =>
    setCompletionDraft((current) => ({ ...current, ...changes }))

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
    {
      value: 'feedback',
      label: t('activity.create.optFeedbackLabel'),
      hint: t('activity.create.optFeedbackHint'),
    },
    {
      value: 'glossary',
      label: t('activity.create.optGlossaryLabel'),
      hint: t('activity.create.optGlossaryHint'),
    },
    {
      value: 'sticky_notes',
      label: t('activity.create.optStickyNotesLabel'),
      hint: t('activity.create.optStickyNotesHint'),
    },
    {
      value: 'wiki',
      label: t('activity.create.optWikiLabel'),
      hint: t('activity.create.optWikiHint'),
    },
    {
      value: 'lesson',
      label: t('activity.create.optLessonLabel'),
      hint: t('activity.create.optLessonHint'),
    },
    {
      value: 'workshop',
      label: t('activity.create.optWorkshopLabel'),
      hint: t('activity.create.optWorkshopHint'),
    },
    {
      value: 'database',
      label: t('activity.create.optDatabaseLabel'),
      hint: t('activity.create.optDatabaseHint'),
    },
    {
      value: 'imscp',
      label: t('activity.create.optImscpLabel'),
      hint: t('activity.create.optImscpHint'),
    },
    {
      value: 'scorm',
      label: t('activity.create.optScormLabel'),
      hint: t('activity.create.optScormHint'),
    },
    {
      value: 'h5p',
      label: t('activity.create.optH5pLabel'),
      hint: t('activity.create.optH5pHint'),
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
    feedback: t('activity.create.submitFeedback'),
    glossary: t('activity.create.submitGlossary'),
    sticky_notes: t('activity.create.submitStickyNotes'),
    wiki: t('activity.create.submitWiki'),
    lesson: t('activity.create.submitLesson'),
    workshop: t('activity.create.submitWorkshop'),
    database: t('activity.create.submitDatabase'),
    imscp: t('activity.create.submitImscp'),
    scorm: t('activity.create.submitScorm'),
    h5p: t('activity.create.submitH5p'),
  }

  const submit = async (): Promise<string> => {
    if (completionEnabled) {
      const compErr = validateCompletionDraft(completionDraft)
      if (compErr === 'auto_condition_required') {
        throw invalidField('mode', t('completion.form.errAutoConditionRequired'))
      }
      if (compErr === 'min_grade_range') {
        throw invalidField('min_grade_percent', t('completion.form.errMinGradeRange'))
      }
    }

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

    let id = createdActivityIdRef.current
    if (id === null) {
      try {
        id = await create.mutateAsync({
          sectionId: section.id,
          input: toNewActivity(draft, locale, courseMaxUploadBytes),
        })
      } catch (err) {
        throw explainPackageError(err, t)
      }
      createdActivityIdRef.current = id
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

    if (completionEnabled && hasCompletionDraftChanges(completionDraft, EMPTY_COMPLETION_DRAFT)) {
      try {
        if (completionDraft.mode !== 'none') {
          await setRule.mutateAsync({
            activityId: id,
            request: toCompletionRuleRequest(completionDraft),
          })
        }
        if (completionDraft.prerequisiteIds.length > 0) {
          await setPrerequisites.mutateAsync({
            activityId: id,
            prerequisiteActivityIds: completionDraft.prerequisiteIds,
          })
        }
      } catch (err) {
        if (err instanceof ApiError && err.code === 'prerequisite_cycle') {
          throw invalidField('prerequisite_activity_ids', t('completion.form.errPrereqCycle'))
        }
        throw err
      }
    }

    // Text and media areas live inline inside the course section; return straight
    // to the workspace so the author immediately sees it in place.
    if (draft.type === 'text_media') {
      return courseRoute(courseId)
    }
    return activityRoute({ course_id: courseId, id })
  }

  const isUploading =
    draft.type === 'file' ||
    draft.type === 'imscp' ||
    draft.type === 'scorm' ||
    draft.type === 'h5p' ||
    (draft.type === 'folder' && draft.folderFiles.length > 0)

  return (
    <FormPage
      title={title}
      description={t('activity.create.desc', { section: section.title })}
      breadcrumbs={breadcrumbs}
      fallbackPath={courseRoute(courseId)}
      width="wide"
      isDirty={
        hasChanges(draft, initialDraft) ||
        (completionEnabled && hasCompletionDraftChanges(completionDraft, EMPTY_COMPLETION_DRAFT))
      }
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
            {completionEnabled && (
              <CompletionRuleFields
                activityKind={draft.type}
                courseActivities={courseActivities}
                value={completionDraft}
                onChange={changeCompletion}
                errors={errors}
              />
            )}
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
      completionEnabled={course.completion_enabled}
      section={section}
      initialType={initialType}
      title={title}
      breadcrumbs={breadcrumbs}
    />
  )
}
