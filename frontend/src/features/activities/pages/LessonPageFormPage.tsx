import { useCallback, useRef, useState } from 'react'
import { Navigate, useParams } from 'react-router'
import { RichTextEditor } from '../../../components/editor/RichTextEditor.tsx'
import type { FormPageCrumb } from '../../../components/layout/FormPageLayout.tsx'
import { Input, RadioGroup } from '../../../components/ui/index.ts'
import { useI18n } from '../../../core/i18n/index.ts'
import { FormPage } from '../../courses/components/FormPage.tsx'
import { FormPageUnavailable } from '../../courses/components/FormPageUnavailable.tsx'
import { hasChanges } from '../../courses/utils/changes.ts'
import { courseCrumb } from '../../courses/utils/routes.ts'
import { uploadCourseMedia } from '../api.ts'
import { LessonBranchesField } from '../components/LessonBranchesField.tsx'
import { LessonNotice } from '../components/LessonNotice.tsx'
import { useActivityManagedCourse } from '../hooks/useActivityFormAccess.ts'
import {
  draftFromPage,
  emptyPageDraft,
  initialBranches,
  MAX_PAGE_TITLE,
  PAGE_TYPES,
  parsePageDraft,
} from '../lesson/guards.ts'
import type { PageDraftProblem } from '../lesson/guards.ts'
import type {
  LessonBranchDraft,
  LessonPage,
  LessonPageDraft,
  LessonPageType,
} from '../lesson/types.ts'
import {
  useLessonPageMutations,
  useLessonPagesQuery,
  useLessonQuery,
} from '../lesson/useLessonQueries.ts'
import type { Activity } from '../types.ts'
import {
  activityRoute,
  editLessonPageRoute,
  invalidField,
  newLessonPageRoute,
} from '../utils/format.ts'

interface PageFormProps {
  readonly activity: Activity
  /** The page being edited; absent for a new one. */
  readonly page?: LessonPage
  /** Every page of the lesson, as targets of the jumps. */
  readonly pages: readonly LessonPage[]
  readonly maxUploadBytes?: number
  readonly breadcrumbs: readonly FormPageCrumb[]
}

function PageForm({ activity, page, pages, maxUploadBytes, breadcrumbs }: PageFormProps) {
  const { t } = useI18n()
  const { create, update } = useLessonPageMutations(activity.id)
  const [initial] = useState<LessonPageDraft>(() =>
    page === undefined ? emptyPageDraft() : draftFromPage(page),
  )
  const [draft, setDraft] = useState(initial)
  // What was written for a type comes back when the type is chosen again.
  const writtenRef = useRef(new Map<LessonPageType, readonly LessonBranchDraft[]>())
  const editing = page !== undefined
  const answered = page !== undefined && page.answer_count > 0
  const change = (changes: Partial<LessonPageDraft>) =>
    setDraft((current) => ({ ...current, ...changes }))

  const changeType = (type: LessonPageType) => {
    writtenRef.current.set(draft.type, draft.branches)
    change({
      type,
      branches:
        writtenRef.current.get(type) ??
        initialBranches(type, {
          true: t('activity.lesson.trueDefault'),
          false: t('activity.lesson.falseDefault'),
        }),
    })
  }

  const handleImageUpload = useCallback(
    async (file: File): Promise<{ readonly url: string }> => {
      const uploaded = await uploadCourseMedia(activity.course_id, file)
      return { url: uploaded.url }
    },
    [activity.course_id],
  )

  const problemMessage = (problem: PageDraftProblem): string => {
    switch (problem.kind) {
      case 'title_required':
        return t('activity.lesson.pageTitleRequired')
      case 'label_required':
        return t('activity.lesson.errLabelRequired', { number: problem.number })
      case 'answer_required':
        return t('activity.lesson.errAnswerRequired', { number: problem.number })
      case 'invalid_score':
        return t('activity.lesson.errScore')
      case 'target_required':
        return t('activity.lesson.errTargetRequired')
      case 'min_choices':
        return t('activity.lesson.errMinChoices')
      case 'no_answers':
        return t('activity.lesson.errNoAnswers')
      case 'no_correct':
        return t('activity.lesson.errNoCorrect')
      case 'one_correct':
        return t('activity.lesson.errOneCorrect')
      case 'duplicate_answer':
        return t('activity.lesson.errDuplicateAnswer')
    }
  }

  const submit = async (): Promise<string> => {
    const parsed = parsePageDraft(draft)
    if (!parsed.ok) {
      throw invalidField(parsed.problem.field, problemMessage(parsed.problem))
    }
    if (page !== undefined) {
      await update.mutateAsync({ pageId: page.id, body: parsed.input })
    } else {
      await create.mutateAsync(parsed.input)
    }
    return activityRoute(activity)
  }

  return (
    <FormPage
      title={editing ? t('activity.lesson.pageEditTitle') : t('activity.lesson.pageCreateTitle')}
      description={t('activity.lesson.pageFormDesc', { activity: activity.title })}
      breadcrumbs={breadcrumbs}
      fallbackPath={activityRoute(activity)}
      width="wide"
      isDirty={hasChanges(draft, initial)}
      submitLabel={editing ? t('common.saveChanges') : t('activity.lesson.addPage')}
      errorByStatus={{
        403: t('activity.lesson.pageForbidden'),
        404: t('activity.lesson.pageNotFoundBody'),
      }}
      errorByCode={{
        lesson_page_has_answers: t('activity.lesson.errKindLocked'),
        lesson_too_many_pages: t('activity.lesson.errTooManyPages'),
      }}
      onSubmit={submit}
    >
      {(errors) => (
        <>
          {answered ? (
            <LessonNotice
              tone="neutral"
              title={t('activity.lesson.kindFixed', {
                type: t(`activity.lesson.type_${draft.type}`),
              })}
            >
              <p>{t('activity.lesson.answersLockNotice')}</p>
            </LessonNotice>
          ) : (
            <RadioGroup
              legend={t('activity.lesson.typeLegend')}
              name="page_type"
              value={draft.type}
              options={PAGE_TYPES.map((type) => ({
                value: type,
                label: t(`activity.lesson.type_${type}`),
                hint: t(`activity.lesson.typeHint_${type}`),
              }))}
              onChange={changeType}
            />
          )}

          <Input
            label={t('activity.lesson.pageTitleLabel')}
            name="title"
            value={draft.title}
            onChange={(event) => change({ title: event.target.value })}
            placeholder={t('activity.lesson.pageTitlePlaceholder')}
            error={errors['title']}
            maxLength={MAX_PAGE_TITLE}
            autoComplete="off"
            required
          />

          <RichTextEditor
            label={
              draft.type === 'content'
                ? t('activity.lesson.bodyLabel')
                : t('activity.lesson.questionBodyLabel')
            }
            value={draft.bodyHtml}
            onChange={(bodyHtml) => change({ bodyHtml })}
            placeholder={t('activity.lesson.bodyPlaceholder')}
            error={errors['body_html']}
            onImageUpload={handleImageUpload}
            imageMaxBytes={maxUploadBytes}
          />

          <LessonBranchesField
            key={draft.type}
            type={draft.type}
            branches={draft.branches}
            pages={pages}
            errors={errors}
            onChange={(branches) => change({ branches })}
          />
        </>
      )}
    </FormPage>
  )
}

function PageFormLoader({
  courseId,
  activityId,
  pageId,
}: {
  readonly courseId: string
  readonly activityId: string
  readonly pageId: string | undefined
}) {
  const { t } = useI18n()
  const editing = pageId !== undefined
  const title = editing
    ? t('activity.lesson.pageEditTitle')
    : t('activity.lesson.pageCreateTitle')
  const fallbackPath = activityRoute({ course_id: courseId, id: activityId })

  const lessonQuery = useLessonQuery(activityId)
  const access = useActivityManagedCourse(courseId)
  const allowed = access.unavailable === undefined
  const pagesQuery = useLessonPagesQuery(allowed ? activityId : '')
  // Taken once, from a read made now: later refetches leave the open form alone.
  const [loaded, setLoaded] = useState<readonly LessonPage[] | null>(null)
  if (loaded === null && pagesQuery.data !== undefined && pagesQuery.isFetchedAfterMount) {
    if (!pagesQuery.isError) {
      setLoaded(pagesQuery.data.items)
    }
  }

  const lesson = lessonQuery.data
  if (lesson === undefined) {
    return (
      <FormPageUnavailable
        title={title}
        breadcrumbs={[{ label: title }]}
        fallbackPath={fallbackPath}
        width="wide"
        error={lessonQuery.isError ? lessonQuery.error : undefined}
        onRetry={() => void lessonQuery.refetch()}
        loadingLabel={t('activity.lesson.loading')}
        notFound={{ title: t('activity.notFoundTitle'), body: t('activity.notFoundBody') }}
      />
    )
  }

  const { activity } = lesson
  if (activity.course_id !== courseId) {
    return (
      <Navigate
        to={
          editing
            ? editLessonPageRoute(activity.course_id, activity.id, pageId)
            : newLessonPageRoute(activity.course_id, activity.id)
        }
        replace
      />
    )
  }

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

  const breadcrumbs: readonly FormPageCrumb[] = [
    courseCrumb(access.course),
    { label: activity.title, to: activityRoute(activity) },
    { label: title },
  ]
  const page = loaded?.find((item) => item.id === pageId)

  if (loaded === null || (editing && page === undefined)) {
    return (
      <FormPageUnavailable
        title={title}
        breadcrumbs={breadcrumbs}
        fallbackPath={fallbackPath}
        width="wide"
        error={pagesQuery.isError ? pagesQuery.error : undefined}
        onRetry={() => void pagesQuery.refetch()}
        loadingLabel={t('activity.lesson.pagesLoading')}
        message={
          loaded !== null
            ? {
                title: t('activity.lesson.pageNotFoundTitle'),
                body: t('activity.lesson.pageNotFoundBody'),
              }
            : undefined
        }
      />
    )
  }

  return (
    <PageForm
      activity={activity}
      page={page}
      pages={loaded}
      maxUploadBytes={access.course.max_upload_bytes}
      breadcrumbs={breadcrumbs}
    />
  )
}

/** Dedicated full-page form to add or edit one page of a lesson and its branches. */
export function LessonPageFormPage() {
  const { courseId = '', activityId = '', pageId } = useParams()
  // Keyed so that a draft never carries over between pages.
  return (
    <PageFormLoader
      key={`${activityId}:${pageId ?? 'new'}`}
      courseId={courseId}
      activityId={activityId}
      pageId={pageId}
    />
  )
}
