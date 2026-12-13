import {
  ArrowLeft,
  Lock,
  Pencil,
  Pin,
  PinOff,
  Reply,
  Send,
  Trash2,
  Unlock,
  X,
} from 'lucide-react'
import { useCallback, useMemo, useRef, useState } from 'react'
import type { FormEvent } from 'react'
import { Link, Navigate, useNavigate, useParams } from 'react-router'
import { ApiError } from '../../../api/types.ts'
import { RichTextEditor } from '../../../components/editor/RichTextEditor.tsx'
import { UnsavedChangesDialog } from '../../../components/layout/UnsavedChangesDialog.tsx'
import { useReturnToState } from '../../../components/layout/formPageNavigation.ts'
import {
  releaseUnsavedChangesGuard,
  useUnsavedChangesGuard,
} from '../../../components/layout/useUnsavedChangesGuard.ts'
import { SafeContent } from '../../../components/ui/SafeContent.tsx'
import { Button, buttonClassName, cn } from '../../../components/ui/index.ts'
import { useRegisterCourseEditContext } from '../../../core/editmode/index.ts'
import { useI18n } from '../../../core/i18n/index.ts'
import { ExtensionSlot } from '../../../core/plugins/index.ts'
import { ConfirmDialog } from '../../courses/components/ConfirmDialog.tsx'
import { ErrorNotice } from '../../courses/components/Feedback.tsx'
import { Pagination } from '../../courses/components/Pagination.tsx'
import { useCourseIndexSidebar } from '../../courses/hooks/useCourseIndexSidebar.tsx'
import { useCanEditCourse } from '../../courses/hooks/useCoursePermissions.ts'
import { useCourseQuery } from '../../courses/hooks/useCourseQueries.ts'
import { toFormError } from '../../courses/utils/format.ts'
import { uploadCourseMedia } from '../api.ts'
import { ForumAuthorAvatar, ForumLiveIndicator } from '../components/ForumChrome.tsx'
import { groupForumPosts, isRichHtmlBlank } from '../forum/threadTree.ts'
import type { ForumPost } from '../forum/types.ts'
import {
  FORUM_POSTS_PAGE_SIZE,
  useForumPostMutations,
  useForumPostsQuery,
  useForumQuery,
  useForumThreadMutations,
  useForumThreadQuery,
} from '../forum/useForumQueries.ts'
import { useForumSocket } from '../forum/useForumSocket.ts'
import { useCanManageActivities } from '../hooks/useActivityPermissions.ts'
import {
  activityRoute,
  editForumThreadRoute,
  formatDateTime,
  forumThreadRoute,
} from '../utils/format.ts'

export function ForumThreadPage() {
  const { t, locale, formatNumber } = useI18n()
  const { courseId = '', activityId = '', threadId = '' } = useParams()
  const navigate = useNavigate()
  const returnTo = useReturnToState()
  const composerRef = useRef<HTMLDivElement>(null)

  const [postsPage, setPostsPage] = useState(1)
  const [deletedLive, setDeletedLive] = useState(false)
  const [deletingThread, setDeletingThread] = useState(false)
  const [deletingPost, setDeletingPost] = useState<ForumPost | null>(null)
  const [moderationError, setModerationError] = useState<string | null>(null)

  // Reply composer state
  const [replyingTo, setReplyingTo] = useState<ForumPost | null>(null)
  const [replyHtml, setReplyHtml] = useState('')
  const [replyError, setReplyError] = useState<string | null>(null)

  // Inline post edit state
  const [editingPost, setEditingPost] = useState<ForumPost | null>(null)
  const [editPostHtml, setEditPostHtml] = useState('')
  const [editPostError, setEditPostError] = useState<string | null>(null)

  const forumQuery = useForumQuery(activityId)
  const forum = forumQuery.data
  const resolvedCourseId = forum?.activity.course_id ?? courseId
  const courseQuery = useCourseQuery(resolvedCourseId)
  const categoryId = courseQuery.data?.category_id

  const canEditCourse = useCanEditCourse(
    resolvedCourseId,
    categoryId !== undefined ? [categoryId] : [],
  )
  const canManageActivities = useCanManageActivities(resolvedCourseId, categoryId)
  const courseEditContext = useMemo(
    () =>
      courseQuery.data !== undefined
        ? {
            courseId: courseQuery.data.id,
            createdBy: courseQuery.data.created_by,
            hasEditCapability: canManageActivities || canEditCourse,
          }
        : null,
    [canEditCourse, canManageActivities, courseQuery.data],
  )
  useRegisterCourseEditContext(courseEditContext)
  useCourseIndexSidebar({ course: courseQuery.data, activeActivityId: activityId })

  const socket = useForumSocket(activityId, {
    enabled: forum !== undefined && !deletedLive,
    threadId,
    onActiveThreadDeleted: () => setDeletedLive(true),
  })

  const threadQuery = useForumThreadQuery(threadId, {
    enabled: forum !== undefined && !deletedLive,
    fallbackPolling: socket.fallbackPolling,
  })
  const postsQuery = useForumPostsQuery(
    threadId,
    {
      limit: FORUM_POSTS_PAGE_SIZE,
      offset: (postsPage - 1) * FORUM_POSTS_PAGE_SIZE,
    },
    {
      enabled: threadQuery.data !== undefined && !deletedLive,
      fallbackPolling: socket.fallbackPolling,
    },
  )

  const threadMutations = useForumThreadMutations(activityId)
  const postMutations = useForumPostMutations(activityId, threadId)

  const hasUnsavedReply = !isRichHtmlBlank(replyHtml)
  const hasUnsavedPostEdit =
    editingPost !== null && editPostHtml !== editingPost.body_html
  const unsavedGuard = useUnsavedChangesGuard(hasUnsavedReply || hasUnsavedPostEdit)

  const handleImageUpload = useCallback(
    async (file: File): Promise<{ readonly url: string }> => {
      const uploaded = await uploadCourseMedia(resolvedCourseId, file)
      return { url: uploaded.url }
    },
    [resolvedCourseId],
  )
  const imageUploadHandler = forum?.can_manage ? handleImageUpload : undefined

  const groupedPosts = useMemo(
    () => groupForumPosts(postsQuery.data?.items ?? []),
    [postsQuery.data?.items],
  )

  const slotContext = useMemo(
    () => ({
      courseId: resolvedCourseId,
      forumId: activityId,
      threadId,
    }),
    [activityId, resolvedCourseId, threadId],
  )

  if (forum !== undefined && forum.activity.course_id !== courseId) {
    return (
      <Navigate
        to={forumThreadRoute(forum.activity.course_id, forum.activity.id, threadId)}
        replace
      />
    )
  }

  const backToForumHref = activityRoute({ course_id: resolvedCourseId, id: activityId })

  const handleTogglePin = async () => {
    const current = threadQuery.data
    if (current === undefined) {
      return
    }
    setModerationError(null)
    try {
      await threadMutations.update.mutateAsync({
        threadId: current.id,
        body: { pinned: !current.pinned },
      })
    } catch {
      setModerationError(t('activity.forum.moderationError'))
    }
  }

  const handleToggleLock = async () => {
    const current = threadQuery.data
    if (current === undefined) {
      return
    }
    setModerationError(null)
    try {
      await threadMutations.update.mutateAsync({
        threadId: current.id,
        body: { locked: !current.locked },
      })
    } catch {
      setModerationError(t('activity.forum.moderationError'))
    }
  }

  const handleDeleteThread = async () => {
    const current = threadQuery.data
    if (current === undefined) {
      return
    }
    await threadMutations.remove.mutateAsync(current.id)
    releaseUnsavedChangesGuard()
    await navigate(backToForumHref, { replace: true })
  }

  const handleReplySubmit = async (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault()
    if (isRichHtmlBlank(replyHtml)) {
      setReplyError(t('activity.forum.replyRequired'))
      return
    }
    setReplyError(null)
    try {
      await postMutations.create.mutateAsync({
        body_html: replyHtml,
        ...(replyingTo !== null ? { parent_post_id: replyingTo.id } : {}),
      })
      setReplyHtml('')
      setReplyingTo(null)
    } catch (error: unknown) {
      const formErr = toFormError(
        error,
        { 403: t('activity.forum.replyForbidden') },
        { thread_locked: t('activity.forum.threadLockedError') },
        locale,
      )
      setReplyError(formErr.message)
    }
  }

  const startEditPost = (post: ForumPost) => {
    setEditingPost(post)
    setEditPostHtml(post.body_html)
    setEditPostError(null)
  }

  const cancelEditPost = () => {
    setEditingPost(null)
    setEditPostHtml('')
    setEditPostError(null)
  }

  const handleSavePostEdit = async (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault()
    if (editingPost === null) {
      return
    }
    if (isRichHtmlBlank(editPostHtml)) {
      setEditPostError(t('activity.forum.replyRequired'))
      return
    }
    setEditPostError(null)
    try {
      await postMutations.update.mutateAsync({
        postId: editingPost.id,
        body: { body_html: editPostHtml },
      })
      cancelEditPost()
    } catch (error: unknown) {
      const formErr = toFormError(
        error,
        { 403: t('activity.forum.threadForbidden') },
        { thread_locked: t('activity.forum.threadLockedError') },
        locale,
      )
      setEditPostError(formErr.message)
    }
  }

  const startReplyTo = (post: ForumPost) => {
    setReplyingTo(post)
    setReplyError(null)
    composerRef.current?.scrollIntoView({ behavior: 'smooth', block: 'center' })
  }

  const thread = threadQuery.data
  const loading = forumQuery.isPending || (forum !== undefined && threadQuery.isPending && !deletedLive)
  const loadError = forumQuery.isError ? forumQuery.error : threadQuery.isError ? threadQuery.error : null

  return (
    <div className="space-y-6">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <Link
          to={backToForumHref}
          className={buttonClassName('ghost', 'sm', '-ms-2.5 max-w-full')}
        >
          <ArrowLeft className="h-3.5 w-3.5 shrink-0 rtl:rotate-180" aria-hidden="true" />
          <span className="truncate">
            {forum !== undefined ? forum.activity.title : t('activity.forum.backToForum')}
          </span>
        </Link>

        {forum !== undefined && !deletedLive && (
          <ForumLiveIndicator
            state={socket.connectionState}
            onRefresh={socket.reconnectNow}
            refreshing={threadQuery.isFetching || postsQuery.isFetching}
          />
        )}
      </div>

      {deletedLive ? (
        <section className="space-y-4 rounded-md border border-border bg-surface p-6 shadow-card sm:p-8">
          <h1 className="font-display text-2xl font-medium text-foreground">
            {t('activity.forum.threadNotFoundTitle')}
          </h1>
          <p className="max-w-prose text-sm text-text-muted">
            {t('activity.forum.threadDeletedNotice')}
          </p>
          <div>
            <Link to={backToForumHref} className={buttonClassName('secondary', 'sm')}>
              <ArrowLeft className="h-3.5 w-3.5 rtl:rotate-180" aria-hidden="true" />
              <span>{t('activity.forum.backToForum')}</span>
            </Link>
          </div>
        </section>
      ) : loading ? (
        <p aria-live="polite" className="text-sm text-text-muted">
          {t('activity.forum.loadingThread')}
        </p>
      ) : loadError !== null || forum === undefined || thread === undefined ? (
        (() => {
          const status = loadError instanceof ApiError ? loadError.status : 0
          if (status === 403 || status === 404) {
            return (
              <section className="space-y-2 rounded-md border border-border bg-surface p-6 shadow-card sm:p-8">
                <h1 className="font-display text-2xl font-medium text-foreground">
                  {status === 403
                    ? t('activity.forbiddenTitle')
                    : t('activity.forum.threadNotFoundTitle')}
                </h1>
                <p className="max-w-prose text-sm text-text-muted">
                  {status === 403
                    ? t('activity.forbiddenBody')
                    : t('activity.forum.threadNotFoundBody')}
                </p>
              </section>
            )
          }
          return (
            <ErrorNotice
              message={toFormError(loadError, {}, {}, locale).message}
              onRetry={() => {
                if (forumQuery.isError) {
                  void forumQuery.refetch()
                } else {
                  void threadQuery.refetch()
                }
              }}
            />
          )
        })()
      ) : (
        <>
          {moderationError !== null && <ErrorNotice message={moderationError} />}

          {/* Thread Header & Opening Message */}
          <article className="space-y-5 rounded-md border border-border bg-surface p-6 shadow-card sm:p-7">
            <header className="space-y-4 border-b border-border pb-5">
              <div className="space-y-2">
                {(thread.pinned || thread.locked) && (
                  <div className="flex flex-wrap items-center gap-3 text-xs">
                    {thread.pinned && (
                      <span className="inline-flex items-center gap-1 font-medium text-accent-foreground">
                        <Pin className="h-3.5 w-3.5" aria-hidden="true" />
                        <span>{t('activity.forum.pinnedLabel')}</span>
                      </span>
                    )}
                    {thread.locked && (
                      <span className="inline-flex items-center gap-1 text-text-muted">
                        <Lock className="h-3.5 w-3.5" aria-hidden="true" />
                        <span>{t('activity.forum.lockedLabel')}</span>
                      </span>
                    )}
                  </div>
                )}

                <h1 className="font-display text-2xl leading-tight font-medium tracking-tight wrap-anywhere text-foreground sm:text-3xl">
                  {thread.title}
                </h1>
              </div>

              <div className="flex flex-wrap items-center justify-between gap-4">
                <div className="flex items-center gap-3">
                  <ForumAuthorAvatar author={thread.author} />
                  <div className="min-w-0 text-sm">
                    <p className="font-medium text-foreground">
                      {thread.author?.full_name ?? t('activity.forum.unknownAuthor')}
                    </p>
                    <p className="flex flex-wrap items-center gap-x-2 text-xs text-text-muted">
                      <time dateTime={thread.created_at}>
                        {formatDateTime(thread.created_at, locale)}
                      </time>
                      {thread.updated_at !== thread.created_at && (
                        <span>· {t('activity.forum.editedLabel')}</span>
                      )}
                    </p>
                  </div>
                </div>

                {(forum.can_manage || thread.can_edit || thread.can_delete) && (
                  <div className="flex flex-wrap items-center gap-1.5">
                    {forum.can_manage && (
                      <>
                        <Button
                          variant="secondary"
                          size="sm"
                          disabled={threadMutations.update.isPending}
                          onClick={() => void handleTogglePin()}
                        >
                          {thread.pinned ? (
                            <PinOff className="h-3.5 w-3.5" aria-hidden="true" />
                          ) : (
                            <Pin className="h-3.5 w-3.5" aria-hidden="true" />
                          )}
                          <span>
                            {thread.pinned
                              ? t('activity.forum.unpinAction')
                              : t('activity.forum.pinAction')}
                          </span>
                        </Button>
                        <Button
                          variant="secondary"
                          size="sm"
                          disabled={threadMutations.update.isPending}
                          onClick={() => void handleToggleLock()}
                        >
                          {thread.locked ? (
                            <Unlock className="h-3.5 w-3.5" aria-hidden="true" />
                          ) : (
                            <Lock className="h-3.5 w-3.5" aria-hidden="true" />
                          )}
                          <span>
                            {thread.locked
                              ? t('activity.forum.unlockAction')
                              : t('activity.forum.lockAction')}
                          </span>
                        </Button>
                      </>
                    )}
                    {thread.can_edit && (
                      <Link
                        to={editForumThreadRoute(resolvedCourseId, activityId, thread.id)}
                        state={returnTo}
                        className={buttonClassName('ghost', 'sm')}
                      >
                        <Pencil className="h-3.5 w-3.5" aria-hidden="true" />
                        <span>{t('activity.forum.editThread')}</span>
                      </Link>
                    )}
                    {thread.can_delete && (
                      <Button
                        variant="ghost-danger"
                        size="sm"
                        onClick={() => setDeletingThread(true)}
                      >
                        <Trash2 className="h-3.5 w-3.5" aria-hidden="true" />
                        <span>{t('activity.forum.deleteThread')}</span>
                      </Button>
                    )}
                  </div>
                )}
              </div>
            </header>

            <SafeContent content={thread.body_html} format="html" />
          </article>

          {/* Replies Section */}
          <section
            aria-labelledby="forum-replies-heading"
            className="overflow-hidden rounded-md border border-border bg-surface shadow-card"
          >
            <div className="flex items-baseline justify-between gap-3 border-b border-border px-6 py-4">
              <h2
                id="forum-replies-heading"
                className="font-display text-xl font-medium tracking-tight text-foreground"
              >
                {t('activity.forum.repliesHeading')}
              </h2>
              <span className="font-mono text-xs tabular-nums text-text-muted">
                {thread.reply_count === 0
                  ? t('activity.forum.noRepliesYet')
                  : thread.reply_count === 1
                    ? t('activity.forum.replyCountOne')
                    : t('activity.forum.replyCount', {
                        count: formatNumber(thread.reply_count),
                      })}
              </span>
            </div>

            {postsQuery.isPending ? (
              <p aria-live="polite" className="px-6 py-6 text-sm text-text-muted">
                {t('activity.forum.loadingPosts')}
              </p>
            ) : postsQuery.isError ? (
              <div className="p-6">
                <ErrorNotice
                  message={toFormError(postsQuery.error, {}, {}, locale).message}
                  onRetry={() => void postsQuery.refetch()}
                />
              </div>
            ) : groupedPosts.length === 0 ? (
              <p className="px-6 py-8 text-sm text-text-muted">
                {t('activity.forum.noRepliesBody')}
              </p>
            ) : (
              <ol className="divide-y divide-border">
                {groupedPosts.map(({ post, replies, isOrphanReply }) => (
                  <li
                    key={post.id}
                    className={cn('px-6 py-5', isOrphanReply && 'ps-10 sm:ps-12')}
                  >
                    <ForumPostItem
                      post={post}
                      canReply={thread.can_reply && !post.deleted && isOrphanReply !== true}
                      isEditing={editingPost?.id === post.id}
                      editHtml={editPostHtml}
                      editError={editPostError}
                      savingEdit={postMutations.update.isPending}
                      imageUploadHandler={imageUploadHandler}
                      courseMaxUploadBytes={courseQuery.data?.max_upload_bytes}
                      onReply={() => startReplyTo(post)}
                      onStartEdit={() => startEditPost(post)}
                      onCancelEdit={cancelEditPost}
                      onEditChange={setEditPostHtml}
                      onSaveEdit={handleSavePostEdit}
                      onDelete={() => setDeletingPost(post)}
                    />

                    {replies.length > 0 && (
                      <ol className="mt-4 ms-4 divide-y divide-border border-s-2 border-border ps-4 sm:ms-8 sm:ps-5">
                        {replies.map((child) => (
                          <li key={child.id} className="py-3.5 first:pt-1 last:pb-0">
                            <ForumPostItem
                              post={child}
                              canReply={false}
                              compact
                              isEditing={editingPost?.id === child.id}
                              editHtml={editPostHtml}
                              editError={editPostError}
                              savingEdit={postMutations.update.isPending}
                              imageUploadHandler={imageUploadHandler}
                              courseMaxUploadBytes={courseQuery.data?.max_upload_bytes}
                              onStartEdit={() => startEditPost(child)}
                              onCancelEdit={cancelEditPost}
                              onEditChange={setEditPostHtml}
                              onSaveEdit={handleSavePostEdit}
                              onDelete={() => setDeletingPost(child)}
                            />
                          </li>
                        ))}
                      </ol>
                    )}
                  </li>
                ))}
              </ol>
            )}
          </section>

          <Pagination
            page={postsPage}
            pageSize={FORUM_POSTS_PAGE_SIZE}
            total={postsQuery.data?.total ?? 0}
            busy={postsQuery.isFetching}
            onPageChange={setPostsPage}
          />

          {/* Reply Composer or Locked Banner */}
          <div ref={composerRef}>
            {thread.can_reply ? (
              <section className="space-y-4 rounded-md border border-border bg-surface p-6 shadow-card">
                {replyingTo !== null && (
                  <div className="flex flex-wrap items-center justify-between gap-2 rounded-sm border border-border bg-surface-muted/70 px-3 py-2 text-xs text-foreground">
                    <span className="inline-flex items-center gap-1.5 font-medium">
                      <Reply className="h-3.5 w-3.5 text-primary" aria-hidden="true" />
                      <span>
                        {t('activity.forum.replyingTo', {
                          author:
                            replyingTo.author?.full_name ?? t('activity.forum.unknownAuthor'),
                        })}
                      </span>
                    </span>
                    <button
                      type="button"
                      onClick={() => setReplyingTo(null)}
                      aria-label={t('activity.forum.cancelReplyTo')}
                      className="inline-flex cursor-pointer items-center gap-1 rounded-sm px-1.5 py-0.5 text-text-muted transition-colors hover:bg-surface hover:text-foreground focus-visible:outline-2 focus-visible:outline-primary"
                    >
                      <X className="h-3.5 w-3.5" aria-hidden="true" />
                      <span>{t('common.cancel')}</span>
                    </button>
                  </div>
                )}

                {replyError !== null && <ErrorNotice message={replyError} />}

                <form onSubmit={(event) => void handleReplySubmit(event)} className="space-y-4">
                  <RichTextEditor
                    label={t('activity.forum.replyEditorLabel')}
                    value={replyHtml}
                    onChange={(next) => {
                      setReplyHtml(next)
                      if (replyError !== null) {
                        setReplyError(null)
                      }
                    }}
                    placeholder={t('activity.forum.replyEditorPlaceholder')}
                    onImageUpload={imageUploadHandler}
                    imageMaxBytes={courseQuery.data?.max_upload_bytes}
                  />

                  <div className="flex flex-wrap items-center justify-end gap-2">
                    <Button
                      type="submit"
                      variant="primary"
                      disabled={postMutations.create.isPending}
                    >
                      <Send className="h-4 w-4" aria-hidden="true" />
                      <span>
                        {postMutations.create.isPending
                          ? t('activity.forum.replySending')
                          : t('activity.forum.replySubmit')}
                      </span>
                    </Button>
                  </div>
                </form>
              </section>
            ) : thread.locked ? (
              <div
                role="status"
                className="flex items-center gap-2.5 rounded-md border border-border bg-surface-muted/60 px-5 py-4 text-sm text-text-muted"
              >
                <Lock className="h-4 w-4 shrink-0" aria-hidden="true" />
                <span>{t('activity.forum.threadLockedBanner')}</span>
              </div>
            ) : null}
          </div>

          <ExtensionSlot name="forum.thread.after" context={slotContext} />

          {deletingThread && (
            <ConfirmDialog
              title={t('activity.forum.deleteThreadTitle')}
              confirmLabel={t('activity.forum.deleteThreadConfirm')}
              pendingLabel={t('common.deleting')}
              errorByStatus={{ 403: t('activity.forum.deleteThreadForbidden') }}
              errorByCode={{ thread_locked: t('activity.forum.threadLockedError') }}
              onConfirm={handleDeleteThread}
              onClose={() => setDeletingThread(false)}
            >
              <p>{t('activity.forum.deleteThreadBody', { title: thread.title })}</p>
            </ConfirmDialog>
          )}

          {deletingPost !== null && (
            <ConfirmDialog
              title={t('activity.forum.deletePostTitle')}
              confirmLabel={t('activity.forum.deletePostConfirm')}
              pendingLabel={t('common.deleting')}
              errorByStatus={{ 403: t('activity.forum.deletePostForbidden') }}
              errorByCode={{ thread_locked: t('activity.forum.threadLockedError') }}
              onConfirm={async () => {
                await postMutations.remove.mutateAsync(deletingPost.id)
                if (editingPost?.id === deletingPost.id) {
                  cancelEditPost()
                }
                if (replyingTo?.id === deletingPost.id) {
                  setReplyingTo(null)
                }
              }}
              onClose={() => setDeletingPost(null)}
            >
              <p>{t('activity.forum.deletePostBody')}</p>
            </ConfirmDialog>
          )}
        </>
      )}

      <UnsavedChangesDialog
        open={unsavedGuard.isConfirming}
        onStay={unsavedGuard.stay}
        onDiscard={unsavedGuard.discard}
      />
    </div>
  )
}

interface ForumPostItemProps {
  readonly post: ForumPost
  readonly canReply: boolean
  readonly compact?: boolean
  readonly isEditing: boolean
  readonly editHtml: string
  readonly editError: string | null
  readonly savingEdit: boolean
  readonly imageUploadHandler?: (file: File) => Promise<{ readonly url: string }>
  readonly courseMaxUploadBytes?: number
  readonly onReply?: () => void
  readonly onStartEdit: () => void
  readonly onCancelEdit: () => void
  readonly onEditChange: (html: string) => void
  readonly onSaveEdit: (event: FormEvent<HTMLFormElement>) => Promise<void>
  readonly onDelete: () => void
}

function ForumPostItem({
  post,
  canReply,
  compact = false,
  isEditing,
  editHtml,
  editError,
  savingEdit,
  imageUploadHandler,
  courseMaxUploadBytes,
  onReply,
  onStartEdit,
  onCancelEdit,
  onEditChange,
  onSaveEdit,
  onDelete,
}: ForumPostItemProps) {
  const { t, locale } = useI18n()

  if (post.deleted) {
    return (
      <p className="text-sm italic text-text-muted">
        {t('activity.forum.deletedPostPlaceholder')}
      </p>
    )
  }

  return (
    <article className="space-y-3">
      <div className="flex flex-wrap items-start justify-between gap-2">
        <div className="flex items-center gap-2.5">
          <ForumAuthorAvatar author={post.author} size={compact ? 'sm' : 'md'} />
          <div className="min-w-0">
            <p className="text-sm font-medium text-foreground">
              {post.author?.full_name ?? t('activity.forum.unknownAuthor')}
            </p>
            <p className="flex flex-wrap items-center gap-x-2 text-xs text-text-muted">
              <time dateTime={post.created_at}>{formatDateTime(post.created_at, locale)}</time>
              {post.updated_at !== post.created_at && (
                <span>· {t('activity.forum.editedLabel')}</span>
              )}
            </p>
          </div>
        </div>

        {!isEditing && (canReply || post.can_edit || post.can_delete) && (
          <div className="flex flex-wrap items-center gap-1">
            {canReply && onReply !== undefined && (
              <Button variant="ghost" size="sm" onClick={onReply}>
                <Reply className="h-3.5 w-3.5" aria-hidden="true" />
                <span>{t('activity.forum.replyAction')}</span>
              </Button>
            )}
            {post.can_edit && (
              <Button variant="ghost" size="sm" onClick={onStartEdit}>
                <Pencil className="h-3.5 w-3.5" aria-hidden="true" />
                <span>{t('common.edit')}</span>
              </Button>
            )}
            {post.can_delete && (
              <Button variant="ghost-danger" size="sm" onClick={onDelete}>
                <Trash2 className="h-3.5 w-3.5" aria-hidden="true" />
                <span>{t('common.delete')}</span>
              </Button>
            )}
          </div>
        )}
      </div>

      {isEditing ? (
        <form onSubmit={(event) => void onSaveEdit(event)} className="space-y-3">
          {editError !== null && <ErrorNotice message={editError} />}
          <RichTextEditor
            label={t('activity.forum.editPostLabel')}
            value={editHtml}
            onChange={onEditChange}
            onImageUpload={imageUploadHandler}
            imageMaxBytes={courseMaxUploadBytes}
          />
          <div className="flex flex-wrap items-center gap-2">
            <Button type="submit" variant="primary" size="sm" disabled={savingEdit}>
              {savingEdit ? t('common.saving') : t('common.saveChanges')}
            </Button>
            <Button type="button" variant="ghost" size="sm" onClick={onCancelEdit}>
              {t('common.cancel')}
            </Button>
          </div>
        </form>
      ) : (
        <SafeContent content={post.body_html} format="html" className="text-sm" />
      )}
    </article>
  )
}
