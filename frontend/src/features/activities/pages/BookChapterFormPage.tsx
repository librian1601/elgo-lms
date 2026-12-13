import { useCallback, useState } from 'react'
import { Navigate, useParams } from 'react-router'
import { RichTextEditor } from '../../../components/editor/RichTextEditor.tsx'
import type { FormPageCrumb } from '../../../components/layout/FormPageLayout.tsx'
import { Checkbox, Input } from '../../../components/ui/index.ts'
import { useI18n } from '../../../core/i18n/index.ts'
import { FormPage } from '../../courses/components/FormPage.tsx'
import { FormPageUnavailable } from '../../courses/components/FormPageUnavailable.tsx'
import { hasChanges } from '../../courses/utils/changes.ts'
import { courseCrumb } from '../../courses/utils/routes.ts'
import { uploadCourseMedia } from '../api.ts'
import { useActivityManagedCourse } from '../hooks/useActivityFormAccess.ts'
import {
  useActivityQuery,
  useBookChapterMutations,
  useBookChaptersQuery,
} from '../hooks/useActivityQueries.ts'
import type { ActivityDetail, BookChapter } from '../types.ts'
import {
  activityRoute,
  bookChapterRoute,
  editBookChapterRoute,
  invalidField,
  newBookChapterRoute,
} from '../utils/format.ts'

interface ChapterDraft {
  readonly title: string
  readonly contentHtml: string
  readonly isSubchapter: boolean
  readonly isVisible: boolean
}

const EMPTY_CHAPTER_DRAFT: ChapterDraft = {
  title: '',
  contentHtml: '',
  isSubchapter: false,
  isVisible: true,
}

function draftFromChapter(chapter: BookChapter): ChapterDraft {
  return {
    title: chapter.title,
    contentHtml: chapter.content_html,
    isSubchapter: chapter.is_subchapter,
    isVisible: !chapter.hidden,
  }
}

interface ChapterFormBodyProps {
  readonly book: ActivityDetail
  readonly courseMaxUploadBytes: number
  readonly existingChapter?: BookChapter
  readonly initial: ChapterDraft
  readonly breadcrumbs: readonly FormPageCrumb[]
}

function ChapterFormBody({
  book,
  courseMaxUploadBytes,
  existingChapter,
  initial,
  breadcrumbs,
}: ChapterFormBodyProps) {
  const { t } = useI18n()
  const { create, update } = useBookChapterMutations(book.id)
  const [draft, setDraft] = useState<ChapterDraft>(initial)
  const isEditing = existingChapter !== undefined

  const handleImageUpload = useCallback(
    async (file: File): Promise<{ readonly url: string }> => {
      const uploaded = await uploadCourseMedia(book.course_id, file)
      return { url: uploaded.url }
    },
    [book.course_id],
  )

  const submit = async (): Promise<string> => {
    const trimmedTitle = draft.title.trim()
    if (trimmedTitle === '') {
      throw invalidField('title', t('activity.book.chapterTitleRequired'))
    }

    if (isEditing) {
      const updated = await update.mutateAsync({
        chapterId: existingChapter.id,
        body: {
          title: trimmedTitle,
          content_html: draft.contentHtml,
          is_subchapter: draft.isSubchapter,
          hidden: !draft.isVisible,
        },
      })
      return bookChapterRoute(book, updated.id)
    }

    const created = await create.mutateAsync({
      title: trimmedTitle,
      content_html: draft.contentHtml,
      is_subchapter: draft.isSubchapter,
      hidden: !draft.isVisible,
    })
    return bookChapterRoute(book, created.id)
  }

  return (
    <FormPage
      title={
        isEditing
          ? t('activity.book.chapterFormEditTitle')
          : t('activity.book.chapterFormCreateTitle')
      }
      description={t('activity.book.chapterFormDesc', { book: book.title })}
      breadcrumbs={breadcrumbs}
      fallbackPath={
        isEditing ? bookChapterRoute(book, existingChapter.id) : activityRoute(book)
      }
      width="wide"
      isDirty={hasChanges(draft, initial)}
      submitLabel={
        isEditing ? t('common.saveChanges') : t('activity.book.chapterSubmitCreate')
      }
      errorByStatus={{ 403: t('activity.book.chapterForbidden') }}
      onSubmit={submit}
    >
      {(errors) => (
        <div className="space-y-5">
          <Input
            label={t('activity.book.chapterTitleLabel')}
            name="title"
            value={draft.title}
            onChange={(event) =>
              setDraft((current) => ({ ...current, title: event.target.value }))
            }
            error={errors['title']}
            maxLength={200}
            autoComplete="off"
            required
          />

          <Checkbox
            label={t('activity.book.chapterSubchapterLabel')}
            hint={t('activity.book.chapterSubchapterHint')}
            checked={draft.isSubchapter}
            onChange={(event) =>
              setDraft((current) => ({ ...current, isSubchapter: event.target.checked }))
            }
          />

          <RichTextEditor
            label={t('activity.book.chapterContentLabel')}
            value={draft.contentHtml}
            onChange={(contentHtml) =>
              setDraft((current) => ({ ...current, contentHtml }))
            }
            placeholder={t('activity.book.chapterContentPlaceholder')}
            error={errors['content_html']}
            onImageUpload={handleImageUpload}
            imageMaxBytes={courseMaxUploadBytes}
          />

          <Checkbox
            label={t('activity.book.chapterVisibleLabel')}
            hint={t('activity.book.chapterVisibleHint')}
            checked={draft.isVisible}
            onChange={(event) =>
              setDraft((current) => ({ ...current, isVisible: event.target.checked }))
            }
          />
        </div>
      )}
    </FormPage>
  )
}

interface ChapterEditLoaderProps {
  readonly book: ActivityDetail
  readonly chapterId: string
  readonly courseMaxUploadBytes: number
  readonly breadcrumbs: readonly FormPageCrumb[]
}

function ChapterEditLoader({
  book,
  chapterId,
  courseMaxUploadBytes,
  breadcrumbs,
}: ChapterEditLoaderProps) {
  const { t } = useI18n()
  const chaptersQuery = useBookChaptersQuery(book.id, book.book_chapters)
  const [loaded, setLoaded] = useState<BookChapter | null>(null)

  if (loaded === null && chaptersQuery.isFetchedAfterMount && !chaptersQuery.isError) {
    const match = chaptersQuery.data?.items.find((item) => item.id === chapterId)
    if (match !== undefined) {
      setLoaded(match)
    }
  }

  if (loaded !== null) {
    return (
      <ChapterFormBody
        key={loaded.id}
        book={book}
        courseMaxUploadBytes={courseMaxUploadBytes}
        existingChapter={loaded}
        initial={draftFromChapter(loaded)}
        breadcrumbs={breadcrumbs}
      />
    )
  }

  const missingAfterFetch = chaptersQuery.isFetchedAfterMount && !chaptersQuery.isError
  return (
    <FormPageUnavailable
      title={t('activity.book.chapterFormEditTitle')}
      breadcrumbs={breadcrumbs}
      fallbackPath={activityRoute(book)}
      width="wide"
      error={chaptersQuery.isError ? chaptersQuery.error : undefined}
      onRetry={() => void chaptersQuery.refetch()}
      loadingLabel={t('activity.book.loading')}
      message={
        missingAfterFetch
          ? {
              title: t('activity.book.chapterNotFoundTitle'),
              body: t('activity.book.chapterNotFoundBody'),
            }
          : undefined
      }
      notFound={{
        title: t('activity.book.chapterNotFoundTitle'),
        body: t('activity.book.chapterNotFoundBody'),
      }}
    />
  )
}

/**
 * Full-page create & edit form for Book chapters with `useBlocker` unsaved
 * changes protection and `<RichTextEditor/>` (with inline course media upload).
 */
export function BookChapterFormPage() {
  const { t } = useI18n()
  const { courseId = '', activityId = '', chapterId } = useParams()
  const isEditing = chapterId !== undefined && chapterId !== ''
  const title = isEditing
    ? t('activity.book.chapterFormEditTitle')
    : t('activity.book.chapterFormCreateTitle')
  const fallbackPath = activityRoute({ course_id: courseId, id: activityId })

  const activityQuery = useActivityQuery(activityId)
  const access = useActivityManagedCourse(courseId)
  const activity = activityQuery.data

  if (activity === undefined) {
    return (
      <FormPageUnavailable
        title={title}
        breadcrumbs={[{ label: title }]}
        fallbackPath={fallbackPath}
        width="wide"
        error={activityQuery.isError ? activityQuery.error : undefined}
        onRetry={() => void activityQuery.refetch()}
        loadingLabel={t('common.loadingActivity')}
        notFound={{ title: t('activity.notFoundTitle'), body: t('activity.notFoundBody') }}
      />
    )
  }

  if (activity.course_id !== courseId) {
    return (
      <Navigate
        to={
          isEditing
            ? editBookChapterRoute(activity.course_id, activity.id, chapterId)
            : newBookChapterRoute(activity.course_id, activity.id)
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

  if (activity.kind !== 'book') {
    return (
      <FormPageUnavailable
        title={title}
        breadcrumbs={breadcrumbs}
        fallbackPath={activityRoute(activity)}
        width="wide"
        message={{
          title: t('activity.notFoundTitle'),
          body: t('activity.notFoundBody'),
        }}
      />
    )
  }

  if (isEditing) {
    return (
      <ChapterEditLoader
        key={`${activity.id}:${chapterId}`}
        book={activity}
        chapterId={chapterId}
        courseMaxUploadBytes={access.course.max_upload_bytes}
        breadcrumbs={breadcrumbs}
      />
    )
  }

  return (
    <ChapterFormBody
      key={`${activity.id}:new`}
      book={activity}
      courseMaxUploadBytes={access.course.max_upload_bytes}
      initial={EMPTY_CHAPTER_DRAFT}
      breadcrumbs={breadcrumbs}
    />
  )
}
