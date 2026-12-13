import { useState } from 'react'
import { useParams } from 'react-router'
import { ApiError } from '../../../api/types.ts'
import { RichTextEditor } from '../../../components/editor/RichTextEditor.tsx'
import type { FormPageCrumb } from '../../../components/layout/FormPageLayout.tsx'
import { Checkbox, Input } from '../../../components/ui/index.ts'
import { useI18n } from '../../../core/i18n/index.ts'
import { FormPage } from '../../courses/components/FormPage.tsx'
import { FormPageUnavailable } from '../../courses/components/FormPageUnavailable.tsx'
import { ADMIN_ROUTE } from '../../iam/utils/routes.ts'
import {
  usePortalAnnouncementMutations,
  usePortalAnnouncementQuery,
} from '../hooks/usePortalQueries.ts'
import type { PortalAnnouncement } from '../types.ts'
import {
  buildCreateAnnouncementRequest,
  buildUpdateAnnouncementRequest,
  draftFromAnnouncement,
  EMPTY_ANNOUNCEMENT_DRAFT,
  isAnnouncementDraftDirty,
  validateAnnouncementDraft,
} from '../utils/portalDraft.ts'
import type { AnnouncementDraft } from '../utils/portalDraft.ts'
import { ADMIN_PORTAL_ANNOUNCEMENTS_ROUTE } from '../utils/routes.ts'

interface AnnouncementFormBodyProps {
  readonly announcement: PortalAnnouncement | null
  readonly initial: AnnouncementDraft
  readonly breadcrumbs: readonly FormPageCrumb[]
}

function AnnouncementFormBody({
  announcement,
  initial,
  breadcrumbs,
}: AnnouncementFormBodyProps) {
  const { t } = useI18n()
  const { create, update } = usePortalAnnouncementMutations()
  const [draft, setDraft] = useState<AnnouncementDraft>(initial)

  const change = (patch: Partial<AnnouncementDraft>) =>
    setDraft((current) => ({ ...current, ...patch }))

  const submit = async (): Promise<string> => {
    const clientErrors = validateAnnouncementDraft(draft)
    if (Object.keys(clientErrors).length > 0) {
      const mapped: Record<string, string> = {}
      if (clientErrors.title === 'title_required') {
        mapped['title'] = t('portal.announcementForm.titleRequired')
      }
      if (clientErrors.body_html === 'body_required') {
        mapped['body_html'] = t('portal.announcementForm.bodyRequired')
      }
      throw new ApiError(400, 'validation_failed', t('form.checkMarkedFields'), mapped)
    }

    if (announcement === null) {
      await create.mutateAsync(buildCreateAnnouncementRequest(draft))
      return ADMIN_PORTAL_ANNOUNCEMENTS_ROUTE
    }
    const body = buildUpdateAnnouncementRequest(draft, announcement)
    if (Object.keys(body).length > 0) {
      await update.mutateAsync({ id: announcement.id, body })
    }
    return ADMIN_PORTAL_ANNOUNCEMENTS_ROUTE
  }

  return (
    <FormPage
      title={
        announcement === null
          ? t('portal.announcementForm.createTitle')
          : t('portal.announcementForm.editTitle')
      }
      description={
        announcement === null
          ? t('portal.announcementForm.createDesc')
          : t('portal.announcementForm.editDesc')
      }
      breadcrumbs={breadcrumbs}
      fallbackPath={ADMIN_PORTAL_ANNOUNCEMENTS_ROUTE}
      width="wide"
      isDirty={isAnnouncementDraftDirty(draft, initial)}
      submitLabel={
        announcement === null
          ? t('portal.announcementForm.submitCreate')
          : t('common.saveChanges')
      }
      errorByStatus={{
        403: t('portal.admin.forbidden'),
        404: t('portal.announcementForm.notFoundBody'),
      }}
      onSubmit={submit}
    >
      {(errors) => (
        <div className="space-y-5">
          <Input
            label={t('portal.announcementForm.titleLabel')}
            name="title"
            value={draft.title}
            onChange={(event) => change({ title: event.target.value })}
            placeholder={t('portal.announcementForm.titlePlaceholder')}
            error={errors['title']}
            maxLength={200}
            autoComplete="off"
            required
          />

          <RichTextEditor
            label={t('portal.announcementForm.bodyLabel')}
            value={draft.bodyHtml}
            onChange={(bodyHtml) => change({ bodyHtml })}
            placeholder={t('portal.announcementForm.bodyPlaceholder')}
            error={errors['body_html']}
          />

          <div className="space-y-3 border-t border-border pt-4">
            <Checkbox
              label={t('portal.announcementForm.publishedLabel')}
              hint={t('portal.announcementForm.publishedHint')}
              checked={draft.published}
              onChange={(event) => change({ published: event.target.checked })}
            />
            <Checkbox
              label={t('portal.announcementForm.pinnedLabel')}
              hint={t('portal.announcementForm.pinnedHint')}
              checked={draft.pinned}
              onChange={(event) => change({ pinned: event.target.checked })}
            />
          </div>
        </div>
      )}
    </FormPage>
  )
}

function AnnouncementEditor({ announcementId }: { readonly announcementId: string | undefined }) {
  const { t } = useI18n()
  const creating = announcementId === undefined
  const query = usePortalAnnouncementQuery(announcementId ?? '', !creating)

  const [taken, setTaken] = useState<{
    readonly announcement: PortalAnnouncement | null
    readonly initial: AnnouncementDraft
  } | null>(creating ? { announcement: null, initial: EMPTY_ANNOUNCEMENT_DRAFT } : null)

  if (!creating && taken === null && query.data !== undefined && query.isFetchedAfterMount) {
    setTaken({ announcement: query.data, initial: draftFromAnnouncement(query.data) })
  }

  const title = creating
    ? t('portal.announcementForm.createTitle')
    : t('portal.announcementForm.editTitle')
  const crumbs: readonly FormPageCrumb[] = [
    { label: t('admin.hubTitle'), to: ADMIN_ROUTE },
    { label: t('portal.admin.title'), to: ADMIN_PORTAL_ANNOUNCEMENTS_ROUTE },
  ]

  if (taken !== null) {
    return (
      <AnnouncementFormBody
        announcement={taken.announcement}
        initial={taken.initial}
        breadcrumbs={[...crumbs, { label: taken.announcement?.title ?? title }]}
      />
    )
  }

  return (
    <FormPageUnavailable
      title={title}
      breadcrumbs={[...crumbs, { label: title }]}
      fallbackPath={ADMIN_PORTAL_ANNOUNCEMENTS_ROUTE}
      width="wide"
      error={query.isError ? query.error : undefined}
      onRetry={() => void query.refetch()}
      loadingLabel={t('portal.announcementForm.loading')}
      forbidden={{ title: t('formPage.forbiddenTitle'), body: t('portal.admin.forbidden') }}
      notFound={{
        title: t('portal.announcementForm.notFoundTitle'),
        body: t('portal.announcementForm.notFoundBody'),
      }}
    />
  )
}

/** Dedicated full page for creating or editing a portal announcement (`useBlocker` + `<RichTextEditor/>`). */
export function PortalAnnouncementFormPage() {
  const { announcementId } = useParams()
  return <AnnouncementEditor key={announcementId ?? 'new'} announcementId={announcementId} />
}
