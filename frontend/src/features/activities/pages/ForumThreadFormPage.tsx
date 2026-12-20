import { useCallback, useState } from 'react'
import { Navigate, useParams } from 'react-router'
import { RichTextEditor } from '../../../components/editor/RichTextEditor.tsx'
import type { FormPageCrumb } from '../../../components/layout/FormPageLayout.tsx'
import { Input, Select } from '../../../components/ui/index.ts'
import { useI18n } from '../../../core/i18n/index.ts'
import { FormPage } from '../../courses/components/FormPage.tsx'
import { FormPageUnavailable } from '../../courses/components/FormPageUnavailable.tsx'
import { useCourseQuery } from '../../courses/hooks/useCourseQueries.ts'
import { hasChanges } from '../../courses/utils/changes.ts'
import { courseCrumb } from '../../courses/utils/routes.ts'
import { useCourseGroupsQuery } from '../../courses/groups/hooks.ts'
import { threadGroupChoice } from '../../courses/groups/utils.ts'
import { uploadCourseMedia } from '../api.ts'
import { isRichHtmlBlank } from '../forum/threadTree.ts'
import type { Forum, ForumThread } from '../forum/types.ts'
import {
  useForumQuery,
  useForumThreadMutations,
  useForumThreadQuery,
} from '../forum/useForumQueries.ts'
import {
  activityRoute,
  editForumThreadRoute,
  forumThreadRoute,
  invalidField,
  newForumThreadRoute,
} from '../utils/format.ts'

interface ThreadDraft {
  readonly title: string
  readonly bodyHtml: string
}

const EMPTY_THREAD_DRAFT: ThreadDraft = {
  title: '',
  bodyHtml: '',
}

interface ThreadFormBodyProps {
  readonly forum: Forum
  readonly courseMaxUploadBytes?: number
  readonly existingThread?: ForumThread
  readonly initial: ThreadDraft
  readonly breadcrumbs: readonly FormPageCrumb[]
}

function ThreadFormBody({
  forum,
  courseMaxUploadBytes,
  existingThread,
  initial,
  breadcrumbs,
}: ThreadFormBodyProps) {
  const { t } = useI18n()
  const { create, update } = useForumThreadMutations(forum.activity.id)
  const [draft, setDraft] = useState<ThreadDraft>(initial)
  const isEditing = existingThread !== undefined
  // A discussion's group is chosen once, when it starts.
  const groupsQuery = useCourseGroupsQuery(forum.activity.course_id, !isEditing)
  const groupChoice = threadGroupChoice(
    groupsQuery.data?.items ?? [],
    forum.can_manage,
    groupsQuery.data?.group_mode ?? 'none',
  )
  const [pickedGroup, setPickedGroup] = useState<string | null>(null)
  const groupId = pickedGroup ?? groupChoice.defaultValue
  const offersGroups =
    !isEditing && groupsQuery.data !== undefined && groupChoice.options.some((o) => o.value !== '')

  const handleImageUpload = useCallback(
    async (file: File): Promise<{ readonly url: string }> => {
      const uploaded = await uploadCourseMedia(forum.activity.course_id, file)
      return { url: uploaded.url }
    },
    [forum.activity.course_id],
  )
  // Course media uploads require activity:manage on the server.
  const imageUploadHandler = forum.can_manage ? handleImageUpload : undefined

  const submit = async (): Promise<string> => {
    const trimmedTitle = draft.title.trim()
    if (trimmedTitle === '') {
      throw invalidField('title', t('activity.forum.threadTitleRequired'))
    }
    if (isRichHtmlBlank(draft.bodyHtml)) {
      throw invalidField('body_html', t('activity.forum.threadBodyRequired'))
    }

    if (isEditing) {
      const updated = await update.mutateAsync({
        threadId: existingThread.id,
        body: {
          title: trimmedTitle,
          body_html: draft.bodyHtml,
        },
      })
      return forumThreadRoute(forum.activity.course_id, forum.activity.id, updated.id)
    }

    const created = await create.mutateAsync({
      title: trimmedTitle,
      body_html: draft.bodyHtml,
      ...(groupId !== '' ? { group_id: groupId } : {}),
    })
    return forumThreadRoute(forum.activity.course_id, forum.activity.id, created.id)
  }

  return (
    <FormPage
      title={
        isEditing
          ? t('activity.forum.threadFormEditTitle')
          : t('activity.forum.threadFormCreateTitle')
      }
      description={t('activity.forum.threadFormDesc', { forum: forum.activity.title })}
      breadcrumbs={breadcrumbs}
      fallbackPath={
        isEditing
          ? forumThreadRoute(forum.activity.course_id, forum.activity.id, existingThread.id)
          : activityRoute(forum.activity)
      }
      width="wide"
      isDirty={hasChanges(draft, initial)}
      submitLabel={
        isEditing ? t('common.saveChanges') : t('activity.forum.threadSubmitCreate')
      }
      errorByStatus={{ 403: t('activity.forum.threadForbidden') }}
      errorByCode={{
        thread_locked: t('activity.forum.threadLockedError'),
        group_membership_required: t('groups.thread.membershipRequired'),
      }}
      onSubmit={submit}
    >
      {(errors) => (
        <div className="space-y-5">
          {!isEditing && groupChoice.blocked && (
            <p role="alert" className="text-sm text-danger">
              {t('groups.thread.membershipRequired')}
            </p>
          )}
          {offersGroups && (
            <Select
              label={t('groups.thread.groupLabel')}
              hint={
                forum.can_manage ? t('groups.thread.groupHintManager') : t('groups.thread.groupHint')
              }
              name="group_id"
              value={groupId}
              onChange={(event) => setPickedGroup(event.target.value)}
              options={groupChoice.options.map((option) => ({
                value: option.value,
                label: option.label ?? t('groups.thread.everyone'),
              }))}
              error={errors['group_id']}
            />
          )}
          <Input
            label={t('activity.forum.threadTitleLabel')}
            name="title"
            value={draft.title}
            onChange={(event) =>
              setDraft((current) => ({ ...current, title: event.target.value }))
            }
            placeholder={t('activity.forum.threadTitlePlaceholder')}
            error={errors['title']}
            maxLength={200}
            autoComplete="off"
            required
          />

          <RichTextEditor
            label={t('activity.forum.threadBodyLabel')}
            value={draft.bodyHtml}
            onChange={(bodyHtml) => setDraft((current) => ({ ...current, bodyHtml }))}
            placeholder={t('activity.forum.threadBodyPlaceholder')}
            error={errors['body_html']}
            onImageUpload={imageUploadHandler}
            imageMaxBytes={courseMaxUploadBytes}
          />
        </div>
      )}
    </FormPage>
  )
}

interface ThreadEditLoaderProps {
  readonly forum: Forum
  readonly threadId: string
  readonly courseMaxUploadBytes?: number
  readonly breadcrumbs: readonly FormPageCrumb[]
}

function ThreadEditLoader({
  forum,
  threadId,
  courseMaxUploadBytes,
  breadcrumbs,
}: ThreadEditLoaderProps) {
  const { t } = useI18n()
  const threadQuery = useForumThreadQuery(threadId)
  const [loaded, setLoaded] = useState<ForumThread | null>(null)

  if (loaded === null && threadQuery.isFetchedAfterMount && !threadQuery.isError && threadQuery.data !== undefined) {
    setLoaded(threadQuery.data)
  }

  if (loaded !== null) {
    if (loaded.forum_id !== forum.activity.id) {
      return (
        <FormPageUnavailable
          title={t('activity.forum.threadFormEditTitle')}
          breadcrumbs={breadcrumbs}
          fallbackPath={activityRoute(forum.activity)}
          width="wide"
          message={{
            title: t('activity.forum.threadNotFoundTitle'),
            body: t('activity.forum.threadNotFoundBody'),
          }}
        />
      )
    }
    if (!loaded.can_edit) {
      return (
        <FormPageUnavailable
          title={t('activity.forum.threadFormEditTitle')}
          breadcrumbs={breadcrumbs}
          fallbackPath={forumThreadRoute(forum.activity.course_id, forum.activity.id, loaded.id)}
          width="wide"
          message={{
            title: t('formPage.forbiddenTitle'),
            body: loaded.locked
              ? t('activity.forum.threadLockedError')
              : t('activity.forum.threadForbidden'),
          }}
        />
      )
    }
    return (
      <ThreadFormBody
        key={loaded.id}
        forum={forum}
        courseMaxUploadBytes={courseMaxUploadBytes}
        existingThread={loaded}
        initial={{ title: loaded.title, bodyHtml: loaded.body_html }}
        breadcrumbs={breadcrumbs}
      />
    )
  }

  return (
    <FormPageUnavailable
      title={t('activity.forum.threadFormEditTitle')}
      breadcrumbs={breadcrumbs}
      fallbackPath={activityRoute(forum.activity)}
      width="wide"
      error={threadQuery.isError ? threadQuery.error : undefined}
      onRetry={() => void threadQuery.refetch()}
      loadingLabel={t('activity.forum.loadingThread')}
      notFound={{
        title: t('activity.forum.threadNotFoundTitle'),
        body: t('activity.forum.threadNotFoundBody'),
      }}
    />
  )
}

/**
 * Full-page create & edit form for forum topics, guarded by `useBlocker` via
 * `FormPage` and authored with `<RichTextEditor/>`.
 */
export function ForumThreadFormPage() {
  const { t } = useI18n()
  const { courseId = '', activityId = '', threadId } = useParams()
  const isEditing = threadId !== undefined && threadId !== ''
  const title = isEditing
    ? t('activity.forum.threadFormEditTitle')
    : t('activity.forum.threadFormCreateTitle')
  const fallbackPath = activityRoute({ course_id: courseId, id: activityId })

  const forumQuery = useForumQuery(activityId)
  const forum = forumQuery.data
  const courseQuery = useCourseQuery(forum?.activity.course_id ?? courseId)

  if (forum === undefined) {
    return (
      <FormPageUnavailable
        title={title}
        breadcrumbs={[{ label: title }]}
        fallbackPath={fallbackPath}
        width="wide"
        error={forumQuery.isError ? forumQuery.error : undefined}
        onRetry={() => void forumQuery.refetch()}
        loadingLabel={t('activity.forum.loading')}
        notFound={{ title: t('activity.notFoundTitle'), body: t('activity.notFoundBody') }}
      />
    )
  }

  if (forum.activity.course_id !== courseId) {
    return (
      <Navigate
        to={
          isEditing
            ? editForumThreadRoute(forum.activity.course_id, forum.activity.id, threadId)
            : newForumThreadRoute(forum.activity.course_id, forum.activity.id)
        }
        replace
      />
    )
  }

  const breadcrumbs: readonly FormPageCrumb[] = [
    ...(courseQuery.data !== undefined ? [courseCrumb(courseQuery.data)] : []),
    { label: forum.activity.title, to: activityRoute(forum.activity) },
    { label: title },
  ]

  if (!isEditing && !forum.can_create_thread) {
    return (
      <FormPageUnavailable
        title={title}
        breadcrumbs={breadcrumbs}
        fallbackPath={activityRoute(forum.activity)}
        width="wide"
        message={{
          title: t('formPage.forbiddenTitle'),
          body: t('activity.forum.threadForbidden'),
        }}
      />
    )
  }

  if (isEditing) {
    return (
      <ThreadEditLoader
        key={`${forum.activity.id}:${threadId}`}
        forum={forum}
        threadId={threadId}
        courseMaxUploadBytes={courseQuery.data?.max_upload_bytes}
        breadcrumbs={breadcrumbs}
      />
    )
  }

  return (
    <ThreadFormBody
      key={`${forum.activity.id}:new`}
      forum={forum}
      courseMaxUploadBytes={courseQuery.data?.max_upload_bytes}
      initial={EMPTY_THREAD_DRAFT}
      breadcrumbs={breadcrumbs}
    />
  )
}
