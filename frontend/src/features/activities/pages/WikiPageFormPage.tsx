import { AlertTriangle, RefreshCw } from 'lucide-react'
import { useCallback, useState } from 'react'
import { Navigate, useParams } from 'react-router'
import { ApiError } from '../../../api/types.ts'
import { RichTextEditor } from '../../../components/editor/RichTextEditor.tsx'
import type { FormPageCrumb } from '../../../components/layout/FormPageLayout.tsx'
import { Button, Input } from '../../../components/ui/index.ts'
import { useI18n } from '../../../core/i18n/index.ts'
import { FormPage } from '../../courses/components/FormPage.tsx'
import { FormPageUnavailable } from '../../courses/components/FormPageUnavailable.tsx'
import { useCourseQuery } from '../../courses/hooks/useCourseQueries.ts'
import { hasChanges } from '../../courses/utils/changes.ts'
import { courseCrumb } from '../../courses/utils/routes.ts'
import { uploadCourseMedia } from '../api.ts'
import {
  activityRoute,
  editWikiPageRoute,
  invalidField,
  newWikiPageRoute,
  wikiPageRoute,
} from '../utils/format.ts'
import { getWikiPage } from '../wiki/api.ts'
import {
  deriveWikiSlug,
  draftFromWikiPage,
  EMPTY_WIKI_PAGE_DRAFT,
  MAX_EDIT_SUMMARY,
  MAX_PAGE_SLUG,
  MAX_PAGE_TITLE,
  parseCreateWikiPageDraft,
  parseUpdateWikiPageDraft,
} from '../wiki/guards.ts'
import type { Wiki, WikiPage, WikiPageDraft } from '../wiki/types.ts'
import { useWikiMutations, useWikiPageQuery, useWikiQuery } from '../wiki/useWikiQueries.ts'

interface WikiPageFormProps {
  readonly wiki: Wiki
  readonly page?: WikiPage
  readonly courseMaxUploadBytes?: number
  readonly breadcrumbs: readonly FormPageCrumb[]
}

function WikiPageForm({ wiki, page, courseMaxUploadBytes, breadcrumbs }: WikiPageFormProps) {
  const { t } = useI18n()
  const { activity } = wiki
  const { createPage, updatePage } = useWikiMutations(activity.id)

  const [baseVersion, setBaseVersion] = useState<number>(page?.current_version_number ?? 1)
  const [initial, setInitial] = useState<WikiPageDraft>(() =>
    page !== undefined ? draftFromWikiPage(page) : EMPTY_WIKI_PAGE_DRAFT,
  )
  const [draft, setDraft] = useState<WikiPageDraft>(initial)
  const [versionConflict, setVersionConflict] = useState(false)
  const [reloadingLatest, setReloadingLatest] = useState(false)
  const [reloadedVersion, setReloadedVersion] = useState<number | null>(null)

  const change = (changes: Partial<WikiPageDraft>) =>
    setDraft((current) => ({ ...current, ...changes }))

  const handleImageUpload = useCallback(
    async (file: File): Promise<{ readonly url: string }> => {
      const uploaded = await uploadCourseMedia(activity.course_id, file)
      return { url: uploaded.url }
    },
    [activity.course_id],
  )

  const handleReloadLatest = async () => {
    if (page === undefined) {
      return
    }
    setReloadingLatest(true)
    try {
      const latest = await getWikiPage(activity.id, page.id)
      const nextDraft = draftFromWikiPage(latest)
      setBaseVersion(latest.current_version_number)
      setInitial(nextDraft)
      setDraft(nextDraft)
      setVersionConflict(false)
      setReloadedVersion(latest.current_version_number)
    } finally {
      setReloadingLatest(false)
    }
  }

  const submit = async (): Promise<string> => {
    setVersionConflict(false)
    setReloadedVersion(null)
    if (page === undefined) {
      const parsed = parseCreateWikiPageDraft(draft)
      if (!parsed.ok) {
        throw invalidField(parsed.problem.field, problemMessage(parsed.problem.kind))
      }
      const created = await createPage.mutateAsync(parsed.input)
      return wikiPageRoute(activity, created.id)
    }

    const parsed = parseUpdateWikiPageDraft(draft, baseVersion)
    if (!parsed.ok) {
      throw invalidField(parsed.problem.field, problemMessage(parsed.problem.kind))
    }
    try {
      const updated = await updatePage.mutateAsync({ pageId: page.id, body: parsed.input })
      return wikiPageRoute(activity, updated.id)
    } catch (err) {
      if (err instanceof ApiError && err.status === 409 && err.code === 'wiki_version_conflict') {
        setVersionConflict(true)
      }
      throw err
    }
  }

  const problemMessage = (
    kind:
      | 'title_required'
      | 'title_too_long'
      | 'slug_invalid'
      | 'content_required'
      | 'summary_too_long',
  ): string => {
    switch (kind) {
      case 'title_required':
        return t('activity.wiki.titleRequired')
      case 'title_too_long':
        return t('activity.wiki.titleTooLong', { max: MAX_PAGE_TITLE })
      case 'slug_invalid':
        return t('activity.wiki.slugInvalid')
      case 'content_required':
        return t('activity.wiki.contentRequired')
      case 'summary_too_long':
        return t('activity.wiki.editSummaryTooLong', { max: MAX_EDIT_SUMMARY })
    }
  }

  const fallbackPath =
    page !== undefined ? wikiPageRoute(activity, page.id) : activityRoute(activity)
  const slugPreview = deriveWikiSlug(draft.title)

  return (
    <FormPage
      title={
        page !== undefined
          ? t('activity.wiki.formEditTitle')
          : t('activity.wiki.formCreateTitle')
      }
      description={
        page !== undefined
          ? `${t('activity.wiki.formDesc', { activity: activity.title })} ${t('activity.wiki.formVersionHint', { version: baseVersion })}`
          : t('activity.wiki.formDesc', { activity: activity.title })
      }
      breadcrumbs={breadcrumbs}
      fallbackPath={fallbackPath}
      width="wide"
      isDirty={hasChanges(draft, initial)}
      submitLabel={
        page !== undefined ? t('activity.wiki.savePage') : t('activity.wiki.createPage')
      }
      errorByStatus={{
        403: t('activity.wiki.pageForbidden'),
        404: t('activity.wiki.pageNotFoundBody'),
      }}
      errorByCode={{
        wiki_slug_exists: t('activity.wiki.errSlugExists'),
        wiki_locked: t('activity.wiki.errLocked'),
        wiki_page_locked: t('activity.wiki.errPageLocked'),
        wiki_version_conflict: t('activity.wiki.errVersionConflictBody'),
        rate_limited: t('activity.wiki.errRateLimited'),
      }}
      onSubmit={submit}
    >
      {(errors) => (
        <>
          {versionConflict && page !== undefined && (
            <div
              role="alert"
              className="space-y-3 rounded-sm border border-warning bg-warning-soft px-4 py-3 text-sm text-warning-foreground"
            >
              <div className="flex items-start gap-2.5">
                <AlertTriangle className="mt-0.5 h-4 w-4 shrink-0" aria-hidden="true" />
                <div className="space-y-1">
                  <p className="font-semibold">{t('activity.wiki.errVersionConflictTitle')}</p>
                  <p>{t('activity.wiki.errVersionConflictBody')}</p>
                </div>
              </div>
              <div>
                <Button
                  variant="secondary"
                  size="sm"
                  loading={reloadingLatest}
                  onClick={() => void handleReloadLatest()}
                >
                  <RefreshCw className="h-3.5 w-3.5" aria-hidden="true" />
                  <span>
                    {reloadingLatest
                      ? t('activity.wiki.reloadingLatest')
                      : t('activity.wiki.reloadLatestVersion')}
                  </span>
                </Button>
              </div>
            </div>
          )}

          {reloadedVersion !== null && (
            <div
              role="status"
              className="rounded-sm border border-success bg-success-soft px-4 py-2.5 text-sm text-success-foreground"
            >
              {t('activity.wiki.reloadedNotice', { version: reloadedVersion })}
            </div>
          )}

          <Input
            label={t('activity.wiki.titleLabel')}
            name="title"
            value={draft.title}
            onChange={(event) => change({ title: event.target.value })}
            placeholder={t('activity.wiki.titlePlaceholder')}
            error={errors['title']}
            maxLength={MAX_PAGE_TITLE}
            autoComplete="off"
            required
          />

          {page === undefined && (
            <Input
              label={t('activity.wiki.slugLabel')}
              name="slug"
              mono
              value={draft.slug}
              onChange={(event) => change({ slug: event.target.value })}
              placeholder={slugPreview !== '' ? slugPreview : 'halaman-baru'}
              hint={t('activity.wiki.slugHint')}
              error={errors['slug']}
              maxLength={MAX_PAGE_SLUG}
              autoComplete="off"
              spellCheck={false}
            />
          )}

          <RichTextEditor
            key={`${page?.id ?? 'new'}:v${baseVersion}`}
            label={t('activity.wiki.contentLabel')}
            value={draft.contentHtml}
            onChange={(contentHtml) => change({ contentHtml })}
            placeholder={t('activity.wiki.contentPlaceholder')}
            error={errors['content_html']}
            onImageUpload={wiki.can_manage ? handleImageUpload : undefined}
            imageMaxBytes={courseMaxUploadBytes}
          />

          <Input
            label={t('activity.wiki.editSummaryLabel')}
            name="edit_summary"
            value={draft.editSummary}
            onChange={(event) => change({ editSummary: event.target.value })}
            placeholder={t('activity.wiki.editSummaryPlaceholder')}
            error={errors['edit_summary']}
            maxLength={MAX_EDIT_SUMMARY}
            autoComplete="off"
          />
        </>
      )}
    </FormPage>
  )
}

function WikiPageEditLoader({
  pageId,
  ...props
}: Omit<WikiPageFormProps, 'page'> & { readonly pageId: string }) {
  const { t } = useI18n()
  const { activity } = props.wiki
  const query = useWikiPageQuery(activity.id, pageId)
  const [loaded, setLoaded] = useState<WikiPage | null>(null)
  if (loaded === null && query.isFetchedAfterMount && !query.isError && query.data !== undefined) {
    setLoaded(query.data)
  }

  if (loaded !== null && loaded.can_edit) {
    return <WikiPageForm {...props} page={loaded} />
  }
  return (
    <FormPageUnavailable
      title={t('activity.wiki.formEditTitle')}
      breadcrumbs={props.breadcrumbs}
      fallbackPath={activityRoute(activity)}
      width="wide"
      error={query.isError ? query.error : undefined}
      onRetry={() => void query.refetch()}
      loadingLabel={t('activity.wiki.loadingPage')}
      notFound={{
        title: t('activity.wiki.pageNotFoundTitle'),
        body: t('activity.wiki.pageNotFoundBody'),
      }}
      message={
        loaded !== null
          ? {
              title: t('formPage.forbiddenTitle'),
              body: loaded.locked
                ? t('activity.wiki.errPageLocked')
                : t('activity.wiki.pageForbidden'),
            }
          : undefined
      }
    />
  )
}

/** Dedicated full-page form to create or edit a wiki page with useBlocker unsaved-changes guard. */
export function WikiPageFormPage() {
  const { t } = useI18n()
  const { courseId = '', activityId = '', pageId } = useParams()
  const editing = pageId !== undefined && pageId !== ''
  const title = editing
    ? t('activity.wiki.formEditTitle')
    : t('activity.wiki.formCreateTitle')
  const fallbackPath = activityRoute({ course_id: courseId, id: activityId })

  const query = useWikiQuery(activityId)
  const wiki = query.data
  const course = useCourseQuery(wiki?.activity.course_id ?? courseId).data

  if (wiki === undefined) {
    return (
      <FormPageUnavailable
        title={title}
        breadcrumbs={[{ label: title }]}
        fallbackPath={fallbackPath}
        width="wide"
        error={query.isError ? query.error : undefined}
        onRetry={() => void query.refetch()}
        loadingLabel={t('activity.wiki.loading')}
        notFound={{ title: t('activity.notFoundTitle'), body: t('activity.notFoundBody') }}
      />
    )
  }

  const { activity } = wiki
  if (activity.course_id !== courseId) {
    return (
      <Navigate
        to={
          editing
            ? editWikiPageRoute(activity.course_id, activity.id, pageId)
            : newWikiPageRoute(activity.course_id, activity.id)
        }
        replace
      />
    )
  }

  const breadcrumbs: readonly FormPageCrumb[] = [
    ...(course !== undefined ? [courseCrumb(course)] : []),
    { label: activity.title, to: activityRoute(activity) },
    { label: title },
  ]
  const shared = { wiki, courseMaxUploadBytes: course?.max_upload_bytes, breadcrumbs }

  if (editing) {
    return <WikiPageEditLoader key={`${activity.id}:${pageId}`} pageId={pageId} {...shared} />
  }
  if (!wiki.can_create_page) {
    return (
      <FormPageUnavailable
        title={title}
        breadcrumbs={breadcrumbs}
        fallbackPath={activityRoute(activity)}
        width="wide"
        message={{
          title: t('formPage.forbiddenTitle'),
          body: wiki.locked ? t('activity.wiki.errLocked') : t('activity.wiki.pageForbidden'),
        }}
      />
    )
  }
  return <WikiPageForm key={`${activity.id}:new`} {...shared} />
}
